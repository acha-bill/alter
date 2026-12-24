package network_test

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"

	"alter/internal/llm"
	"alter/internal/match"
	"alter/internal/platform/testkit"
)

func TestIslandIntentAndProfileHandoff(t *testing.T) {
	for _, seekerFirst := range []bool{false, true} {
		e, seeker, peer := islandPair(t)

		e.Network.Config.IntroductionPriority = 90
		e.Want(t, seeker, match.Want{Category: "sports", Topics: []string{"tennis"}, Objective: "An objective that must remain private"})
		fact := e.Fact(t, peer, "shareable", "interest.tennis", "Tennis on a particular day")
		e.Clock.Advance(16 * time.Minute)
		w := e.Engine.(*testWriter)
		w.next = func(in llm.TurnInput) (llm.TurnResult, error) {
			if in.IntroductionPriority != 90 || in.Topic != "" {
				t.Fatal("priority or shared-topic attribution incorrect")
			}
			if in.ProfileID == peer.ID.String() {
				if len(in.Goals) != 0 || !slices.Equal(in.Interests, []string{"Tennis"}) {
					t.Fatal("expected only the speaker's own catalog interest")
				}
				if len(in.History) < 2 {
					return llm.TurnResult{Action: "continue", Body: "I enjoy tennis, especially doubles."}, nil
				}
				return llm.TurnResult{Action: "continue", Body: "I love tennis for the teamwork when a rally picks up."}, nil
			}
			if len(in.Interests) != 0 || len(in.Goals) != 1 || in.Goals[0] != "Sports · Tennis" {
				t.Fatal("expected only a private, catalog-derived intention")
			}
			if len(in.History) >= 3 {
				if last := in.History[len(in.History)-1]; last.Speaker == in.Speaker || last.Body != "I love tennis for the teamwork when a rally picks up." {
					t.Fatal("missing evidence from the other speaker")
				}
				return llm.TurnResult{Action: "suggest", Goal: 1, Body: "That teamwork sounds fun. Thanks for the chat!"}, nil
			}
			if len(in.History) == 0 {
				return llm.TurnResult{Action: "continue", Body: "What do you like to play?"}, nil
			}
			return llm.TurnResult{Action: "continue", Body: "What makes doubles fun for you?"}, nil
		}
		ctx := context.Background()
		checkIsland(t, e.Network.Meet(ctx))
		var id uuid.UUID
		var starts bool
		checkIsland(t, e.Deps.DB.QueryRow(ctx, `SELECT encounter_id,seat=0 FROM island_seats WHERE profile_id=$1 AND active`, seeker.ID).Scan(&id, &starts))
		// Meet shuffles walkers. Exercise both valid speaker orders deterministically.
		if starts != seekerFirst {
			for _, seats := range [][2]int{{0, 2}, {1, 0}, {2, 1}} {
				e.Exec(t, "UPDATE island_seats SET seat=$2 WHERE encounter_id=$1 AND seat=$3", id, seats[1], seats[0])
			}
		}
		for i := 0; i <= 5; i++ {
			e.Clock.Advance(5 * time.Second)
			checkIsland(t, e.Network.TakeTurn(context.Background(), id, i))
		}
		if e.Count(t, `SELECT count(*) FROM island_seats WHERE encounter_id=$1 AND profile_id=$2 AND interest_ids=ARRAY[$3::uuid]`, id, peer.ID, fact) != 1 {
			t.Fatal("missing source for a one-sided profile interest")
		}
		var inv uuid.UUID
		checkIsland(t, e.Deps.DB.QueryRow(context.Background(), `SELECT v.id FROM investigations v JOIN island_encounters e ON v.id=e.investigation_id WHERE e.id=$1 AND v.kind='intentional' AND v.seeker_id=$2`, id, seeker.ID).Scan(&inv))
		checkIsland(t, e.Network.Advance(context.Background(), inv))
		if e.Count(t, `SELECT count(*) FROM discoveries WHERE investigation_id=$1`, inv) != 2 || e.Count(t, `SELECT count(*) FROM connections`) != 0 {
			t.Fatal("an eligible handoff should offer both members a decision and never connect them")
		}
	}
}

