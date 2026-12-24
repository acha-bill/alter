package network_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/riverqueue/river"

	"alter/internal/llm"
	"alter/internal/match"
	"alter/internal/network"
	"alter/internal/network/networktest"
)

// Exercise the jobs the scheduler actually dispatches, without a browser,
// an HTTP request, a socket lease, or an activity notification from a client.
func runBackground(t *testing.T, e *networktest.Env, args river.JobArgs) {
	t.Helper()
	_, err := e.Deps.Jobs.Insert(context.Background(), args, nil)
	checkIsland(t, err)
	e.WorkJobs(t)
	if e.Count(t, `SELECT count(*) FROM realtime_presence`) != 0 {
		t.Fatal("background work should never register a browser")
	}
}

func TestBackgroundWalkWithoutModel(t *testing.T) {
	e := networktest.New(t)
	a, b := e.Person(t, "Ana"), e.Person(t, "Ben")
	e.Exec(t, `UPDATE profiles SET last_seen_at=NULL`)
	e.Exec(t, `UPDATE agents SET paused_at=now() WHERE profile_id=$1`, b.ID)
	e.Network.Island = fixedStop("market")
	runBackground(t, e, network.MeetArgs{})
	if e.Count(t, `SELECT count(*) FROM island_walks`) != 1 {
		t.Fatal("expected one idle agent to take a walk without a model")
	}
	e.Exec(t, `UPDATE agents SET paused_at=NULL`)
	e.Want(t, a, match.Want{Category: "sports", Topics: []string{"hiking"}})
	e.Network.Island = fixedStop("pier")
	runBackground(t, e, network.MeetArgs{})
	if e.Count(t, `SELECT count(*) FROM island_walks w JOIN agents a ON a.id=w.agent_id WHERE (a.profile_id=$1 AND w.stops[1]='market') OR (a.profile_id=$2 AND w.stops[1]='pier')`, a.ID, b.ID) != 2 {
		t.Fatal("searching agent moved or resumed agent stayed home")
	}
	e.Clock.Advance(16 * time.Minute)
	e.Network.Island = fixedStop("cafe")
	runBackground(t, e, network.MeetArgs{})
	if e.Count(t, `SELECT count(*) FROM island_walks WHERE stops[1]='cafe'`) != 2 || e.Count(t, `SELECT count(*) FROM island_encounters`) != 0 {
		t.Fatal("idle walkers should move without creating scripted conversations")
	}
}

func TestBackgroundWalkRespectsControls(t *testing.T) {
	e, a, b := islandPair(t)
	e.Exec(t, `UPDATE discovery_controls SET spontaneous_enabled=false WHERE profile_id=$1`, a.ID)
	e.Exec(t, `UPDATE profiles SET discoverable=false,location=NULL WHERE id=$1`, b.ID)
	e.Exec(t, `UPDATE agents SET autonomy='selective' WHERE profile_id=$1`, b.ID)
	runBackground(t, e, network.MeetArgs{})
	if e.Count(t, `SELECT count(*) FROM island_walks WHERE stops[1]='market'`) != 2 || e.Count(t, `SELECT count(*) FROM island_encounters`) != 0 {
		t.Fatal("private walks should continue without social invitations")
	}
	e.Exec(t, `UPDATE profiles SET suspended_at=now() WHERE id=$1`, a.ID)
	e.Exec(t, `UPDATE profiles SET onboarding_step='about' WHERE id=$1`, b.ID)
	e.Network.Island = fixedStop("pier")
	e.Fact(t, a, "shareable", "interest.running", "Running")
	runBackground(t, e, network.MeetArgs{})
	if e.Count(t, `SELECT count(*) FROM island_walks WHERE stops[1]='pier'`) != 0 {
		t.Fatal("inactive profiles generated visits")
	}
}

func TestBackgroundConversationAndReunion(t *testing.T) {
	e, a, _ := islandPair(t)
	shareTopic(t, e, "hiking")
	runBackground(t, e, network.MeetArgs{})
	e.Network.Island = fixedStop("pier")
	runBackground(t, e, network.MeetArgs{})
	if e.Count(t, `SELECT count(*) FROM island_walks WHERE stops[1]='market'`) != 2 {
		t.Fatal("agents left while talking")
	}
	for range 4 {
		e.Clock.Advance(5 * time.Second)
		runBackground(t, e, network.SpeakArgs{})
	}
	if e.Count(t, `SELECT count(*) FROM island_encounters WHERE state='closed'`) != 1 || len(e.Engine.(*testWriter).calls) != 4 {
		t.Fatal("the market conversation did not finish")
	}
	e.Fact(t, a, "shareable", "interest.running", "Running")
	runBackground(t, e, network.MeetArgs{})
	if e.Count(t, `SELECT count(*) FROM island_walks WHERE stops[1]='pier'`) != 2 ||
		e.Count(t, `SELECT count(*) FROM visible_island_encounters WHERE district='pier' AND state='talking'`) != 1 ||
		len(e.Engine.(*testWriter).calls) != 5 {
		t.Fatal("the agents should be able to talk when they meet again at the pier")
	}
}

