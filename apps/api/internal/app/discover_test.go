package app

import (
	"context"
	"testing"

	"github.com/google/uuid"

	"alter/internal/peopletest"
	"alter/internal/platform/testkit"
)

// The modules the real processes run, not a test's own wiring: when a member
// answers an ask-first request, the investigation that waited for it goes on.
func TestDecisionResumesTheInvestigation(t *testing.T) {
	for _, c := range []struct{ decision, kind string }{{"approve", "answer"}, {"deny", "declined"}} {
		t.Run(c.decision, func(t *testing.T) {
			t.Parallel()
			e := testkit.New(t)
			modules := Modules(e.Deps)
			peopletest.CaptureMail(t, modules)
			e.Use(modules...)
			ana, ben := e.MemberWithAgent(t, "Ana", "Milo"), e.MemberWithAgent(t, "Ben", "Luna")
			e.Exec(t, `UPDATE profiles SET location = 'SRID=4326;POINT(-79.38 43.65)', languages = '{en}'`)
			testkit.Call[any](t, e, ben, "POST", "/v1/memories", map[string]any{"category": "background", "body": "Owns a tennis racket", "visibility": "ask"}, 201)

			start := func(m testkit.Member, extra map[string]any) {
				in := map[string]any{"category": "sports", "objective": "Find a tennis partner", "topics": []string{"tennis"}}
				for k, v := range extra {
					in[k] = v
				}
				i := testkit.Call[struct{ ID uuid.UUID }](t, e, m, "POST", "/v1/intentions", in, 201)
				testkit.Call[any](t, e, m, "POST", "/v1/intentions/"+i.ID.String()+"/activate", nil, 200)
			}
			start(ben, nil)
			start(ana, map[string]any{"requirements": []map[string]any{{"label": "Owns a racket"}}})
			e.WorkJobs(t)

			// Both search at once, so either may have found the other.
			cards := func() (ids []uuid.UUID) {
				for _, view := range []string{"new", "incoming"} {
					page := testkit.Call[struct{ Items []struct{ ID uuid.UUID } }](t, e, ana, "GET", "/v1/discoveries?view="+view, nil, 200)
					for _, x := range page.Items {
						ids = append(ids, x.ID)
					}
				}
				return ids
			}
			if n := len(cards()); n != 0 {
				t.Fatalf("%d cards before the answer", n)
			}
			asked := testkit.Call[struct {
				Items []struct {
					ID   uuid.UUID
					Fact *string
				}
			}](t, e, ben, "GET", "/v1/disclosure/requests", nil, 200).Items
			if len(asked) != 1 || asked[0].Fact == nil || *asked[0].Fact != "Owns a tennis racket" {
				t.Fatalf("requests: %+v", asked)
			}
			testkit.Call[any](t, e, ben, "POST", "/v1/disclosure/requests/"+asked[0].ID.String(), map[string]any{"decision": c.decision}, 200)
			e.WorkJobs(t) // only the job the decision queued: no sweep runs here

			found := cards()
			if len(found) != 1 {
				t.Fatalf("%d cards after the answer", len(found))
			}
			d := testkit.Call[struct {
				Exchange []struct{ From, Kind, Body string }
			}](t, e, ana, "GET", "/v1/discoveries/"+found[0].String(), nil, 200)
			if len(d.Exchange) != 0 {
				t.Fatal("automatic checks exposed agent dialogue")
			}
			var decided bool
			if err := e.Deps.DB.QueryRow(context.Background(), `SELECT EXISTS (
				SELECT 1 FROM investigation_messages m JOIN discoveries d ON d.investigation_id=m.investigation_id
				WHERE d.id=$1 AND m.sender_id=$2 AND m.kind=$3 AND (m.body='Owns a tennis racket.')=$4)`,
				found[0], ben.ID, c.kind, c.decision == "approve").Scan(&decided); err != nil || !decided {
				t.Fatal("the investigation did not honor the disclosure decision")
			}
		})
	}
}
