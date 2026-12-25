package account_test

import (
	"context"
	"encoding/json"
	"encoding/xml"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"alter/internal/account"
	"alter/internal/analytics"
	"alter/internal/billing"
	"alter/internal/billing/stripetest"
	"alter/internal/entitlement"
	"alter/internal/memory"
	"alter/internal/notify"
	"alter/internal/platform/config"
	"alter/internal/platform/storage"
	"alter/internal/platform/testkit"
	"alter/internal/profile"
)

var ctx = context.Background()

// services stands in for file storage, the auth admin API and Stripe.
type services struct {
	mu       sync.Mutex
	files    map[string]bool
	users    map[string]bool
	authDown bool
	fileDown bool
}

func (s *services) with(fn func()) { s.mu.Lock(); defer s.mu.Unlock(); fn() }

func (s *services) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if subject, ok := strings.CutPrefix(r.URL.Path, "/auth/admin/users/"); ok {
		switch {
		case s.authDown:
			w.WriteHeader(503)
		case r.Method != "DELETE" || r.Header.Get("apikey") == "" || strings.HasPrefix(r.Header.Get("apikey"), "sb_secret_") != (r.Header.Get("Authorization") == ""):
			w.WriteHeader(401)
		case !s.users[subject]:
			w.WriteHeader(404)
		default:
			delete(s.users, subject)
			w.Write([]byte(`{}`))
		}
		return
	}
	if s.fileDown {
		w.WriteHeader(403) // not retried by the client, unlike a 5xx
		return
	}
	key, _ := strings.CutPrefix(r.URL.Path, "/alter/")
	if r.Method == "DELETE" {
		delete(s.files, key)
		w.WriteHeader(204)
		return
	}
	type object struct{ Key string }
	var out struct {
		XMLName  xml.Name `xml:"ListBucketResult"`
		Contents []object
	}
	for f := range s.files {
		if strings.HasPrefix(f, r.URL.Query().Get("prefix")) {
			out.Contents = append(out.Contents, object{f})
		}
	}
	w.Header().Set("Content-Type", "application/xml")
	xml.NewEncoder(w).Encode(out)
}

var stripe = stripetest.New()

func TestMain(m *testing.M) {
	server := httptest.NewServer(stripe)
	os.Setenv("STRIPE_API_BASE", server.URL)
	code := m.Run()
	server.Close()
	os.Exit(code)
}

func setup(t *testing.T) (*testkit.Env, *services) {
	t.Helper()
	e := testkit.New(t)
	out := &services{files: map[string]bool{}, users: map[string]bool{}}
	server := httptest.NewServer(out)
	t.Cleanup(server.Close)
	e.Deps.Config.Auth.AdminURL = server.URL + "/auth"
	e.Deps.Config.Stripe = config.Stripe{SecretKey: stripetest.SecretKey, WebhookSecret: stripetest.WebhookSecret, PriceID: stripetest.PriceID}
	s3 := e.Deps.Config.S3
	s3.Endpoint, s3.PublicURL = server.URL, server.URL
	files, err := storage.New(s3)
	if err != nil {
		t.Fatal(err)
	}
	e.Deps.Files = files

	bills := billing.New(e.Deps, entitlement.New(e.Deps), analytics.New(e.Deps), notify.New(e.Deps))
	people := profile.New(e.Deps)
	accounts := account.New(e.Deps)
	accounts.CloseBilling = bills.CloseAccount
	e.Use(bills, people, memory.New(e.Deps, people), accounts)
	return e, out
}

func scalar[T any](t *testing.T, e *testkit.Env, sql string, args ...any) T {
	t.Helper()
	var v T
	if err := e.Deps.DB.QueryRow(ctx, sql, args...).Scan(&v); err != nil {
		t.Fatalf("%v: %s", err, sql)
	}
	return v
}

