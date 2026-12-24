package agentstats

import (
	"context"
	"testing"
	"time"

	"alter/internal/platform/testkit"
)

func TestWorkerTimeWithoutSockets(t *testing.T) {
	e := testkit.New(t)
	s := New(e.Deps)
	e.Use(s)
	a := e.MemberWithAgent(t, "Ana", "Pip")
	b := e.MemberWithAgent(t, "Bo", "Rune")
	e.Exec(t, `UPDATE profiles SET suspended_at=now() WHERE id=$1`, b.ID)
	now := e.Clock.Now().UTC().Truncate(24 * time.Hour).Add(24*time.Hour - 10*time.Second)
	s.Clock = func() time.Time { return now }
	count := func(sql string) int {
		t.Helper()
		var n int
		if err := s.DB.QueryRow(context.Background(), sql).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	tick := func() {
		t.Helper()
		if err := s.Tick(context.Background()); err != nil {
			t.Fatal(err)
		}
	}
	get := func() report { return testkit.Call[report](t, e, a, "GET", "/v1/agent/stats?days=2", nil, 200) }
	tick()
	tick()
	if count("SELECT count(*) FROM agent_runtime") != 1 {
		t.Fatal("eligible agent must be running exactly once")
	}
	now = now.Add(20 * time.Second)
	tick()
	x := get()
	if !x.Running || x.Paused || len(x.Daily) != 2 || x.Daily[0].Counts["active_seconds"] != 10 || x.Daily[1].Counts["active_seconds"] != 10 {
		t.Fatal("wrong running status or UTC boundary")
	}
	now = now.Add(90 * time.Second)
	if get().Running {
		t.Fatal("worker outage counted as online")
	}
	tick()
	if get().Totals["active_seconds"] != 20 {
		t.Fatal("worker outage counted as activity")
	}
	e.Exec(t, `UPDATE agents SET paused_at=now() WHERE profile_id=$1`, a.ID)
	now = now.Add(time.Minute)
	tick()
	if x = get(); x.Running || !x.Paused || x.LastTick != nil {
		t.Fatal("paused agent kept a lease")
	}
	e.Exec(t, `UPDATE agents SET paused_at=NULL WHERE profile_id=$1`, a.ID)
	tick()
	now = now.Add(20 * time.Second)
	tick()
	if x = get(); !x.Running || x.Totals["active_seconds"] != 40 || x.Daily[1].Counts["active_seconds"] != 30 {
		t.Fatal("resume counted paused time")
	}
	e.Exec(t, `DELETE FROM agents WHERE profile_id=$1`, a.ID)
	if count("SELECT count(*) FROM agent_runtime")+count("SELECT count(*) FROM agent_counters") != 0 {
		t.Fatal("deleted agent left usage data")
	}
}

func TestAgentStatistics(t *testing.T) {
	e := testkit.New(t)
	e.Use(New(e.Deps))
	a := e.MemberWithAgent(t, "Ana", "Pip")
	b := e.MemberWithAgent(t, "Bo", "Rune")
	e.Exec(t, `INSERT INTO memories(profile_id,category,key,body,source) VALUES($1,'preferences','sample','old','chat')`, a.ID)
	e.Exec(t, `UPDATE memories SET body='new' WHERE profile_id=$1`, a.ID)
	e.Exec(t, `INSERT INTO agent_messages(profile_id,role,body,remember) VALUES($1,'human','x',true),($1,'agent','z',true),($1,'human','y',false)`, a.ID)
	e.Exec(t, `DELETE FROM agent_messages`)
	e.Exec(t, `INSERT INTO island_walks SELECT id,current_date,ARRAY['pier'] FROM agents WHERE profile_id=$1`, a.ID)
	e.Exec(t, `UPDATE island_walks SET stops=stops`)
	e.Exec(t, `UPDATE island_walks SET stops=ARRAY['cafe','pier']`)
	e.Exec(t, `INSERT INTO world_events(profile_id,kind,dedupe_key,created_at) VALUES($1,'search_started','one',now()-interval '40 days')`, a.ID)
	e.Exec(t, `INSERT INTO inference_usage(profile_id,purpose,model,input_tokens,output_tokens,cost_micros,ok)
		VALUES($1,'island_turn','test',5,10,4,true),($1,'island_turn','test',0,0,999,false)`, a.ID)
	e.Exec(t, `INSERT INTO island_encounters(live,district,category,state,started_at,updated_at,next_at,expires_at)
	SELECT live,'pier','friendship','closed',now(),now(),now(),now() FROM (VALUES(true),(false)) v(live)`)
	e.Exec(t, `INSERT INTO island_seats(encounter_id,profile_id,seat,active)
		SELECT id,p,n,false FROM island_encounters CROSS JOIN (VALUES($1::uuid,0),($2::uuid,1)) v(p,n)`, a.ID, b.ID)
	e.Exec(t, `INSERT INTO island_turns SELECT encounter_id,seat,profile_id,'test',now() FROM island_seats`)
	e.Exec(t, `UPDATE island_seats SET owner_question='test' WHERE profile_id=$1 AND encounter_id IN (SELECT id FROM island_encounters WHERE live)`, a.ID)
	get := func(m testkit.Member) report {
		return testkit.Call[report](t, e, m, "GET", "/v1/agent/stats?days=1&profile_id="+a.ID.String(), nil, 200)
	}
	if get(a).Current["pending_questions"] != 1 {
		t.Fatal("missing pending question")
	}
	e.Exec(t, `UPDATE island_seats SET owner_answer='dismiss' WHERE owner_question IS NOT NULL`)
	x := get(a)
	for k, n := range (counts{"memories_added": 1, "memories_from_chat": 1, "memories_revised": 1, "owner_messages": 1, "private_replies": 1, "public_stops": 2, "search_started": 1, "turns_received": 1, "turns_sent": 1, "chats_started": 1, "chats_initiated": 1, "chats_completed": 1, "questions_asked": 1, "questions_dismissed": 1}) {
		if x.Totals[k] != n {
			t.Errorf("%s count %d, expected %d", k, x.Totals[k], n)
		}
	}
	if len(x.Daily) != 1 || x.Daily[0].Counts["search_started"] != 0 || x.Current["agents_met"] != 1 || x.Current["memories"] != 1 || x.Current["pending_questions"] != 0 {
		t.Fatal("bad window or current counts")
	}
	for _, key := range []string{"model_requests", "model_successes", "input_tokens", "output_tokens", "model_cost_micros", "island_requests"} {
		for _, metrics := range []counts{x.Current, x.Totals, x.Daily[0].Counts} {
			if _, found := metrics[key]; found {
				t.Errorf("member stats exposed %s", key)
			}
		}
	}
	y := get(b)
	if y.Totals["memories_added"]+y.Totals["questions_asked"]+y.Totals["chats_initiated"] != 0 {
		t.Fatal("private metrics crossed accounts")
	}
	if e.Do(t, a, "GET", "/v1/agent/stats?days=366", nil).Status != 422 {
		t.Fatal("accepted invalid range")
	}
	if e.Do(t, e.Member(t, "Cam"), "GET", "/v1/agent/stats", nil).Status != 404 {
		t.Fatal("missing agent")
	}
}
