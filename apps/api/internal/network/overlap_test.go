package network_test

import (
	"testing"

	"github.com/google/uuid"

	"alter/internal/match"
	"alter/internal/network/networktest"
	"alter/internal/platform/testkit"
)

// A confirmation is scoped to one pair. Another conversation can finish while
// the first waits, and resuming the first must not reuse the second's answers.
func TestOverlappingAgentConversations(t *testing.T) {
	e := networktest.New(t)
	ana, ben, want := pair(t, e)
	e.Want(t, ben, want)
	e.Fact(t, ben, "ask", "background.racket", "Owns a tennis racket")
	first := want
	first.Requirements = []match.Term{{Label: "Owns a racket"}}
	e.Explore(t, e.Want(t, ana, first))
	type requests struct{ Items []struct{ ID uuid.UUID } }
	pending := func() requests {
		return testkit.Call[requests](t, e.Env, ben, "GET", "/v1/disclosure/requests", nil, 200)
	}
	before := pending()
	if len(before.Items) != 1 {
		t.Fatalf("wanted one question, got %d", len(before.Items))
	}

	cy := e.Person(t, "Cy")
	e.Exec(t, "INSERT INTO blocks (blocker_id, blocked_id) VALUES ($1,$2)", cy.ID, ana.ID)
	e.Explore(t, e.Want(t, cy, want))
	after := pending()
	if len(after.Items) != 1 || before.Items[0].ID != after.Items[0].ID {
		t.Fatal("the second exchange displaced the first confirmation")
	}
	if len(e.Cards(t, cy, "new")) != 1 || len(e.Cards(t, ben, "incoming")) != 1 || len(e.Cards(t, ana, "new")) != 0 {
		t.Fatal("the second exchange should finish independently")
	}

	testkit.Call[any](t, e.Env, ben, "POST", "/v1/disclosure/requests/"+before.Items[0].ID.String(),
		map[string]any{"decision": "approve"}, 200)
	e.WorkJobs(t)
	if len(e.Cards(t, ana, "new")) != 1 || len(e.Cards(t, ben, "incoming")) != 2 || len(e.Cards(t, cy, "new")) != 1 {
		t.Fatal("resuming the first exchange did not yield two independent introductions")
	}
	if n := e.Count(t, `SELECT count(*) FROM investigation_messages m
		JOIN investigations v ON v.id = m.investigation_id
		WHERE v.seeker_id = $1 AND EXISTS (SELECT 1 FROM disclosure_requests r
			WHERE r.id = $2 AND r.memory_id = ANY(m.memory_ids))`, cy.ID, before.Items[0].ID); n != 0 {
		t.Fatal("a confirmation crossed between conversations")
	}
}