// live puts something about the first member in every table that can hold it.
func live(t *testing.T, e *testkit.Env, s *services, m, other testkit.Member) {
	t.Helper()
	s.with(func() {
		s.users[m.Subject], s.users[other.Subject] = true, true
		s.files["members/"+m.ID.String()+"/photo/a.jpg"] = true
		s.files["members/"+other.ID.String()+"/photo/b.jpg"] = true
	})
	e.Exec(t, `UPDATE profiles SET photo_key = 'members/' || id || '/photo/a.jpg', location = ST_MakePoint(-79.6, 43.6)::geography WHERE id = $1`, m.ID)
	for _, q := range []string{
		`INSERT INTO personality_results VALUES ($1, 1, '[]', '{}', 'gatherer', 'mine-summary')`,
		`INSERT INTO discovery_controls (profile_id) VALUES ($1)`,
		`INSERT INTO memories (profile_id, category, key, body, source) VALUES ($1, 'interests', 'k', 'mine-memory', 'chat')`,
		`INSERT INTO disclosure_overrides VALUES ($1, 'sports', 'interests', 'ask')`,
		`INSERT INTO intentions (profile_id, category, objective, status) VALUES ($1, 'sports', 'mine-intention', 'active')`,
		`INSERT INTO goal_links (code, intention_id, profile_id, text) SELECT 'aaaaaaaaaaaaaaaa', id, $1, 'mine-link' FROM intentions WHERE profile_id = $1`,
		`INSERT INTO agent_messages (profile_id, role, body) VALUES ($1, 'human', 'mine-chat')`,
		`INSERT INTO notifications (profile_id, kind, title, dedupe_key) VALUES ($1, 'summary', 'mine-notice', 'k')`,
		`INSERT INTO email_deliveries (notification_id) SELECT id FROM notifications WHERE profile_id = $1`,
		`INSERT INTO notification_preferences (profile_id) VALUES ($1)`,
		`INSERT INTO push_subscriptions (profile_id, endpoint, p256dh, auth) VALUES ($1, 'https://example.invalid/private-push-url', 'private-push-key', 'private-push-auth')`,
		`INSERT INTO world_events (profile_id, kind, dedupe_key, text) VALUES ($1, 'paused', 'k', 'mine-event')`,
		`INSERT INTO usage_counters VALUES ($1, 'exploration', '2026-01-01', 1)`,
		`INSERT INTO usage_receipts VALUES ($1, 'exploration', 'r')`,
		`INSERT INTO inference_usage (profile_id, purpose, model, input_tokens, output_tokens, cost_micros, ok) VALUES ($1, 'chat', 'rules', 1, 1, 7, true)`,
		`INSERT INTO analytics_events (profile_id, name) VALUES ($1, 'app_opened')`,
	} {
		e.Exec(t, q, m.ID)
	}
	for _, q := range []string{
		`INSERT INTO intentions (profile_id, category, objective, status) SELECT $2, 'sports', 'theirs-goal', 'active' WHERE $1::uuid <> $2::uuid`,
		`INSERT INTO goal_links (code, intention_id, profile_id, text) SELECT 'bbbbbbbbbbbbbbbb', id, $2, 'theirs-link' FROM intentions WHERE profile_id = $2 AND $1::uuid <> $2::uuid`,
		`INSERT INTO goal_invites (link_id, profile_id) SELECT id, CASE WHEN profile_id = $1 THEN $2::uuid ELSE $1::uuid END FROM goal_links`,
		`INSERT INTO investigations (category, seeker_id, candidate_id, pair_key) VALUES ('sports', $1, $2, 'pair')`,
		`INSERT INTO investigation_messages (investigation_id, sender_id, kind, body) SELECT id, p, 'statement', CASE WHEN p = $1 THEN 'mine-said' ELSE 'theirs-said' END FROM investigations, unnest(ARRAY[$1, $2]::uuid[]) p`,
		`INSERT INTO disclosure_requests (owner_id, recipient_id, investigation_id, question, purpose, expires_at) SELECT $1, $2, id, 'mine-question', 'p', now() + interval '1 day' FROM investigations`,
		`INSERT INTO disclosure_requests (owner_id, recipient_id, investigation_id, question, purpose, expires_at) SELECT $2, $1, id, 'theirs-question', 'p', now() + interval '1 day' FROM investigations`,
		`INSERT INTO discoveries (profile_id, other_id, investigation_id, direction, headline, message) SELECT $1, $2, id, 'outgoing', 'mine-card', 'm' FROM investigations`,
		`INSERT INTO discoveries (profile_id, other_id, investigation_id, direction, headline, message) SELECT $2, $1, id, 'incoming', 'theirs-card', 'm' FROM investigations`,
		`INSERT INTO connections (a_id, b_id, category) VALUES (LEAST($1::uuid, $2::uuid), GREATEST($1::uuid, $2::uuid), 'sports')`,
		`INSERT INTO introductions (investigation_id, a_id, b_id, connection_id) SELECT i.id, c.a_id, c.b_id, c.id FROM investigations i, connections c WHERE $1::uuid <> $2::uuid`,
		`INSERT INTO reminders (profile_id, connection_id, body, due_at) SELECT $1, id, 'mine-reminder', now() FROM connections WHERE $2::uuid IS NOT NULL`,
		`INSERT INTO groups (owner_id, name, purpose, category, target_size) SELECT $1, 'mine-group', 'p', 'sports', 4 WHERE $2::uuid IS NOT NULL`,
		`INSERT INTO group_members (group_id, profile_id, state) SELECT id, p, 'joined' FROM groups, unnest(ARRAY[$1, $2]::uuid[]) p`,
		`INSERT INTO conversations (kind, connection_id, group_id) SELECT 'direct', id, NULL::uuid FROM connections UNION ALL SELECT 'group', NULL, id FROM groups WHERE $1::uuid <> $2::uuid`,
		`INSERT INTO conversation_members (conversation_id, profile_id) SELECT id, p FROM conversations, unnest(ARRAY[$1, $2]::uuid[]) p`,
		`INSERT INTO messages (conversation_id, sender_id, client_id, body) SELECT id, p, gen_random_uuid(), CASE WHEN p = $1 THEN 'mine-message' ELSE 'theirs-message' END FROM conversations, unnest(ARRAY[$1, $2]::uuid[]) p`,
		`INSERT INTO activities (conversation_id, proposed_by, title, starts_at) SELECT id, $1, 'mine-plan', now() FROM conversations WHERE $2::uuid IS NOT NULL`,
		`INSERT INTO activity_responses SELECT id, p, 'yes' FROM activities, unnest(ARRAY[$1, $2]::uuid[]) p`,
		`INSERT INTO blocks VALUES ($1, $2)`,
		`INSERT INTO reports (reporter_id, subject_id, subject_kind, subject_ref, reason, details) VALUES ($1, $2, 'profile', $2, 'spam', 'mine-report'), ($2, $1, 'profile', $1, 'harassment', 'theirs-report')`,
		`INSERT INTO moderation_actions (report_id, moderator_id, action, note) SELECT id, $1, 'review', 'mine-note' FROM reports WHERE subject_id = $2`,
	} {
		e.Exec(t, q, m.ID, other.ID)
	}
}