func TestIslandPriorityAndGroupSize(t *testing.T) {
	for _, priority := range []int{0, 60, 75, 100} {
		e, a, b := islandPair(t)
		e.Network.Config.IntroductionPriority = priority
		c := e.Person(t, "Cy")
		e.Exec(t, `INSERT INTO discovery_controls(profile_id,social_mode) VALUES($1,'outgoing')`, c.ID)
		for _, m := range []testkit.Member{a, b, c} {
			e.Fact(t, m, "shareable", "interest.cooking", "Cooking")
			e.Fact(t, m, "shareable", "interest.hiking", "Hiking")
			e.Want(t, m, match.Want{Category: "sports", Topics: []string{"hiking"}})
		}
		e.Clock.Advance(16 * time.Minute)
		prepareWalk(t, e)
		in := e.Engine.(*testWriter).calls[0]
		if in.IntroductionPriority != priority {
			t.Fatal("priority not sent to speaker")
		}
		if in.Participants != 2 || in.Topic != "Hiking" || len(in.Goals) != 1 {
			t.Fatal("a mutual intent should take priority over an incidental group at every initiative level")
		}
	}
}

func TestIslandInterestClearance(t *testing.T) {
	e, a, b := islandPair(t)
	c := e.Person(t, "Cy")
	e.Exec(t, `INSERT INTO discovery_controls(profile_id,social_mode,excluded_topics) VALUES($1,'outgoing',ARRAY['cooking'])`, c.ID)
	for _, m := range []testkit.Member{a, b} {
		for key, visibility := range map[string]string{"cooking": "shareable", "tennis": "private", "gardening": "ask", "running": "matching", "new_parents": "shareable", "hiking": "shareable", "chess": "shareable"} {
			e.Fact(t, m, visibility, "interest."+key, "Sample profile detail")
		}
	}
	e.Exec(t, `UPDATE memories SET review_after=now()-interval '1 minute' WHERE key='interest.hiking'`)
	e.Exec(t, `UPDATE memories SET certainty='inferred' WHERE key='interest.chess'`)
	shareTopic(t, e, "cycling")
	e.Fact(t, a, "shareable", "interest.photography", "Sample profile text")
	id := prepareWalk(t, e)
	for i := 1; i < 3; i++ {
		e.Clock.Advance(5 * time.Second)
		checkIsland(t, e.Network.TakeTurn(context.Background(), id, i))
	}
	for _, in := range e.Engine.(*testWriter).calls {
		if in.Participants != 3 || in.Topic != "Cycling" {
			t.Fatal("wrong audience or unsupported shared topic")
		}
		if in.ProfileID == a.ID.String() {
			if !slices.Equal(in.Interests, []string{"Photography"}) {
				t.Fatal("incorrect speaker clearance")
			}
		} else if len(in.Interests) != 0 {
			t.Fatal("disclosed another agent's interest or ignored an audience restriction")
		}
	}
}

func TestIslandInterestRevokedDuringInference(t *testing.T) {
	e, a, b := islandPair(t)
	shareTopic(t, e, "cycling")
	e.Fact(t, a, "shareable", "interest.hiking", "Hiking")
	e.Fact(t, b, "shareable", "interest.tennis", "Tennis")
	w := e.Engine.(*testWriter)
	w.next = func(in llm.TurnInput) (llm.TurnResult, error) {
		if len(in.Interests) != 1 {
			t.Fatal("fixture missing speaker's interest")
		}
		e.Exec(t, `UPDATE memories SET visibility='private' WHERE profile_id=$1`, uuid.MustParse(in.ProfileID))
		return llm.TurnResult{Action: "continue", Body: "A late reply."}, nil
	}
	checkIsland(t, e.Network.Meet(context.Background()))
	e.WorkJobs(t)
	if len(w.calls) != 1 || e.Count(t, `SELECT count(*) FROM island_turns`) != 0 || e.Count(t, `SELECT count(*) FROM island_seats WHERE active`) != 0 {
		t.Fatal("stale profile context was published")
	}
}

func TestIslandRetryDoesNotReuseRejectedSpeech(t *testing.T) {
	e, _, _ := islandPair(t)
	shareTopic(t, e, "cycling")
	w := e.Engine.(*testWriter)
	w.next = func(in llm.TurnInput) (llm.TurnResult, error) {
		if len(w.calls) == 1 {
			return llm.TurnResult{}, llm.ErrTurnRejected
		}
		return llm.TurnResult{Action: "continue", Body: "A new greeting."}, nil
	}
	ctx := context.Background()
	checkIsland(t, e.Network.Meet(ctx))
	var id uuid.UUID
	checkIsland(t, e.Deps.DB.QueryRow(ctx, `SELECT id FROM island_encounters`).Scan(&id))
	checkIsland(t, e.Network.TakeTurn(ctx, id, 0))
	e.Clock.Advance(5 * time.Second)
	checkIsland(t, e.Network.TakeTurn(ctx, id, 0))
	e.Clock.Advance(5 * time.Second)
	checkIsland(t, e.Network.TakeTurn(ctx, id, 1))
	if len(w.calls) != 3 || w.calls[0].Retry || !w.calls[1].Retry || w.calls[2].Retry || len(w.calls[1].History) != 0 || len(w.calls[2].History) != 1 {
		t.Fatal("retry guidance escaped the one rejected turn")
	}
}

