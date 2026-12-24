package network_test

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"alter/internal/discovery"
	"alter/internal/network"
	"alter/internal/network/networktest"
	"alter/internal/platform/testkit"
)

// introduced is two people who each have a card about the other.
func introduced(t *testing.T, e *networktest.Env) (ana, ben testkit.Member, mine, theirs string) {
	t.Helper()
	ana, ben, want := pair(t, e)
	e.Want(t, ben, want)
	e.Explore(t, e.Want(t, ana, want))
	a, b := e.Cards(t, ana, "new"), e.Cards(t, ben, "incoming")
	if len(a) != 1 || len(b) != 1 {
		t.Fatalf("cards: %d and %d", len(a), len(b))
	}
	return ana, ben, "/v1/discoveries/" + a[0].ID.String(), "/v1/discoveries/" + b[0].ID.String()
}

func view(t *testing.T, e *networktest.Env, m testkit.Member, path string) discovery.Discovery {
	t.Helper()
	return testkit.Call[discovery.Discovery](t, e.Env, m, "GET", path, nil, 200)
}

func do(t *testing.T, e *networktest.Env, m testkit.Member, path string, status int) {
	t.Helper()
	if r := e.Do(t, m, "POST", path, nil); r.Status != status {
		t.Fatalf("%s: status %d, want %d: %s", path, r.Status, status, r.Body)
	}
}

func TestConcurrentAcceptsConnectOnce(t *testing.T) {
	e := networktest.New(t)
	ana, ben, mine, theirs := introduced(t, e)
	var wg sync.WaitGroup
	for range 10 {
		wg.Go(func() {
			if r := e.Do(t, ana, "POST", mine+"/accept", nil); r.Status != 200 {
				t.Errorf("status %d: %s", r.Status, r.Body)
			}
		})
		wg.Go(func() {
			if r := e.Do(t, ben, "POST", theirs+"/accept", nil); r.Status != 200 {
				t.Errorf("status %d: %s", r.Status, r.Body)
			}
		})
	}
	wg.Wait()
	for _, table := range []string{"connections", "conversations"} {
		if n := e.Count(t, `SELECT count(*) FROM `+table); n != 1 {
			t.Errorf("%d %s", n, table)
		}
	}
	if n := e.Count(t, `SELECT count(*) FROM analytics_events WHERE name = 'connection_made'`); n != 2 {
		t.Errorf("%d connection events", n)
	}
}

func TestAcceptAgainstWithdraw(t *testing.T) {
	for range 6 {
		e := networktest.New(t)
		ana, ben, mine, theirs := introduced(t, e)
		do(t, e, ana, mine+"/accept", 200)
		var wg sync.WaitGroup
		var withdrew, accepted int
		wg.Go(func() { withdrew = e.Do(t, ana, "POST", mine+"/withdraw", nil).Status })
		wg.Go(func() { accepted = e.Do(t, ben, "POST", theirs+"/accept", nil).Status })
		wg.Wait()
		n := e.Count(t, `SELECT count(*) FROM connections`)
		if !(withdrew == 200 && accepted == 409 && n == 0 || withdrew == 409 && accepted == 200 && n == 1) {
			t.Fatalf("withdraw %d, accept %d, %d connections", withdrew, accepted, n)
		}
	}
}

