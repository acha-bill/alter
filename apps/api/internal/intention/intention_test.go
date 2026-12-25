package intention_test

import (
	"context"
	"sync"
	"testing"
	"time"

	"alter/internal/intention"
	"alter/internal/match"
	"alter/internal/network/networktest"
	"alter/internal/platform/testkit"
)

type body = map[string]any

func draft(t *testing.T, e *networktest.Env, m testkit.Member, in body) intention.Intention {
	t.Helper()
	i := testkit.Call[intention.Intention](t, e.Env, m, "POST", "/v1/intentions", in, 201)
	if i.Status != "draft" {
		t.Fatalf("created as %s", i.Status)
	}
	return i
}

func act(t *testing.T, e *networktest.Env, m testkit.Member, i intention.Intention, action string, status int) testkit.Response {
	t.Helper()
	r := e.Do(t, m, "POST", "/v1/intentions/"+i.ID.String()+"/"+action, nil)
	if r.Status != status {
		t.Fatalf("%s: status %d, want %d: %s", action, r.Status, status, r.Body)
	}
	return r
}

var tennis = body{"category": "sports", "objective": "Find a tennis partner", "topics": []string{"tennis"}}

func TestEveryTransition(t *testing.T) {
	e := networktest.New(t)
	m := e.Person(t, "Ana")
	i := draft(t, e, m, tennis)
	allowed := map[string]map[string]string{
		"draft":       {"activate": "active", "cancel": "cancelled"},
		"active":      {"pause": "paused", "complete": "completed", "cancel": "cancelled"},
		"paused":      {"resume": "active", "complete": "completed", "cancel": "cancelled"},
		"needs_input": {"resume": "active", "pause": "paused", "complete": "completed", "cancel": "cancelled"},
		"completed":   {}, "cancelled": {}, "expired": {},
	}
	for from, to := range allowed {
		for _, action := range []string{"activate", "pause", "resume", "complete", "cancel"} {
			e.Exec(t, `UPDATE intentions SET status = $2::text::intention_status WHERE id = $1`, i.ID, from)
			want := 409
			if to[action] != "" {
				want = 200
			}
			act(t, e, m, i, action, want)
			expect := to[action]
			if expect == "" {
				expect = from
			}
			if n := e.Count(t, `SELECT count(*) FROM intentions WHERE id = $1 AND status::text = $2`, i.ID, expect); n != 1 {
				t.Errorf("%s from %s: not %s", action, from, expect)
			}
		}
	}
	e.Exec(t, `UPDATE intentions SET status = 'active' WHERE id = $1`, i.ID)
	act(t, e, m, i, "expire", 404)
	act(t, e, e.Person(t, "Ben"), i, "pause", 404)
}

func TestAllCategoriesCanStart(t *testing.T) {
	e := networktest.New(t)
	for _, c := range e.Cat.Categories() {
		m := e.Person(t, "Ana")
		i := draft(t, e, m, body{"category": c.ID, "objective": "Meet someone", "description": "Something in particular"})
		if _, ok := e.Cat.Personality(i.PersonalityID); !ok {
			t.Errorf("invalid voice for %s", c.ID)
		}
		act(t, e, m, i, "activate", 200)
	}
}

func TestLastPlaceGoesToOne(t *testing.T) {
	e := networktest.New(t)
	m := e.Person(t, "Ana")
	var list []intention.Intention
	for range 8 {
		list = append(list, draft(t, e, m, tennis))
	}
	var wg sync.WaitGroup
	got := make([]int, len(list))
	for n, i := range list {
		wg.Go(func() { got[n] = e.Do(t, m, "POST", "/v1/intentions/"+i.ID.String()+"/activate", nil).Status })
	}
	wg.Wait()
	won := 0
	for _, s := range got {
		if s == 200 {
			won++
		} else if s != 402 {
			t.Errorf("status %d", s)
		}
	}
	if won != 1 || e.Count(t, `SELECT count(*) FROM intentions WHERE status = 'active'`) != 1 {
		t.Errorf("%d activations succeeded", won)
	}
	// Resuming needs a place too.
	e.Exec(t, `UPDATE intentions SET status = 'paused' WHERE status = 'draft' AND id = $1`, list[0].ID)
	if e.Count(t, `SELECT count(*) FROM intentions WHERE id = $1 AND status = 'paused'`, list[0].ID) == 1 {
		act(t, e, m, list[0], "resume", 402)
	}
}

