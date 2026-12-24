package world_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"alter/internal/catalog"
	"alter/internal/platform/config"
	"alter/internal/platform/testkit"
	"alter/internal/profile"
	"alter/internal/world"
)

type publicMap struct {
	Walkers []struct {
		ID, District string
		Look         struct {
			Name       string
			TestMember bool `json:"test_member"`
		}
		Cohort bool
	}
	Totals struct {
		Online *int `json:"online_now"`
		Tests  *int `json:"test_online"`
		Cohort *int `json:"cohort_online"`
	}
}

func publicIsland(t *testing.T) (*testkit.Env, *world.Service) {
	t.Helper()
	e := testkit.New(t)
	cat, err := catalog.Load()
	if err != nil {
		t.Fatal(err)
	}
	e.Deps.Config.Env = config.Development
	s := world.New(e.Deps, cat, profile.New(e.Deps))
	e.Use(s)
	return e, s
}

func TestPublicIslandShowsRealStopsWithoutConnections(t *testing.T) {
	e, s := publicIsland(t)
	me := e.MemberWithAgent(t, "Ana", "Pip")
	other := e.MemberWithAgent(t, "Lee", "Fern")
	visitor := e.MemberWithAgent(t, "Remy", "Kite")
	e.Exec(t, `UPDATE profiles SET synthetic=true,test_cohort=gen_random_uuid() WHERE id=$1`, visitor.ID)
	var aid uuid.UUID
	if err := s.DB.QueryRow(context.Background(), `SELECT id FROM agents WHERE profile_id=$1`, visitor.ID).Scan(&aid); err != nil {
		t.Fatal(err)
	}
	now := e.Clock.Now()
	s.Clock = func() time.Time { return now }
	stop := func() string { return s.WalkStop(aid, "warm_encourager", "UTC", now) }
	for stop() == "garden" {
		now = now.Add(time.Minute)
	}
	tick := func() {
		e.Exec(t, `INSERT INTO agent_runtime(agent_id,started_at,last_tick) VALUES($1,$2,$2)
        ON CONFLICT(agent_id) DO UPDATE SET last_tick=EXCLUDED.last_tick`, aid, now)
	}
	tick()
	at := func(m testkit.Member) publicMap {
		t.Helper()
		return testkit.Call[publicMap](t, e, m, "GET", "/v1/world", nil, 200)
	}
	x := at(me)
	if len(x.Walkers) != 1 || x.Totals.Online == nil || *x.Totals.Online != 1 || x.Totals.Tests == nil || *x.Totals.Tests != 1 || x.Totals.Cohort == nil || *x.Totals.Cohort != 1 {
		t.Fatal("no connections should still show the one public test agent")
	}
	w := x.Walkers[0]
	if !w.Cohort || !w.Look.TestMember || w.Look.Name != "Kite" || w.ID == "" || w.District != stop() || w.ID != at(me).Walkers[0].ID || w.ID == at(other).Walkers[0].ID {
		t.Fatal("missing test label, wrong stop or non-private renderer key")
	}
	raw := string(e.Do(t, me, "GET", "/v1/world", nil).Body)
	for _, secret := range []string{aid.String(), visitor.ID.String(), visitor.Email, "Remy", "test_cohort"} {
		if strings.Contains(raw, secret) {
			t.Fatal("public crowd disclosed an identifier")
		}
	}
	if len(at(visitor).Walkers) != 0 {
		t.Fatal("viewer was shown twice")
	}
	now = now.Add(2 * time.Minute)
	if len(at(me).Walkers) != 0 {
		t.Fatal("stale heartbeat kept agent visible")
	}
	for i := 0; i < 1440 && stop() != "garden"; i++ {
		now = now.Add(time.Minute)
	}
	if stop() != "garden" {
		t.Fatal("fixture missed private stop")
	}
	tick()
	if len(at(me).Walkers) != 0 {
		t.Fatal("private garden appeared on the map")
	}
}

