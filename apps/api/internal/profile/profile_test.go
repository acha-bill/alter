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

func TestPendingProfileCannotStoreDetails(t *testing.T) {
	t.Parallel()
	e, _ := setup(t)
	m := newcomer(e)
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

func TestEligibility(t *testing.T) {
	t.Parallel()
	e, _ := setup(t)
	m := newcomer(e)
	for _, bad := range []string{`{"first_name":" "}`, `{"first_name":"a@b.com"}`} {
		if res := e.Do(t, m, "POST", "/v1/me/eligibility", bad); res.Status != 422 {
			t.Errorf("%s: %d", bad, res.Status)
		}
	}
	good := map[string]string{"first_name": " Ada "}
	me := testkit.Call[profile.Me](t, e, m, "POST", "/v1/me/eligibility", good, 200)
	if me.FirstName != "Ada" || me.OnboardingStep != "about" || me.Plan != "free" {
		t.Fatalf("%+v", me)
	}
	testkit.Call[profile.Me](t, e, m, "POST", "/v1/me/eligibility", good, 200)
	if scalar[bool](t, e, `SELECT birth_date IS NOT NULL FROM profiles WHERE id=$1`, me.ID) {
		t.Fatal("unexpected date of birth")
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
		t.Fatalf("eligibility without a name: %d", res.Status)
	}
	me := testkit.Call[profile.Me](t, e, m, "POST", "/v1/me/eligibility", map[string]string{"first_name": "Ada"}, 200)
	order := []string{"about", "criteria", "agent", "privacy", "intention", "done"}
	supply := map[string]func(){
		"agent": func() {
			e.Exec(t, `INSERT INTO agents (profile_id, name, avatar_id, personality_id) VALUES ($1, 'Pip', 'moss', 'warm_encourager')`, me.ID)
		},
		"intention": func() {
			e.Exec(t, `INSERT INTO intentions (profile_id, category, objective, status) VALUES ($1, 'sports', 'Tennis', 'active')`, me.ID)
		},
	}
	for i, step := range order[:len(order)-1] {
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

func TestOnlyDirectoryCitiesHaveCoordinates(t *testing.T) {
	t.Parallel()
	e, _ := setup(t)
	m := e.Member(t, "Maya")
	me := testkit.Call[profile.Me](t, e, m, "PATCH", "/v1/me", `{"area_label":"Mississauga, Ontario, Canada"}`, 200)
	if !me.HasLocation || me.WideArea {
		t.Fatal("missing city centre")
	}
	if !scalar[bool](t, e, `SELECT ST_Equals(location::geometry,ST_SetSRID(ST_MakePoint(-79.658,43.579),4326)) FROM profiles WHERE id=$1`, m.ID) {
		t.Fatal("wrong centre")
	}
	for _, body := range []string{`{"location":{"lat":43.58,"lng":-79.63}}`, `{"area_label":"Port Credit, Mississauga"}`, `{"location":{"lat":1}}`, `{"area_label":"12 Elm Street"}`,
		`{"area_label":"Brooklyn, New York, United States"}`, `{"area_label":"Camden Town, England, United Kingdom"}`,
		`{"area_label":"Montréal-Nord, Quebec, Canada"}`, `{"area_label":"Paris 15 Vaugirard, Île-de-France, France"}`,
		`{"area_label":"L5B 3C2"}`, `{"headline":"Text me on +1 416 555 0199"}`, `{"timezone":"Mars/Base"}`, `{"languages":[""]}`} {
		if res := e.Do(t, m, "PATCH", "/v1/me", body); res.Status != 422 {
			t.Errorf("%s: %d", body, res.Status)
		}
	}
	me = testkit.Call[profile.Me](t, e, m, "PATCH", "/v1/me", `{"area_label":"Ontario, Canada"}`, 200)
	if me.HasLocation || !me.WideArea || me.AreaLabel != "Ontario, Canada" {
		t.Fatalf("%+v", me)
	}
	for _, body := range []string{`{"area_label":"Toronto, Ontario, Canada"}`, `{"area_label":""}`} {
		if me = testkit.Call[profile.Me](t, e, m, "PATCH", "/v1/me", body, 200); me.WideArea {
			t.Errorf("%s is not a larger area", body)
		}
	}
}

// Places saved before larger areas could be searched are sorted once.
func TestOlderAreasAreSortedOnce(t *testing.T) {
	t.Parallel()
	e, _ := setup(t)
	wide, bare := e.Member(t, "Ana"), e.Member(t, "Ben")
	e.Exec(t, `UPDATE profiles SET area_label='Ontario, Canada', location=NULL, wide_area=NULL WHERE id=$1`, wide.ID)
	e.Exec(t, `UPDATE profiles SET area_label='London', location=NULL, wide_area=NULL WHERE id=$1`, bare.ID)
	for range 2 {
		if err := profile.UpgradePlaces(context.Background(), e.Deps.DB); err != nil {
			t.Fatal(err)
		}
	}
	if !testkit.Call[profile.Me](t, e, wide, "GET", "/v1/me", nil, 200).WideArea {
		t.Error("a saved province was not recognised")
	}
	if testkit.Call[profile.Me](t, e, bare, "GET", "/v1/me", nil, 200).WideArea {
		t.Error("a bare city name was taken for an area")
	}
	if n := scalar[int](t, e, `SELECT count(*) FROM profiles WHERE wide_area IS NULL`); n != 0 {
		t.Errorf("%d places not sorted", n)
	}
}

func TestDatingIsAvailableAndLegacyStopStillPauses(t *testing.T) {
	t.Parallel()
	e, _ := setup(t)
	m, other := e.MemberWithAgent(t, "Maya", "Pip"), e.MemberWithAgent(t, "Noah", "Bo")
	if !testkit.Call[profile.Me](t, e, m, "GET", "/v1/me", nil, 200).DatingOptIn {
		t.Fatal("dating was not available by default")
	}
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
	testkit.Call[profile.Me](t, e, noah, "PATCH", "/v1/me", `{"area_label":"Mississauga, Ontario, Canada"}`, 200)
	e.Exec(t, `UPDATE profiles SET headline = 'Learning tennis', photo_key = 'members/x/photo/secret.jpg',
		birth_date = '1990-05-01', location = ST_MakePoint(-79.64, 43.59)::geography WHERE id = $1`, noah.ID)
	e.Exec(t, `UPDATE profiles SET location = ST_MakePoint(-79.64, 43.65)::geography WHERE id = $1`, maya.ID)

	p, err := people.Person(ctx, e.Deps.DB, maya.ID, noah.ID)
	if err != nil {
		t.Fatal(err)
	}
	if p.FirstName != "Noah" || p.PhotoURL != nil || *p.DistanceBand != "Within 10 km" || p.AgeRange != nil ||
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
	testkit.Call[profile.Me](t, e, m, "PATCH", "/v1/me", `{"languages":["French","french"," English "],"area_label":"Mississauga, Ontario, Canada"}`, 200)
	if got := scalar[string](t, e, `SELECT string_agg(body || ':' || visibility, '|' ORDER BY key) FROM memories`); got != "Speaks French, English:matching|Lives around Mississauga, Ontario, Canada:shareable" {
		t.Fatal(got)
	}
	testkit.Call[profile.Me](t, e, m, "PATCH", "/v1/me", `{"languages":[],"area_label":""}`, 200)
	if n := scalar[int](t, e, `SELECT count(*) FROM memories`); n != 0 {
		t.Fatal(n)
	}
}

func TestDistanceBandsCannotLocateAPerson(t *testing.T) {
	t.Parallel()
	e, people := setup(t)
	ctx := context.Background()
	eve, maya, noah := e.Member(t, "Eve"), e.Member(t, "Maya"), e.Member(t, "Noah")
	at := func(m testkit.Member, city string) {
		testkit.Call[profile.Me](t, e, m, "PATCH", "/v1/me", map[string]string{"area_label": city + ", Ontario, Canada"}, 200)
	}
	at(maya, "Mississauga")
	at(noah, "Mississauga")
	bands := []string{"Within 5 km", "Within 10 km", "Within 25 km", "Within 50 km", "Within 100 km"}
	for _, city := range []string{"Toronto", "Hamilton", "Brampton", "Mississauga"} {
		at(eve, city)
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
			t.Errorf("from %s the two are told apart: %v", city, seen)
		}
	}
}

func TestPreviousDevicePointIsForgotten(t *testing.T) {
	t.Parallel()
	e, _ := setup(t)
	m := e.Member(t, "Jo")
	e.Exec(t, `UPDATE profiles SET area_label='Port Credit, Mississauga', location=ST_MakePoint(-79.65,43.57)::geography,legacy_place=true WHERE id=$1`, m.ID)
	for range 2 {
		if err := profile.UpgradePlaces(context.Background(), e.Deps.DB); err != nil {
			t.Fatal(err)
		}
	}
	me := testkit.Call[profile.Me](t, e, m, "GET", "/v1/me", nil, 200)
	if me.HasLocation || me.AreaLabel != "Mississauga" {
		t.Fatal("expected a city without a device location")
	}
}

func TestPlaceSharingFollowsMemberChoice(t *testing.T) {
	t.Parallel()
	e, people := setup(t)
	ctx := context.Background()
	owner := e.MemberWithAgent(t, "Jules", "Pip")
	viewer := e.MemberWithAgent(t, "Cory", "Ash")
	city := func(place string) {
		t.Helper()
		testkit.Call[profile.Me](t, e, owner, "PATCH", "/v1/me", map[string]string{"area_label": place}, 200)
	}
	testkit.Call[profile.Me](t, e, viewer, "PATCH", "/v1/me", `{"area_label":"Toronto, Ontario, Canada"}`, 200)
	check := func(shared bool) {
		t.Helper()
		p, err := people.Person(ctx, e.Deps.DB, viewer.ID, owner.ID)
		if err != nil {
			t.Fatal(err)
		}
		if (p.AreaLabel != nil) != shared || (p.DistanceBand != nil) != shared {
			t.Errorf("area and distance visibility should both be %v", shared)
		}
	}
	areaPath := func() string {
		t.Helper()
		return "/v1/memories/" + scalar[uuid.UUID](t, e, `SELECT id FROM memories WHERE profile_id=$1 AND key='identity.area'`, owner.ID).String()
	}
	city("Toronto, Ontario, Canada")
	check(true)
	for _, level := range []string{"private", "ask", "matching", "restricted"} {
		testkit.Call[memory.Memory](t, e, owner, "PATCH", areaPath(), map[string]string{"visibility": level}, 200)
		check(false)
	}
	city("Markham, Ontario, Canada")
	check(false)
	city("")
	city("Toronto, Ontario, Canada")
	check(false)
	testkit.Call[memory.Memory](t, e, owner, "PATCH", areaPath(), `{"visibility":"shareable"}`, 200)
	check(true)
	if got := e.Do(t, owner, "DELETE", areaPath(), nil).Status; got != 204 {
		t.Fatalf("remove area memory: %d", got)
	}
	check(false)
}

func TestFinishWithoutSearchOrPersonalityQuiz(t *testing.T) {
	e, _ := setup(t)
	m := newcomer(e)
	me := testkit.Call[profile.Me](t, e, m, "POST", "/v1/me/eligibility", map[string]string{"first_name": "Ari"}, 200)
	for _, step := range []string{"about", "criteria"} {
		testkit.Call[profile.Me](t, e, m, "POST", "/v1/me/onboarding", map[string]string{"step": step}, 200)
	}
	if r := e.Do(t, m, "POST", "/v1/me/onboarding", map[string]any{"step": "agent", "skip_intention": true}); r.Status != 422 {
		t.Fatal("skip must not bypass agent creation", r.Status)
	}
	e.Exec(t, `INSERT INTO agents(profile_id,name,avatar_id,personality_id) VALUES ($1,'Pip','moss','warm_encourager')`, me.ID)
	for _, step := range []string{"agent", "privacy", "intention"} {
		me = testkit.Call[profile.Me](t, e, m, "POST", "/v1/me/onboarding", map[string]any{"step": step, "skip_intention": step == "intention"}, 200)
	}
	if me.OnboardingStep != "done" || scalar[int](t, e, `SELECT count(*) FROM personality_results WHERE profile_id=$1`, me.ID) != 0 || scalar[int](t, e, `SELECT count(*) FROM intentions WHERE profile_id=$1`, me.ID) != 0 {
		t.Fatal("skipping must leave the member without a quiz result or a search")
	}
}