// The other person cannot tell a pass from a withdrawal.
func TestANoRevealsNothing(t *testing.T) {
	type ending struct{ card, notice string }
	end := func(how string) ending {
		e := networktest.New(t)
		ana, ben, mine, theirs := introduced(t, e)
		if how == "pass" {
			do(t, e, ben, theirs+"/accept", 200)
			do(t, e, ana, mine+"/pass", 200)
			if got := view(t, e, ben, theirs); got.Status != "accepted" {
				t.Errorf("a fresh pass already shows: %s", got.Status)
			}
			do(t, e, ana, mine+"/undo_pass", 200)
			do(t, e, ana, mine+"/pass", 200)
			e.Clock.Advance(11 * time.Minute)
			e.WorkJobs(t)
			do(t, e, ana, mine+"/undo_pass", 409)
		} else {
			do(t, e, ana, mine+"/accept", 200)
			do(t, e, ana, mine+"/withdraw", 200)
		}
		got := view(t, e, ben, theirs)
		do(t, e, ben, theirs+"/accept", 409)
		if e.Count(t, `SELECT count(*) FROM connections`) != 0 {
			t.Error("a no must not connect anyone")
		}
		rows, err := e.Deps.DB.Query(context.Background(), `SELECT title || '. ' || body FROM notifications WHERE profile_id = $1 AND title LIKE '%going ahead%'`, ben.ID)
		if err != nil {
			t.Fatal(err)
		}
		notices, err := pgx.CollectRows(rows, pgx.RowTo[string])
		if err != nil {
			t.Fatal(err)
		}
		out := ending{card: got.Status + ": " + got.NextStep}
		if len(notices) == 1 {
			out.notice = notices[0]
		}
		return out
	}
	pass, withdraw := end("pass"), end("withdraw")
	if pass.card != withdraw.card || pass.card != "closed: This introduction isn't going ahead. There is nothing you need to do." {
		t.Errorf("%q and %q", pass.card, withdraw.card)
	}
	if pass.notice != "An introduction isn't going ahead. There is nothing you need to do. Your agent keeps looking." {
		t.Errorf("%q", pass.notice)
	}
}

func TestSaveAndFeedback(t *testing.T) {
	e := networktest.New(t)
	ana, _, mine, _ := introduced(t, e)
	do(t, e, ana, mine+"/save", 200)
	if len(e.Cards(t, ana, "saved")) != 1 || len(e.Cards(t, ana, "new")) != 0 {
		t.Error("saved cards belong on their own tab")
	}
	do(t, e, ana, mine+"/unsave", 200)
	testkit.Call[any](t, e.Env, ana, "POST", mine+"/feedback", map[string]any{"reasons": []string{"too_far"}, "note": "Other side of town"}, 204)
	if r := e.Do(t, ana, "POST", mine+"/feedback", map[string]any{"reasons": []string{"ugly"}}); r.Status < 400 || r.Status > 499 {
		t.Errorf("unknown reason: %d", r.Status)
	}
	if n := e.Count(t, `SELECT count(*) FROM memories WHERE profile_id = $1 AND category = 'feedback' AND visibility = 'private'`, ana.ID); n != 2 {
		t.Errorf("%d feedback memories", n)
	}
}

func TestStrangersSeeNothing(t *testing.T) {
	e := networktest.New(t)
	_, ben, mine, _ := introduced(t, e)
	for _, m := range []testkit.Member{ben, e.Person(t, "Cy")} {
		if r := e.Do(t, m, "GET", mine, nil); r.Status != 404 {
			t.Errorf("GET: %d", r.Status)
		}
		do(t, e, m, mine+"/accept", 404)
	}
}

func TestReplayedJobsHaveOneEffect(t *testing.T) {
	e := networktest.New(t)
	introduced(t, e)
	tables := []string{"investigations", "investigation_messages", "discoveries", "introductions", "notifications", "usage_receipts"}
	count := func() (out [6]int) {
		for i, x := range tables {
			out[i] = e.Count(t, `SELECT count(*) FROM `+x)
		}
		return out
	}
	before := count()
	e.Exec(t, `UPDATE river_job SET state = 'available', finalized_at = NULL, attempt = 0, scheduled_at = now() WHERE kind LIKE 'network.%'`)
	e.WorkJobs(t)
	if after := count(); after != before {
		t.Errorf("%v: %v became %v", tables, before, after)
	}
}

// halfway stops an investigation at a question only Ben can answer.
func halfway(t *testing.T, e *networktest.Env) (ana, ben testkit.Member, investigation uuid.UUID) {
	t.Helper()
	ana, ben, want := pair(t, e)
	e.Want(t, ben, want)
	id := e.Want(t, ana, want)
	e.Exec(t, `UPDATE intentions SET requirements = '[{"label": "Owns a racket", "topic": null}]' WHERE id = $1`, id)
	e.Explore(t, id)
	if err := e.Deps.DB.QueryRow(context.Background(), `SELECT id FROM investigations WHERE state = 'waiting_approval'`).Scan(&investigation); err != nil {
		t.Fatal(err)
	}
	return ana, ben, investigation
}

