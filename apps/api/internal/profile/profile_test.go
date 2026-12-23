package profile_test

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"

	"alter/internal/memory"
	"alter/internal/platform/testkit"
	"alter/internal/profile"
)

func setup(t *testing.T) (*testkit.Env, *profile.Service) {
	t.Helper()
	e := testkit.New(t)
	people := profile.New(e.Deps)
	memories := memory.New(e.Deps, people)
	people.Note = memories.Note
	e.Use(people, memories)
	return e, people
}

// newcomer is a signed-in person who has done nothing yet.
func newcomer(e *testkit.Env) testkit.Member {
	m := testkit.Member{Subject: uuid.NewString(), Email: "new@example.test"}
	m.Token = e.Token(m.Subject, m.Email, func(jwt.MapClaims) {})
	return m
}

func scalar[T any](t *testing.T, e *testkit.Env, sql string, args ...any) T {
	t.Helper()
	var v T
	if err := e.Deps.DB.QueryRow(context.Background(), sql, args...).Scan(&v); err != nil {
		t.Fatal(err)
	}
	return v
}

func connect(t *testing.T, e *testkit.Env, a, b testkit.Member) {
	t.Helper()
	e.Exec(t, `INSERT INTO connections (a_id, b_id, category) VALUES (LEAST($1::uuid, $2::uuid), GREATEST($1::uuid, $2::uuid), 'sports')`, a.ID, b.ID)
}

func TestUnder18IsRefusedAndNothingIsStored(t *testing.T) {
	t.Parallel()
	e, _ := setup(t)
	m := newcomer(e)
	minor := e.Clock.Now().AddDate(-17, 0, 0).Format("2006-01-02")
	res := e.Do(t, m, "POST", "/v1/me/eligibility", map[string]any{"first_name": "Kid", "birth_date": minor})
	if res.Status != 403 || res.ErrorCode() != "under_age" {
		t.Fatalf("%d %s", res.Status, res.Body)
	}
	if n := scalar[int](t, e, `SELECT count(*) FROM profiles WHERE first_name <> '' OR birth_date IS NOT NULL OR onboarding_step <> 'eligibility'`); n != 0 {
		t.Fatal("something was stored about a minor")
	}
	// Nothing personal can be stored through another door either.
	for _, c := range []struct{ method, path, body string }{
		{"PATCH", "/v1/me", `{"first_name":"Kid"}`},
		{"PATCH", "/v1/me", `{"location":{"lat":43.6,"lng":-79.6}}`},
		{"POST", "/v1/me/photo", `{"content_type":"image/png","size":10}`},
		{"POST", "/v1/memories", `{"category":"interests","body":"Chess"}`},
	} {
		if res := e.Do(t, m, c.method, c.path, c.body); res.ErrorCode() != "eligibility_required" {
			t.Errorf("%s %s: %d %s", c.method, c.path, res.Status, res.Body)
		}
	}
	if res := e.Do(t, m, "PATCH", "/v1/me", `{"timezone":"America/Toronto"}`); res.Status != 200 {
		t.Fatalf("time zone: %d %s", res.Status, res.Body)
	}
}

func TestAgeFollowsTheMembersCalendar(t *testing.T) {
	t.Parallel()
	e, _ := setup(t)
	// At one instant it is a different date in Auckland and in Honolulu.
	now := e.Clock.Now()
	date := func(zone string) time.Time {
		loc, err := time.LoadLocation(zone)
		if err != nil {
			t.Fatal(err)
		}
		return now.In(loc)
	}
	try := func(zone, birth string) string {
		m := newcomer(e)
		testkit.Call[profile.Me](t, e, m, "PATCH", "/v1/me", map[string]string{"timezone": zone}, 200)
		return e.Do(t, m, "POST", "/v1/me/eligibility", map[string]string{"first_name": "Ada", "birth_date": birth}).ErrorCode()
	}
	for _, zone := range []string{"Pacific/Kiritimati", "America/Toronto", "Pacific/Pago_Pago"} {
		y, m, d := date(zone).Date()
		today := time.Date(y-18, m, d, 0, 0, 0, 0, time.UTC)
		if code := try(zone, today.Format("2006-01-02")); code != "" {
			t.Errorf("%s: turning 18 today was refused: %s", zone, code)
		}
		if code := try(zone, today.AddDate(0, 0, 1).Format("2006-01-02")); code != "under_age" {
			t.Errorf("%s: turning 18 tomorrow gave %q", zone, code)
		}
	}
}