// subscribe gives a member a paid plan at the stand-in for Stripe.
func subscribe(t *testing.T, e *testkit.Env, m testkit.Member) string {
	t.Helper()
	testkit.Call[any](t, e, m, "POST", "/v1/billing/checkout", nil, 200)
	return scalar[string](t, e, `SELECT stripe_customer_id FROM subscriptions WHERE profile_id = $1`, m.ID)
}

func customerExists(id string) bool {
	stripe.Lock()
	defer stripe.Unlock()
	return stripe.Customers[id]
}

// traces lists the columns that still hold text.
func traces(t *testing.T, e *testkit.Env, text string) []string {
	t.Helper()
	rows, err := e.Deps.DB.Query(ctx, `SELECT table_name, column_name FROM information_schema.columns JOIN information_schema.tables USING (table_schema, table_name)
		WHERE table_schema = 'public' AND table_type = 'BASE TABLE' ORDER BY 1, 2`)
	if err != nil {
		t.Fatal(err)
	}
	columns, err := pgx.CollectRows(rows, pgx.RowToStructByPos[struct{ Table, Column string }])
	if err != nil {
		t.Fatal(err)
	}
	var found []string
	for _, c := range columns {
		name := pgx.Identifier{c.Column}.Sanitize()
		if scalar[bool](t, e, `SELECT EXISTS (SELECT 1 FROM `+pgx.Identifier{c.Table}.Sanitize()+` WHERE strpos(`+name+`::text, $1) > 0)`, text) {
			found = append(found, c.Table+"."+c.Column)
		}
	}
	return found
}

