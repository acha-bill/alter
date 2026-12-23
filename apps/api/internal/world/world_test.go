package world_test

import (
	"fmt"
	"testing"
	"time"

	"alter/internal/agent"
	"alter/internal/catalog"
	"alter/internal/match"
	"alter/internal/network/networktest"
	"alter/internal/platform/config"
	"alter/internal/platform/testkit"
	"alter/internal/profile"
	"alter/internal/world"
)

type state struct {
	Activity struct {
		State, Text string
		District    *string
		IntentionID *string `json:"intention_id"`
		Partner     *struct{ Name string }
	}
	Neighbours []struct{ Look struct{ Name string } }
	Totals     struct {
		ExploringNow *int `json:"exploring_now"`
		OnlineNow    *int `json:"online_now"`
		TestOnline   *int `json:"test_online"`
	}
	LastSeq int64   `json:"last_seq"`
	Model   *string `json:"model"`
}

func TestOldStopsInReplay(t *testing.T) {
	e := networktest.New(t)
	member := e.Person(t, "Ana")
	e.Exec(t, `INSERT INTO world_events(profile_id,kind,district,dedupe_key) VALUES($1,'search_started','tennis','earlier')`, member.ID)
	type page struct{ Items []world.Entry }
	events := testkit.Call[page](t, e.Env, member, "GET", "/v1/world/events", nil, 200)
	if len(events.Items) != 1 || events.Items[0].District == nil || *events.Items[0].District != "gym" {
		t.Fatal("old events must replay at their current venue")
	}
	if e.Count(t, "SELECT count(*) FROM world_events WHERE district='tennis' AND profile_id=$1", member.ID) != 1 {
		t.Fatal("reading a replay changed the recorded destination")
	}
}

func TestWorldFollowsRealActivity(t *testing.T) {
	e := networktest.New(t)
	ana, ben, cy := e.Person(t, "Ana"), e.Person(t, "Ben"), e.Person(t, "Cy")
	at := func(m testkit.Member) state { return testkit.Call[state](t, e.Env, m, "GET", "/v1/world", nil, 200) }
	if s := at(ana); s.Model != nil || s.Activity.State != "exploring" || s.Activity.IntentionID != nil || s.LastSeq != 0 || len(s.Neighbours) != 0 {
		t.Errorf("%+v", s)
	}
	w := match.Want{Category: "sports", Topics: []string{"tennis"}, Requirements: []match.Term{{Label: "Owns a racket"}}}
	id := e.Want(t, ana, w)
	if s := at(ana); s.Activity.State != "exploring" || *s.Activity.District != "gym" {
		t.Errorf("%+v", s.Activity)
	}
	w.Requirements = nil
	e.Want(t, ben, w)
	e.Explore(t, id)
	if s := at(ana); s.Activity.State != "waiting" || s.Activity.Partner == nil || s.Activity.Partner.Name != "Benbot" {
		t.Errorf("%+v", s.Activity)
	}
	if s := at(cy); s.Activity.State != "exploring" || s.Activity.Partner != nil || s.Activity.IntentionID != nil || s.LastSeq != 0 || len(s.Neighbours) != 0 {
		t.Errorf("a bystander sees %+v", s)
	}
	e.Exec(t, `INSERT INTO connections (a_id, b_id, category) VALUES (LEAST($1::uuid, $2::uuid), GREATEST($1::uuid, $2::uuid), 'sports')`, ana.ID, cy.ID)
	if s := at(ana); len(s.Neighbours) != 1 || s.Neighbours[0].Look.Name != "Cybot" {
		t.Errorf("%+v", s.Neighbours)
	}
	e.Exec(t, `UPDATE agents SET paused_at = now() WHERE profile_id = $1`, ana.ID)
	if s := at(ana); s.Activity.State != "paused" || s.Activity.Partner != nil {
		t.Errorf("%+v", s.Activity)
	}

	type page struct {
		Items []struct {
			Seq  int64
			Refs map[string]string
		}
		LastSeq int64 `json:"last_seq"`
	}
	all := testkit.Call[page](t, e.Env, ana, "GET", "/v1/world/events", nil, 200)
	rest := testkit.Call[page](t, e.Env, ana, "GET", fmt.Sprintf("/v1/world/events?after=%d", all.Items[0].Seq), nil, 200)
	if len(rest.Items) != len(all.Items)-1 || rest.LastSeq != all.LastSeq {
		t.Errorf("%d then %d events", len(all.Items), len(rest.Items))
	}
}