func advance(t *testing.T, e *networktest.Env, id uuid.UUID) {
	t.Helper()
	if _, err := e.Deps.Jobs.Insert(context.Background(), network.AdvanceArgs{InvestigationID: id}, nil); err != nil {
		t.Fatal(err)
	}
	e.WorkJobs(t)
}

func TestInterruptedInvestigations(t *testing.T) {
	for _, c := range []struct {
		name, sql string
		paused    bool
	}{
		{"block", `INSERT INTO blocks (blocker_id, blocked_id) VALUES ($1, $2)`, false},
		{"suspension", `UPDATE profiles SET suspended_at = now() WHERE id = $1 AND $2::uuid IS NOT NULL`, false},
		{"expiry", `UPDATE intentions SET expires_at = now() - interval '1 minute' WHERE profile_id = $1 AND $2::uuid IS NOT NULL`, false},
		{"cancel", `UPDATE intentions SET status = 'cancelled' WHERE profile_id = $1 AND $2::uuid IS NOT NULL`, false},
		{"pause", `UPDATE agents SET paused_at = now() WHERE profile_id = $1 AND $2::uuid IS NOT NULL`, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			e := networktest.New(t)
			ana, ben, id := halfway(t, e)
			e.Exec(t, `UPDATE disclosure_requests SET state = 'denied', decided_at = now()`)
			e.Exec(t, c.sql, ben.ID, ana.ID)
			messages := e.Count(t, `SELECT count(*) FROM investigation_messages`)
			advance(t, e, id)
			if e.Count(t, `SELECT count(*) FROM discoveries`) != 0 || e.Count(t, `SELECT count(*) FROM investigation_messages`) != messages {
				t.Fatal("the agents went on talking")
			}
			state := "closed"
			if c.paused {
				state = "waiting_approval"
			}
			if e.Count(t, `SELECT count(*) FROM investigations WHERE state = $1`, state) != 1 {
				t.Errorf("not %s", state)
			}
			if c.paused {
				e.Exec(t, `UPDATE agents SET paused_at = NULL`)
				advance(t, e, id)
				if e.Count(t, `SELECT count(*) FROM discoveries`) != 2 {
					t.Error("resuming must finish the work")
				}
			}
		})
	}
}

func TestFollowUpQuestion(t *testing.T) {
	e := networktest.New(t)
	ana, ben, mine, theirs := introduced(t, e)
	question := map[string]any{"question": "Does Ben prefer indoor courts?"}
	for range 2 { // a repeated tap asks once
		if d := testkit.Call[discovery.Discovery](t, e.Env, ana, "POST", mine+"/questions", question, 200); d.Status != "investigating" {
			t.Errorf("status %s", d.Status)
		}
	}
	e.WorkJobs(t)
	if n := e.Count(t, `SELECT count(*) FROM usage_receipts WHERE kind = 'investigation'`); n != 1 {
		t.Errorf("counted %d times", n)
	}
	list := testkit.Call[struct{ Items []struct{ ID uuid.UUID } }](t, e.Env, ben, "GET", "/v1/disclosure/requests", nil, 200).Items
	if len(list) != 1 {
		t.Fatalf("%d requests", len(list))
	}
	testkit.Call[any](t, e.Env, ben, "POST", "/v1/disclosure/requests/"+list[0].ID.String(), map[string]any{"decision": "approve", "answer": "Prefers outdoor courts"}, 200)
	e.WorkJobs(t)
	d := view(t, e, ana, mine)
	if d.Status != "seen" || len(d.Exchange) != 0 || len(d.FollowUps) != 2 || d.FollowUps[0].Body != question["question"] || d.FollowUps[1].Kind != "answer" || d.FollowUps[1].Body != "Prefers outdoor courts." {
		t.Fatal("expected only the member's question and its answer")
	}
	if other := view(t, e, ben, theirs); len(other.Exchange) != 0 || len(other.FollowUps) != 0 {
		t.Fatal("the other member saw a private follow-up")
	}
	e.Exec(t, "UPDATE disclosure_requests SET state='revoked' WHERE id=$1", list[0].ID)
	if redacted := view(t, e, ana, mine); len(redacted.FollowUps) != 1 || redacted.FollowUps[0].Kind != "question" {
		t.Fatal("revoked answer remained visible in follow-ups")
	}
}