func TestDeletionErasesEverything(t *testing.T) {
	t.Parallel()
	e, s := setup(t)
	maya, noah := e.MemberWithAgent(t, "Maya", "Pip"), e.MemberWithAgent(t, "Noah", "Bo")
	cus := subscribe(t, e, maya)
	live(t, e, s, maya, noah)
	socket := e.Connect(t, maya)

	for _, bad := range []string{`{}`, `{"confirm":"delete"}`} {
		if res := e.Do(t, maya, "DELETE", "/v1/me", bad); res.Status != 422 {
			t.Fatalf("%s: %d", bad, res.Status)
		}
	}
	if res := e.Do(t, maya, "DELETE", "/v1/me", `{"confirm":"DELETE"}`); res.Status != 202 {
		t.Fatalf("%d %s", res.Status, res.Body)
	}

	// Access ends with the request, before any job has run.
	var retained bool
	if err := e.Deps.DB.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM push_subscriptions WHERE profile_id = $1)", maya.ID).Scan(&retained); err != nil {
		t.Fatal(err)
	}
	if retained {
		t.Fatal("deletion retained device delivery credentials")
	}
	read, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	for {
		if _, _, err := socket.Read(read); err != nil {
			if errors.Is(err, context.DeadlineExceeded) {
				t.Fatal("the connection stayed open")
			}
			break
		}
	}
	for range 2 {
		if res := e.Do(t, maya, "DELETE", "/v1/me", `{"confirm":"DELETE"}`); res.ErrorCode() != "account_deleted" {
			t.Fatalf("%d %s", res.Status, res.Body)
		}
	}
	if _, err := profile.New(e.Deps).Person(ctx, e.Deps.DB, noah.ID, maya.ID); err != profile.ErrNoPerson {
		t.Fatal("still visible to others:", err)
	}

	e.WorkJobs(t)
	if got := traces(t, e, maya.ID.String()); len(got) != 0 && !slices.Equal(got, []string{"river_job.args"}) {
		t.Errorf("the profile id is still in %v", got)
	}
	if got := traces(t, e, maya.Subject); !slices.Equal(got, []string{"account_deletions.auth_subject", "river_job.args"}) {
		t.Errorf("the sign-in id is in %v", got)
	}
	if got := traces(t, e, maya.Email); len(got) != 0 {
		t.Errorf("the email is still in %v", got)
	}
	// What stays: group messages without a sender, and reports without names.
	if got := traces(t, e, "mine-"); !slices.Equal(got, []string{"groups.name", "messages.body", "moderation_actions.note", "reports.details"}) {
		t.Errorf("still stored: %v", got)
	}
	if n := scalar[int](t, e, `SELECT count(*) FROM messages WHERE body = 'mine-message' AND sender_id IS NULL`); n != 1 {
		t.Error("group messages without a sender:", n)
	}
	if n := scalar[int](t, e, `SELECT count(*) FROM reports WHERE num_nonnulls(subject_id, reporter_id) = 1 AND subject_ref IS NULL`); n != 2 {
		t.Error("de-identified reports:", n)
	}
	if owner := scalar[string](t, e, `SELECT owner_id::text FROM groups`); owner != noah.ID.String() {
		t.Error("the group was not handed over")
	}
	s.with(func() {
		if s.users[maya.Subject] || !s.users[noah.Subject] {
			t.Error("sign-in accounts:", s.users)
		}
		if len(s.files) != 1 {
			t.Error("files:", s.files)
		}
		s.files["members/"+maya.ID.String()+"/photo/late.jpg"] = true // through a link signed earlier
	})
	if customerExists(cus) {
		t.Error("the Stripe customer still exists")
	}
	if !scalar[bool](t, e, `SELECT completed_at IS NOT NULL FROM account_deletions`) {
		t.Error("not marked as completed")
	}
	e.Clock.Advance(20 * time.Minute)
	e.WorkJobs(t)
	s.with(func() {
		if len(s.files) != 1 {
			t.Error("a late upload stayed:", s.files)
		}
	})
	// The token has not expired and must not bring the account back.
	if res := e.Do(t, maya, "GET", "/v1/me", nil); res.ErrorCode() != "account_deleted" || scalar[int](t, e, `SELECT count(*) FROM profiles`) != 1 {
		t.Fatalf("%d %s", res.Status, res.Body)
	}
	if res := e.Do(t, noah, "GET", "/v1/me", nil); res.Status != 200 {
		t.Fatal(res.Status)
	}
}

