package app

import (
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"alter/internal/platform/testkit"
)

// recorder notes every route the real modules register.
type recorder struct{ to *[]string }

func (r recorder) Handle(pattern string, _ http.Handler) { *r.to = append(*r.to, pattern) }
func (r recorder) Public(pattern string, _ http.Handler) { *r.to = append(*r.to, pattern) }

func all(e *testkit.Env) (out []string) {
	for _, m := range Modules(e.Deps) {
		m.Routes(recorder{&out})
	}
	return out
}

// A stranger who knows every id of another member gets the answer an unknown id
// gets, on every route that takes one.
func TestAnotherMembersIDsLookUnknown(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	e.Use(Modules(e.Deps)...)
	maya, noah, eve := e.MemberWithAgent(t, "Maya", "Pip"), e.MemberWithAgent(t, "Noah", "Bo"), e.MemberWithAgent(t, "Eve", "Luna")
	for _, sql := range []string{
		`INSERT INTO memories (profile_id, category, key, body, source) VALUES ($1, 'interests', 'k', 'secret-memory', 'chat')`,
		`INSERT INTO intentions (profile_id, category, objective, description, status) VALUES ($1, 'sports', 'secret-want', 'x', 'active')`,
		`INSERT INTO reminders (profile_id, body, due_at) VALUES ($1, 'secret-reminder', now() + interval '1 day')`,
		`INSERT INTO groups (owner_id, name, purpose, category, target_size) VALUES ($1, 'secret-group', 'p', 'sports', 4)`,
		`INSERT INTO notifications (profile_id, kind, title, dedupe_key) VALUES ($1, 'summary', 'secret-notice', 'k')`,
	} {
		e.Exec(t, sql, maya.ID)
	}
	for _, sql := range []string{
		`INSERT INTO investigations (category, seeker_id, candidate_id, pair_key, state) VALUES ('sports', $1, $2, 'pair', 'ready')`,
		`INSERT INTO disclosure_requests (owner_id, recipient_id, investigation_id, question, purpose, expires_at) SELECT $1, $2, id, 'secret-question', 'p', now() + interval '1 day' FROM investigations`,
		`INSERT INTO discoveries (profile_id, other_id, investigation_id, direction, headline, message) SELECT $1, $2, id, 'outgoing', 'secret-card', 'm' FROM investigations`,
		`INSERT INTO connections (a_id, b_id, category) VALUES (LEAST($1::uuid, $2::uuid), GREATEST($1::uuid, $2::uuid), 'sports')`,
		`INSERT INTO introductions (investigation_id, a_id, b_id) SELECT i.id, LEAST($1::uuid, $2::uuid), GREATEST($1::uuid, $2::uuid) FROM investigations i`,
		`INSERT INTO group_members (group_id, profile_id, state) SELECT id, p, 'joined' FROM groups, unnest(ARRAY[$1, $2]::uuid[]) p`,
		`INSERT INTO conversations (kind, connection_id, group_id) SELECT 'direct', id, NULL::uuid FROM connections UNION ALL SELECT 'group', NULL, id FROM groups WHERE $1::uuid <> $2::uuid`,
		`INSERT INTO conversation_members (conversation_id, profile_id) SELECT id, p FROM conversations, unnest(ARRAY[$1, $2]::uuid[]) p`,
		`INSERT INTO messages (conversation_id, sender_id, client_id, body) SELECT id, p, gen_random_uuid(), 'secret-message' FROM conversations, unnest(ARRAY[$1, $2]::uuid[]) p`,
		`INSERT INTO activities (conversation_id, proposed_by, title, starts_at) SELECT id, $1, 'secret-plan', now() + interval '1 day' FROM conversations WHERE $2::uuid IS NOT NULL`,
		`INSERT INTO blocks VALUES ($1, $2)`,
		`INSERT INTO reports (reporter_id, subject_id, subject_kind, subject_ref, reason, details) VALUES ($1, $2, 'profile', $2, 'spam', 'secret-report')`,
	} {
		e.Exec(t, sql, maya.ID, noah.ID)
	}
	e.Exec(t, `DELETE FROM blocks`) // blocks would hide the pair from each other, not from Eve
	ids := map[string][]uuid.UUID{"profiles": {maya.ID, noah.ID}}
	for _, table := range []string{"memories", "intentions", "reminders", "groups", "notifications", "investigations", "disclosure_requests",
		"discoveries", "connections", "conversations", "messages", "activities", "reports"} {
		rows, err := e.Deps.DB.Query(context.Background(), `SELECT id FROM `+table)
		if err != nil {
			t.Fatal(err)
		}
		if ids[table], err = pgx.CollectRows(rows, pgx.RowTo[uuid.UUID]); err != nil || len(ids[table]) == 0 {
			t.Fatal(table, err)
		}
	}
	before := state(t, e)

	// Bodies that are valid for the route, so that only ownership can refuse them.
	later := e.Clock.Now().AddDate(0, 0, 2)
	bodies := map[string]any{
		"PATCH /v1/intentions/{id}":                map[string]any{"objective": "Taken over"},
		"PATCH /v1/memories/{id}":                  map[string]any{"visibility": "shareable"},
		"POST /v1/disclosure/requests/{id}":        map[string]any{"decision": "approve"},
		"PATCH /v1/conversations/{id}":             map[string]any{"agent_access": true},
		"POST /v1/conversations/{id}/messages":     map[string]any{"client_id": uuid.New(), "body": "hello"},
		"POST /v1/conversations/{id}/activities":   map[string]any{"title": "Coffee", "place": "Cafe", "starts_at": later},
		"POST /v1/activities/{id}":                 map[string]any{"action": "yes"},
		"POST /v1/discoveries/{id}/questions":      map[string]any{"question": "Where do they live?"},
		"POST /v1/discoveries/{id}/feedback":       map[string]any{"reasons": []string{"too_far"}},
		"POST /v1/groups/{id}/invitations":         map[string]any{"connection_ids": ids["connections"]},
		"POST /v1/moderation/reports/{id}/actions": map[string]any{"action": "dismiss", "note": "x"},
	}
	actions := []string{"activate", "pause", "resume", "complete", "cancel", "accept", "pass", "undo_pass", "withdraw", "save", "unsave", "join", "decline", "leave", "close"}
	tried := 0
	// Some routes allow only a few requests an hour, so a tired stranger is replaced.
	send := func(method, path string, body any) testkit.Response {
		res := e.Do(t, eve, method, path, body)
		if res.Status == 429 {
			eve = e.MemberWithAgent(t, "Eve", "Luna")
			res = e.Do(t, eve, method, path, body)
		}
		return res
	}
	for _, route := range all(e) {
		method, path, _ := strings.Cut(route, " ")
		if !strings.Contains(path, "{id}") {
			continue
		}
		paths := []string{path}
		if strings.Contains(path, "{action}") {
			paths = nil
			for _, a := range actions {
				paths = append(paths, strings.Replace(path, "{action}", a, 1))
			}
		}
		for _, p := range paths {
			unknown := send(method, strings.Replace(p, "{id}", uuid.NewString(), 1), bodies[route])
			for table, list := range ids {
				for _, x := range list {
					got := send(method, strings.Replace(p, "{id}", x.String(), 1), bodies[route])
					tried++
					if got.Status != unknown.Status || got.ErrorCode() != unknown.ErrorCode() || strings.Contains(string(got.Body), "secret-") {
						t.Errorf("%s %s with an id from %s: %d %s, an unknown id gets %d", method, p, table, got.Status, got.Body, unknown.Status)
					}
				}
			}
			if unknown.Status/100 == 2 && method != "DELETE" {
				t.Errorf("%s %s accepted an unknown id", method, p)
			}
		}
	}
	if tried < 500 {
		t.Fatalf("only %d requests were tried", tried)
	}

	// Ids that travel in a body or a query.
	for _, x := range slices.Concat(ids["profiles"], ids["conversations"], ids["discoveries"], ids["groups"], ids["connections"], ids["intentions"]) {
		for _, kind := range []string{"discovery", "conversation", "group", "profile"} {
			for _, path := range []string{"/v1/blocks", "/v1/reports"} {
				body := map[string]any{"kind": kind, "id": x, "profile_id": maya.ID}
				if path == "/v1/reports" {
					body = map[string]any{"subject": body, "reason": "spam", "details": ""}
				}
				if got := send("POST", path, body); got.Status/100 == 2 || got.Status == 403 {
					t.Errorf("POST %s about a %s she cannot see: %d %s", path, kind, got.Status, got.Body)
				}
			}
		}
		for path, body := range map[string]any{
			"/v1/reminders":      map[string]any{"connection_id": x, "body": "x", "due_at": later},
			"/v1/groups":         map[string]any{"name": "g", "purpose": "p", "category": "sports", "cadence": "once", "target_size": 3, "invite_connection_ids": []uuid.UUID{x}},
			"/v1/agent/messages": map[string]any{"client_id": uuid.New(), "body": "Tell me about this", "about": map[string]any{"kind": "connection", "id": x}},
		} {
			got := send("POST", path, body)
			if strings.Contains(string(got.Body), "secret-") || strings.Contains(string(got.Body), "Maya") || got.Status == 403 || path != "/v1/agent/messages" && got.Status/100 == 2 {
				t.Errorf("POST %s: %d %s", path, got.Status, got.Body)
			}
		}
	}
	for _, path := range []string{"/v1/moderation/reports", "/v1/moderation/reports?state=open"} {
		if got := send("GET", path, nil); got.Status != 404 {
			t.Errorf("GET %s: %d", path, got.Status)
		}
	}
	if after := state(t, e); after != before {
		t.Errorf("a stranger changed something:\n%s\n%s", before, after)
	}
}