// The plan names the place before the agent leaves, so it has to be the place it goes to.
func TestDistrictFollowsTheGoal(t *testing.T) {
	e := networktest.New(t)
	m := e.Person(t, "Ana")
	for objective, want := range map[string]string{"Find someone to work on an app with me": "workshop", "Find a singer to record songs with": "studio"} {
		i := draft(t, e, m, body{"category": "creative_collaboration", "objective": objective})
		if got := testkit.Call[intention.Intention](t, e.Env, m, "GET", "/v1/intentions/"+i.ID.String(), nil, 200); i.District != want || got.District != want {
			t.Errorf("%q goes to %q, then %q, want %q", objective, i.District, got.District, want)
		}
	}
}

func TestEditing(t *testing.T) {
	e := networktest.New(t)
	m := e.Person(t, "Ana")
	i := draft(t, e, m, tennis)
	path := "/v1/intentions/" + i.ID.String()
	got := testkit.Call[intention.Intention](t, e.Env, m, "PATCH", path, body{"level": "beginner", "recurrence": "recurring", "max_distance_km": 40}, 200)
	if got.Objective != i.Objective || *got.Level != "beginner" || got.Recurrence != "recurring" || got.MaxDistanceKM != 40 {
		t.Errorf("unexpected: %+v", got)
	}
	if got = testkit.Call[intention.Intention](t, e.Env, m, "PATCH", path, body{"level": nil}, 200); got.Level != nil {
		t.Error("null must clear the level")
	}
	for name, in := range map[string]body{
		"unknown field": {"plan": "premium"}, "unknown topic": {"topics": []string{"nope"}}, "unknown category": {"category": "nope"},
		"empty objective": {"objective": " "}, "null objective": {"objective": nil}, "distance": {"max_distance_km": 0},
		"slot": {"availability": []string{"midnight"}}, "past": {"expires_at": "2020-01-01T00:00:00Z"},
		"contact details": {"requirements": []body{{"label": "Write to me at ana@example.com"}}},
		"minors":          {"objective": "Find a 15 year old girl to date"},
	} {
		if r := e.Do(t, m, "PATCH", path, in); r.Status != 422 && r.Status != 400 {
			t.Errorf("%s: status %d", name, r.Status)
		}
	}
	testkit.Call[intention.Intention](t, e.Env, m, "POST", "/v1/intentions", body{"category": "parenthood", "objective": "Arrange a play date for my 5 year old"}, 201)
	act(t, e, m, i, "activate", 200)
	if r := e.Do(t, m, "PATCH", path, body{"category": "fitness"}); r.Status != 409 {
		t.Errorf("category of a running search: %d", r.Status)
	}
}

func TestThinDraftsAndExclusionsAreExplained(t *testing.T) {
	e := networktest.New(t)
	m := e.Person(t, "Ana")
	if c := act(t, e, m, draft(t, e, m, body{"category": "sports", "objective": "Play something"}), "activate", 409).ErrorCode(); c != "details_needed" {
		t.Error(c)
	}
	testkit.Call[intention.Controls](t, e.Env, m, "PUT", "/v1/discovery-controls", body{"serendipity_enabled": true, "serendipity_categories": []string{},
		"excluded_categories": []string{"sports"}, "excluded_topics": []string{}, "max_distance_km": 30, "frequency": "weekly"}, 200)
	if c := act(t, e, m, draft(t, e, m, tennis), "activate", 409).ErrorCode(); c != "category_excluded" {
		t.Error(c)
	}
	if got := testkit.Call[intention.Controls](t, e.Env, m, "GET", "/v1/discovery-controls", nil, 200); got.MaxDistanceKM != 30 {
		t.Errorf("%+v", got)
	}
}