// A new secret key goes in the apikey header only, which the stand-in checks.
func TestDeletionWithANewSecretKey(t *testing.T) {
	t.Parallel()
	e, s := setup(t)
	e.Deps.Config.Auth.ServiceRoleKey = "sb_secret_made-up"
	fresh := testkit.New(t)
	fresh.Deps.Config, fresh.Deps.Files = e.Deps.Config, e.Deps.Files
	fresh.Use(account.New(fresh.Deps))
	maya := fresh.Member(t, "Maya")
	s.with(func() { s.users[maya.Subject] = true })
	testkit.Call[any](t, fresh, maya, "DELETE", "/v1/me", `{"confirm":"DELETE"}`, 202)
	fresh.WorkJobs(t)
	s.with(func() {
		if len(s.users) != 0 {
			t.Error("the sign-in was not erased")
		}
	})
}

func TestDeletionFinishesAfterOutages(t *testing.T) {
	t.Parallel()
	e, s := setup(t)
	maya := e.MemberWithAgent(t, "Maya", "Pip")
	s.with(func() {
		s.users[maya.Subject], s.authDown, s.fileDown = true, true, true
		s.files["members/"+maya.ID.String()+"/photo/a.jpg"] = true
	})
	testkit.Call[any](t, e, maya, "DELETE", "/v1/me", `{"confirm":"DELETE"}`, 202)
	left := func() [3]int {
		var users, files int
		s.with(func() { users, files = len(s.users), len(s.files) })
		return [3]int{scalar[int](t, e, `SELECT count(*) FROM profiles`), users, files}
	}
	done := func() bool { return scalar[bool](t, e, `SELECT completed_at IS NOT NULL FROM account_deletions`) }

	if f := e.TryJobs(t); len(f) != 1 || left() != [3]int{1, 1, 1} || done() || strings.Contains(f[0], maya.Subject) {
		t.Fatal(f, left())
	}
	// Files recover first: the data goes although the sign-in service is still down.
	s.with(func() { s.fileDown = false })
	if f := e.TryJobs(t); len(f) != 1 || left() != [3]int{0, 1, 0} || done() {
		t.Fatal(f, left())
	}
	if res := e.Do(t, maya, "GET", "/v1/me", nil); res.ErrorCode() != "account_deleted" {
		t.Fatal(res.Status)
	}
	// Even a job that was lost altogether is started again by the sweep.
	e.Exec(t, `DELETE FROM river_job WHERE kind = 'account.erase'`)
	s.with(func() { s.authDown = false })
	sweep(t, e)
	if left() != [3]int{0, 0, 0} || !done() {
		t.Fatal(left())
	}
	// Running the same job again changes nothing.
	e.Exec(t, `UPDATE river_job SET state = 'available', finalized_at = NULL WHERE kind = 'account.erase'`)
	e.WorkJobs(t)

	e.Clock.Advance(31 * 24 * time.Hour)
	sweep(t, e)
	if n := scalar[int](t, e, `SELECT count(*) FROM account_deletions`); n != 0 {
		t.Fatal("a finished deletion was remembered for too long")
	}
}