func TestBackgroundPauseCancelsPendingReplyAcrossResume(t *testing.T) {
	e, a, _ := islandPair(t)
	shareTopic(t, e, "hiking")
	id := prepareWalk(t, e)
	w := e.Engine.(*testWriter)
	w.next = func(llm.TurnInput) (llm.TurnResult, error) {
		e.Exec(t, `UPDATE agents SET paused_at=now() WHERE profile_id=$1`, a.ID)
		if e.Count(t, `SELECT count(*) FROM island_seats WHERE active`) != 0 {
			t.Fatal("pause did not release every seat immediately")
		}
		e.Exec(t, `UPDATE agents SET paused_at=NULL WHERE profile_id=$1`, a.ID)
		return llm.TurnResult{Body: "Late reply", Action: "continue"}, nil
	}
	e.Clock.Advance(5 * time.Second)
	checkIsland(t, e.Network.TakeTurn(context.Background(), id, 1))
	if e.Count(t, `SELECT count(*) FROM island_turns`) != 1 || e.Count(t, `SELECT count(*) FROM island_encounters WHERE state='cancelled' AND interrupted AND lease IS NULL`) != 1 {
		t.Fatal("resume resurrected a cancelled turn")
	}
}

func TestBackgroundDiscoveryWaitsForResume(t *testing.T) {
	e := networktest.New(t)
	a := e.Person(t, "Ana")
	id := e.Want(t, a, match.Want{Category: "sports", Topics: []string{"hiking"}})
	e.Exec(t, `UPDATE profiles SET last_seen_at=NULL, created_at=now()-interval '2 months'`)
	e.Exec(t, `UPDATE agents SET paused_at=now()`)
	runBackground(t, e, network.ExploreArgs{IntentionID: id, Background: true})
	runBackground(t, e, network.SweepArgs{})
	if e.Count(t, `SELECT count(*) FROM intentions WHERE last_explored_at IS NOT NULL`) != 0 || e.Count(t, `SELECT count(*) FROM world_events`) != 0 {
		t.Fatal("paused search progressed")
	}
	e.Exec(t, `UPDATE agents SET paused_at=NULL`)
	runBackground(t, e, network.SweepArgs{})
	if e.Count(t, `SELECT count(*) FROM intentions WHERE last_explored_at IS NOT NULL`) != 1 {
		t.Fatal("search did not resume without a browser")
	}
}

type pausingComposer struct {
	llm.Engine
	calls int
	pause func(context.Context) error
}

func (c *pausingComposer) ComposeDiscovery(ctx context.Context, in llm.DiscoveryInput) (llm.DiscoveryText, error) {
	c.calls++
	if c.calls == 1 {
		if err := c.pause(ctx); err != nil {
			return llm.DiscoveryText{}, err
		}
	}
	return c.Engine.ComposeDiscovery(ctx, in)
}

func TestBackgroundSearchPausesDuringComposition(t *testing.T) {
	composer := &pausingComposer{}
	e := networktest.WithEngine(t, composer)
	composer.Engine = e.Rules
	a, b := e.Person(t, "Ana"), e.Person(t, "Ben")
	e.Exec(t, `UPDATE profiles SET created_at=now()-interval '2 months'`)
	composer.pause = func(ctx context.Context) error {
		_, err := e.Deps.DB.Exec(ctx, `UPDATE agents SET paused_at=now() WHERE profile_id=$1`, b.ID)
		return err
	}
	want := match.Want{Category: "sports", Topics: []string{"hiking"}, Objective: "Find a hiking partner"}
	e.Want(t, b, want)
	e.Explore(t, e.Want(t, a, want))
	if composer.calls != 1 || e.Count(t, `SELECT count(*) FROM discoveries`) != 0 {
		t.Fatal("a paused agent kept composing or delivered an introduction")
	}
	e.Exec(t, `UPDATE agents SET paused_at=NULL`)
	e.Clock.Advance(2 * time.Minute)
	runBackground(t, e, network.SweepArgs{})
	if composer.calls != 3 || e.Count(t, `SELECT count(*) FROM discoveries`) != 2 {
		t.Fatal("resume did not finish both sides of the introduction")
	}
}

func TestDiscoveryReactsToNewEvidenceWithoutClockOrBrowser(t *testing.T) {
	e := networktest.New(t)
	a, b := e.Person(t, "Ana"), e.Person(t, "Ben")
	goal := e.Want(t, a, match.Want{Category: "sports", Topics: []string{"hiking"}, Objective: "Find someone to hike with"})
	e.Exec(t, `UPDATE profiles SET created_at=now()-interval '90 days',last_seen_at=NULL`)
	e.Explore(t, goal)
	runBackground(t, e, network.SweepArgs{})
	events := e.Count(t, `SELECT count(*) FROM world_events`)
	for range 2 {
		runBackground(t, e, network.SweepArgs{})
	}
	if e.Count(t, `SELECT count(*) FROM world_events`) != events || e.Count(t, `SELECT count(*) FROM discoveries`) != 0 {
		t.Fatal("no new evidence should produce no new activity")
	}
	e.Fact(t, b, "shareable", "interest.hiking", "I enjoy hiking")
	runBackground(t, e, network.SweepArgs{})
	if e.Count(t, `SELECT count(*) FROM discoveries WHERE profile_id=$1 AND other_id=$2 AND intention_id=$3`, a.ID, b.ID, goal) != 1 {
		t.Fatal("a change from an existing member should reach the active intention immediately")
	}
}

