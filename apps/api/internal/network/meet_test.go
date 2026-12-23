package network_test

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"alter/internal/network/networktest"
	"alter/internal/platform/testkit"
)

type fixedStop string

func (f fixedStop) WalkStop(uuid.UUID, string, string, time.Time) string { return string(f) }

func islandPair(t *testing.T) (*networktest.Env, testkit.Member, testkit.Member) {
	t.Helper()
	e := networktest.New(t)
	a, b := e.Person(t, "Ana"), e.Person(t, "Ben")
	e.Network.Island = fixedStop("market")
	e.Exec(t, `INSERT INTO discovery_controls(profile_id,social_mode) SELECT id,'outgoing' FROM profiles`)
	return e, a, b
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
	checkIsland(t, e.Network.PlanEncounter(ctx, id))
	if e.Count(t, `SELECT count(*) FROM visible_island_encounters WHERE id=$1 AND state='talking'`, id) != 1 {
		t.Fatal("chat did not start")
	}
	return id
}
func finishWalk(t *testing.T, e *networktest.Env, id uuid.UUID) {
	t.Helper()
	ctx := context.Background()
	n := e.Count(t, `SELECT count(*) FROM island_turns WHERE encounter_id=$1`, id)
	if n < 4 || n > 8 {
		t.Fatal("unexpected length", n)
	}
	for i := 1; i <= n; i++ {
		checkIsland(t, e.Network.AdvanceEncounters(ctx))
		if e.Count(t, `SELECT count(*) FROM island_turns WHERE encounter_id=$1 AND published_at IS NOT NULL`, id) != i {
			t.Fatalf("wrong number of published lines after %d steps", i)
		}
		e.Clock.Advance(5 * time.Second)
		checkIsland(t, e.Network.AdvanceEncounters(ctx))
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
	id := prepareWalk(t, e)
	if e.Count(t, `SELECT count(*) FROM island_encounters WHERE topic IS NOT NULL`) != 0 {
		t.Fatal("private topic used")
	}
	checkIsland(t, e.Network.PlanEncounter(ctx, id))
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
		t.Fatal("ignored pair cooldown")
	}
	e.Clock.Advance(6 * time.Hour)
	e.Network.Island = fixedStop("pier")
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
	checkIsland(t, e.Network.PlanEncounter(ctx, id))
	e.Exec(t, `UPDATE agents SET paused_at=now() WHERE profile_id=$1`, b.ID)
	e.Clock.Advance(5 * time.Second)
	checkIsland(t, e.Network.AdvanceEncounters(ctx))
	if e.Count(t, `SELECT count(*) FROM visible_island_encounters`) != 0 || e.Count(t, `SELECT count(*) FROM island_turns`) != 1 || e.Count(t, `SELECT count(*) FROM island_seats WHERE active`) != 0 {
		t.Fatal("chat survived pause")
	}
}

func TestWalkCrowdAndDailyCap(t *testing.T) {
	e := networktest.New(t)
	ctx := context.Background()
	e.Exec(t, `WITH members AS (INSERT INTO profiles(auth_subject,email,first_name,onboarding_step,location)
 SELECT 'walker-'||i,'walker-'||i||'@example.test','Walker','done',$1::geography FROM generate_series(1,200) i RETURNING id)
 INSERT INTO agents(profile_id,name,avatar_id,personality_id) SELECT id,'Fern','moss','warm_encourager' FROM members`, networktest.Toronto)
	e.Exec(t, `INSERT INTO discovery_controls(profile_id,social_mode) SELECT id,'outgoing' FROM profiles`)
	e.Network.Island = fixedStop("cafe")
	checkIsland(t, e.Network.Meet(ctx))
	if n := e.Count(t, `SELECT count(DISTINCT profile_id) FROM island_seats WHERE active`); n < 198 || n > 200 {
		t.Fatalf("unexpected number of speakers %d", n)
	}
	if e.Count(t, `SELECT count(*) FROM (SELECT profile_id FROM island_seats GROUP BY 1 HAVING count(*)>1) x`) != 0 {
		t.Fatal("double booked in crowd")
	}
	// Six completed conversations in the past day, all older than the pair cooldown.
	e.Exec(t, `UPDATE island_encounters SET state='closed',started_at=now()-interval '8 hours'`)
	e.Exec(t, `UPDATE island_seats SET active=false`)
	e.Exec(t, `INSERT INTO island_turns(encounter_id,ordinal,speaker_id,body,published_at)
 SELECT encounter_id,0,profile_id,'Hello',now()-interval '8 hours' FROM island_seats WHERE seat=0`)
	for range 5 {
		e.Exec(t, `WITH copies AS (SELECT id,gen_random_uuid() AS new_id FROM island_encounters WHERE district='cafe'),
 new_chats AS (INSERT INTO island_encounters(id,district,category,state,started_at,updated_at,next_at,expires_at)
 SELECT new_id,'pier','friendship','closed',now()-interval '7 hours',now(),now(),now() FROM copies RETURNING id),
 seats AS (INSERT INTO island_seats(encounter_id,profile_id,seat,active)
 SELECT n.id,s.profile_id,s.seat,false FROM new_chats n JOIN copies c ON c.new_id=n.id JOIN island_seats s ON s.encounter_id=c.id
 RETURNING encounter_id,profile_id,seat)
 INSERT INTO island_turns(encounter_id,ordinal,speaker_id,body,published_at)
 SELECT encounter_id,0,profile_id,'Hello',now()-interval '7 hours' FROM seats WHERE seat=0`)
	}
	checkIsland(t, e.Network.Meet(ctx))
	if e.Count(t, `SELECT count(*) FROM island_seats WHERE active`) != 0 {
		t.Fatal("daily cap ignored")
	}
	e.Clock.Advance(25 * time.Hour)
	checkIsland(t, e.Network.Meet(ctx))
	if e.Count(t, `SELECT count(*) FROM island_seats WHERE active`) == 0 {
		t.Fatal("rolling day never reset")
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
	if e.Count(t, `SELECT count(*) FROM island_turns WHERE published_at IS NULL`) != 0 {
		t.Fatal("drafts retained")
	}
	checkIsland(t, e.Network.Meet(ctx))
	if e.Count(t, `SELECT count(*) FROM island_encounters WHERE state='preparing'`) != 1 {
		t.Fatal("did not reserve seats")
	}
	e.Clock.Advance(2 * time.Minute)
	checkIsland(t, e.Network.AdvanceEncounters(ctx))
	if e.Count(t, `SELECT count(*) FROM island_seats WHERE active`) != 0 {
		t.Fatal("orphan seats")
	}
}

func TestWalkSocketsAndPreferenceChanges(t *testing.T) {
	e, a, b := islandPair(t)
	ctx := context.Background()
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