func TestEligibility(t *testing.T) {
	t.Parallel()
	e, _ := setup(t)
	m := newcomer(e)
	for _, bad := range []string{`{"first_name":" ","birth_date":"1990-01-01"}`, `{"first_name":"A","birth_date":"1990-02-30"}`,
		`{"first_name":"A","birth_date":"1850-01-01"}`, `{"first_name":"A","birth_date":"3000-01-01"}`, `{"first_name":"a@b.com","birth_date":"1990-01-01"}`} {
		if res := e.Do(t, m, "POST", "/v1/me/eligibility", bad); res.Status != 422 {
			t.Errorf("%s: %d", bad, res.Status)
		}
	}
	good := map[string]string{"first_name": " Ada ", "birth_date": "1990-02-28"}
	me := testkit.Call[profile.Me](t, e, m, "POST", "/v1/me/eligibility", good, 200)
	if me.FirstName != "Ada" || me.OnboardingStep != "personality" || *me.BirthDate != "1990-02-28" || me.Plan != "free" {
		t.Fatalf("%+v", me)
	}
	testkit.Call[profile.Me](t, e, m, "POST", "/v1/me/eligibility", good, 200)
	good["birth_date"] = "1991-02-28"
	if res := e.Do(t, m, "POST", "/v1/me/eligibility", good); res.Status != 409 {
		t.Fatalf("birth date changed: %d", res.Status)
	}

	unverified := e.Member(t, "Una")
	e.Exec(t, `UPDATE profiles SET email_verified_at = NULL, onboarding_step = 'eligibility', birth_date = NULL WHERE id = $1`, unverified.ID)
	if res := e.Do(t, unverified, "POST", "/v1/me/eligibility", good); res.ErrorCode() != "email_unverified" {
		t.Fatalf("%d %s", res.Status, res.Body)
	}
}

func TestOnboardingOrder(t *testing.T) {
	t.Parallel()
	e, _ := setup(t)
	m := newcomer(e)
	post := func(step string) testkit.Response {
		return e.Do(t, m, "POST", "/v1/me/onboarding", map[string]string{"step": step})
	}
	if res := post("eligibility"); res.Status != 403 {
		t.Fatalf("eligibility without a birth date: %d", res.Status)
	}
	me := testkit.Call[profile.Me](t, e, m, "POST", "/v1/me/eligibility", map[string]string{"first_name": "Ada", "birth_date": "1990-01-01"}, 200)
	order := []string{"personality", "agent", "about", "privacy", "intention", "done"}
	supply := map[string]func(){
		"personality": func() {
			e.Exec(t, `INSERT INTO personality_results (profile_id, bank_version, answers, dimensions, archetype_id, summary) VALUES ($1, 1, '[]', '{}', 'x', 'x')`, me.ID)
		},
		"agent": func() {
			e.Exec(t, `INSERT INTO agents (profile_id, name, avatar_id, personality_id) VALUES ($1, 'Pip', 'moss', 'warm_encourager')`, me.ID)
			// Results of the personality check do not count as telling the agent something.
			e.Exec(t, `INSERT INTO memories (profile_id, category, key, body, source) VALUES ($1, 'personality', 'personality.novelty', 'x', 'onboarding')`, me.ID)
		},
		"about": func() {
			testkit.Call[any](t, e, m, "POST", "/v1/memories", map[string]string{"category": "interests", "body": "Tennis"}, 201)
		},
		"intention": func() {
			e.Exec(t, `INSERT INTO intentions (profile_id, category, objective, status) VALUES ($1, 'sports', 'Tennis', 'active')`, me.ID)
		},
	}
	for i, step := range order[:5] {
		for _, later := range order[i+1:] {
			if res := post(later); res.ErrorCode() != "step_not_ready" {
				t.Errorf("at %s, skipping to %s gave %d", step, later, res.Status)
			}
		}
		if add := supply[step]; add != nil {
			if step == "intention" {
				e.Exec(t, `INSERT INTO intentions (profile_id, category, objective) VALUES ($1, 'sports', 'A draft')`, me.ID)
			}
			if res := post(step); res.ErrorCode() != "step_not_ready" {
				t.Errorf("%s without its data gave %d", step, res.Status)
			}
			add()
		}
		got := testkit.Call[profile.Me](t, e, m, "POST", "/v1/me/onboarding", map[string]string{"step": step}, 200)
		if got.OnboardingStep != order[i+1] {
			t.Fatalf("after %s: %s", step, got.OnboardingStep)
		}
		if res := post(step); res.Status != 200 { // repeated tap
			t.Errorf("repeating %s: %d", step, res.Status)
		}
	}
	if res := post("nonsense"); res.Status != 422 {
		t.Error(res.Status)
	}
}