func TestIslandArrivalPursuesGoalWithoutChat(t *testing.T) {
	e := networktest.New(t)
	a, b, want := pair(t, e)
	e.Want(t, a, want)
	e.Want(t, b, want)
	e.Network.Island = fixedStop("market")
	e.Clock.Advance(16 * time.Minute)
	runBackground(t, e, network.MeetArgs{})
	jobs := e.Count(t, `SELECT count(*) FROM river_job WHERE kind='network.explore'`)
	if jobs == 0 || e.Count(t, `SELECT count(*) FROM investigations WHERE kind='intentional' AND state='ready'`) != 1 ||
		e.Count(t, `SELECT count(*) FROM island_encounters`) != 0 {
		t.Fatal("actual arrivals should find compatible people even without a language model")
	}
	runBackground(t, e, network.MeetArgs{})
	if e.Count(t, `SELECT count(*) FROM river_job WHERE kind='network.explore'`) != jobs || e.Count(t, `SELECT count(*) FROM introductions`) != 1 {
		t.Fatal("checking the same stop duplicated work")
	}
}

func TestOngoingIntroductionsBeyondPlanAndBatch(t *testing.T) {
	e := networktest.New(t)
	a, b, want := pair(t, e)
	e.Want(t, b, want)
	for _, name := range []string{"Cy", "Dee", "Eli", "Flo"} {
		e.Want(t, e.Person(t, name), want)
	}
	e.Exec(t, `INSERT INTO usage_counters(profile_id,kind,period,used) VALUES($1,'proactive_discovery',date_trunc('month',$2::timestamptz),300)`, a.ID, e.Clock.Now())
	id := e.Want(t, a, want)
	e.Explore(t, id)
	if n := e.Count(t, `SELECT count(*) FROM discoveries WHERE profile_id=$1 AND status='new' AND direction='outgoing'`, a.ID); n != 5 {
		t.Fatalf("got %d introductions, want all five without clearing the first three", n)
	}
	e.Explore(t, id)
	if e.Count(t, `SELECT count(*) FROM introductions`) != 5 || e.Count(t, `SELECT count(*) FROM connections`) != 0 ||
		e.Count(t, `SELECT used FROM usage_counters WHERE profile_id=$1 AND kind='proactive_discovery'`, a.ID) != 305 {
		t.Fatal("retry created duplicates, charged twice, or bypassed consent")
	}
}

func TestRefillWhilePreviousSearchIsStillRunning(t *testing.T) {
	e := networktest.New(t)
	a, b, want := pair(t, e)
	e.Want(t, b, want)
	for _, name := range []string{"Cy", "Dee", "Eli", "Flo"} {
		e.Want(t, e.Person(t, name), want)
	}
	id := e.Want(t, a, want)
	ctx := t.Context()
	advanceOne := func() {
		t.Helper()
		var next uuid.UUID
		checkIsland(t, e.Deps.DB.QueryRow(ctx, `SELECT id FROM investigations WHERE state='open' ORDER BY id LIMIT 1`).Scan(&next))
		checkIsland(t, e.Network.Advance(ctx, next))
	}
	// Start three investigations. Finishing the first frees one slot and
	// queues a search that can only pick up the fourth person.
	checkIsland(t, network.RunExplore(e.Network, ctx, network.ExploreArgs{IntentionID: id}, 0))
	advanceOne()
	var job int64
	checkIsland(t, e.Deps.DB.QueryRow(ctx, `UPDATE river_job SET state='running' WHERE kind='network.explore' RETURNING id`).Scan(&job))
	checkIsland(t, network.RunExplore(e.Network, ctx, network.ExploreArgs{IntentionID: id, Background: true}, job))

	// All remaining investigations finish before River acknowledges that
	// search. At least one more search must still run to find person five.
	for range 3 {
		advanceOne()
	}
	e.Exec(t, `UPDATE river_job SET state='completed', finalized_at=now() WHERE id=$1`, job)
	e.WorkJobs(t) // also replays the already advanced investigations
	if n := e.Count(t, `SELECT count(DISTINCT other_id) FROM discoveries WHERE profile_id=$1 AND direction='outgoing'`, a.ID); n != 5 {
		t.Fatalf("got %d distinct introductions after delayed job completion, want 5", n)
	}
	if e.Count(t, `SELECT count(*) FROM introductions`) != 5 || e.Count(t, `SELECT count(*) FROM connections`) != 0 {
		t.Fatal("a replay duplicated an introduction or bypassed consent")
	}
}