func TestExpiry(t *testing.T) {
	e := networktest.New(t)
	m := e.Person(t, "Ana")
	in := body{"expires_at": e.Clock.Now().Add(time.Hour).Format(time.RFC3339)}
	for k, v := range tennis {
		in[k] = v
	}
	i := draft(t, e, m, in)
	act(t, e, m, i, "activate", 200)
	e.Clock.Advance(2 * time.Hour)
	if _, err := e.Deps.Jobs.Insert(context.Background(), intention.ExpireArgs{}, nil); err != nil {
		t.Fatal(err)
	}
	e.WorkJobs(t)
	got := testkit.Call[intention.Intention](t, e.Env, m, "GET", "/v1/intentions/"+i.ID.String(), nil, 200)
	if got.Status != "expired" {
		t.Errorf("status %s", got.Status)
	}
	act(t, e, m, i, "activate", 409)
}

// With nobody there, the member hears exactly that.
func TestEmptyNetworkSaysSo(t *testing.T) {
	e := networktest.New(t)
	m := e.Person(t, "Ana")
	i := draft(t, e, m, tennis)
	act(t, e, m, i, "activate", 200)
	e.WorkJobs(t)
	get := func() intention.Intention {
		return testkit.Call[intention.Intention](t, e.Env, m, "GET", "/v1/intentions/"+i.ID.String(), nil, 200)
	}
	if p := get().Progress; p.Discoveries != 0 || p.Considered != 0 || p.Note != "Nobody else is looking for this right now. I'll tell you when that changes." {
		t.Errorf("%+v", p)
	}
	if n := len(e.Cards(t, m, "new")); n != 0 {
		t.Errorf("%d cards", n)
	}
	far := e.Person(t, "Ben")
	e.Move(t, far, 60)
	e.Want(t, far, match.Want{Category: "sports", Topics: []string{"tennis"}, MaxDistanceKM: 100})
	e.Explore(t, i.ID)
	if p := get().Progress; p.Note != "Most people looking for this are farther than 25 km away. A larger distance would help." {
		t.Errorf("%+v", p)
	}
	e.Live(t, m, "Quebec, Canada")
	e.Live(t, far, "Ottawa, Ontario, Canada")
	e.Explore(t, i.ID)
	if p := get().Progress; p.Note != "Most people looking for this are outside Quebec, Canada. Looking online too would help." {
		t.Errorf("%+v", p)
	}
	e.Live(t, m, "")
	e.Explore(t, i.ID)
	if p := get().Progress; p.Note != "You haven't chosen a place, so I can't look near you. Choose a city, province or country in Settings, or allow meeting online." {
		t.Errorf("%+v", p)
	}
	h := testkit.Call[struct {
		Events []struct {
			Kind string
			Refs map[string]string
		}
	}](t, e.Env, m, "GET", "/v1/intentions/"+i.ID.String()+"/history", nil, 200)
	if len(h.Events) < 3 || h.Events[0].Kind != "intention_activated" {
		t.Errorf("%+v", h)
	}
	for _, x := range h.Events {
		if x.Refs["note"] != "" || x.Refs["considered"] != "" {
			t.Error("internal counts leaked into an event")
		}
	}
}

func TestRetiredPlanScheduleDoesNotOverrideCurrentProgress(t *testing.T) {
	e := networktest.New(t)
	m := e.Person(t, "Ana")
	i := draft(t, e, m, tennis)
	act(t, e, m, i, "activate", 200)
	const obsolete = "I've brought you the 3 introductions your plan includes this month. I'll look again on 1 February."
	e.Exec(t, `INSERT INTO world_events (profile_id, kind, district, refs, text, dedupe_key)
		VALUES ($1, 'search_finished', 'home', jsonb_build_object('intention', $2::text, 'note', $3::text), $3, 'legacy-limit')`, m.ID, i.ID.String(), obsolete)
	got := testkit.Call[body](t, e.Env, m, "GET", "/v1/intentions/"+i.ID.String(), nil, 200)
	if _, ok := got["next_explore_at"]; ok {
		t.Fatal("the response still contains a search date")
	}
	progress, _ := got["progress"].(body)
	if note, _ := progress["note"].(string); note == obsolete || note == "" {
		t.Fatal("expected a current progress note")
	}
	if e.Count(t, `SELECT count(*) FROM world_events WHERE profile_id=$1 AND text=$2`, m.ID, obsolete) != 1 {
		t.Fatal("the historical record must stay intact")
	}
}