// The live agent, replay and conversation history must all point to the same place.
func TestIslandSearches(t *testing.T) {
	e := networktest.New(t)
	for _, tc := range []struct{ category, topic, objective, district string }{
		{"community", "newcomers", "Meet newcomers", "market"},
		{"volunteering", "environment", "Help the environment", "greenhouse"},
		{"fitness", "running", "Find a running partner", "gym"},
		{"shared_activities", "kayaking", "Try kayaking", "beach"},
		{"sports", "basketball", "Play basketball nearby", "gym"},
		{"entertainment", "films", "Meet friends for a trip to the cinema", "theatre"},
	} {
		t.Run(tc.category, func(t *testing.T) {
			a, b := e.Person(t, "Ana"), e.Person(t, "Ben")
			w := match.Want{Category: tc.category, Topics: []string{tc.topic}, Objective: tc.objective}
			e.Want(t, b, w)
			id := e.Want(t, a, w)
			s := testkit.Call[state](t, e.Env, a, "GET", "/v1/world", nil, 200)
			if s.Activity.State != "exploring" || s.Activity.District == nil || *s.Activity.District != tc.district {
				t.Fatalf("expected live search in %s", tc.district)
			}
			e.Explore(t, id)
			type page struct{ Items []world.Entry }
			events := testkit.Call[page](t, e.Env, a, "GET", "/v1/world/events", nil, 200)
			found := false
			for _, event := range events.Items {
				if event.Kind == world.SearchStarted && event.Refs["intention"] == id.String() && event.District != nil && *event.District == tc.district {
					found = true
				}
			}
			if !found {
				t.Fatalf("expected replay in %s", tc.district)
			}
			talks := history(t, e, a)
			if len(talks) != 1 || talks[0].District != tc.district {
				t.Fatalf("expected conversation in %s", tc.district)
			}
		})
	}
}

func TestWalksYieldToWorkAndPause(t *testing.T) {
	e := networktest.New(t)
	e.Use(agent.New(e.Deps, e.Cat, e.Memories))
	m := e.Person(t, "Ana")
	at := func() state { return testkit.Call[state](t, e.Env, m, "GET", "/v1/world", nil, 200) }
	visited := map[string]bool{}
	for range 10 {
		s := at()
		if s.LastSeq != 0 || s.Activity.State != "exploring" || s.Activity.District == nil || s.Activity.IntentionID != nil || s.Activity.Partner != nil {
			t.Fatal("a solo walk appeared to start a search, encounter or replay")
		}
		place, ok := e.Cat.District(*s.Activity.District)
		if !ok || s.Activity.Text != "Anabot "+place.Activity+"." {
			t.Fatal("walk did not describe its actual stop")
		}
		visited[place.ID] = true
		e.Clock.Advance(time.Minute)
	}
	if len(visited) < 5 || e.Count(t, "SELECT count(*) FROM investigations") != 0 || e.Count(t, "SELECT count(*) FROM intentions") != 0 {
		t.Fatal("expected a varied walk without any social side effects")
	}
	w := match.Want{Category: "sports", Objective: "Find a tennis partner", Topics: []string{"tennis"}}
	id := e.Want(t, m, w)
	searching := func() bool {
		s := at()
		return s.Activity.District != nil && *s.Activity.District == "gym" && s.Activity.IntentionID != nil && *s.Activity.IntentionID == id.String()
	}
	if !searching() {
		t.Fatal("a new request did not interrupt the walk")
	}
	e.Clock.Advance(2 * time.Minute)
	if s := at(); s.Activity.District == nil || *s.Activity.District == "gym" || s.Activity.IntentionID != nil {
		t.Fatal("a short break should be distinct from a search")
	}
	e.Clock.Advance(time.Minute)
	if !searching() {
		t.Fatal("agent did not return to the request after a walk")
	}
	testkit.Call[any](t, e.Env, m, "POST", "/v1/agent/pause", nil, 200)
	e.Clock.Advance(time.Hour)
	if s := at(); s.Activity.State != "paused" || s.Activity.District == nil || *s.Activity.District != "home" {
		t.Fatal("a paused agent left home")
	}
	testkit.Call[any](t, e.Env, m, "POST", "/v1/agent/resume", nil, 200)
	if s := at(); s.Activity.State != "exploring" || s.Activity.IntentionID != nil {
		t.Fatal("an older search prevented the agent from resuming its walk")
	}
}

