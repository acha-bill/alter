package world_test

import (
	"context"
	"strconv"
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

type mapLook struct {
	Name       string
	TestMember bool `json:"test_member"`
}

type publicMap struct {
	Neighbours []struct {
		Connection             uuid.UUID `json:"connection_id"`
		District, Conversation string
		Speaking               bool
		Look                   mapLook
	}
	Walkers []struct {
		ID, District, Conversation string
		Speaking                   bool
		Look                       mapLook
		Cohort                     bool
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
	if len(x.Walkers) != 1 {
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
	// It never walks out of sight.
	for range 60 {
		now = now.Add(time.Minute)
		tick()
		if x := at(me); len(x.Walkers) != 1 || x.Walkers[0].District != stop() {
			t.Fatalf("lost sight of an active agent at %s", stop())
		}
	}
}

// One rule for every agent and every viewer: active is on the map, paused is not.
func TestEveryActiveAgentIsOnTheMap(t *testing.T) {
	e, s := publicIsland(t)
	s.Config.Env = config.Production
	me := e.MemberWithAgent(t, "Ana", "Pip")
	now := s.Clock()
	s.Clock = func() time.Time { return now }
	e.Exec(t, `INSERT INTO profiles(auth_subject,email,first_name,onboarding_step)
        SELECT 'person-'||i,i||'@example.test','Guest '||i,'done' FROM generate_series(1,18) i`)
	var ids []uuid.UUID
	if err := s.DB.QueryRow(context.Background(), `SELECT array_agg(id ORDER BY split_part(auth_subject,'-',2)::int) FROM profiles WHERE id<>$1`, me.ID).Scan(&ids); err != nil {
		t.Fatal(err)
	}
	e.Exec(t, `INSERT INTO agents(profile_id,name,avatar_id,personality_id) SELECT id,first_name,'moss','warm_encourager' FROM profiles WHERE id<>$1`, me.ID)
	e.Exec(t, `INSERT INTO agent_runtime(agent_id,started_at,last_tick) SELECT id,$1,$1 FROM agents`, now)
	raw := func() string { return string(e.Do(t, me, "GET", "/v1/world", nil).Body) }
	on := func() map[string]string {
		t.Helper()
		x := testkit.Call[publicMap](t, e, me, "GET", "/v1/world", nil, 200)
		found := map[string]string{}
		for _, n := range x.Neighbours {
			found[n.Look.Name] = n.District
		}
		for _, w := range x.Walkers {
			found[w.Look.Name] = w.District
		}
		if len(found) != len(x.Neighbours)+len(x.Walkers) {
			t.Fatal("an agent appeared twice")
		}
		for name, district := range found {
			var id uuid.UUID
			if err := s.DB.QueryRow(context.Background(), `SELECT id FROM agents WHERE name=$1`, name).Scan(&id); err != nil {
				t.Fatal(err)
			}
			if stop := s.WalkStop(id, "warm_encourager", "UTC", now); district != stop {
				t.Fatalf("%s is at %q, not on its walk at %q", name, district, stop)
			}
		}
		return found
	}
	if len(on()) != len(ids) {
		t.Fatal("invalid fixture")
	}
	pair := func(id uuid.UUID, ended string) {
		e.Exec(t, `INSERT INTO connections(a_id,b_id,category,ended_at) VALUES(LEAST($1::uuid,$2::uuid),GREATEST($1::uuid,$2::uuid),'sports',`+ended+`)`, me.ID, id)
	}
	// No choice, no block and nothing private takes an agent off the map.
	e.Exec(t, `UPDATE profiles SET discoverable=false WHERE id=$1`, ids[0])
	e.Exec(t, `INSERT INTO discovery_controls(profile_id,spontaneous_enabled,serendipity_enabled) VALUES($1,false,true),($2,true,false)`, ids[1], ids[2])
	e.Exec(t, `UPDATE agents SET autonomy='selective' WHERE profile_id=$1`, ids[3])
	e.Exec(t, `INSERT INTO blocks(blocker_id,blocked_id) VALUES($1,$2),($3,$1),($1,$4)`, me.ID, ids[4], ids[5], ids[6])
	pair(ids[6], "NULL")
	pair(ids[7], "now()")
	pair(ids[8], "NULL")
	e.Exec(t, `INSERT INTO intentions(profile_id,category,objective,status,activated_at) VALUES($1,'sports','Private search','active',$2)`, ids[9], now)
	e.Exec(t, `INSERT INTO investigations(seeker_id,candidate_id,category,pair_key) VALUES($1,$2,'sports','example')`, ids[10], ids[11])
	e.Exec(t, `INSERT INTO investigations(seeker_id,candidate_id,category,pair_key,state) VALUES($1,$2,'sports','found','ready')`, ids[12], ids[13])
	e.Exec(t, `INSERT INTO discoveries(profile_id,other_id,investigation_id,direction,headline,message,created_at) SELECT $1::uuid,$2::uuid,id,'outgoing','Private find','',$3 FROM investigations WHERE pair_key='found'`, ids[12], ids[13], now)
	e.Exec(t, `WITH chat AS (INSERT INTO island_encounters(live,district,category,state,started_at,updated_at,next_at,expires_at)
        VALUES(true,'pier','dating','talking',now(),now(),now(),now()+interval '1 minute') RETURNING id)
        INSERT INTO island_seats(encounter_id,profile_id,seat) SELECT id,$1::uuid,0 FROM chat UNION ALL SELECT id,$2::uuid,1 FROM chat`, ids[14], ids[15])
	found := on()
	if len(found) != len(ids) {
		for i := range ids {
			if _, ok := found["Guest "+strconv.Itoa(i+1)]; !ok {
				t.Errorf("Guest %d is active and not on the map", i+1)
			}
		}
		t.FailNow()
	}
	for _, private := range []string{"Private search", "Private find", "dating", "conversation", "blocked"} {
		if strings.Contains(raw(), private) {
			t.Fatalf("the map says %q about another agent", private)
		}
	}
	// Only a connection that still stands is one, and a block hides that it was.
	if x := testkit.Call[publicMap](t, e, me, "GET", "/v1/world", nil, 200); len(x.Neighbours) != 1 || x.Neighbours[0].Look.Name != "Guest 9" {
		t.Fatalf("expected one connected agent: %+v", x.Neighbours)
	}
	// Pausing does, connected or not. So does an account that is gone.
	e.Exec(t, `UPDATE agents SET paused_at=now() WHERE profile_id=ANY($1)`, []uuid.UUID{ids[8], ids[16]})
	e.Exec(t, `UPDATE profiles SET deleted_at=now() WHERE id=$1`, ids[17])
	e.Exec(t, `UPDATE profiles SET suspended_at=now() WHERE id=$1`, ids[0])
	found = on()
	for _, gone := range []string{"Guest 9", "Guest 17", "Guest 18", "Guest 1"} {
		if _, ok := found[gone]; ok {
			t.Errorf("%s is not active and still on the map", gone)
		}
	}
	if len(found) != len(ids)-4 {
		t.Fatalf("expected %d agents, got %d", len(ids)-4, len(found))
	}
}

// The agent beside mine is drawn there, not a second time on a walk.
func TestAPartnerAppearsOnce(t *testing.T) {
	e, s := publicIsland(t)
	me, other := e.MemberWithAgent(t, "Ana", "Pip"), e.MemberWithAgent(t, "Lee", "Fern")
	e.Exec(t, `INSERT INTO agent_runtime(agent_id,started_at,last_tick) SELECT id,$1,$1 FROM agents`, s.Clock())
	e.Exec(t, `INSERT INTO intentions(profile_id,category,objective,status,activated_at) VALUES($1,'sports','Play tennis','active',now())`, me.ID)
	e.Exec(t, `INSERT INTO investigations(seeker_id,candidate_id,category,pair_key,seeker_intention_id) SELECT $1,$2,'sports','example',id FROM intentions`, me.ID, other.ID)
	x := testkit.Call[struct {
		publicMap
		Activity struct{ Partner *mapLook }
	}](t, e, me, "GET", "/v1/world", nil, 200)
	if x.Activity.Partner == nil || x.Activity.Partner.Name != "Fern" || len(x.Walkers) != 0 {
		t.Fatalf("expected Fern beside Pip only: %+v", x)
	}
	// Lee sees Pip on its usual walk, and nothing about the check.
	if y := testkit.Call[publicMap](t, e, other, "GET", "/v1/world", nil, 200); len(y.Walkers) != 1 || y.Walkers[0].Look.Name != "Pip" {
		t.Fatalf("expected Pip on a walk: %+v", y)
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
	if len(x.Walkers) != 80 {
		t.Fatal("the visible sample should be bounded")
	}
	var expected []uuid.UUID
	if err := s.DB.QueryRow(context.Background(), `SELECT array_agg(a.id) FROM agents a JOIN profiles p ON p.id=a.profile_id WHERE p.test_cohort IS NOT NULL`).Scan(&expected); err != nil {
		t.Fatal(err)
	}
	for i, w := range x.Walkers {
		if !w.Look.TestMember || w.Cohort != (i < len(expected)) {
			t.Fatal("manual cohort was dropped or not labelled")
		}
	}
}

func TestPublicIslandConversationContinuity(t *testing.T) {
	e, s := publicIsland(t)
	viewer, other := e.MemberWithAgent(t, "Ana", "Pip"), e.MemberWithAgent(t, "Ben", "Fern")
	first, second := e.MemberWithAgent(t, "Cai", "Kite"), e.MemberWithAgent(t, "Dee", "Reed")
	e.Exec(t, `UPDATE profiles SET location=ST_SetSRID(ST_MakePoint(-79.384,43.653),4326)::geography`)
	now := e.Clock.Now()
	s.Clock = func() time.Time { return now }
	var actors []uuid.UUID
	if err := s.DB.QueryRow(context.Background(), "SELECT array_agg(id) FROM agents WHERE profile_id IN ($1,$2)", first.ID, second.ID).Scan(&actors); err != nil {
		t.Fatal(err)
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
	check := func(speaker string) string {
		t.Helper()
		walkers := at(viewer).Walkers
		if len(walkers) != 2 {
			t.Fatal("a participant vanished")
		}
		group := walkers[0].Conversation
		for _, w := range walkers {
			if w.ID != handles[w.Look.Name] || w.District != "pier" || w.Conversation != group || w.Speaking != (w.Look.Name == speaker) {
				t.Fatal("a seat lost its handle, moved, or signalled the wrong turn")
			}
		}
		if (group == "") != (speaker == "") {
			t.Fatal("speech indicator does not match publication")
		}
		return group
	}
	check("")
	if len(at(first).Walkers) != 1 {
		t.Fatal("lost the other walker while waiting for the opening turn")
	}
	body := uuid.NewString()
	e.Exec(t, `INSERT INTO island_turns(encounter_id,ordinal,speaker_id,body,published_at) VALUES($1,0,$2,$3,$4)`, chat, first.ID, body, now)
	e.Exec(t, "UPDATE island_encounters SET state='talking' WHERE id=$1", chat)
	group := check("Kite")
	others := at(other).Walkers
	if len(others) != 2 || others[0].Conversation == "" || others[0].Conversation == group || others[0].ID == handles[others[0].Look.Name] {
		t.Fatal("the viewer's private handles were reusable")
	}
	if len(at(first).Walkers) != 0 || len(at(second).Walkers) != 0 {
		t.Fatal("conversation partners were duplicated on their own maps")
	}
	raw := string(e.Do(t, viewer, "GET", "/v1/world", nil).Body)
	for _, secret := range []string{chat.String(), first.ID.String(), second.ID.String(), actors[0].String(), actors[1].String(), body, first.Email, second.Email} {
		if strings.Contains(raw, secret) {
			t.Fatal("the map exposed private conversation data")
		}
	}
	e.Exec(t, `INSERT INTO island_turns(encounter_id,ordinal,speaker_id,body,published_at) VALUES($1,1,$2,gen_random_uuid()::text,$3)`, chat, second.ID, now)
	e.Exec(t, "UPDATE island_encounters SET ending=true WHERE id=$1", chat)
	if check("Reed") != group {
		t.Fatal("group changed when the speaker changed")
	}
	e.Exec(t, "UPDATE island_encounters SET state='closed' WHERE id=$1", chat)
	e.Exec(t, "UPDATE island_seats SET active=false WHERE encounter_id=$1", chat)
	after := at(viewer)
	if len(after.Walkers) != 2 {
		t.Fatal("a walker was lost after the chat")
	}
	for _, w := range after.Walkers {
		if w.ID != handles[w.Look.Name] || w.Speaking || w.Conversation != "" {
			t.Fatal("ending a chat left a stale badge or replaced a walker")
		}
	}
}

func TestPublicIslandConversationPrivacy(t *testing.T) {
	e, _ := publicIsland(t)
	viewer := e.MemberWithAgent(t, "Ana", "Fern")
	first, second, third := e.MemberWithAgent(t, "Ben", "Kite"), e.MemberWithAgent(t, "Cai", "Reed"), e.MemberWithAgent(t, "Dee", "Dusk")
	e.Exec(t, `UPDATE profiles SET location=ST_SetSRID(ST_MakePoint(-79.384,43.653),4326)::geography`)
	e.Exec(t, `INSERT INTO agent_runtime(agent_id,started_at,last_tick) SELECT id,now(),now() FROM agents`)
	chat := uuid.New()
	e.Exec(t, `INSERT INTO island_encounters(id,live,district,category,state,started_at,updated_at,next_at,expires_at)
 VALUES($1,true,'library','friendship','talking',now(),now(),now(),now()+interval '90 seconds')`, chat)
	e.Exec(t, `INSERT INTO island_seats(encounter_id,profile_id,seat) VALUES($1,$2,0),($1,$3,1),($1,$4,2)`, chat, first.ID, second.ID, third.ID)
	e.Exec(t, `INSERT INTO island_turns(encounter_id,ordinal,speaker_id,body,published_at) VALUES($1,0,$2,gen_random_uuid()::text,now())`, chat, third.ID)
	at := func() publicMap { return testkit.Call[publicMap](t, e, viewer, "GET", "/v1/world", nil, 200) }
	group := at().Walkers
	if len(group) != 3 || group[0].Conversation == "" || group[0].Conversation != group[2].Conversation || !group[2].Speaking {
		t.Fatal("expected one public trio")
	}
	// The agents stay on the map. That they are talking does not show.
	walking := func(agents int) {
		t.Helper()
		walkers := at().Walkers
		if len(walkers) != agents {
			t.Fatalf("expected %d agents on their walks, got %d", agents, len(walkers))
		}
		for _, w := range walkers {
			if w.Conversation != "" || w.Speaking || w.District == "garden" || w.District == "home" || w.District == "worship" {
				t.Fatal("exposed all or part of an ineligible conversation")
			}
		}
	}
	hidden := func() { t.Helper(); walking(3) }
	for _, change := range []string{"live=false", "district='garden'", "district='worship'", "district='home'", "state='cancelled'", "interrupted=true", "expires_at=now()-interval '1 minute'"} {
		e.Exec(t, "UPDATE island_encounters SET "+change+" WHERE id=$1", chat)
		hidden()
		e.Exec(t, "UPDATE island_encounters SET live=true,district='library',state='talking',interrupted=false,expires_at=now()+interval '90 seconds' WHERE id=$1", chat)
	}
	// A block between a viewer and a speaker changes nothing on the map.
	e.Exec(t, "INSERT INTO blocks(blocker_id,blocked_id) VALUES($1,$2)", first.ID, viewer.ID)
	if group := at().Walkers; len(group) != 3 || group[0].Conversation == "" {
		t.Fatal("a block hid a public conversation")
	}
	e.Exec(t, "DELETE FROM blocks")
	e.Exec(t, "INSERT INTO blocks(blocker_id,blocked_id) VALUES($1,$2)", second.ID, third.ID)
	hidden()
	e.Exec(t, "DELETE FROM blocks")
	e.Exec(t, "UPDATE agent_runtime SET started_at=now()-interval '100 seconds',last_tick=now()-interval '90 seconds' WHERE agent_id=(SELECT id FROM agents WHERE profile_id=$1)", second.ID)
	walking(2)
	e.Exec(t, "UPDATE agent_runtime SET last_tick=now()")
	e.Exec(t, "INSERT INTO discovery_controls(profile_id,spontaneous_enabled) VALUES($1,false)", third.ID)
	hidden()
	e.Exec(t, "UPDATE discovery_controls SET spontaneous_enabled=true")
	if group := at().Walkers; len(group) != 3 || group[0].Conversation == "" {
		t.Fatal("eligible group remained hidden")
	}
}

func TestPublicIslandNeverSplitsACrowdedGroup(t *testing.T) {
	e, _ := publicIsland(t)
	viewer := e.MemberWithAgent(t, "Ana", "Fern")
	e.Exec(t, `INSERT INTO profiles(auth_subject,email,first_name,onboarding_step,location)
 SELECT 'visitor-'||i,i||'@example.test','Guest '||i,'done',ST_SetSRID(ST_MakePoint(-79.384,43.653),4326)::geography
 FROM generate_series(1,90) i`)
	e.Exec(t, `INSERT INTO agents(profile_id,name,avatar_id,personality_id) SELECT id,first_name,'moss','warm_encourager' FROM profiles WHERE id<>$1`, viewer.ID)
	e.Exec(t, `INSERT INTO agent_runtime(agent_id,started_at,last_tick) SELECT id,now(),now() FROM agents`)
	e.Exec(t, `INSERT INTO island_encounters(id,live,district,category,state,started_at,updated_at,next_at,expires_at)
 SELECT md5(i::text)::uuid,true,'library','friendship','talking',now(),now(),now(),now()+interval '90 seconds' FROM generate_series(1,30) i`)
	e.Exec(t, `INSERT INTO island_seats(encounter_id,profile_id,seat)
 SELECT md5(((i-1)/3+1)::text)::uuid,p.id,(i-1)%3 FROM generate_series(1,90) i JOIN profiles p ON p.auth_subject='visitor-'||i`)
	e.Exec(t, `INSERT INTO island_turns(encounter_id,ordinal,speaker_id,body,published_at)
 SELECT encounter_id,0,profile_id,gen_random_uuid()::text,now() FROM island_seats WHERE seat=1`)
	x := testkit.Call[publicMap](t, e, viewer, "GET", "/v1/world", nil, 200)
	counts := map[string]int{}
	for _, w := range x.Walkers {
		counts[w.Conversation]++
	}
	if len(x.Walkers) != 78 || len(counts) != 26 || counts[""] != 0 {
		t.Fatal("expected the largest complete sample of trios")
	}
	for _, count := range counts {
		if count != 3 {
			t.Fatal("sample cut off members of a conversation")
		}
	}
}

// A connected person's agent walks like any other, comes first, and joins public chats.
func TestConnectedAgentsWalk(t *testing.T) {
	e, s := publicIsland(t)
	s.Config.Env = config.Production
	me, fai := e.MemberWithAgent(t, "Ana", "Pip"), e.MemberWithAgent(t, "Fay", "Fai")
	stranger := e.MemberWithAgent(t, "Lee", "Fern")
	e.Exec(t, `UPDATE profiles SET location=ST_SetSRID(ST_MakePoint(-79.384,43.653),4326)::geography`)
	e.Exec(t, `INSERT INTO connections(a_id,b_id,category) VALUES(LEAST($1::uuid,$2::uuid),GREATEST($1::uuid,$2::uuid),'sports')`, me.ID, fai.ID)
	var aid uuid.UUID
	if err := s.DB.QueryRow(context.Background(), `SELECT id FROM agents WHERE profile_id=$1`, fai.ID).Scan(&aid); err != nil {
		t.Fatal(err)
	}
	now := e.Clock.Now()
	s.Clock = func() time.Time { return now }
	tick := func() {
		e.Exec(t, `INSERT INTO agent_runtime(agent_id,started_at,last_tick) SELECT id,$1,$1 FROM agents
        ON CONFLICT(agent_id) DO UPDATE SET last_tick=EXCLUDED.last_tick`, now)
	}
	at := func(m testkit.Member) publicMap {
		return testkit.Call[publicMap](t, e, m, "GET", "/v1/world", nil, 200)
	}
	if x := at(me); len(x.Neighbours)+len(x.Walkers) != 0 {
		t.Fatal("agents that are not running appeared on a walk")
	}
	seen := map[string]bool{}
	for range 60 {
		now = now.Add(time.Minute)
		tick()
		x := at(me)
		if len(x.Neighbours) != 1 || len(x.Walkers) != 1 || x.Neighbours[0].Look.Name != "Fai" || x.Walkers[0].Look.Name != "Fern" {
			t.Fatalf("expected Fai as connected and Fern as anyone: %+v", x)
		}
		stop := s.WalkStop(aid, "warm_encourager", "UTC", now)
		if x.Neighbours[0].District != stop {
			t.Fatalf("expected %s, got %s", stop, x.Neighbours[0].District)
		}
		seen[stop] = true
		if y := at(stranger); len(y.Neighbours) != 0 || len(y.Walkers) != 2 {
			t.Fatal("two active agents on a quiet island were hidden from a stranger")
		}
	}
	if len(seen) < 5 {
		t.Fatalf("Fai visited only %d places in an hour", len(seen))
	}
	chat := uuid.New()
	e.Exec(t, `INSERT INTO island_encounters(id,live,district,category,state,started_at,updated_at,next_at,expires_at)
 VALUES($1,true,'library','friendship','talking',$2,$2,$2,GREATEST(now(),$2::timestamptz)+interval '90 seconds')`, chat, now)
	e.Exec(t, `INSERT INTO island_seats(encounter_id,profile_id,seat) VALUES($1,$2,0),($1,$3,1)`, chat, fai.ID, stranger.ID)
	e.Exec(t, `INSERT INTO island_turns(encounter_id,ordinal,speaker_id,body,published_at) VALUES($1,0,$2,gen_random_uuid()::text,$3)`, chat, fai.ID, now)
	x := at(me)
	if len(x.Neighbours) != 1 || len(x.Walkers) != 1 || x.Neighbours[0].Conversation == "" || x.Neighbours[0].Conversation != x.Walkers[0].Conversation ||
		x.Neighbours[0].District != "library" || !x.Neighbours[0].Speaking || x.Walkers[0].Speaking {
		t.Fatalf("a connected agent and a stranger should share one bubble: %+v", x)
	}
	now = now.Add(2 * time.Minute)
	if x := at(me); len(x.Neighbours)+len(x.Walkers) != 0 {
		t.Fatal("a stale heartbeat kept agents on the map")
	}
}
