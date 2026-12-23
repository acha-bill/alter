package analytics_test

import (
	"context"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"alter/internal/analytics"
	"alter/internal/platform/db"
	"alter/internal/platform/testkit"
)

var ctx = context.Background()

func TestOnlyListedEventsAreStored(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	s := analytics.New(e.Deps)
	me := e.Member(t, "Maya").ID
	track := func(name string, props map[string]any) error {
		return db.Tx(ctx, e.Deps.DB, func(tx pgx.Tx) error { return s.Track(ctx, tx, me, name, props) })
	}
	const private = "maya@example.test"
	for name, c := range map[string]struct {
		event string
		props map[string]any
	}{
		"unknown event":        {"maya@example.test signed up", nil},
		"message text":         {"message_sent", map[string]any{"body": private}},
		"text in a known key":  {"message_sent", map[string]any{"chat": private}},
		"name":                 {"agent_created", map[string]any{"name": private}},
		"email":                {"app_opened", map[string]any{"email": private}},
		"memory":               {"agent_message_sent", map[string]any{"memory": private}},
		"coordinates":          {"activity_proposed", map[string]any{"lat": 43.6532, "lng": -79.3832}},
		"place":                {"activity_proposed", map[string]any{"place": private}},
		"dating":               {"intention_created", map[string]any{"category": "dating"}},
		"any category":         {"intention_created", map[string]any{"category": "sports"}},
		"dating as a value":    {"intention_created", map[string]any{"mode": "dating"}},
		"fraction":             {"group_formed", map[string]any{"size": 3.5}},
		"number out of range":  {"group_formed", map[string]any{"size": 4165550123}},
		"negative":             {"group_formed", map[string]any{"size": -1}},
		"not a number":         {"group_formed", map[string]any{"size": math.NaN()}},
		"text for a number":    {"group_formed", map[string]any{"size": "4"}},
		"nested value":         {"message_sent", map[string]any{"chat": map[string]any{"body": private}}},
		"list value":           {"message_sent", map[string]any{"chat": []string{"direct", private}}},
		"null":                 {"message_sent", map[string]any{"chat": nil}},
		"one good and one bad": {"message_sent", map[string]any{"chat": "direct", "to": private}},
	} {
		err := track(c.event, c.props)
		if err == nil {
			t.Errorf("%s was accepted", name)
		} else if strings.Contains(err.Error(), private) {
			t.Errorf("%s: the error repeats the refused value", name)
		}
	}
	count := func() (n int) {
		e.Deps.DB.QueryRow(ctx, `SELECT count(*) FROM analytics_events`).Scan(&n)
		return n
	}
	if n := count(); n != 0 {
		t.Fatalf("%d refused events were stored", n)
	}
	for name, props := range map[string]map[string]any{
		analytics.MessageSent: {"chat": "direct"}, analytics.GroupFormed: {"size": 4}, analytics.AgentCreated: nil,
	} {
		if err := track(name, props); err != nil {
			t.Error(err)
		}
	}
	for range 3 {
		if err := s.Seen(ctx, e.Deps.DB, me); err != nil {
			t.Fatal(err)
		}
	}
	if n := count(); n != 4 {
		t.Fatalf("%d events, want 3 and one visit", n)
	}
	e.Clock.Advance(24 * time.Hour)
	if s.Seen(ctx, e.Deps.DB, me); count() != 5 {
		t.Fatal("the next day's visit was not stored")
	}
}

func TestOldEventsAreDeleted(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	s := analytics.New(e.Deps)
	e.Use(s)
	e.Exec(t, `INSERT INTO analytics_events (name, created_at) VALUES ('app_opened', $1), ('app_opened', $2)`,
		e.Clock.Now().AddDate(0, 0, -181), e.Clock.Now().AddDate(0, 0, -179))
	if _, err := e.Deps.Jobs.Insert(ctx, analytics.PruneArgs{}, nil); err != nil {
		t.Fatal(err)
	}
	e.WorkJobs(t)
	var n int
	if e.Deps.DB.QueryRow(ctx, `SELECT count(*) FROM analytics_events`).Scan(&n); n != 1 {
		t.Fatal(n, "events left")
	}
}