func TestLocationIsRoundedBeforeStorage(t *testing.T) {
	t.Parallel()
	e, _ := setup(t)
	m := e.Member(t, "Maya")
	me := testkit.Call[profile.Me](t, e, m, "PATCH", "/v1/me", `{"location":{"lat":43.589123,"lng":-79.644567},"area_label":"Mississauga"}`, 200)
	if !me.HasLocation {
		t.Fatal("no location")
	}
	got := scalar[string](t, e, `SELECT ST_Y(location::geometry) || ',' || ST_X(location::geometry) FROM profiles WHERE id = $1`, m.ID)
	if strings.Contains(got, "43.5891") || strings.Contains(got, "79.6445") {
		t.Fatalf("exact position stored: %s", got)
	}
	metres := scalar[float64](t, e, `SELECT ST_Distance(location, ST_MakePoint(-79.644567, 43.589123)::geography) FROM profiles WHERE id = $1`, m.ID)
	if metres > 900 {
		t.Fatalf("moved %f m", metres)
	}
	for _, body := range []string{`{"location":{"lat":91,"lng":0}}`, `{"location":{"lat":1}}`, `{"area_label":"12 Elm Street"}`,
		`{"area_label":"L5B 3C2"}`, `{"headline":"Text me on +1 416 555 0199"}`, `{"timezone":"Mars/Base"}`, `{"languages":[""]}`} {
		if res := e.Do(t, m, "PATCH", "/v1/me", body); res.Status != 422 {
			t.Errorf("%s: %d", body, res.Status)
		}
	}
	me = testkit.Call[profile.Me](t, e, m, "PATCH", "/v1/me", `{"location":null}`, 200)
	if me.HasLocation || me.AreaLabel != "Mississauga" {
		t.Fatalf("%+v", me)
	}
}

func TestDatingChoice(t *testing.T) {
	t.Parallel()
	e, _ := setup(t)
	m, other := e.MemberWithAgent(t, "Maya", "Pip"), e.MemberWithAgent(t, "Noah", "Bo")
	if testkit.Call[profile.Me](t, e, m, "GET", "/v1/me", nil, 200).DatingOptIn {
		t.Fatal("dating is on by default")
	}
	e.Exec(t, `UPDATE profiles SET email_verified_at = NULL WHERE id = $1`, m.ID)
	if res := e.Do(t, m, "PATCH", "/v1/me", `{"dating_opt_in":true}`); res.ErrorCode() != "email_unverified" {
		t.Fatalf("%d %s", res.Status, res.Body)
	}
	e.Exec(t, `UPDATE profiles SET email_verified_at = now(), birth_date = (now() - interval '17 years')::date WHERE id = $1`, m.ID)
	if res := e.Do(t, m, "PATCH", "/v1/me", `{"dating_opt_in":true}`); res.ErrorCode() != "under_age" {
		t.Fatalf("%d %s", res.Status, res.Body)
	}
	e.Exec(t, `UPDATE profiles SET birth_date = '1990-01-01' WHERE id = $1`, m.ID)
	testkit.Call[profile.Me](t, e, m, "PATCH", "/v1/me", `{"dating_opt_in":true}`, 200)

	for _, category := range []string{"dating", "sports"} {
		e.Exec(t, `INSERT INTO intentions (profile_id, category, objective, status) VALUES ($1, $2, 'x', 'active')`, m.ID, category)
		e.Exec(t, `WITH i AS (INSERT INTO investigations (category, seeker_id, candidate_id, pair_key) VALUES ($3, $1, $2, $3) RETURNING id)
			INSERT INTO discoveries (profile_id, other_id, investigation_id, direction, headline, message) SELECT $1, $2, id, 'outgoing', $3, 'x' FROM i`,
			m.ID, other.ID, category)
	}
	testkit.Call[profile.Me](t, e, m, "PATCH", "/v1/me", `{"dating_opt_in":false}`, 200)
	for sql, want := range map[string]string{
		`SELECT string_agg(category || ':' || status, ' ' ORDER BY category) FROM intentions`:    "dating:paused sports:active",
		`SELECT string_agg(category || ':' || state, ' ' ORDER BY category) FROM investigations`: "dating:closed sports:open",
		`SELECT string_agg(headline || ':' || status, ' ' ORDER BY headline) FROM discoveries`:   "dating:closed sports:new",
	} {
		if got := scalar[string](t, e, sql); got != want {
			t.Errorf("got %q, want %q", got, want)
		}
	}
}