// state is everything Maya and Noah own that a request could have changed.
func state(t *testing.T, e *testkit.Env) string {
	t.Helper()
	var out string
	if err := e.Deps.DB.QueryRow(context.Background(), `SELECT concat_ws('/',
		(SELECT string_agg(visibility::text || body, ',') FROM memories WHERE body LIKE 'secret%'),
		(SELECT string_agg(status::text || objective, ',') FROM intentions),
		(SELECT string_agg(status::text, ',') FROM discoveries), (SELECT string_agg(state::text, ',') FROM disclosure_requests),
		(SELECT string_agg(a_decision::text || b_decision::text, ',') FROM introductions), (SELECT count(*) FROM reminders),
		(SELECT string_agg(state, ',') FROM groups), (SELECT count(*) FROM group_members WHERE state = 'joined'),
		(SELECT count(*) FROM messages), (SELECT string_agg(state::text, ',') FROM activities), (SELECT count(*) FROM activity_responses),
		(SELECT count(*) FROM connections WHERE ended_at IS NULL), (SELECT string_agg(state::text, ',') FROM reports), (SELECT count(*) FROM blocks))`).Scan(&out); err != nil {
		t.Fatal(err)
	}
	return out
}

// A zero character is valid JSON and impossible in PostgreSQL text. Every place
// that takes words says so instead of failing.
func TestZeroCharacterIsRefusedPolitely(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	e.Use(Modules(e.Deps)...)
	m := e.MemberWithAgent(t, "Maya", "Pip")
	const z = "a\x00b"
	mem := testkit.Call[struct{ ID uuid.UUID }](t, e, m, "POST", "/v1/memories", map[string]any{"category": "interests", "body": "Tennis"}, 201)
	want := testkit.Call[struct{ ID uuid.UUID }](t, e, m, "POST", "/v1/intentions", map[string]any{"category": "sports", "objective": "Play"}, 201)
	for _, c := range []struct {
		route string
		body  map[string]any
	}{
		{"PATCH /v1/me", map[string]any{"headline": z}},
		{"PATCH /v1/me", map[string]any{"area_label": z}},
		{"PATCH /v1/me", map[string]any{"first_name": z}},
		{"PATCH /v1/me", map[string]any{"languages": []string{z}}},
		{"PATCH /v1/me", map[string]any{"timezone": z}},
		{"POST /v1/memories", map[string]any{"category": "interests", "body": z}},
		{"PATCH /v1/memories/" + mem.ID.String(), map[string]any{"body": z}},
		{"POST /v1/intentions", map[string]any{"category": "sports", "objective": z}},
		{"POST /v1/intentions", map[string]any{"category": "sports", "objective": "x", "description": z}},
		{"PATCH /v1/intentions/" + want.ID.String(), map[string]any{"requirements": []map[string]any{{"label": z}}}},
		{"POST /v1/intentions/parse", map[string]any{"text": z}},
		{"POST /v1/agent/messages", map[string]any{"client_id": uuid.New(), "body": z}},
		{"PUT /v1/agent", map[string]any{"name": z, "avatar_id": "moss", "personality_id": "warm_encourager"}},
		{"PATCH /v1/personality", map[string]any{"summary": z}},
		{"POST /v1/groups", map[string]any{"name": z, "purpose": z, "category": "sports", "target_size": 3}},
		{"POST /v1/reminders", map[string]any{"body": z, "due_at": e.Clock.Now().AddDate(0, 0, 1)}},
		{"PUT /v1/me/photo", map[string]any{"key": z}},
		{"POST /v1/reports", map[string]any{"subject": map[string]any{"kind": z, "id": uuid.New()}, "reason": z, "details": z}},
		{"PUT /v1/notifications/preferences", map[string]any{"email_enabled": true, "email_mode": z, "muted_kinds": []string{z}, "quiet_start": z, "quiet_end": z, "hide_content": true}},
	} {
		method, path, _ := strings.Cut(c.route, " ")
		if res := e.Do(t, m, method, path, c.body); res.Status >= 500 {
			raw, _ := json.Marshal(c.body)
			t.Errorf("%s %s: %d", c.route, raw, res.Status)
		}
	}
	for _, path := range []string{"/v1/discoveries?view=%00", "/v1/discoveries?cursor=%00", "/v1/disclosure/preview?category=%00", "/v1/world/events?after=%00", "/v1/memories/%00", "/v1/moderation/reports?state=%00"} {
		if res := e.Do(t, m, "GET", path, nil); res.Status >= 500 {
			t.Errorf("GET %s: %d", path, res.Status)
		}
	}
}