func TestConversationPlaceUsesOnlyOwnObjective(t *testing.T) {
	e := networktest.New(t)
	a, b := e.Person(t, "Ana"), e.Person(t, "Ben")
	w := match.Want{Category: "fitness", Topics: []string{"running"}}
	e.Want(t, b, w)
	w.Objective = "Find a running partner at the gym"
	w.Requirements = []match.Term{{Label: "Owns running shoes"}}
	e.Explore(t, e.Want(t, a, w))
	e.Clock.Advance(2 * time.Minute)
	s := testkit.Call[state](t, e.Env, a, "GET", "/v1/world", nil, 200)
	if s.Activity.State != "waiting" || s.Activity.District == nil || *s.Activity.District != "gym" {
		t.Fatal("an ongoing exchange should stay at its venue throughout a scheduled break")
	}
	if n := e.Count(t, `SELECT count(*) FROM world_events WHERE profile_id = $1 AND district = 'gym'
		AND kind IN ('search_started', 'candidate_found', 'investigation_started', 'waiting')`, a.ID); n != 4 {
		t.Fatal("replay should keep the same venue throughout a conversation")
	}
	mine, theirs := history(t, e, a), history(t, e, b)
	if len(mine) != 1 || mine[0].District != "gym" || len(theirs) != 1 || theirs[0].District != "trail" {
		t.Fatal("a conversation must not reveal the other person's private objective through its venue")
	}
}

func TestSmallCrowdsAreNotCounted(t *testing.T) {
	e := networktest.New(t)
	for i := range 12 {
		m := e.Person(t, fmt.Sprintf("M%d", i))
		c := "sports"
		if i >= 9 {
			c = "dating"
		}
		e.Want(t, m, match.Want{Category: c, Topics: []string{"tennis"}})
	}
	e.Exec(t, `UPDATE intentions SET last_explored_at = now()`)
	m := e.Person(t, "Ana")
	total := func() *int { return testkit.Call[state](t, e.Env, m, "GET", "/v1/world", nil, 200).Totals.ExploringNow }
	if n := total(); n != nil {
		t.Errorf("nine people and some dating were reported as %d", *n)
	}
	e.Exec(t, `UPDATE intentions SET category = 'sports'`)
	if n := total(); n == nil || *n != 12 {
		t.Errorf("%v", n)
	}
}

// Simulated members are labelled wherever their agent appears; real ones carry no label.
func TestSimulatedMembersAreLabelled(t *testing.T) {
	type raw struct {
		Activity   struct{ Partner map[string]any }
		Neighbours []struct{ Look map[string]any }
	}
	for _, simulated := range []bool{true, false} {
		e := networktest.New(t)
		ana, ben, cy := e.Person(t, "Ana"), e.Person(t, "Ben"), e.Person(t, "Cy")
		e.Exec(t, `UPDATE profiles SET synthetic = $1 WHERE id <> $2`, simulated, ana.ID)
		e.Want(t, ben, match.Want{Category: "sports", Topics: []string{"tennis"}})
		e.Explore(t, e.Want(t, ana, match.Want{Category: "sports", Topics: []string{"tennis"}, Requirements: []match.Term{{Label: "Owns a racket"}}}))
		e.Exec(t, `INSERT INTO connections (a_id, b_id, category) VALUES (LEAST($1::uuid, $2::uuid), GREATEST($1::uuid, $2::uuid), 'sports')`, ana.ID, cy.ID)
		s := testkit.Call[raw](t, e.Env, ana, "GET", "/v1/world", nil, 200)
		if s.Activity.Partner == nil || len(s.Neighbours) != 1 {
			t.Fatalf("%+v", s)
		}
		for where, look := range map[string]map[string]any{"partner": s.Activity.Partner, "neighbour": s.Neighbours[0].Look} {
			label, present := look["test_member"]
			if look["name"] == nil || present != simulated || simulated && label != true {
				t.Errorf("simulated %v, %s: %v", simulated, where, look)
			}
		}
	}
}

