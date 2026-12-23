package world_test

import (
	"reflect"
	"testing"
	"time"

	"github.com/google/uuid"

	"alter/internal/match"
	"alter/internal/network/networktest"
	"alter/internal/platform/testkit"
	"alter/internal/world"
)

func history(t *testing.T, e *networktest.Env, m testkit.Member) []world.Conversation {
	t.Helper()
	type result struct{ Items []world.Conversation }
	items := testkit.Call[result](t, e.Env, m, "GET", "/v1/world/conversations", nil, 200).Items
	if items == nil {
		t.Fatal("expected an items array")
	}
	return items
}

func TestWorldConversations(t *testing.T) {
	e := networktest.New(t)
	ana, ben, cy := e.Person(t, "Ana"), e.Person(t, "Ben"), e.Person(t, "Cy")
	w := match.Want{Category: "sports", Topics: []string{"tennis"}}
	e.Want(t, ben, w)
	e.Explore(t, e.Want(t, ana, w))
	e.Exec(t, "UPDATE profiles SET synthetic = true WHERE id = $1", ben.ID)
	e.Exec(t, `UPDATE investigations SET checks = '[{"key":"common","state":"met","label":"Both"},
		{"key":"a","state":"unknown","label":"A","for":"seeker"},
		{"key":"b","state":"met","label":"B","for":"candidate"}]'`)
	mine, theirs := history(t, e, ana), history(t, e, ben)
	if len(mine) != 1 || len(theirs) != 1 || len(history(t, e, cy)) != 0 {
		t.Fatal("only the two participants should see the exchange")
	}
	a, b := mine[0], theirs[0]
	if a.ID == uuid.Nil || a.ID != b.ID || a.Status != "ready" || a.District != "arena" ||
		a.Partner.Name != "Benbot" || !a.Partner.TestMember || b.Partner.Name != "Anabot" ||
		a.DiscoveryID == nil || b.DiscoveryID == nil || *a.DiscoveryID == *b.DiscoveryID {
		t.Fatal("missing or incorrect participant and discovery metadata")
	}
	if len(a.Checks) != 2 || len(b.Checks) != 2 || a.Checks[0].Key != "common" || a.Checks[1].Key != "a" ||
		b.Checks[1].Key != "b" || a.Checks[1].For != "" || b.Checks[1].For != "" {
		t.Fatal("checks were not restricted to the viewer")
	}
	if len(a.Exchange) < 3 || len(a.Exchange) != len(b.Exchange) || a.Exchange[0].From != "mine" ||
		a.Exchange[0].Kind != "statement" || !a.UpdatedAt.Equal(a.Exchange[len(a.Exchange)-1].CreatedAt) {
		t.Fatal("expected the actual opening and the most recent turn's time")
	}
	for i, turn := range a.Exchange {
		other := b.Exchange[i]
		if turn.From == other.From || turn.Body == nil || other.Body == nil || *turn.Body != *other.Body ||
			turn.Kind != other.Kind || i > 0 && !turn.CreatedAt.After(a.Exchange[i-1].CreatedAt) {
			t.Fatal("directions, order or recorded words did not match")
		}
	}
	if cards := e.Cards(t, ana, "new"); len(cards) != 1 || cards[0].ID != *a.DiscoveryID {
		t.Fatal("reading history should leave the discovery unread")
	}
	e.Clock.Advance(time.Minute)
	testkit.Call[any](t, e.Env, ben, "POST", "/v1/discoveries/"+b.DiscoveryID.String()+"/accept", nil, 200)
	if !reflect.DeepEqual(mine, history(t, e, ana)) {
		t.Fatal("a private decision changed the other person's history")
	}
	testkit.Call[any](t, e.Env, ben, "POST", "/v1/discoveries/"+b.DiscoveryID.String()+"/withdraw", nil, 200)
	if len(history(t, e, ana)) != 0 || len(history(t, e, ben)) != 0 {
		t.Fatal("a withdrawn introduction is still visible")
	}
}

func TestWorldConversationAwaitingConfirmation(t *testing.T) {
	e := networktest.New(t)
	ana, ben := e.Person(t, "Ana"), e.Person(t, "Ben")
	w := match.Want{Category: "sports", Topics: []string{"tennis"}}
	e.Want(t, ben, w)
	w.Requirements = []match.Term{{Label: "Owns a racket"}}
	e.Explore(t, e.Want(t, ana, w))
	for _, m := range []testkit.Member{ana, ben} {
		items := history(t, e, m)
		if len(items) != 1 || items[0].Checks == nil || items[0].Status != "waiting" || items[0].DiscoveryID != nil || len(items[0].Exchange) == 0 {
			t.Fatal("expected activity awaiting confirmation")
		}
		for _, turn := range items[0].Exchange {
			if turn.Body != nil || turn.Certainty != "unknown" {
				t.Fatal("a turn revealed more than the action before discovery")
			}
		}
	}
	e.Exec(t, "UPDATE disclosure_requests SET expires_at = now() - interval '1 second'")
	if len(history(t, e, ben)) != 0 {
		t.Fatal("the candidate's expired confirmation is still visible")
	}
	e.Exec(t, "UPDATE profiles SET discoverable = false WHERE id = $1", ben.ID)
	if len(history(t, e, ana)) != 0 {
		t.Fatal("an undiscoverable candidate is still visible before introduction")
	}
}

