package network_test

import (
	"context"
	"fmt"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"alter/internal/llm"
	"alter/internal/match"
	"alter/internal/network"
	"alter/internal/network/networktest"
	"alter/internal/platform/testkit"
)

// Only tests provide local replies. The product has no offline TurnWriter.
type testWriter struct {
	llm.Engine
	calls []llm.TurnInput
	next  func(llm.TurnInput) (llm.TurnResult, error)
}

func (*testWriter) Name() string { return "rules" }
func (w *testWriter) WriteTurn(_ context.Context, in llm.TurnInput) (llm.TurnResult, error) {
	w.calls = append(w.calls, in)
	if w.next != nil {
		return w.next(in)
	}
	r := llm.TurnResult{Body: fmt.Sprintf("Observation %d", len(w.calls)), Action: "continue"}
	if len(in.History) == 3 {
		r.Action = "end"
		if in.Topic != "" {
			r.Action = "suggest"
		}
	}
	return r, nil
}

type fixedStop string

func (f fixedStop) WalkStop(uuid.UUID, string, string, time.Time) string { return string(f) }

func islandPair(t *testing.T) (*networktest.Env, testkit.Member, testkit.Member) {
	t.Helper()
	e := networktest.WithEngine(t, &testWriter{})
	a, b := e.Person(t, "Ana"), e.Person(t, "Ben")
	e.Network.Island = fixedStop("market")
	e.Exec(t, `INSERT INTO discovery_controls(profile_id,social_mode) SELECT id,'outgoing' FROM profiles`)
	return e, a, b
}

// These workers only talk if the fixture gives them a real reason.
func shareTopic(t *testing.T, e *networktest.Env, key string) {
	t.Helper()
	e.Exec(t, `INSERT INTO memories(profile_id,category,key,body,visibility,source,created_at,updated_at)
 SELECT id,'interests','interest.'||$1,$1,'shareable','manual',$2,$2 FROM profiles
 ON CONFLICT(profile_id,key) DO NOTHING`, key, e.Clock.Now())
}
func checkIsland(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}
func prepareWalk(t *testing.T, e *networktest.Env) uuid.UUID {
	t.Helper()
	ctx := context.Background()
	checkIsland(t, e.Network.Meet(ctx))
	var id uuid.UUID
	checkIsland(t, e.Deps.DB.QueryRow(ctx, `SELECT id FROM island_encounters WHERE state='preparing'`).Scan(&id))
	checkIsland(t, e.Network.TakeTurn(ctx, id, 0))
	if e.Count(t, `SELECT count(*) FROM visible_island_encounters WHERE id=$1 AND state='talking'`, id) != 1 {
		t.Fatal("chat did not start")
	}
	return id
}
func finishWalk(t *testing.T, e *networktest.Env, id uuid.UUID) {
	t.Helper()
	ctx := context.Background()
	for i := 1; i <= 4; i++ {
		if e.Count(t, `SELECT count(*) FROM island_turns WHERE encounter_id=$1`, id) != i {
			t.Fatalf("unexpected future turns at step %d", i)
		}
		e.Clock.Advance(5 * time.Second)
		checkIsland(t, e.Network.TakeTurn(ctx, id, i))
	}
	if e.Count(t, `SELECT count(*) FROM island_seats WHERE active`) != 0 || e.Count(t, `SELECT count(*) FROM visible_island_encounters WHERE id=$1 AND state='closed'`, id) != 1 {
		t.Fatal("did not finish")
	}
}

func TestWalkWithoutIntentions(t *testing.T) {
	e, a, b := islandPair(t)
	ctx := context.Background()
	e.Fact(t, a, "private", "interest.cooking", "Loves cooking")
	e.Fact(t, b, "shareable", "interest.cooking", "Loves cooking")
	checkIsland(t, e.Network.Meet(ctx))
	if e.Count(t, `SELECT count(*) FROM island_encounters`) != 0 {
		t.Fatal("created an encounter solely from a shared stop")
	}
	shareTopic(t, e, "hiking")
	id := prepareWalk(t, e)
	if e.Count(t, `SELECT count(*) FROM island_encounters WHERE topic='cooking'`) != 0 {
		t.Fatal("private topic used")
	}
	checkIsland(t, e.Network.TakeTurn(ctx, id, 0))
	checkIsland(t, e.Network.Meet(ctx))
	if e.Count(t, `SELECT count(*) FROM island_seats WHERE active`) != 2 {
		t.Fatal("duplicate seats")
	}
	finishWalk(t, e, id)
	if e.Count(t, `SELECT count(*) FROM investigations`) != 0 {
		t.Fatal("a hello isn't a match")
	}
	e.Clock.Advance(time.Hour)
	checkIsland(t, e.Network.Meet(ctx))
	if e.Count(t, `SELECT count(*) FROM island_encounters`) != 1 {
		t.Fatal("restarted the same conversation without a new visit")
	}
	e.Network.Island = fixedStop("pier")
	checkIsland(t, e.Network.Meet(ctx))
	if e.Count(t, `SELECT count(*) FROM island_encounters`) != 1 {
		t.Fatal("repeated the same discussion at a new stop")
	}
	e.Fact(t, b, "shareable", "interest.running", "Running")
	e.Clock.Advance(time.Minute)
	e.Network.Island = fixedStop("market")
	finishWalk(t, e, prepareWalk(t, e))
	if e.Count(t, `SELECT count(*) FROM visible_island_encounters`) != 2 {
		t.Fatal("missing reunion")
	}
}