func TestIslandRecallRequiresCurrentAudiencePermissions(t *testing.T) {
	e, a, _ := islandPair(t)
	shareTopic(t, e, "cycling")
	fact := e.Fact(t, a, "shareable", "interest.tennis", "Tennis")
	w := e.Engine.(*testWriter)
	first := prepareWalk(t, e)
	finishWalk(t, e, first)
	// A shared topic may also lead to a separately approved interest.
	if e.Count(t, `SELECT count(*) FROM island_seats WHERE encounter_id=$1 AND $2=ANY(interest_ids)`, first, fact) != 1 {
		t.Fatal("missing source")
	}
	e.Exec(t, `INSERT INTO disclosure_overrides(profile_id,memory_category,intention_category,visibility)
 VALUES($1,'interests','learning','private')`, a.ID)
	e.Network.Island = fixedStop("library")
	shareTopic(t, e, "chess")
	checkIsland(t, e.Network.Meet(t.Context()))
	if len(w.calls) != 4 || e.Count(t, `SELECT count(*) FROM island_seats WHERE active`) != 0 {
		t.Fatal("an earlier category's clearance authorized a new audience context")
	}
	if e.Count(t, `SELECT count(*) FROM visible_island_encounters WHERE id=$1`, first) != 1 {
		t.Fatal("fixture lost the first conversation independently of recall checks")
	}
}

func TestIslandRecallInheritsSources(t *testing.T) {
	e, a, b := islandPair(t)
	fact := e.Fact(t, a, "shareable", "interest.tennis", "Tennis")
	shareTopic(t, e, "cooking")
	e.Fact(t, b, "shareable", "interest.chess", "Chess")
	finishWalk(t, e, prepareWalk(t, e))
	e.Network.Island = fixedStop("pier")
	e.Fact(t, a, "shareable", "interest.running", "Running")
	id := prepareWalk(t, e)
	if len(e.Engine.(*testWriter).calls[4].Previous) != 4 || e.Count(t, `SELECT count(*) FROM island_seats WHERE encounter_id=$1 AND cardinality(interest_ids)>=1`, id) != 2 {
		t.Fatal("recalled exchange did not retain both speakers' sources before the second reply")
	}
	e.Exec(t, "DELETE FROM memories WHERE id=$1", fact)
	e.Clock.Advance(5 * time.Second)
	checkIsland(t, e.Network.TakeTurn(context.Background(), id, 1))
	if len(e.Engine.(*testWriter).calls) != 5 || e.Count(t, `SELECT count(*) FROM visible_island_encounters`) != 0 {
		t.Fatal("deleted interest was reusable through a paraphrase")
	}
}

func TestIslandInterestsBalanceTheDiscussionAndCurrentGoals(t *testing.T) {
	for _, test := range []struct {
		priority int
		want     []string
	}{
		{0, []string{"Chess", "Tennis", "Running"}},
		{60, []string{"Tennis", "Chess", "Running"}},
		{100, []string{"Tennis", "Running", "Chess"}},
	} {
		e, a, b := islandPair(t)
		e.Network.Config.IntroductionPriority = test.priority
		for _, key := range []string{"chess", "tennis", "running", "gardening"} {
			e.Fact(t, a, "shareable", "interest."+key, "Sample interest")
		}
		e.Want(t, a, match.Want{Category: "sports", Topics: []string{"tennis", "running", "hiking"}})
		e.Want(t, b, match.Want{Category: "sports", Topics: []string{"hiking"}})
		e.Clock.Advance(16 * time.Minute)
		w := e.Engine.(*testWriter)
		w.next = func(in llm.TurnInput) (llm.TurnResult, error) {
			if in.ProfileID == b.ID.String() {
				if !slices.Equal(in.Goals, []string{"Sports · Hiking"}) || len(in.Interests) != 0 {
					t.Fatal("the listener received the speaker's private context")
				}
				return llm.TurnResult{Action: "continue", Body: "What do you think about chess?"}, nil
			}
			return llm.TurnResult{Action: "continue", Body: "I like a careful opening."}, nil
		}
		id := prepareWalk(t, e)
		for i := 1; i <= 2; i++ {
			e.Clock.Advance(5 * time.Second)
			checkIsland(t, e.Network.TakeTurn(context.Background(), id, i))
		}
		found := false
		for _, in := range w.calls[1:] {
			if in.ProfileID == a.ID.String() {
				found = true
				if !slices.Equal(in.Interests, test.want) {
					t.Fatalf("wrong interest order at priority %d", test.priority)
				}
			}
		}
		if !found {
			t.Fatal("speaker did not respond")
		}
	}
}
