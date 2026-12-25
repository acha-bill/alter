package network_test

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"alter/internal/llm"
	"alter/internal/match"
	"alter/internal/network/networktest"
	"alter/internal/platform/testkit"
)

func TestIslandIntentBinding(t *testing.T) {
	e, a, b := islandPair(t)
	e.Exec(t, `INSERT INTO subscriptions(profile_id,status) SELECT id,'active' FROM profiles`)
	for _, who := range []testkit.Member{a, b} {
		e.Want(t, who, match.Want{Category: "dating", Topics: []string{"cooking"}, PersonalityID: "playful_sidekick"})
	}
	q := match.Question{Question: "What is your favourite opening?", Answer: uuid.NewString(), Acceptable: []string{uuid.NewString()}, Ask: true, Required: true}
	private := match.Question{Question: "Who taught you to play?", Answer: uuid.NewString()}
	ida := e.Want(t, a, match.Want{Category: "sports", Topics: []string{"tennis"}, Availability: []string{"sat_morning"}, PersonalityID: "quiet_observer", MatchQuestions: []match.Question{q, private}})
	idb := e.Want(t, b, match.Want{Category: "sports", Topics: []string{"tennis"}, Availability: []string{"sat_morning"}, PersonalityID: "straight_shooter"})
	// Both people have time for tennis on Saturday. That stronger fit wins
	// even if their old clients ranked dating above sports.
	e.Exec(t, `UPDATE intentions SET priority=CASE WHEN category='dating' THEN 3 ELSE 1 END`)
	e.Clock.Advance(16 * time.Minute)
	id := prepareWalk(t, e)
	finishWalk(t, e, id)
	writer := e.Engine.(*testWriter)
	if len(writer.calls) != 4 {
		t.Fatal("missing calls")
	}
	for _, in := range writer.calls {
		if !slices.Equal(in.Goals, []string{"Sports · Tennis"}) || in.MutualCategory != "sports" || in.Topic != "Tennis" {
			t.Fatal("more than one intent or wrong subject")
		}
		if in.ProfileID == a.ID.String() {
			if !slices.Equal(in.Questions, []string{q.Question}) {
				t.Fatal("expected only approved question text")
			}
		} else if len(in.Questions) != 0 {
			t.Fatal("peer received owner's private criteria")
		}
	}
	if e.Count(t, `SELECT count(*) FROM island_seats WHERE encounter_id=$1 AND goal_revision=1 AND goal_id IN ($2,$3)`, id, ida, idb) != 2 {
		t.Fatal("lost intent binding")
	}
	if e.Count(t, `SELECT count(*) FROM investigations`) != 0 {
		t.Fatal("the chat itself decided about an introduction")
	}
	e.WorkJobs(t)
	asked := waiting(t, e, b)
	if len(asked) != 1 || asked[0].Question != q.Question || len(waiting(t, e, a)) != 0 || e.Count(t, `SELECT count(*) FROM discoveries`) != 0 {
		t.Fatal("required unknown was not privately referred to the correct member")
	}
	reply(t, e, b, asked[0], "") // One open check at a time for the same two people.
	// A fresh compatible context can stand on its own. Never recall
	// a previous meeting with this pair into a different purpose.
	e.Clock.Advance(time.Hour)
	e.Network.Island = fixedStop("pier")
	finishWalk(t, e, prepareWalk(t, e))
	for _, in := range writer.calls[4:] {
		if in.MutualCategory != "dating" || len(in.Previous) > 0 || len(in.Questions) > 0 || in.Topic != "Cooking" {
			t.Fatal("fresh request overshadowed or previous context recalled")
		}
	}
	// An old client changing the retired style should not create a new purpose.
	e.Exec(t, `UPDATE intentions SET personality_id='curious_explorer' WHERE id=$1`, ida)
	e.Clock.Advance(time.Hour)
	e.Network.Island = fixedStop("market")
	checkIsland(t, e.Network.Meet(t.Context()))
	if e.Count(t, `SELECT count(*) FROM island_encounters`) != 2 {
		t.Fatal("unchanged pair restarted")
	}
	// If someone revokes the question, a paraphrase cannot be recalled.
	e.Exec(t, `UPDATE intentions SET match_questions='[]' WHERE id=$1`, ida)
	if e.Count(t, `SELECT count(*) FROM visible_island_encounters WHERE id=$1`, id) != 0 {
		t.Fatal("revoked question still visible")
	}
}