// The subscription must end even when Stripe is down while the account goes.
func TestDeletionStopsChargesAfterAStripeOutage(t *testing.T) {
	own := stripetest.New()
	server := httptest.NewServer(own)
	defer server.Close()
	t.Setenv("STRIPE_API_BASE", server.URL)
	e, _ := setup(t)
	maya := e.MemberWithAgent(t, "Maya", "Pip")
	cus := subscribe(t, e, maya)
	set := func(down bool) { own.Lock(); own.Down = down; own.Unlock() }
	alive := func() bool { own.Lock(); defer own.Unlock(); return own.Customers[cus] }

	set(true)
	testkit.Call[any](t, e, maya, "DELETE", "/v1/me", `{"confirm":"DELETE"}`, 202)
	if f := e.TryJobs(t); len(f) != 1 || !strings.HasPrefix(f[0], "billing.close") || !alive() {
		t.Fatal(f)
	}
	if n := scalar[int](t, e, `SELECT count(*) FROM profiles`); n != 0 {
		t.Fatal("an outage at Stripe kept the member's data")
	}
	set(false)
	e.WorkJobs(t)
	if alive() {
		t.Fatal("the member would still be charged")
	}
}

type sweepNow struct{}

func (sweepNow) Kind() string { return "account.sweep" }

func sweep(t *testing.T, e *testkit.Env) {
	t.Helper()
	if _, err := e.Deps.Jobs.Insert(ctx, sweepNow{}, nil); err != nil {
		t.Fatal(err)
	}
	e.WorkJobs(t)
}

type someoneElsesJob struct {
	ID string `json:"id"`
}

func (someoneElsesJob) Kind() string { return "notify.email" }

func TestQueuedWorkIsDropped(t *testing.T) {
	t.Parallel()
	e, s := setup(t)
	maya, noah := e.MemberWithAgent(t, "Maya", "Pip"), e.MemberWithAgent(t, "Noah", "Bo")
	live(t, e, s, maya, noah)
	intention := scalar[string](t, e, `SELECT id::text FROM intentions`)
	for _, id := range []string{maya.ID.String(), intention, noah.ID.String()} {
		if _, err := e.Deps.Jobs.Insert(ctx, someoneElsesJob{id}, nil); err != nil {
			t.Fatal(err)
		}
	}
	// Keep these queued while the deletion runs.
	e.Exec(t, `UPDATE river_job SET state = 'scheduled', scheduled_at = now() + interval '1 day'`)
	testkit.Call[any](t, e, maya, "DELETE", "/v1/me", `{"confirm":"DELETE"}`, 202)
	e.WorkJobs(t)
	if got := scalar[string](t, e, `SELECT string_agg(args->>'id', ',') FROM river_job WHERE kind = 'notify.email'`); got != noah.ID.String() {
		t.Fatal(got)
	}
}

func TestDeletingTwiceAtOnce(t *testing.T) {
	t.Parallel()
	e, _ := setup(t)
	maya := e.MemberWithAgent(t, "Maya", "Pip")
	var wg sync.WaitGroup
	for range 6 {
		wg.Go(func() {
			if s := e.Do(t, maya, "DELETE", "/v1/me", `{"confirm":"DELETE"}`).Status; s != 202 && s != 401 {
				t.Error(s)
			}
		})
	}
	wg.Wait()
	if n := scalar[int](t, e, `SELECT count(*) FROM river_job WHERE kind = 'account.erase'`); n != 1 {
		t.Fatal("jobs:", n)
	}
	e.WorkJobs(t)
	if n := scalar[int](t, e, `SELECT count(*) FROM profiles`); n != 0 {
		t.Fatal(n)
	}
}