func TestWalkDiscovery(t *testing.T) {
	e, a, b := islandPair(t)
	for _, m := range []testkit.Member{a, b} {
		e.Fact(t, m, "shareable", "interest.cooking", "Enjoys cooking")
		e.Fact(t, m, "shareable", "interest.hiking", "Enjoys hiking")
	}
	id := prepareWalk(t, e)
	finishWalk(t, e, id)
	var inv uuid.UUID
	checkIsland(t, e.Deps.DB.QueryRow(context.Background(), `SELECT investigation_id FROM island_encounters WHERE id=$1`, id).Scan(&inv))
	checkIsland(t, e.Network.Advance(context.Background(), inv))
	if e.Count(t, `SELECT count(*) FROM discoveries WHERE investigation_id=$1`, inv) != 2 || e.Count(t, `SELECT count(*) FROM connections`) != 0 {
		t.Fatal("expected two pending decisions and no connection")
	}
}

// Agents talk when one member chose an area that includes the other's city, and the
// chat disappears if that stops being true.
func TestWalkAcrossAnArea(t *testing.T) {
	e, a, b := islandPair(t)
	shareTopic(t, e, "hiking")
	e.Live(t, a, "Quebec, Canada")
	e.Live(t, b, "Ottawa, Ontario, Canada")
	checkIsland(t, e.Network.Meet(context.Background()))
	if e.Count(t, `SELECT count(*) FROM island_encounters`) != 0 {
		t.Fatal("met outside the area")
	}
	e.Live(t, a, "Ontario, Canada")
	id := prepareWalk(t, e)
	e.Live(t, a, "Quebec, Canada")
	if e.Count(t, `SELECT count(*) FROM visible_island_encounters WHERE id=$1`, id) != 0 {
		t.Fatal("a chat outside the area is still visible")
	}
}
func TestWalkControlsAndConcurrentReservations(t *testing.T) {
	e, a, b := islandPair(t)
	ctx := context.Background()
	e.Move(t, b, 26)
	checkIsland(t, e.Network.Meet(ctx))
	e.Move(t, b, 0)
	e.Exec(t, `UPDATE discovery_controls SET spontaneous_enabled=false WHERE profile_id=$1`, a.ID)
	checkIsland(t, e.Network.Meet(ctx))
	e.Exec(t, `UPDATE discovery_controls SET spontaneous_enabled=true`)
	e.Network.Island = fixedStop("garden")
	checkIsland(t, e.Network.Meet(ctx))
	if e.Count(t, `SELECT count(*) FROM island_encounters`) != 0 {
		t.Fatal("ineligible chat")
	}
	e.Network.Island = fixedStop("cafe")
	c := e.Person(t, "Cy")
	e.Exec(t, `INSERT INTO discovery_controls(profile_id,social_mode) VALUES($1,'outgoing')`, c.ID)
	shareTopic(t, e, "hiking")
	var wg sync.WaitGroup
	for range 4 {
		wg.Go(func() {
			if err := e.Network.Meet(ctx); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	if e.Count(t, `SELECT count(*) FROM island_seats WHERE active`) != 3 || e.Count(t, `SELECT count(*) FROM island_encounters`) != 1 {
		t.Fatal("expected group of three")
	}
	var id uuid.UUID
	checkIsland(t, e.Deps.DB.QueryRow(ctx, `SELECT id FROM island_encounters`).Scan(&id))
	checkIsland(t, e.Network.TakeTurn(ctx, id, 0))
	e.Exec(t, `UPDATE agents SET paused_at=now() WHERE profile_id=$1`, b.ID)
	e.Clock.Advance(5 * time.Second)
	checkIsland(t, e.Network.AdvanceEncounters(ctx))
	e.WorkJobs(t)
	if e.Count(t, `SELECT count(*) FROM visible_island_encounters`) != 0 || e.Count(t, `SELECT count(*) FROM island_turns`) != 1 || e.Count(t, `SELECT count(*) FROM island_seats WHERE active`) != 0 {
		t.Fatal("chat survived pause")
	}
}

func TestWalkCrowdReservesEachAgentOnce(t *testing.T) {
	e := networktest.WithEngine(t, &testWriter{})
	ctx := context.Background()
	e.Exec(t, `WITH members AS (INSERT INTO profiles(auth_subject,email,first_name,onboarding_step,location)
 SELECT 'walker-'||i,'walker-'||i||'@example.test','Walker','done',$1::geography FROM generate_series(1,200) i RETURNING id)
 INSERT INTO agents(profile_id,name,avatar_id,personality_id) SELECT id,'Fern','moss','warm_encourager' FROM members`, networktest.Toronto)
	e.Exec(t, `INSERT INTO discovery_controls(profile_id,social_mode) SELECT id,'outgoing' FROM profiles`)
	e.Network.Island = fixedStop("cafe")
	shareTopic(t, e, "tennis")
	checkIsland(t, e.Network.Meet(ctx))
	if n := e.Count(t, `SELECT count(DISTINCT profile_id) FROM island_seats WHERE active`); n < 198 || n > 200 {
		t.Fatalf("unexpected number of speakers %d", n)
	}
	if e.Count(t, `SELECT count(*) FROM (SELECT profile_id FROM island_seats GROUP BY 1 HAVING count(*)>1) x`) != 0 {
		t.Fatal("double booked in crowd")
	}
}

// Run actual turns with a local test writer. One member is Free and the
// other Premium. They keep crossing paths without advancing the day.
func TestSpontaneousChatsHaveNoPlanQuota(t *testing.T) {
	e, a, b := islandPair(t)
	e.Exec(t, `INSERT INTO subscriptions(profile_id,status) VALUES ($1,'active')`, b.ID)
	stops := []fixedStop{"market", "pier", "cafe"}
	shareTopic(t, e, "hiking")
	// The pair may reconnect when a new, permitted profile interest gives them a reason.
	for i := range 14 {
		if i > 0 {
			topic := e.Cat.Topics()[i-1]
			e.Fact(t, a, "shareable", "interest."+topic.ID, topic.Label)
		}
		e.Network.Island = stops[i%len(stops)]
		id := prepareWalk(t, e)
		finishWalk(t, e, id)
		checkIsland(t, e.Network.Meet(context.Background()))
		if e.Count(t, `SELECT count(*) FROM island_encounters`) != i+1 {
			t.Fatal("same pair restarted without leaving")
		}
		e.Clock.Advance(time.Minute)
	}
	for _, member := range []testkit.Member{a, b} {
		if n := e.Count(t, `SELECT count(*) FROM island_seats s JOIN island_encounters e ON e.id=s.encounter_id
			WHERE s.profile_id=$1 AND e.state='closed' AND e.started_at>$2::timestamptz-interval '24 hours'
			AND EXISTS (SELECT 1 FROM island_turns t WHERE t.encounter_id=e.id AND t.published_at IS NOT NULL)`, member.ID, e.Clock.Now()); n != 14 {
			t.Fatalf("got %d published chats for one member, want 14", n)
		}
	}
}

func TestNewArrivalCanChatImmediately(t *testing.T) {
	e, _, b := islandPair(t)
	shareTopic(t, e, "hiking")
	finishWalk(t, e, prepareWalk(t, e))
	e.Exec(t, `UPDATE agents SET paused_at=now() WHERE profile_id=$1`, b.ID)
	visitor := e.Person(t, "Cy")
	shareTopic(t, e, "hiking")
	e.Exec(t, `INSERT INTO discovery_controls(profile_id,social_mode) VALUES($1,'outgoing')`, visitor.ID)
	id := prepareWalk(t, e)
	if e.Count(t, `SELECT count(*) FROM island_seats WHERE encounter_id=$1 AND profile_id=$2 AND active`, id, visitor.ID) != 1 {
		t.Fatal("new arrival could not join a fresh conversation")
	}
}

func TestWalkRevocationAndLostWorker(t *testing.T) {
	e, a, b := islandPair(t)
	ctx := context.Background()
	for _, m := range []testkit.Member{a, b} {
		e.Fact(t, m, "shareable", "interest.cooking", "Cooking")
	}
	id := prepareWalk(t, e)
	e.Exec(t, `UPDATE memories SET visibility='private' WHERE profile_id=$1`, b.ID)
	if e.Count(t, `SELECT count(*) FROM visible_island_encounters WHERE id=$1`, id) != 0 {
		t.Fatal("history remained visible after revocation")
	}
	e.Clock.Advance(10 * time.Minute)
	checkIsland(t, e.Network.AdvanceEncounters(ctx))
	e.WorkJobs(t)
	if e.Count(t, `SELECT count(*) FROM island_turns WHERE published_at IS NULL`) != 0 {
		t.Fatal("drafts retained")
	}
	shareTopic(t, e, "hiking")
	checkIsland(t, e.Network.Meet(ctx))
	if e.Count(t, `SELECT count(*) FROM island_encounters WHERE state='preparing'`) != 1 {
		t.Fatal("did not reserve seats")
	}
	e.Clock.Advance(2 * time.Minute)
	checkIsland(t, e.Network.AdvanceEncounters(ctx))
	e.WorkJobs(t)
	if e.Count(t, `SELECT count(*) FROM island_seats WHERE active`) != 0 {
		t.Fatal("orphan seats")
	}
}

func TestWalkSocketsAndPreferenceChanges(t *testing.T) {
	e, a, b := islandPair(t)
	ctx := context.Background()
	shareTopic(t, e, "hiking")
	phones := []*testkit.Socket{e.Connect(t, a), e.Connect(t, b)}
	id := prepareWalk(t, e)
	for i := range 2 {
		for _, phone := range phones {
			event := phone.Next(t)
			if event.Type != "world.event" || len(event.Payload) != 1 || event.Payload["id"] != id.String() {
				t.Fatal("expected only the encounter id on each socket")
			}
		}
		if i == 0 {
			e.Clock.Advance(5 * time.Second)
			checkIsland(t, e.Network.AdvanceEncounters(ctx))
			e.WorkJobs(t)
		}
	}
	body := map[string]any{"spontaneous_enabled": false, "social_mode": "reserved", "serendipity_enabled": true, "serendipity_categories": []string{}, "excluded_categories": []string{}, "excluded_topics": []string{}, "max_distance_km": 25, "frequency": "weekly"}
	const path = "/v1/discovery-controls"
	testkit.Call[map[string]any](t, e.Env, a, "PUT", path, body, 200)
	if e.Count(t, `SELECT count(*) FROM visible_island_encounters`) != 0 {
		t.Fatal("opt-out did not take effect")
	}
	e.Clock.Advance(5 * time.Second)
	checkIsland(t, e.Network.AdvanceEncounters(ctx))
	e.WorkJobs(t)
	if e.Count(t, `SELECT count(*) FROM island_seats WHERE active`) != 0 {
		t.Fatal("seats still active")
	}
	delete(body, "spontaneous_enabled")
	delete(body, "social_mode")
	oldClient := testkit.Call[map[string]any](t, e.Env, a, "PUT", path, body, 200)
	if oldClient["spontaneous_enabled"] != false || oldClient["social_mode"] != "reserved" || oldClient["serendipity_enabled"] != true {
		t.Fatal("older settings client overwrote social preferences")
	}
}

func TestLiveConversationIsCausalAndRemembers(t *testing.T) {
	e, a, b := islandPair(t)
	for _, m := range []testkit.Member{a, b} {
		e.Fact(t, m, "shareable", "interest.cooking", "Cooking")
	}
	writer := e.Engine.(*testWriter)
	first := prepareWalk(t, e)
	finishWalk(t, e, first)
	if len(writer.calls) != 4 {
		t.Fatal("each turn needs a separate call")
	}
	for i, c := range writer.calls {
		if len(c.History) != i || c.Speaker != i%2 || len(c.Previous) != 0 {
			t.Fatal("wrong speaker or leaked context")
		}
		if i > 0 && (c.History[i-1].Body != fmt.Sprintf("Observation %d", i) || c.ProfileID == writer.calls[i-1].ProfileID) {
			t.Fatal("wrong preceding reply or speaker identity")
		}
	}
	e.Clock.Advance(7 * time.Hour)
	e.Fact(t, a, "shareable", "interest.running", "Running")
	e.Network.Island = fixedStop("pier")
	_ = prepareWalk(t, e)
	reunion := writer.calls[4]
	if len(reunion.Previous) != 4 || reunion.PreviousPlace != "market" || len(reunion.History) > 0 {
		t.Fatal("reunion did not carry prior dialogue")
	}
	for i, line := range reunion.Previous {
		own := reunion.ProfileID == writer.calls[i].ProfileID
		if (line.Speaker == 0) != own || line.Body != fmt.Sprintf("Observation %d", i+1) {
			t.Fatal("wrong attribution of remembered dialogue")
		}
	}
}

func TestLiveConversationNeverSubstitutes(t *testing.T) {
	ctx := context.Background()
	e, _, _ := islandPair(t)
	shareTopic(t, e, "hiking")
	w := e.Engine.(*testWriter)
	id := prepareWalk(t, e)
	w.next = func(llm.TurnInput) (llm.TurnResult, error) { return llm.TurnResult{}, llm.ErrTurnUnavailable }
	e.Clock.Advance(5 * time.Second)
	checkIsland(t, e.Network.TakeTurn(ctx, id, 1))
	if e.Count(t, `SELECT count(*) FROM visible_island_encounters WHERE id=$1 AND interrupted AND state='closed'`, id) != 1 || e.Count(t, `SELECT count(*) FROM island_turns`) != 1 {
		t.Fatal("provider failure fabricated a reply or erased a published turn")
	}
	without := networktest.New(t)
	for _, name := range []string{"Ana", "Ben"} {
		without.Person(t, name)
	}
	without.Network.Island = fixedStop("market")
	without.Exec(t, `INSERT INTO discovery_controls(profile_id,social_mode) SELECT id,'outgoing' FROM profiles`)
	checkIsland(t, without.Network.Meet(ctx))
	if without.Count(t, `SELECT count(*) FROM island_encounters`) != 0 {
		t.Fatal("offline engine created a conversation")
	}
}

func TestLiveReplyLeaseAndRevocation(t *testing.T) {
	e, a, _ := islandPair(t)
	shareTopic(t, e, "hiking")
	id := prepareWalk(t, e)
	ctx := context.Background()
	e.Clock.Advance(5 * time.Second)
	w := e.Engine.(*testWriter)
	entered, release := make(chan struct{}), make(chan struct{})
	w.next = func(llm.TurnInput) (llm.TurnResult, error) {
		close(entered)
		<-release
		return llm.TurnResult{Body: "A late answer", Action: "continue"}, nil
	}
	done := make(chan error, 1)
	go func() { done <- e.Network.TakeTurn(ctx, id, 1) }()
	select {
	case <-entered:
	case <-time.After(5 * time.Second):
		t.Fatal("no call")
	}
	checkIsland(t, e.Network.TakeTurn(ctx, id, 1))
	e.Exec(t, `UPDATE discovery_controls SET spontaneous_enabled=false WHERE profile_id=$1`, a.ID)
	close(release)
	checkIsland(t, <-done)
	if len(w.calls) != 2 || e.Count(t, `SELECT count(*) FROM island_turns`) != 1 || e.Count(t, `SELECT count(*) FROM island_seats WHERE active`) != 0 {
		t.Fatal("duplicate inference or late reply after owner opted out")
	}
}

func TestLiveHandoff(t *testing.T) {
	for _, choice := range []string{"investigate", "dismiss", "suggest"} {
		t.Run(choice, func(t *testing.T) {
			e, a, b := islandPair(t)
			for _, m := range []testkit.Member{a, b} {
				e.Fact(t, m, "shareable", "interest.hiking", "Enjoys hiking")
				e.Want(t, m, match.Want{Category: "sports", Topics: []string{"hiking"}, Objective: "Find someone for hiking"})
			}
			e.Clock.Advance(16 * time.Minute)
			w := e.Engine.(*testWriter)
			w.next = func(in llm.TurnInput) (llm.TurnResult, error) {
				r := llm.TurnResult{Action: "continue", Body: fmt.Sprintf("Hiking idea %d", len(in.History))}
				if len(in.History) == 3 {
					if len(in.Goals) != 1 {
						t.Fatal("speaker missing active intention")
					}
					r.Goal = 1
					if choice == "suggest" {
						r.Action = "suggest"
					} else {
						r.Action = "ask_owner"
						r.Question = "Should I explore a hiking introduction?"
					}
				}
				return r, nil
			}
			id := prepareWalk(t, e)
			finishWalk(t, e, id)
			me, other := a, b
			if w.calls[3].ProfileID != me.ID.String() {
				me, other = other, me
			}
			if choice != "suggest" {
				// Other sources of discovery cannot answer on the person's behalf.
				runBackground(t, e, network.SweepArgs{})
				if e.Count(t, `SELECT count(*) FROM investigations`) != 0 || e.Count(t, `SELECT count(*) FROM notifications WHERE profile_id=$1 AND kind='clarification'`, me.ID) != 1 {
					t.Fatal("no owner question or premature handoff")
				}
				path := "/v1/world/conversations/" + id.String() + "/decision"
				decide := func(p testkit.Member, action string) int {
					return e.Do(t, p, "POST", path, map[string]string{"decision": action}).Status
				}
				if decide(other, choice) != 404 || decide(me, choice) != 204 || decide(me, choice) != 204 {
					t.Fatal("decision authorization or retry failed")
				}
				if choice == "dismiss" {
					e.Exec(t, `UPDATE profiles SET discoverable=true`)
					runBackground(t, e, network.SweepArgs{})
					if decide(me, "investigate") != 409 || e.Count(t, `SELECT count(*) FROM investigations`) != 0 {
						t.Fatal("dismissal ignored")
					}
					return
				}
			}
			var inv uuid.UUID
			checkIsland(t, e.Deps.DB.QueryRow(context.Background(), `SELECT v.id FROM investigations v JOIN island_encounters e ON v.id=e.investigation_id WHERE e.id=$1 AND v.kind='intentional' AND v.seeker_id=$2`, id, me.ID).Scan(&inv))
			checkIsland(t, e.Network.Advance(context.Background(), inv))
			if e.Count(t, `SELECT count(*) FROM discoveries WHERE investigation_id=$1`, inv) != 2 || e.Count(t, `SELECT count(*) FROM connections`) != 0 || e.Count(t, `SELECT count(*) FROM investigation_messages`) != 0 {
				t.Fatal("handoff omitted decisions or manufactured another conversation")
			}
		})
	}
}

func TestLiveWalkRemembersOnlyObservedPublicStops(t *testing.T) {
	ctx := context.Background()
	w := &testWriter{}
	e := networktest.WithEngine(t, w)
	a := e.Person(t, "Ana")
	visit := func(place string) {
		e.Network.Island = fixedStop(place)
		checkIsland(t, e.Network.Meet(ctx))
	}
	visit("pier")
	e.Clock.Advance(24 * time.Hour)
	visit("market")
	visit("garden")
	visit("worship")
	visit("home")
	visit("cafe")
	visit("cafe")
	if e.Count(t, `SELECT count(*) FROM island_walks WHERE stops=ARRAY['cafe','market']`) != 1 {
		t.Fatal("unexpected private, stale, duplicate or inferred stop")
	}
	// Older walk records may include two locations now sharing a venue.
	e.Exec(t, `UPDATE island_walks SET stops=ARRAY['basketball','tennis','market']`)
	e.Person(t, "Ben")
	shareTopic(t, e, "hiking")
	e.Exec(t, `INSERT INTO discovery_controls(profile_id,social_mode) SELECT id,'outgoing' FROM profiles`)
	e.Network.Island = fixedStop("pier")
	id := prepareWalk(t, e)
	e.Clock.Advance(5 * time.Second)
	checkIsland(t, e.Network.TakeTurn(ctx, id, 1))
	if len(w.calls) != 2 {
		t.Fatal("missing reply")
	}
	for _, call := range w.calls {
		var want []string
		if call.ProfileID == a.ID.String() {
			want = []string{"gym", "market"}
		}
		if !slices.Equal(call.RecentStops, want) {
			t.Fatal("wrong walk history for speaker")
		}
	}
}

func TestLiveUnavailableBeforeGreeting(t *testing.T) {
	e, _, _ := islandPair(t)
	shareTopic(t, e, "hiking")
	ctx := context.Background()
	w := e.Engine.(*testWriter)
	w.next = func(llm.TurnInput) (llm.TurnResult, error) { return llm.TurnResult{}, llm.ErrTurnUnavailable }
	checkIsland(t, e.Network.Meet(ctx))
	e.WorkJobs(t)
	e.Clock.Advance(time.Minute)
	checkIsland(t, e.Network.Meet(ctx))
	if len(w.calls) != 1 || e.Count(t, `SELECT count(*) FROM visible_island_encounters`) != 0 || e.Count(t, `SELECT count(*) FROM island_seats WHERE active`) != 0 {
		t.Fatal("unavailable provider created a chat or immediately retried")
	}
}