func TestWorldConversationVisibility(t *testing.T) {
	e := networktest.New(t)
	ana, ben := e.Person(t, "Ana"), e.Person(t, "Ben")
	w := match.Want{Category: "sports", Topics: []string{"tennis"}}
	e.Want(t, ben, w)
	fact := e.Fact(t, ben, "ask", "background.racket", "Owns a tennis racket")
	w.Requirements = []match.Term{{Label: "Owns a racket"}}
	e.Explore(t, e.Want(t, ana, w))
	type requests struct{ Items []struct{ ID uuid.UUID } }
	asked := testkit.Call[requests](t, e.Env, ben, "GET", "/v1/disclosure/requests", nil, 200)
	if len(asked.Items) != 1 {
		t.Fatal("expected one confirmation")
	}
	path := "/v1/disclosure/requests/" + asked.Items[0].ID.String()
	testkit.Call[any](t, e.Env, ben, "POST", path, map[string]any{"decision": "approve"}, 200)
	e.WorkJobs(t)
	before := history(t, e, ana)
	if len(before) != 1 || e.Count(t, "SELECT count(*) FROM investigation_messages WHERE $1 = ANY(memory_ids)", fact) == 0 {
		t.Fatal("expected a real exchange containing the approved fact")
	}
	testkit.Call[any](t, e.Env, ben, "PATCH", "/v1/memories/"+fact.String(), map[string]string{"visibility": "restricted"}, 200)
	after := history(t, e, ana)
	if len(after) != 1 || len(after[0].Exchange) != len(before[0].Exchange) {
		t.Fatal("expected a record of the actions after revoking permission")
	}
	redacted := false
	for i, turn := range after[0].Exchange {
		if turn.Body == nil && before[0].Exchange[i].Body != nil && turn.Certainty == "unknown" {
			redacted = true
		}
	}
	if !redacted || len(after[0].Checks) != 0 {
		t.Fatal("the revoked fact is still readable")
	}
	// Even a stale approval cannot override a restricted fact.
	e.Exec(t, "UPDATE disclosure_requests SET state = 'approved' WHERE id = $1", asked.Items[0].ID)
	if !reflect.DeepEqual(after, history(t, e, ana)) {
		t.Fatal("a stale approval revived a restricted fact")
	}
	e.Exec(t, "UPDATE profiles SET suspended_at = now() WHERE id = $1", ben.ID)
	if len(history(t, e, ana)) != 0 {
		t.Fatal("a suspended partner is visible")
	}
	e.Exec(t, "UPDATE profiles SET suspended_at = NULL WHERE id = $1", ben.ID)
	e.Exec(t, "INSERT INTO blocks (blocker_id, blocked_id) VALUES ($1,$2)", ben.ID, ana.ID)
	if len(history(t, e, ana)) != 0 || len(history(t, e, ben)) != 0 {
		t.Fatal("a block must hide both sides")
	}
}

func TestWorldConversationRestartAndConnection(t *testing.T) {
	e := networktest.New(t)
	ana, ben := e.Person(t, "Ana"), e.Person(t, "Ben")
	w := match.Want{Category: "sports", Topics: []string{"tennis"}}
	e.Want(t, ben, w)
	e.Explore(t, e.Want(t, ana, w))
	first := history(t, e, ana)
	if len(first) != 1 {
		t.Fatal("expected one active introduction")
	}
	// A pair can be re-used with another intention. Never replay the old attempt.
	e.Exec(t, `INSERT INTO investigation_messages (investigation_id, sender_id, kind, body, created_at)
		SELECT id, seeker_id, 'question', 'Earlier attempt', created_at - interval '1 day' FROM investigations`)
	if !reflect.DeepEqual(first, history(t, e, ana)) {
		t.Fatal("an earlier attempt appeared in history")
	}
	other := history(t, e, ben)
	if len(other) != 1 || first[0].DiscoveryID == nil || other[0].DiscoveryID == nil {
		t.Fatal("missing participant card")
	}
	for _, x := range []struct {
		member testkit.Member
		id     uuid.UUID
	}{
		{ana, *first[0].DiscoveryID}, {ben, *other[0].DiscoveryID},
	} {
		testkit.Call[any](t, e.Env, x.member, "POST", "/v1/discoveries/"+x.id.String()+"/accept", nil, 200)
	}
	if got := history(t, e, ana); len(got) != 1 || got[0].Status != "connected" || got[0].ID != first[0].ID {
		t.Fatal("a mutual connection should retain the same agent exchange")
	}
}