func TestWorldWithTwoHundredAgents(t *testing.T) {
	e := networktest.New(t)
	me := e.Person(t, "Ana")
	at := func() state { return testkit.Call[state](t, e.Env, me, "GET", "/v1/world", nil, 200) }
	e.Exec(t, `INSERT INTO profiles (auth_subject, email, first_name, onboarding_step, email_verified_at)
		SELECT 'member-' || i, i || '@example.test', 'Visitor ' || i, 'done', now() FROM generate_series(1, 200) i`)
	e.Exec(t, `INSERT INTO agents (profile_id, name, avatar_id, personality_id)
		SELECT id, first_name, 'moss', 'warm_encourager' FROM profiles WHERE id <> $1`, me.ID)
	e.Exec(t, `INSERT INTO connections (a_id, b_id, category, created_at)
		SELECT LEAST($1::uuid, id), GREATEST($1::uuid, id), 'sports', now() - substring(auth_subject from '[0-9]+$')::int * interval '1 minute'
		FROM profiles WHERE id <> $1`, me.ID)
	// Even 400 browser connections don't establish that the worker is running.
	e.Exec(t, `INSERT INTO realtime_presence (socket_id, profile_id, expires_at)
		SELECT gen_random_uuid(), id, now() + interval '1 minute' FROM profiles CROSS JOIN generate_series(1, 2) WHERE id <> $1`, me.ID)
	if at().Totals.OnlineNow != nil {
		t.Fatal("browser sessions were counted as active agents")
	}
	e.Exec(t, `INSERT INTO agent_runtime (agent_id, started_at, last_tick)
		SELECT id, now(), now() FROM agents WHERE profile_id <> $1`, me.ID)
	if s := at(); s.Totals.OnlineNow == nil || *s.Totals.OnlineNow != 200 || s.Totals.TestOnline != nil || len(s.Neighbours) != 60 {
		t.Fatalf("expected 200 online, 60 neighbours and no test count, got %+v and %d neighbours", s.Totals, len(s.Neighbours))
	}
	e.Exec(t, `INSERT INTO blocks (blocker_id, blocked_id) SELECT $1, id FROM profiles WHERE auth_subject = 'member-1'`, me.ID)
	e.Exec(t, `INSERT INTO blocks (blocker_id, blocked_id) SELECT id, $1 FROM profiles WHERE auth_subject = 'member-2'`, me.ID)
	e.Exec(t, `UPDATE profiles SET deleted_at = now() WHERE auth_subject = 'member-3'`)
	e.Exec(t, `UPDATE profiles SET suspended_at = now() WHERE auth_subject = 'member-4'`)
	e.Exec(t, `UPDATE profiles SET synthetic = true WHERE auth_subject = 'member-5'`)
	e.Exec(t, `UPDATE profiles SET discoverable = false WHERE auth_subject = 'member-6'`)
	e.Exec(t, `UPDATE profiles SET onboarding_step = 'agent' WHERE auth_subject = 'member-7'`)
	e.Exec(t, `UPDATE agents SET paused_at = now() WHERE name = 'Visitor 8'`)
	s := at()
	if n := s.Totals.OnlineNow; n == nil || *n != 192 {
		t.Fatal("online count did not exclude all eight ineligible profiles")
	}
	if len(s.Neighbours) != 60 || s.Neighbours[0].Look.Name != "Visitor 5" || s.Neighbours[59].Look.Name != "Visitor 64" {
		t.Fatal("visible neighbours should fill the map in recency order after filtering")
	}
	e.Exec(t, `DELETE FROM agent_runtime r USING agents a, profiles p WHERE a.id = r.agent_id AND p.id = a.profile_id
		AND p.auth_subject NOT IN (SELECT 'member-' || i FROM generate_series(11, 20) i)`)
	if n := at().Totals.OnlineNow; n == nil || *n != 10 {
		t.Fatal("ten visible profiles should meet the privacy floor")
	}
	e.Exec(t, `UPDATE agent_runtime SET started_at = now() - interval '3 minutes', last_tick = now() - interval '75 seconds'
		WHERE agent_id = (SELECT id FROM agents WHERE name = 'Visitor 11')`)
	if at().Totals.OnlineNow != nil {
		t.Fatal("nine eligible agents and one expired heartbeat should be hidden")
	}
}