func TestPublicIslandExcludesPrivateActivity(t *testing.T) {
	e, s := publicIsland(t)
	me := e.MemberWithAgent(t, "Ana", "Pip")
	now := s.Clock()
	s.Clock = func() time.Time { return now }
	// Each row would be visible if the corresponding rule were missing.
	e.Exec(t, `INSERT INTO profiles(auth_subject,email,first_name,onboarding_step)
        SELECT 'person-'||i,i||'@example.test','Guest '||i,'done' FROM generate_series(1,13) i`)
	var ids []uuid.UUID
	if err := s.DB.QueryRow(context.Background(), `SELECT array_agg(id ORDER BY split_part(auth_subject,'-',2)::int) FROM profiles WHERE id<>$1`, me.ID).Scan(&ids); err != nil {
		t.Fatal(err)
	}
	for _, id := range ids {
		aid := uuid.New()
		for s.WalkStop(aid, "warm_encourager", "UTC", now) == "garden" {
			aid = uuid.New()
		}
		e.Exec(t, `INSERT INTO agents(id,profile_id,name,avatar_id,personality_id) VALUES($1,$2,'Walker','moss','warm_encourager')`, aid, id)
	}
	e.Exec(t, `INSERT INTO agent_runtime(agent_id,started_at,last_tick) SELECT id,$1,$1 FROM agents`, now)
	get := func() publicMap { return testkit.Call[publicMap](t, e, me, "GET", "/v1/world", nil, 200) }
	if len(get().Walkers) != len(ids) {
		t.Fatal("invalid public visitor fixture")
	}
	e.Exec(t, `UPDATE agents SET paused_at=now() WHERE profile_id=$1`, ids[0])
	e.Exec(t, `UPDATE profiles SET discoverable=false WHERE id=$1`, ids[1])
	e.Exec(t, `UPDATE profiles SET deleted_at=now() WHERE id=$1`, ids[2])
	e.Exec(t, `UPDATE profiles SET suspended_at=now() WHERE id=$1`, ids[3])
	e.Exec(t, `INSERT INTO blocks(blocker_id,blocked_id) VALUES($1,$2),($3,$1)`, me.ID, ids[4], ids[5])
	e.Exec(t, `INSERT INTO discovery_controls(profile_id,spontaneous_enabled,serendipity_enabled) VALUES($1,false,true),($2,true,false)`, ids[6], ids[7])
	e.Exec(t, `UPDATE agents SET autonomy='selective' WHERE profile_id=$1`, ids[8])
	e.Exec(t, `INSERT INTO connections(a_id,b_id,category) VALUES(LEAST($1::uuid,$2::uuid),GREATEST($1::uuid,$2::uuid),'sports')`, me.ID, ids[9])
	e.Exec(t, `INSERT INTO intentions(profile_id,category,objective,status,activated_at) VALUES($1,'sports','Private search','active',$2)`, ids[10], now)
	e.Exec(t, `INSERT INTO investigations(seeker_id,candidate_id,category,pair_key) VALUES($1,$2,'sports','example')`, ids[11], ids[12])
	if len(get().Walkers) != 0 {
		t.Fatal("ineligible agent appeared as a public walker")
	}
	e.Exec(t, `UPDATE intentions SET activated_at=$1`, now.Add(-16*time.Minute))
	if len(get().Walkers) != 1 {
		t.Fatal("eligible walker stayed hidden after search")
	}
	e.Exec(t, `WITH chat AS (INSERT INTO island_encounters(live,district,category,state,started_at,updated_at,next_at,expires_at)
        VALUES(true,'pier','friendship','preparing',now(),now(),now(),now()+interval '1 minute') RETURNING id)
        INSERT INTO island_seats(encounter_id,profile_id,seat) SELECT id,$1,0 FROM chat`, ids[10])
	if len(get().Walkers) != 0 {
		t.Fatal("an incomplete reservation appeared as a public walk")
	}
}

func TestPublicIslandBoundsAndPrioritizesTestGroup(t *testing.T) {
	e, s := publicIsland(t)
	me := e.MemberWithAgent(t, "Ana", "Pip")
	now := s.Clock()
	s.Clock = func() time.Time { return now }
	e.Exec(t, `INSERT INTO profiles(auth_subject,email,first_name,onboarding_step,synthetic,test_cohort)
        SELECT 'person-'||i,i||'@example.test','Guest '||i,'done',true,
         CASE WHEN i<=25 THEN $1::uuid END FROM generate_series(1,200) i`, uuid.New())
	e.Exec(t, `INSERT INTO agents(profile_id,name,avatar_id,personality_id) SELECT id,first_name,'moss','warm_encourager' FROM profiles WHERE id<>$1`, me.ID)
	e.Exec(t, `INSERT INTO agent_runtime(agent_id,started_at,last_tick) SELECT id,$1,$1 FROM agents`, now)
	x := testkit.Call[publicMap](t, e, me, "GET", "/v1/world", nil, 200)
	if len(x.Walkers) != 80 || x.Totals.Online == nil || *x.Totals.Online != 201 || *x.Totals.Tests != 200 || *x.Totals.Cohort != 25 {
		t.Fatal("the full online count and bounded visible sample must be independent")
	}
	var expected []uuid.UUID
	if err := s.DB.QueryRow(context.Background(), `SELECT array_agg(a.id) FROM agents a JOIN profiles p ON p.id=a.profile_id WHERE p.test_cohort IS NOT NULL`).Scan(&expected); err != nil {
		t.Fatal(err)
	}
	public := 0
	for _, id := range expected {
		if s.WalkStop(id, "warm_encourager", "UTC", now) != "garden" {
			public++
		}
	}
	for i, w := range x.Walkers {
		if !w.Look.TestMember || w.Cohort != (i < public) {
			t.Fatal("manual cohort was dropped or not labelled")
		}
	}
}