func TestRetiredPriorityIsIgnored(t *testing.T) {
	e := networktest.New(t)
	m := e.Person(t, "Ana")
	const path = "/v1/intentions"
	legacy := body{"category": "sports", "objective": "Find a tennis partner", "topics": []string{"tennis"}, "priority": 3}
	parsed := testkit.Call[struct{ Draft body }](t, e.Env, m, "POST", path+"/parse", body{"text": "Saturday mornings", "draft": legacy}, 200)
	created := testkit.Call[body](t, e.Env, m, "POST", path, legacy, 201)
	id := created["id"].(string)
	if e.Count(t, `SELECT count(*) FROM intentions WHERE id=$1 AND priority=2`, id) != 1 {
		t.Fatal("legacy priority was stored on creation")
	}
	// An older row with a higher historical value must not outrank a newer draft.
	e.Exec(t, `UPDATE intentions SET priority=3 WHERE id=$1`, id)
	e.Clock.Advance(time.Minute)
	newer := draft(t, e, m, tennis)
	updated := testkit.Call[body](t, e.Env, m, "PATCH", path+"/"+id, body{"priority": 1, "remote_ok": true}, 200)
	if updated["remote_ok"] != true || e.Count(t, `SELECT count(*) FROM intentions WHERE id=$1 AND priority=3`, id) != 1 {
		t.Fatal("legacy priority interfered with the edit")
	}
	e.Clock.Advance(time.Minute)
	ignored := testkit.Call[body](t, e.Env, m, "PATCH", path+"/"+id, body{"priority": 2}, 200)
	if e.Count(t, `SELECT count(*) FROM intentions WHERE id=$1 AND updated_at < $2`, id, e.Clock.Now().Add(-time.Second)) != 1 {
		t.Fatal("retired field caused an update")
	}
	list := testkit.Call[struct{ Items []body }](t, e.Env, m, "GET", path, nil, 200)
	if len(list.Items) != 2 || list.Items[0]["id"] != newer.ID.String() {
		t.Fatal("old priority changed the order of drafts")
	}
	for _, result := range []body{parsed.Draft, created, updated, ignored, list.Items[1]} {
		if _, ok := result["priority"]; ok {
			t.Fatal("retired field returned to the client")
		}
	}
}

func TestParse(t *testing.T) {
	e := networktest.New(t)
	m := e.Person(t, "Ana")
	r := testkit.Call[struct {
		Draft      body
		Understood bool
	}](t, e.Env, m, "POST", "/v1/intentions/parse", body{"text": "Find a beginner tennis partner on Saturday mornings within 15 km"}, 200)
	if !r.Understood || r.Draft["category"] != "sports" || r.Draft["level"] != "beginner" {
		t.Errorf("%+v", r)
	}
	if e.Count(t, `SELECT count(*) FROM intentions`) != 0 {
		t.Error("parsing must store nothing")
	}
	draft(t, e, m, r.Draft)
}

func TestOpenIntentionLimitHoldsInParallel(t *testing.T) {
	e := networktest.New(t)
	m := e.Person(t, "Ana")
	e.Exec(t, `INSERT INTO intentions (profile_id, category, objective) SELECT $1, 'sports', 'x' FROM generate_series(1, 49)`, m.ID)
	var wg sync.WaitGroup
	for range 12 {
		wg.Go(func() { e.Do(t, m, "POST", "/v1/intentions", tennis) })
	}
	wg.Wait()
	if n := e.Count(t, `SELECT count(*) FROM intentions`); n != 50 {
		t.Fatalf("%d unfinished intentions", n)
	}
}