func TestIslandDatingReciprocity(t *testing.T) {
	e, a, b := islandPair(t)
	q := match.Question{Question: "What kind of relationship are you looking for?", Answer: "Long-term", Acceptable: []string{"Long-term"}, Required: true}
	w := match.Want{Category: "dating", Topics: []string{"cooking"}, MatchQuestions: []match.Question{q}}
	e.Want(t, a, w)
	shareTopic(t, e, "cooking")
	e.Clock.Advance(16 * time.Minute)
	checkIsland(t, e.Network.Meet(t.Context()))
	if e.Count(t, `SELECT count(*) FROM island_encounters`) != 0 {
		t.Fatal("one-sided romantic conversation")
	}
	w.MatchQuestions[0].Answer = "Casual"
	other := e.Want(t, b, w)
	e.Clock.Advance(16 * time.Minute)
	checkIsland(t, e.Network.Meet(t.Context()))
	if e.Count(t, `SELECT count(*) FROM island_encounters`) != 0 {
		t.Fatal("conflicting answers bypassed by a shared interest")
	}
	e.Exec(t, `UPDATE intentions SET match_questions=$2 WHERE id=$1`, other, []match.Question{q})
	id := prepareWalk(t, e)
	finishWalk(t, e, id)
	for _, in := range e.Engine.(*testWriter).calls {
		if in.MutualCategory != "dating" || len(in.Goals) != 1 || len(in.Questions) != 0 || strings.Contains(in.Goals[0], q.Answer) {
			t.Fatal("unexpected relationship context")
		}
	}
	var inv uuid.UUID
	checkIsland(t, e.Deps.DB.QueryRow(t.Context(), `SELECT investigation_id FROM visible_island_encounters WHERE id=$1`, id).Scan(&inv))
	checkIsland(t, e.Network.Advance(t.Context(), inv))
	if e.Count(t, `SELECT count(*) FROM discoveries WHERE investigation_id=$1`, inv) != 2 || e.Count(t, `SELECT count(*) FROM connections`) != 0 {
		t.Fatal("dating handoff failed or auto-connected")
	}
}

func TestIslandRevisionRevokesInFlightReply(t *testing.T) {
	e, a, b := islandPair(t)
	w := match.Want{Category: "sports", Topics: []string{"hiking"}}
	id := e.Want(t, a, w)
	e.Want(t, b, w)
	e.Clock.Advance(16 * time.Minute)
	writer := e.Engine.(*testWriter)
	writer.next = func(in llm.TurnInput) (llm.TurnResult, error) {
		e.Exec(t, `UPDATE intentions SET max_distance_km=max_distance_km+1 WHERE id=$1`, id)
		return llm.TurnResult{Action: "continue", Body: uuid.NewString()}, nil
	}
	checkIsland(t, e.Network.Meet(t.Context()))
	e.WorkJobs(t)
	if len(writer.calls) != 1 || e.Count(t, `SELECT count(*) FROM island_turns`) != 0 || e.Count(t, `SELECT count(*) FROM island_seats WHERE active`) != 0 {
		t.Fatal("stale turn published after intent changed")
	}
}