func TestDevelopmentSearchCountExcludesAbandonedBrowserFixtures(t *testing.T) {
	e, _ := publicIsland(t)
	me := e.MemberWithAgent(t, "Ana", "Pip")
	e.Exec(t, `INSERT INTO profiles(auth_subject,email,first_name,onboarding_step,synthetic,test_cohort)
	SELECT 'testwalk-'||i, CASE WHEN i<=10 THEN 'member-'||i ELSE 'e2e-'||i END || '@alter.test', 'Test', 'done',i<=10,
	CASE WHEN i<=10 THEN gen_random_uuid() END FROM generate_series(1,14) i`)
	e.Exec(t, `INSERT INTO agents(profile_id,name,avatar_id,personality_id)
	  SELECT id,'Pip','moss','warm_encourager' FROM profiles WHERE auth_subject LIKE 'testwalk-%'`)
	e.Exec(t, `INSERT INTO intentions(profile_id,category,objective,status,last_explored_at)
	  SELECT id,'friendship','Sample','active',now() FROM profiles WHERE auth_subject LIKE 'testwalk-%'`)
	count := testkit.Call[state](t, e, me, "GET", "/v1/world", nil, 200).Totals.ExploringNow
	if count == nil || *count != 10 {
		t.Fatal("expected the manual test group only")
	}
}

func TestPublicIslandHidesActiveConversations(t *testing.T) {
	e, s := publicIsland(t)
	viewer := e.MemberWithAgent(t, "Ana", "Pip")
	first, second := e.MemberWithAgent(t, "Cai", "Kite"), e.MemberWithAgent(t, "Dee", "Reed")
	e.Exec(t, `UPDATE profiles SET location=ST_SetSRID(ST_MakePoint(-79.384,43.653),4326)::geography`)
	now := e.Clock.Now()
	s.Clock = func() time.Time { return now }
	var actors []uuid.UUID
	if err := s.DB.QueryRow(context.Background(), "SELECT array_agg(id) FROM agents WHERE profile_id IN ($1,$2)", first.ID, second.ID).Scan(&actors); err != nil {
		t.Fatal(err)
	}
	for s.WalkStop(actors[0], "warm_encourager", "UTC", now) == "garden" || s.WalkStop(actors[1], "warm_encourager", "UTC", now) == "garden" {
		now = now.Add(time.Minute)
	}
	e.Exec(t, `INSERT INTO agent_runtime(agent_id,started_at,last_tick)
 SELECT id,$1,$1 FROM agents WHERE profile_id IN ($2,$3)`, now, first.ID, second.ID)
	at := func(m testkit.Member) publicMap {
		return testkit.Call[publicMap](t, e, m, "GET", "/v1/world", nil, 200)
	}
	before := at(viewer)
	if len(before.Walkers) != 2 {
		t.Fatal("expected two idle agents")
	}
	handles := map[string]string{}
	for _, w := range before.Walkers {
		handles[w.Look.Name] = w.ID
	}
	chat := uuid.New()
	e.Exec(t, `INSERT INTO island_encounters(id,live,district,category,state,started_at,updated_at,next_at,expires_at)
 VALUES($1,true,'pier','friendship','preparing',$2,$2,$2,$2::timestamptz+interval '90 seconds')`, chat, now)
	e.Exec(t, `INSERT INTO island_seats(encounter_id,profile_id,seat) VALUES($1,$2,0),($1,$3,1)`, chat, first.ID, second.ID)
	checkHidden := func() {
		t.Helper()
		if len(at(viewer).Walkers) != 0 || len(at(first).Walkers) != 0 || len(at(second).Walkers) != 0 {
			t.Fatal("agents in a private meeting appeared as public walkers")
		}
	}
	checkHidden()
	body := uuid.NewString()
	e.Exec(t, `INSERT INTO island_turns(encounter_id,ordinal,speaker_id,body,published_at) VALUES($1,0,$2,$3,$4)`, chat, first.ID, body, now)
	e.Exec(t, "UPDATE island_encounters SET state='talking' WHERE id=$1", chat)
	checkHidden()
	for _, path := range []string{"/v1/world", "/v1/world/conversations"} {
		raw := string(e.Do(t, viewer, "GET", path, nil).Body)
		for _, secret := range []string{chat.String(), first.ID.String(), second.ID.String(), actors[0].String(), actors[1].String(), body, first.Email, second.Email} {
			if strings.Contains(raw, secret) {
				t.Fatal("a bystander received private conversation data")
			}
		}
	}
	e.Exec(t, `INSERT INTO island_turns(encounter_id,ordinal,speaker_id,body,published_at) VALUES($1,1,$2,gen_random_uuid()::text,$3)`, chat, second.ID, now)
	e.Exec(t, "UPDATE island_encounters SET ending=true WHERE id=$1", chat)
	checkHidden()
	e.Exec(t, "UPDATE island_encounters SET state='closed' WHERE id=$1", chat)
	e.Exec(t, "UPDATE island_seats SET active=false WHERE encounter_id=$1", chat)
	after := at(viewer)
	if len(after.Walkers) != 2 {
		t.Fatal("a walker was lost after the chat")
	}
	for _, w := range after.Walkers {
		if w.ID != handles[w.Look.Name] {
			t.Fatal("ending a chat replaced a walker")
		}
	}
}