func TestPersonShowsOnlyWhatIsAllowed(t *testing.T) {
	t.Parallel()
	e, people := setup(t)
	ctx := context.Background()
	maya, noah := e.MemberWithAgent(t, "Maya", "Pip"), e.MemberWithAgent(t, "Noah", "Bo")
	e.Exec(t, `UPDATE profiles SET headline = 'Learning tennis', area_label = 'Mississauga', photo_key = 'members/x/photo/secret.jpg',
		birth_date = '1990-05-01', location = ST_MakePoint(-79.64, 43.59)::geography WHERE id = $1`, noah.ID)
	e.Exec(t, `UPDATE profiles SET location = ST_MakePoint(-79.64, 43.65)::geography WHERE id = $1`, maya.ID)

	p, err := people.Person(ctx, e.Deps.DB, maya.ID, noah.ID)
	if err != nil {
		t.Fatal(err)
	}
	if p.FirstName != "Noah" || p.PhotoURL != nil || *p.DistanceBand != "Within 10 km" || *p.AgeRange != "35 to 44" ||
		*p.Headline != "Learning tennis" || p.Agent.Name != "Bo" || !p.Verified || p.TestMember {
		t.Fatalf("%+v", p)
	}
	connect(t, e, maya, noah)
	if p, _ = people.Person(ctx, e.Deps.DB, maya.ID, noah.ID); p.PhotoURL == nil || !strings.Contains(*p.PhotoURL, "secret.jpg") {
		t.Fatal("a connected member should see the photo")
	}
	e.Exec(t, `UPDATE connections SET ended_at = now()`)
	if p, _ = people.Person(ctx, e.Deps.DB, maya.ID, noah.ID); p.PhotoURL != nil {
		t.Fatal("the photo survived the end of the connection")
	}
	e.Exec(t, `UPDATE profiles SET synthetic = true WHERE id = $1`, noah.ID)
	if p, _ = people.Person(ctx, e.Deps.DB, maya.ID, noah.ID); !p.TestMember {
		t.Fatal("a test member is not labelled")
	}

	for name, change := range map[string][2]string{
		"blocked by them": {`INSERT INTO blocks VALUES ($1, $2)`, `DELETE FROM blocks WHERE $1::uuid IS NOT NULL AND $2::uuid IS NOT NULL`},
		"blocked by me":   {`INSERT INTO blocks VALUES ($2, $1)`, `DELETE FROM blocks WHERE $1::uuid IS NOT NULL AND $2::uuid IS NOT NULL`},
		"suspended":       {`UPDATE profiles SET suspended_at = now() WHERE id = $1 AND $2::uuid IS NOT NULL`, `UPDATE profiles SET suspended_at = NULL WHERE id = $1 AND $2::uuid IS NOT NULL`},
		"deleted":         {`UPDATE profiles SET deleted_at = now() WHERE id = $1 AND $2::uuid IS NOT NULL`, `UPDATE profiles SET deleted_at = NULL WHERE id = $1 AND $2::uuid IS NOT NULL`},
	} {
		e.Exec(t, change[0], noah.ID, maya.ID)
		if p, err := people.Person(ctx, e.Deps.DB, maya.ID, noah.ID); err != profile.ErrNoPerson {
			t.Errorf("%s: %+v %v", name, p, err)
		}
		e.Exec(t, change[1], noah.ID, maya.ID)
	}
	if _, err := people.Person(ctx, e.Deps.DB, maya.ID, uuid.New()); err != profile.ErrNoPerson {
		t.Error(err)
	}
}

func TestPhotoKeysBelongToTheirOwner(t *testing.T) {
	t.Parallel()
	e, _ := setup(t)
	maya, noah := e.Member(t, "Maya"), e.Member(t, "Noah")
	up := testkit.Call[struct{ URL, Key string }](t, e, maya, "POST", "/v1/me/photo", `{"content_type":"image/png","size":10}`, 200)
	if !strings.Contains(up.Key, maya.ID.String()) || up.URL == "" {
		t.Fatalf("%+v", up)
	}
	if res := e.Do(t, noah, "PUT", "/v1/me/photo", map[string]string{"key": up.Key}); res.Status != 404 {
		t.Fatalf("used another member's file: %d", res.Status)
	}
	for _, body := range []string{`{"content_type":"image/svg+xml","size":10}`, `{"content_type":"image/png","size":99999999}`} {
		if res := e.Do(t, maya, "POST", "/v1/me/photo", body); res.Status != 422 {
			t.Errorf("%s: %d", body, res.Status)
		}
	}
}