func TestExportIsCompleteAndPrivate(t *testing.T) {
	t.Parallel()
	e, s := setup(t)
	maya, noah := e.MemberWithAgent(t, "Maya", "Pip"), e.MemberWithAgent(t, "Noah", "Bo")
	subscribe(t, e, maya)
	live(t, e, s, maya, noah)
	guest := e.MemberWithAgent(t, "Ivy", "Sol")
	e.Exec(t, `WITH chat AS (
 INSERT INTO island_encounters(district,category,state,started_at,updated_at,next_at,expires_at)
 VALUES('market','friendship','closed',now(),now(),now(),now()) RETURNING id),
 seats AS (INSERT INTO island_seats(encounter_id,profile_id,seat,active)
 SELECT id,$1::uuid,0,false FROM chat UNION ALL SELECT id,$2::uuid,1,false FROM chat RETURNING encounter_id,profile_id,seat)
 INSERT INTO island_turns(encounter_id,speaker_id,ordinal,body,published_at)
 SELECT encounter_id,profile_id,seat,CASE WHEN seat=0 THEN 'mine-walk' ELSE 'theirs-walk' END,now() FROM seats
 `, maya.ID, guest.ID)
	res := e.Do(t, maya, "GET", "/v1/me/export", nil)
	if res.Status != 200 {
		t.Fatalf("%d %s", res.Status, res.Body)
	}
	text := string(res.Body)
	for _, want := range []string{"mine-summary", "mine-memory", "mine-intention", "mine-chat", "mine-notice", "mine-event", "mine-question",
		"mine-card", "mine-reminder", "mine-group", "mine-message", "mine-plan", "mine-report", "mine-note", "Noah", "photo_url", maya.Email} {
		if !strings.Contains(text, want) {
			t.Errorf("missing %s", want)
		}
	}
	for _, private := range []string{"private-push-", "mine-walk", "mine-said", "unpublished-walk", guest.ID.String(), "theirs-", noah.ID.String(), noah.Email} {
		if strings.Contains(text, private) {
			t.Errorf("private data %s is in the export", private)
		}
	}
	var sections map[string]json.RawMessage
	if err := json.Unmarshal(res.Body, &sections); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(sections["agent_statistics"]), "model_cost_micros") {
		t.Fatal("the activity export includes internal model costs")
	}
	for name, body := range sections {
		if string(body) == "[]" {
			t.Errorf("%s is empty although the member has such data", name)
		}
	}
	if len(sections) != account.SectionCount+3 { // plus the date, the note and the photo link
		t.Errorf("%d sections", len(sections))
	}
}

// A new table that refers to a member must be exported, or left out on purpose.
func TestEveryTableIsConsideredForExport(t *testing.T) {
	t.Parallel()
	e, _ := setup(t)
	rows, err := e.Deps.DB.Query(ctx, `SELECT DISTINCT conrelid::regclass::text FROM pg_constraint
		WHERE contype = 'f' AND confrelid = 'profiles'::regclass ORDER BY 1`)
	if err != nil {
		t.Fatal(err)
	}
	tables, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		t.Fatal(err)
	}
	for _, table := range tables {
		// Staff credentials, short-lived approval tokens and security logs belong
		// only to the Access-protected console. Audit records can refer to other
		// members, and a normal member session cannot authorize their disclosure.
		switch table {
		case "admin_grants", "admin_audit", "admin_announcement_previews":
			continue
		}
		// Socket leases are temporary connection state. They expire in at
		// most 75 seconds and contain no member-authored data.
		if table == "realtime_presence" {
			continue
		}
		// Discovery signals are transient queue state and disappear when the
		// worker claims them. Revisit export if their payload ever expands.
		if table == "discovery_changes" {
			var onlySignal bool
			err := e.Deps.DB.QueryRow(ctx, `SELECT count(*)=2 AND bool_and(attname IN ('profile_id','changed_at'))
				FROM pg_attribute WHERE attrelid='discovery_changes'::regclass AND attnum>0 AND NOT attisdropped`).Scan(&onlySignal)
			if err != nil || !onlySignal {
				t.Fatalf("review discovery_changes for export: %v", err)
			}
			continue
		}
		if !account.Exports(table) {
			t.Errorf("%s refers to a member and is not in the export", table)
		}
	}
}