func TestWorldPresenceInDevelopment(t *testing.T) {
	e := testkit.New(t)
	e.Deps.Config.Env = config.Development
	e.Deps.Config.OpenAI = config.OpenAI{APIKey: "unused-in-tests", Model: "test-model"}
	cat, err := catalog.Load()
	if err != nil {
		t.Fatal(err)
	}
	e.Use(world.New(e.Deps, cat, profile.New(e.Deps)))
	me := e.MemberWithAgent(t, "Ana", "Pip")
	sim := e.MemberWithAgent(t, "Ben", "Scout")
	e.Exec(t, `UPDATE profiles SET synthetic = true WHERE id = $1`, sim.ID)
	check := func(online, test int) {
		t.Helper()
		s := testkit.Call[state](t, e, me, "GET", "/v1/world", nil, 200)
		if s.Model == nil || *s.Model != "test-model" {
			t.Fatal("missing configured model")
		}
		n := s.Totals
		if n.OnlineNow == nil || *n.OnlineNow != online || n.TestOnline == nil || *n.TestOnline != test {
			t.Fatalf("expected %d online and %d active test agents", online, test)
		}
	}
	check(0, 0)
	e.Connect(t, me)
	e.Connect(t, me)
	e.Connect(t, sim)
	e.Connect(t, e.Member(t, "NoAgent"))
	check(0, 0)
	e.Exec(t, `INSERT INTO agent_runtime (agent_id, started_at, last_tick) SELECT id, now(), now() FROM agents`)
	check(2, 1)
	e.Exec(t, `UPDATE agents SET paused_at = now()`)
	check(0, 0)
	e.Exec(t, `UPDATE agents SET paused_at = NULL`)
	check(0, 0) // Resume needs a fresh tick from the worker.
	e.Exec(t, `INSERT INTO agent_runtime (agent_id, started_at, last_tick) SELECT id, now(), now() FROM agents`)
	e.Clock.Advance(65 * time.Second)
	check(2, 1)
	e.Clock.Advance(10 * time.Second)
	check(0, 0)
	e.Exec(t, `UPDATE agent_runtime SET last_tick = $1`, e.Clock.Now())
	check(2, 1)
}

// Browser presence ends on disconnect. Agent presence continues independently.
func TestWorldWithTwoHundredLiveSockets(t *testing.T) {
	if testing.Short() {
		t.Skip("opens 201 simultaneous WebSocket connections")
	}
	e := networktest.New(t)
	viewer := e.MemberWithAgent(t, "Sam", "Pip")
	sockets := []*testkit.Socket{e.Connect(t, viewer), e.Connect(t, viewer)}
	for i := 1; i < 200; i++ {
		sockets = append(sockets, e.Connect(t, e.MemberWithAgent(t, fmt.Sprintf("Member%d", i), "Fern")))
	}
	if e.Count(t, "SELECT count(*) FROM realtime_presence") != 201 || e.Count(t, "SELECT count(DISTINCT profile_id) FROM realtime_presence") != 200 {
		t.Fatal("expected 201 live sockets for 200 members")
	}
	e.Exec(t, `INSERT INTO agent_runtime (agent_id, started_at, last_tick) SELECT id, now(), now() FROM agents`)
	s := testkit.Call[state](t, e.Env, viewer, "GET", "/v1/world", nil, 200)
	if n := s.Totals.OnlineNow; n == nil || *n != 200 {
		t.Fatal("expected 200 unique agents with 201 live sockets")
	}
	if len(s.Neighbours) != 0 {
		t.Fatal("being online alone does not make a stranger a connection")
	}
	for _, socket := range sockets {
		socket.CloseNow()
	}
	for deadline := time.Now().Add(10 * time.Second); e.Count(t, "SELECT count(*) FROM realtime_presence") != 0; time.Sleep(20 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("socket presence remained after the clients disconnected")
		}
	}
	s = testkit.Call[state](t, e.Env, viewer, "GET", "/v1/world", nil, 200)
	if n := s.Totals.OnlineNow; n == nil || *n != 200 {
		t.Fatal("closing every browser removed running agents from the World")
	}
}