// The expected numbers below were counted by hand from this data:
//
//	20 members joined 10 days ago; each one visited on the first day. Members 0–11
//	came back on day 1 and 0–5 on day 7. Everyone has an agent except 14–19.
//	Members 0–9 activated an intention. Two test members do everything twice as much.
//	Connections, by member: 0–1 and 2–3 sent three messages each way. 4–5 sent three
//	against two. 6–7 sent none but met and rated it great. 8–9 met but one said it was
//	not for them. 10–11 sent three each way and then blocked. 0–test sent plenty.
//	One old pair (12–13) sent three each way before the period.
func TestReportMatchesHandCount(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	s := analytics.New(e.Deps)
	now := e.Clock.Now()
	joined := now.AddDate(0, 0, -10)
	at := func(days float64) time.Time { return joined.Add(time.Duration(days * 24 * float64(time.Hour))) }

	ids := make([]uuid.UUID, 22)
	for i := range ids {
		ids[i] = e.Member(t, "Member").ID
		e.Exec(t, `UPDATE profiles SET created_at = $2, synthetic = $3 WHERE id = $1`, ids[i], joined, i >= 20)
		visits := []float64{0.1}
		if i < 12 || i >= 20 {
			visits = append(visits, 1.5)
		}
		if i < 6 || i >= 20 {
			visits = append(visits, 7.5)
		}
		for _, v := range visits {
			e.Exec(t, `INSERT INTO analytics_events (profile_id, name, created_at) VALUES ($1, 'app_opened', $2)`, ids[i], at(v))
		}
		if i < 14 || i >= 20 {
			e.Exec(t, `INSERT INTO agents (profile_id, name, avatar_id, personality_id) VALUES ($1, 'Fern', 'moss', 'warm_encourager')`, ids[i])
		}
		if i < 10 || i >= 20 {
			e.Exec(t, `INSERT INTO intentions (profile_id, category, objective, status, activated_at, created_at) VALUES ($1, 'sports', 'Play', 'active', $2, $2)`, ids[i], at(0.2))
		}
	}
	// Something that happened to a member is not activity by them.
	e.Exec(t, `INSERT INTO analytics_events (profile_id, name, created_at) VALUES ($1, 'discovery_delivered', $2)`, ids[19], at(7.5))

	connect := func(i, j int, when time.Time, fromI, fromJ int) uuid.UUID {
		a, b := ids[i], ids[j]
		if a.String() > b.String() {
			a, b = b, a
		}
		var chat uuid.UUID
		if err := e.Deps.DB.QueryRow(ctx, `WITH c AS (INSERT INTO connections (a_id, b_id, category, created_at) VALUES ($1, $2, 'sports', $3) RETURNING id)
			INSERT INTO conversations (kind, connection_id) SELECT 'direct', id FROM c RETURNING id`, a, b, when).Scan(&chat); err != nil {
			t.Fatal(err)
		}
		for who, n := range map[int]int{i: fromI, j: fromJ} {
			e.Exec(t, `INSERT INTO messages (conversation_id, sender_id, client_id, body, created_at)
				SELECT $1, $2, gen_random_uuid(), 'hello', $3 FROM generate_series(1, $4::int)`, chat, ids[who], when.Add(time.Hour), n)
		}
		return chat
	}
	meet := func(chat uuid.UUID, i, j int, feedbackI, feedbackJ string) {
		var id uuid.UUID
		if err := e.Deps.DB.QueryRow(ctx, `INSERT INTO activities (conversation_id, proposed_by, title, starts_at, state)
			VALUES ($1, $2, 'Tennis', $3, 'done') RETURNING id`, chat, ids[i], at(5)).Scan(&id); err != nil {
			t.Fatal(err)
		}
		e.Exec(t, `INSERT INTO activity_responses VALUES ($1, $2, 'yes', $3), ($1, $4, 'yes', $5)`, id, ids[i], feedbackI, ids[j], feedbackJ)
	}
	connect(0, 1, at(2), 3, 3)
	connect(2, 3, at(2), 5, 4)
	connect(4, 5, at(2), 3, 2)
	meet(connect(6, 7, at(2), 0, 0), 6, 7, "great", "okay")
	meet(connect(8, 9, at(2), 0, 0), 8, 9, "great", "not_for_me")
	connect(10, 11, at(2), 3, 3)
	e.Exec(t, `INSERT INTO blocks (blocker_id, blocked_id, created_at) VALUES ($1, $2, $3)`, ids[10], ids[11], at(3))
	connect(0, 20, at(2), 9, 9)
	connect(20, 21, at(2), 9, 9)
	connect(12, 13, now.AddDate(0, 0, -60), 3, 3)

	// 10 discoveries: 6 accepted by members 0–5, 4 passed by 6–9, plus one still new.
	for i := range 11 {
		status := "accepted"
		if i >= 6 {
			status = "passed"
		}
		if i == 10 {
			status = "new"
		}
		e.Exec(t, `WITH v AS (INSERT INTO investigations (category, seeker_id, candidate_id, pair_key) VALUES ('sports', $1, $2, $3) RETURNING id)
			INSERT INTO discoveries (profile_id, other_id, investigation_id, direction, headline, message, status, created_at)
			SELECT $1, $2, id, 'outgoing', 'h', 'm', $4, $5 FROM v`, ids[i], ids[i+1], ids[i].String(), status, at(1))
	}
	// US$0.50 for members, more for a test member. Six pay; a test member too.
	e.Exec(t, `INSERT INTO inference_usage (profile_id, purpose, model, input_tokens, output_tokens, cost_micros, ok, created_at)
		VALUES ($1, 'reply', 'm', 1, 1, 200000, true, $3), ($2, 'reply', 'm', 1, 1, 300000, true, $3), ($4, 'reply', 'm', 1, 1, 9000000, true, $3)`,
		ids[0], ids[1], at(1), ids[20])
	for _, i := range []int{0, 1, 2, 3, 4, 5, 20} {
		e.Exec(t, `INSERT INTO subscriptions (profile_id, status, stripe_subscription_id) VALUES ($1, 'active', $2)`, ids[i], ids[i].String())
	}

	r, err := s.Report(ctx, now.AddDate(0, 0, -30), now, false)
	if err != nil {
		t.Fatal(err)
	}
	for key, want := range map[string][2]float64{
		"active": {20, 0}, "meaningful": {3, 0}, "meaningful_per_active": {3, 20},
		"joined": {20, 0}, "agent": {14, 20}, "first_intention": {10, 20}, "onboarded": {20, 20}, "personality": {0, 20},
		"discoveries": {11, 0}, "discovery_acceptance": {6, 10},
		"connections": {6, 0}, "reciprocal_chat": {4, 6}, "activities": {2, 0},
		"retention_d1": {12, 20}, "retention_d7": {6, 20}, "retention_d30": {0, 0},
		"weekly_active": {6, 0}, "blocks": {1, 20}, "reports": {0, 20},
		"conversion": {6, 20}, "mrr": {59.94, 0}, "inference_per_active": {0.5, 20}, "inference_per_meaningful": {0.5, 3},
	} {
		m, ok := r.Get(key)
		if !ok || math.Abs(m.Num-want[0]) > 1e-6 || m.Den != want[1] {
			t.Errorf("%s = %v of %v, want %v", key, m.Num, m.Den, want)
		}
	}
	if m, _ := r.Get("hours_to_discovery"); math.Abs(m.Num-24) > 0.01 {
		t.Error("hours to discovery", m.Num)
	}

	all, err := s.Report(ctx, now.AddDate(0, 0, -30), now, true)
	if err != nil {
		t.Fatal(err)
	}
	if m, _ := all.Get("meaningful"); m.Num != 5 {
		t.Error("with test members:", m.Num)
	}

	var out strings.Builder
	if err := r.Print(&out); err != nil {
		t.Fatal(err)
	}
	for _, line := range []string{"60% (12 of 20)", "CA$59.94", "US$0.0250", "Test members are not counted.", "hidden: fewer than 5 people", "hidden: fewer than 5 on one side of 10"} {
		if !strings.Contains(out.String(), line) {
			t.Errorf("missing %q in\n%s", line, out.String())
		}
	}
}

func TestEmptyReport(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	r, err := analytics.New(e.Deps).Report(ctx, e.Clock.Now().AddDate(0, 0, -30), e.Clock.Now(), false)
	if err != nil {
		t.Fatal(err)
	}
	var out strings.Builder
	if r.Print(&out); strings.Contains(out.String(), "NaN") || strings.Contains(out.String(), "Inf") {
		t.Fatal(out.String())
	}
}