// The export must not say what the screens keep quiet about.
func TestExportKeepsOthersSecrets(t *testing.T) {
	t.Parallel()
	e, _ := setup(t)
	maya, noah := e.MemberWithAgent(t, "Maya", "Pip"), e.MemberWithAgent(t, "Noah", "Bo")
	type export struct {
		Groups         []struct{ Name string }
		Investigations []struct{ Category string }
		Introductions  []map[string]any
	}
	// An invitation that a block silently stopped is stored as declined, undecided.
	e.Exec(t, `INSERT INTO groups (owner_id, name, purpose, category, target_size) VALUES ($1, 'quiet', 'p', 'sports', 4), ($1, 'refused', 'p', 'sports', 4)`, noah.ID)
	e.Exec(t, `INSERT INTO group_members (group_id, profile_id, state, decided_at) SELECT id, $1, 'declined', CASE WHEN name = 'refused' THEN now() END FROM groups`, maya.ID)
	// Noah's agent looked at Maya and dropped the idea. Nobody told her.
	e.Exec(t, `INSERT INTO investigations (category, seeker_id, candidate_id, pair_key, state) VALUES ('family', $1, $2, 'a', 'rejected'), ('sports', $1, $2, 'b', 'ready')`, noah.ID, maya.ID)
	e.Exec(t, `INSERT INTO discoveries (profile_id, other_id, investigation_id, direction, headline, message) SELECT $1, $2, id, 'incoming', 'h', 'm' FROM investigations WHERE state = 'ready'`, maya.ID, noah.ID)
	e.Exec(t, `INSERT INTO introductions (investigation_id, a_id, b_id) SELECT id, LEAST($1::uuid, $2::uuid), GREATEST($1::uuid, $2::uuid) FROM investigations WHERE state = 'ready'`, maya.ID, noah.ID)

	x := testkit.Call[export](t, e, maya, "GET", "/v1/me/export", nil, 200)
	if len(x.Groups) != 1 || x.Groups[0].Name != "refused" {
		t.Errorf("a hidden invitation shows: %+v", x.Groups)
	}
	if len(x.Investigations) != 1 || x.Investigations[0].Category != "sports" {
		t.Errorf("she learns that somebody considered her: %+v", x.Investigations)
	}
	if len(x.Introductions) != 1 {
		t.Fatalf("%+v", x.Introductions)
	}
	if _, ok := x.Introductions[0]["updated_at"]; ok { // moves when the other person decides
		t.Error("the time of the other person's decision shows")
	}
	if n := len(testkit.Call[export](t, e, noah, "GET", "/v1/me/export", nil, 200).Investigations); n != 2 {
		t.Errorf("Noah's own searches: %d", n)
	}
}

func TestAdministratorCanDeleteOwnAccount(t *testing.T) {
	t.Parallel()
	e, _ := setup(t)
	a := e.Member(t, "Operator")
	e.Exec(t, `INSERT INTO admin_grants(profile_id,identity_hash)
 SELECT id,sha256(convert_to(auth_subject||':'||lower(email),'UTF8')) FROM profiles WHERE id=$1`, a.ID)
	testkit.Call[any](t, e, a, "DELETE", "/v1/me", map[string]string{"confirm": "DELETE"}, 202)
	if scalar[int](t, e, `SELECT count(*) FROM profiles WHERE deleted_at IS NOT NULL`) != 1 {
		t.Fatal("the member's own deletion request must still revoke access")
	}
}
