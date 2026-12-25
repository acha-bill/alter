package network_test

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"alter/internal/match"
	"alter/internal/network"
	"alter/internal/network/networktest"
	"alter/internal/platform/testkit"
)

// Two people who blocked each other, or ended contact, still see each other's agents on the
// map. Their agents pass at the same stop, share interests and want the same thing, and are
// never put together again: not by either search, a chance meeting, a group of three or a tip.
func TestBlockedOwnersAreNeverIntroducedAgain(t *testing.T) {
	block := `INSERT INTO blocks (blocker_id, blocked_id) VALUES ($1, $2)`
	ended := `INSERT INTO connections (a_id, b_id, category, ended_at) VALUES (LEAST($1::uuid, $2::uuid), GREATEST($1::uuid, $2::uuid), 'friendship', now())`
	for name, c := range map[string]struct {
		apart func(e *networktest.Env, ana, ben testkit.Member)
		meet  bool
	}{
		"nothing between them": {func(*networktest.Env, testkit.Member, testkit.Member) {}, true},
		"Ana blocked Ben":      {func(e *networktest.Env, ana, ben testkit.Member) { e.Exec(t, block, ana.ID, ben.ID) }, false},
		"Ben blocked Ana":      {func(e *networktest.Env, ana, ben testkit.Member) { e.Exec(t, block, ben.ID, ana.ID) }, false},
		"a chat was ended":     {func(e *networktest.Env, ana, ben testkit.Member) { e.Exec(t, ended, ana.ID, ben.ID) }, false},
		"contact ended before a chat, about something else": {func(e *networktest.Env, ana, ben testkit.Member) {
			e.Exec(t, `INSERT INTO investigations (seeker_id, candidate_id, category, pair_key, state) VALUES ($1, $2, 'friendship', 'earlier', 'ready')`, ben.ID, ana.ID)
			e.Tx(t, func(tx pgx.Tx) error { return network.EndContact(t.Context(), tx, ana.ID, ben.ID) })
		}, false},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			e, ana, ben := islandPair(t)
			e.Engine.(*testWriter).Engine = e.Rules
			cy := e.Person(t, "Cy")
			e.Exec(t, `INSERT INTO discovery_controls (profile_id, social_mode) VALUES ($1, 'outgoing')`, cy.ID)
			shareTopic(t, e, "tennis")
			c.apart(e, ana, ben)
			before := e.Count(t, `SELECT count(*) FROM investigations`)
			together := func() int {
				return e.Count(t, `SELECT (SELECT count(*) FROM investigations WHERE (seeker_id, candidate_id) IN (($1, $2), ($2, $1)))
					+ (SELECT count(*) FROM island_seats x JOIN island_seats y USING (encounter_id) WHERE x.profile_id = $1 AND y.profile_id = $2)
					+ (SELECT count(*) FROM discoveries WHERE (profile_id, other_id) IN (($1, $2), ($2, $1)))`, ana.ID, ben.ID) - before
			}

			// A stroll past the same places, with someone who gets on with both.
			for _, stop := range []string{"market", "pier", "cafe", "library", "park", "beach"} {
				e.Network.Island = fixedStop(stop)
				checkIsland(t, e.Network.Meet(t.Context()))
				e.Exec(t, `UPDATE island_seats SET active = false`)
				e.Exec(t, `UPDATE island_encounters SET state = 'closed'`)
				e.Clock.Advance(time.Minute)
			}
			if e.Count(t, `SELECT count(*) FROM island_seats WHERE profile_id = $1`, cy.ID) == 0 {
				t.Fatal("Cy met nobody, so this proves nothing")
			}
			if c.meet && together() == 0 {
				t.Fatal("their agents should meet when nothing keeps them apart")
			}

			// The same goal, from both sides, and every kind of background search.
			want := match.Want{Category: "sports", Objective: "Find a tennis partner", Topics: []string{"tennis"}}
			var goals []uuid.UUID
			for _, m := range []testkit.Member{ana, ben} {
				goals = append(goals, e.Want(t, m, want))
			}
			for _, id := range goals {
				e.Explore(t, id)
			}
			if c.meet {
				if e.Count(t, `SELECT count(*) FROM investigations`) == before {
					t.Fatal("these two should suit each other when nothing keeps them apart")
				}
				return
			}
			for _, m := range []testkit.Member{ana, ben} {
				runBackground(t, e, network.WanderArgs{ProfileID: m.ID})
				runBackground(t, e, network.NewcomerArgs{ProfileID: m.ID})
			}
			runBackground(t, e, network.SweepArgs{})
			e.Clock.Advance(16 * time.Minute)
			e.Network.Island = fixedStop("market")
			runBackground(t, e, network.MeetArgs{})
			if n := together(); n != 0 {
				t.Errorf("their agents were put together %d times", n)
			}

			// Each is on the other's map all the same.
			e.Exec(t, `INSERT INTO agent_runtime (agent_id, started_at, last_tick) SELECT id, $1, $1 FROM agents`, e.Clock.Now())
			for m, other := range map[testkit.Member]string{ana: "Benbot", ben: "Anabot"} {
				type seen struct{ Look struct{ Name string } }
				on := false
				for _, w := range testkit.Call[struct{ Walkers []seen }](t, e.Env, m, "GET", "/v1/world", nil, 200).Walkers {
					on = on || w.Look.Name == other
				}
				if !on {
					t.Errorf("%s is active and not on the map", other)
				}
			}
		})
	}
}

// A block that arrives while an introduction waits for its answers ends it, even when both say yes.
func TestBlockStopsAWaitingIntroduction(t *testing.T) {
	e := networktest.New(t)
	ana, ben, mine, theirs := introduced(t, e)
	do(t, e, ana, mine+"/accept", 200)
	e.Exec(t, `INSERT INTO blocks (blocker_id, blocked_id) VALUES ($1, $2)`, ana.ID, ben.ID)
	if r := e.Do(t, ben, "POST", theirs+"/accept", nil); r.Status < 400 {
		t.Errorf("accepting after a block answered %d", r.Status)
	}
	if e.Count(t, `SELECT count(*) FROM connections`)+e.Count(t, `SELECT count(*) FROM conversations`) != 0 {
		t.Error("a block did not stop the introduction")
	}
}