func TestIslandFollowupResumesPrivateMatching(t *testing.T) {
	e, a, b := islandPair(t)
	e.Engine.(*testWriter).Engine = e.Rules
	q := match.Question{Question: "Which day works for a walk?", Answer: "Sunday", Acceptable: []string{"Sunday"}, Ask: true, Required: true}
	w := match.Want{Category: "sports", Topics: []string{"hiking"}, Objective: "Find a hiking partner"}
	goal := e.Want(t, b, w)
	w.MatchQuestions = []match.Question{q}
	e.Want(t, a, w)
	e.Clock.Advance(16 * time.Minute)
	id := prepareWalk(t, e)
	finishWalk(t, e, id)
	if e.Count(t, `SELECT count(*) FROM investigations`) != 0 {
		t.Fatal("started an introduction without an answer")
	}
	// A question sent on the seat by an earlier version can still be answered there.
	e.Exec(t, `UPDATE island_seats SET match_followup=$2 WHERE profile_id=$1`, b.ID, q.Question)
	path := "/v1/world/conversations/" + id.String() + "/match-answer"
	answer := map[string]string{"answer": "Sunday"}
	if e.Do(t, a, "POST", path, answer).Status != 404 {
		t.Fatal("other participant could answer")
	}
	if resp := e.Do(t, b, "POST", path, answer); resp.Status != 204 {
		t.Fatalf("answer rejected with status %d", resp.Status)
	}
	e.WorkJobs(t)
	if e.Count(t, `SELECT count(*) FROM discoveries`) != 2 || e.Count(t, `SELECT count(*) FROM connections`) != 0 {
		t.Fatal("answer did not resume comparison for both members")
	}
	if e.Count(t, `SELECT count(*) FROM visible_island_encounters WHERE id=$1`, id) != 1 || e.Count(t, `SELECT count(*) FROM island_seats WHERE match_followup IS NOT NULL`) != 0 {
		t.Fatal("answer invalidated history or left unresolved question")
	}
	if e.Count(t, `SELECT count(*) FROM island_turns WHERE body ILIKE '%sunday%'`) != 0 || e.Count(t, `SELECT count(*) FROM discoveries WHERE to_jsonb(discoveries)::text ILIKE '%sunday%'`) != 0 {
		t.Fatal("private answer appeared in dialogue or cards")
	}

	// This was another member's question. Keeping the response cannot force
	// this member to choose preferences of their own, or to tell anyone else.
	endpoint := "/v1/intentions/" + goal.String()
	type criteria struct {
		Items []match.Question `json:"match_questions"`
	}
	saved := testkit.Call[criteria](t, e.Env, b, "GET", endpoint, nil, 200)
	if len(saved.Items) != 1 || !saved.Items[0].AnswerOnly || saved.Items[0].AcceptAny || saved.Items[0].Ask || saved.Items[0].Required || len(saved.Items[0].Acceptable) != 0 {
		t.Fatal("private reply was turned into a matching preference")
	}
	testkit.Call[criteria](t, e.Env, b, "PATCH", endpoint, saved, 200)
	for _, change := range []func(*match.Question){
		func(q *match.Question) { q.Ask = true },
		func(q *match.Question) { q.AcceptAny = true },
		func(q *match.Question) { q.Answer = "Tuesday" },
		func(q *match.Question) { q.Question = "Which day works for tennis?" },
		func(q *match.Question) { q.Acceptable = []string{"Monday"} },
	} {
		row := saved.Items[0]
		change(&row)
		if r := e.Do(t, b, "PATCH", endpoint, criteria{Items: []match.Question{row}}); r.Status != 422 {
			t.Fatalf("an altered private response was accepted, status %d", r.Status)
		}
	}
	testkit.Call[criteria](t, e.Env, b, "PATCH", endpoint, criteria{Items: []match.Question{}}, 200)
}

type discoveryRecorder struct {
	llm.Engine
	personalities []string
}

func (r *discoveryRecorder) ComposeDiscovery(ctx context.Context, in llm.DiscoveryInput) (llm.DiscoveryText, error) {
	r.personalities = append(r.personalities, in.Persona.PersonalityID)
	return r.Engine.ComposeDiscovery(ctx, in)
}

func TestDiscoveryKeepsMembersOwnAgentPersonality(t *testing.T) {
	recorder := &discoveryRecorder{}
	e := networktest.WithEngine(t, recorder)
	recorder.Engine = e.Rules
	a, b := e.Person(t, "Ana"), e.Person(t, "Ben")
	e.Exec(t, `UPDATE agents SET personality_id='quiet_observer' WHERE profile_id=$1`, a.ID)
	e.Exec(t, `UPDATE agents SET personality_id='curious_explorer' WHERE profile_id=$1`, b.ID)
	w := match.Want{Category: "sports", Topics: []string{"hiking"}, PersonalityID: "straight_shooter"}
	e.Want(t, b, w)
	e.Explore(t, e.Want(t, a, w))
	if !slices.Equal(recorder.personalities, []string{"quiet_observer", "curious_explorer"}) {
		t.Fatal("discovery cards must use each member's private agent preference")
	}
}