func TestUnreadCounts(t *testing.T) {
	t.Parallel()
	e, _ := setup(t)
	maya, noah := e.Member(t, "Maya"), e.Member(t, "Noah")
	connect(t, e, maya, noah)
	e.Exec(t, `INSERT INTO conversations (kind, connection_id) SELECT 'direct', id FROM connections`)
	e.Exec(t, `INSERT INTO conversation_members (conversation_id, profile_id) SELECT id, p FROM conversations, unnest(ARRAY[$1, $2]::uuid[]) p`, maya.ID, noah.ID)
	e.Exec(t, `INSERT INTO messages (conversation_id, sender_id, client_id, body) SELECT id, $1, gen_random_uuid(), 'hi' FROM conversations, generate_series(1, 3)`, noah.ID)
	e.Exec(t, `INSERT INTO notifications (profile_id, kind, title, dedupe_key) VALUES ($1, 'summary', 'x', 'x')`, maya.ID)
	e.Exec(t, `WITH i AS (INSERT INTO investigations (category, seeker_id, candidate_id, pair_key) VALUES ('sports', $1, $2, 'x') RETURNING id),
		d AS (INSERT INTO discoveries (profile_id, other_id, investigation_id, direction, headline, message) SELECT $1, $2, id, 'outgoing', 'x', 'x' FROM i)
		INSERT INTO disclosure_requests (owner_id, recipient_id, investigation_id, question, purpose, expires_at)
		SELECT $1, $2, id, q, 'x', at FROM i, (VALUES ('open', $3::timestamptz), ('old', $4::timestamptz)) v(q, at)`,
		maya.ID, noah.ID, e.Clock.Now().Add(time.Hour), e.Clock.Now().Add(-time.Hour))
	if got := testkit.Call[profile.Me](t, e, maya, "GET", "/v1/me", nil, 200).Unread; got != (profile.Unread{Discoveries: 1, Chats: 1, Notifications: 1, Approvals: 1}) {
		t.Errorf("maya: %+v", got)
	}
	if got := testkit.Call[profile.Me](t, e, noah, "GET", "/v1/me", nil, 200).Unread; got != (profile.Unread{}) {
		t.Errorf("noah: %+v", got)
	}
}

func TestProfileDetailsBecomeMemories(t *testing.T) {
	t.Parallel()
	e, _ := setup(t)
	m := e.Member(t, "Maya")
	testkit.Call[profile.Me](t, e, m, "PATCH", "/v1/me", `{"languages":["French","french"," English "],"area_label":"Mississauga"}`, 200)
	if got := scalar[string](t, e, `SELECT string_agg(body || ':' || visibility, '|' ORDER BY key) FROM memories`); got != "Speaks French, English:matching|Lives around Mississauga:private" {
		t.Fatal(got)
	}
	testkit.Call[profile.Me](t, e, m, "PATCH", "/v1/me", `{"languages":[],"area_label":""}`, 200)
	if n := scalar[int](t, e, `SELECT count(*) FROM memories`); n != 0 {
		t.Fatal(n)
	}
}

// Somebody may move their own location and read the distance each time. That must
// not find the edge of a circle around the other person: everyone in the same
// area of about 3 km looks the same from everywhere.
func TestDistanceBandsCannotLocateAPerson(t *testing.T) {
	t.Parallel()
	e, people := setup(t)
	ctx := context.Background()
	eve, maya, noah := e.Member(t, "Eve"), e.Member(t, "Maya"), e.Member(t, "Noah")
	at := func(m testkit.Member, lat, lng float64) {
		testkit.Call[profile.Me](t, e, m, "PATCH", "/v1/me", map[string]any{"location": map[string]float64{"lat": lat, "lng": lng}}, 200)
	}
	at(maya, 43.58, -79.66)
	at(noah, 43.60, -79.64) // about 2.7 km away from Maya
	bands := []string{"Within 5 km", "Within 10 km", "Within 25 km", "Within 50 km", "Within 100 km"}
	for lat := 43.40; lat < 43.80; lat += 0.02 {
		at(eve, lat, -79.65)
		var seen []string
		for _, m := range []testkit.Member{maya, noah} {
			p, err := people.Person(ctx, e.Deps.DB, eve.ID, m.ID)
			if err != nil {
				t.Fatal(err)
			}
			seen = append(seen, *p.DistanceBand)
			km := scalar[float64](t, e, `SELECT ST_Distance(a.location, b.location) / 1000 FROM profiles a, profiles b WHERE a.id = $1 AND b.id = $2`, eve.ID, m.ID)
			if i := slices.Index(bands, *p.DistanceBand); i >= 0 && km > []float64{5, 10, 25, 50, 100}[i] {
				t.Errorf("%q is untrue at %.1f km", *p.DistanceBand, km)
			}
		}
		if seen[0] != seen[1] {
			t.Errorf("from %.2f the two are told apart: %v", lat, seen)
		}
	}
}
