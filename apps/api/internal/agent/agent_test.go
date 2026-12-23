package agent_test

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"alter/internal/agent"
	"alter/internal/catalog"
	"alter/internal/memory"
	"alter/internal/personality"
	"alter/internal/platform/db"
	"alter/internal/platform/testkit"
	"alter/internal/profile"
	"alter/internal/world"
)

type fixture struct {
	*testkit.Env
	catalog *catalog.Catalog
	mem     *memory.Service
	mu      sync.Mutex
	plan    string
}

func setup(t *testing.T) *fixture {
	t.Helper()
	e := testkit.New(t)
	c, err := catalog.Load()
	if err != nil {
		t.Fatal(err)
	}
	f := &fixture{Env: e, catalog: c, plan: "free", mem: memory.New(e.Deps, profile.New(e.Deps))}
	s := agent.New(e.Deps, c, f.mem)
	s.Plan = func(context.Context, db.Querier, uuid.UUID) (string, error) {
		f.mu.Lock()
		defer f.mu.Unlock()
		return f.plan, nil
	}
	s.Record = func(ctx context.Context, tx pgx.Tx, id uuid.UUID, kind, text, dedupe string) error {
		return world.Record(ctx, tx, id, world.Event{Kind: kind, Text: text, Dedupe: dedupe})
	}
	e.Use(s, f.mem)
	return f
}

func scalar[T any](t *testing.T, f *fixture, sql string, args ...any) T {
	t.Helper()
	var v T
	if err := f.Deps.DB.QueryRow(context.Background(), sql, args...).Scan(&v); err != nil {
		t.Fatal(err)
	}
	return v
}

func TestCatalogIsPublicAndHidesScoring(t *testing.T) {
	t.Parallel()
	f := setup(t)
	res := f.DoToken(t, "", "GET", "/v1/catalog", nil)
	if res.Status != 200 || strings.Contains(string(res.Body), "weights") {
		t.Fatal(res.Status)
	}
	type item struct {
		ID, Notice  string
		Accessories []struct {
			ID      string
			Premium bool
		}
	}
	got := testkit.Call[struct{ Personalities, Avatars, Categories, Districts []item }](t, f.Env, testkit.Member{}, "GET", "/v1/catalog", nil, 200)
	if len(got.Personalities) != 12 || len(got.Avatars) != 12 || len(got.Categories) != 16 || len(got.Districts) != 45 {
		t.Fatalf("%d %d %d %d", len(got.Personalities), len(got.Avatars), len(got.Categories), len(got.Districts))
	}
	for _, a := range got.Avatars {
		premium := 0
		for _, x := range a.Accessories {
			if x.Premium {
				premium++
			}
		}
		if premium != 1 || len(a.Accessories) != 4 {
			t.Errorf("%s: %d of %d accessories are premium", a.ID, premium, len(a.Accessories))
		}
	}
	for _, c := range got.Categories {
		if c.ID == "dating" && c.Notice == "" {
			t.Error("dating has no notice")
		}
	}
}

func TestPersonalityCheck(t *testing.T) {
	t.Parallel()
	f := setup(t)
	maya, noah := f.Member(t, "Maya"), f.Member(t, "Noah")
	if res := f.Do(t, maya, "GET", "/v1/personality", nil); res.Status != 404 {
		t.Fatal(res.Status)
	}
	answers := []personality.Answer{}
	for {
		n := testkit.Call[personality.Next](t, f.Env, maya, "POST", "/v1/personality/next", map[string]any{"answers": answers}, 200)
		if n.Question == nil {
			break
		}
		choice := n.Question.Choices[0].ID
		answers = append(answers, personality.Answer{Question: n.Question.ID, Choice: &choice})
	}
	if len(answers) < 8 {
		t.Fatal(len(answers))
	}
	v := testkit.Call[personality.View](t, f.Env, maya, "PUT", "/v1/personality", map[string]any{"answers": answers}, 200)
	if !v.EnoughInformation || v.Edited || len(v.Recommendations) != 3 {
		t.Fatalf("%+v", v)
	}
	levels := `SELECT string_agg(DISTINCT visibility::text || ' ' || certainty, ', ') FROM memories WHERE profile_id = $1`
	if got := scalar[string](t, f, levels, maya.ID); got != "matching inferred, shareable inferred" {
		t.Fatal(got)
	}
	if res := f.Do(t, noah, "GET", "/v1/personality", nil); res.Status != 404 {
		t.Fatal("another member's result is visible")
	}

	// Editing and restoring the description.
	summary := func() string {
		return scalar[string](t, f, `SELECT body || '/' || certainty || '/' || visibility FROM memories WHERE key = 'personality.summary'`)
	}
	edited := testkit.Call[personality.View](t, f.Env, maya, "PATCH", "/v1/personality", `{"summary":"I like quiet mornings."}`, 200)
	if !edited.Edited || edited.Summary != "I like quiet mornings." || summary() != "I like quiet mornings./confirmed/shareable" {
		t.Fatalf("%+v %s", edited, summary())
	}
	// An explicit privacy choice survives both edits and the original description.
	f.Exec(t, `UPDATE memories SET visibility = 'private' WHERE key = 'personality.summary'`)
	restored := testkit.Call[personality.View](t, f.Env, maya, "PATCH", "/v1/personality", `{"summary":null}`, 200)
	if restored.Edited || restored.Summary != v.Summary || summary() != v.Summary+"/inferred/private" {
		t.Fatalf("%+v %s", restored, summary())
	}

	// A corrected leaning survives a second check, which may skip everything.
	f.Exec(t, `UPDATE memories SET body = 'corrected', certainty = 'confirmed' WHERE key = 'personality.novelty'`)
	none := testkit.Call[personality.View](t, f.Env, maya, "PUT", "/v1/personality", `{"answers":[]}`, 200)
	if none.EnoughInformation {
		t.Fatal("traits were invented from no answers")
	}
	if got := scalar[string](t, f, `SELECT string_agg(body, ',') FROM memories`); got != "corrected" {
		t.Fatal(got)
	}
	for _, bad := range []string{`{"answers":[{"question":"nope","choice":null}]}`} {
		for _, c := range [][2]string{{"PUT", "/v1/personality"}, {"POST", "/v1/personality/next"}} {
			if res := f.Do(t, maya, c[0], c[1], bad); res.Status != 422 {
				t.Errorf("%s %s: %d", c[0], c[1], res.Status)
			}
		}
	}
	f.Exec(t, `UPDATE personality_results SET bank_version = 0`)
	if res := f.Do(t, maya, "GET", "/v1/personality", nil); res.Status != 404 {
		t.Fatal("old answers were read with new questions")
	}
}

func TestAgentLook(t *testing.T) {
	t.Parallel()
	f := setup(t)
	maya, noah := f.Member(t, "Maya"), f.Member(t, "Noah")
	if res := f.Do(t, maya, "GET", "/v1/agent", nil); res.Status != 404 {
		t.Fatal(res.Status)
	}
	save := func(extra string) testkit.Response {
		return f.Do(t, maya, "PUT", "/v1/agent", `{"name":" Pip ","avatar_id":"moss","personality_id":"dry_wit"`+extra+`}`)
	}
	if res := save(`,"accent":"moss-lichen","autonomy":"selective"`); res.Status != 200 {
		t.Fatalf("%d %s", res.Status, res.Body)
	}
	a := testkit.Call[agent.Agent](t, f.Env, maya, "GET", "/v1/agent", nil, 200)
	if a.Name != "Pip" || a.Accent != "moss-lichen" || a.Accessory != "none" || a.Autonomy != "selective" || a.Paused {
		t.Fatalf("%+v", a)
	}
	for _, bad := range []string{`,"accent":"reed-ink"`, `,"accessory":"reed-spectacles"`, `,"home_theme":"<b>"`, `,"autonomy":"wild"`} {
		if res := save(bad); res.Status != 422 {
			t.Errorf("%s: %d", bad, res.Status)
		}
	}
	for _, name := range []string{"", "   ", strings.Repeat("x", 25)} {
		if res := f.Do(t, maya, "PUT", "/v1/agent", map[string]string{"name": name, "avatar_id": "moss", "personality_id": "dry_wit"}); res.Status != 422 {
			t.Errorf("name %q: %d", name, res.Status)
		}
	}
	if res := save(`,"accessory":"moss-rain-cape"`); res.Status != 402 || res.ErrorCode() != "premium_required" {
		t.Fatalf("%d %s", res.Status, res.Body)
	}
	f.mu.Lock()
	f.plan = "premium"
	f.mu.Unlock()
	if res := save(`,"accessory":"moss-rain-cape"`); res.Status != 200 {
		t.Fatalf("%d %s", res.Status, res.Body)
	}
	f.mu.Lock()
	f.plan = "free"
	f.mu.Unlock()
	if res := save(``); res.Status != 200 || !strings.Contains(string(res.Body), "moss-rain-cape") {
		t.Fatal("an item from Premium was lost after a downgrade")
	}
	// Another avatar starts plain and keeps what is not part of the look.
	b := testkit.Call[agent.Agent](t, f.Env, maya, "PUT", "/v1/agent", `{"name":"Pip","avatar_id":"reed","personality_id":"dry_wit"}`, 200)
	if b.ID != a.ID || b.Accent != "default" || b.Accessory != "none" || b.Autonomy != "selective" {
		t.Fatalf("%+v", b)
	}
	if res := f.Do(t, noah, "GET", "/v1/agent", nil); res.Status != 404 {
		t.Fatal("another member's agent is visible")
	}

	var wg sync.WaitGroup
	for i := range 8 {
		wg.Go(func() {
			if res := f.Do(t, noah, "PUT", "/v1/agent", map[string]string{"name": fmt.Sprint("Bo ", i), "avatar_id": "moss", "personality_id": "dry_wit"}); res.Status != 200 {
				t.Errorf("%d %s", res.Status, res.Body)
			}
		})
	}
	wg.Wait()
	if n := scalar[int](t, f, `SELECT count(*) FROM agents WHERE profile_id = $1`, noah.ID); n != 1 {
		t.Fatal(n)
	}
}

func TestPreviewIsMarkedAsAnExample(t *testing.T) {
	t.Parallel()
	f := setup(t)
	maya := f.Member(t, "Maya")
	seen := map[string]bool{}
	for _, p := range f.catalog.Personalities() {
		got := testkit.Call[struct{ Text string }](t, f.Env, maya, "POST", "/v1/agent/preview", map[string]string{"personality_id": p.ID, "name": "Pip"}, 200).Text
		if !strings.Contains(got, "Example: ") || !strings.Contains(got, "Pip") || seen[got] {
			t.Errorf("%s: %s", p.ID, got)
		}
		seen[got] = true
	}
	if res := f.Do(t, maya, "POST", "/v1/agent/preview", `{"personality_id":"x"}`); res.Status != 422 {
		t.Fatal(res.Status)
	}
}

func TestPauseStopsDisclosureAndTellsTheWorld(t *testing.T) {
	t.Parallel()
	f := setup(t)
	maya, noah := f.MemberWithAgent(t, "Maya", "Pip"), f.MemberWithAgent(t, "Noah", "Bo")
	f.Exec(t, `INSERT INTO memories (profile_id, category, key, body, visibility, source) VALUES ($1, 'interests', 'k', 'Chess', 'shareable', 'chat')`, maya.ID)
	shared := func() int {
		got, err := f.mem.Cleared(context.Background(), f.Deps.DB, maya.ID, noah.ID, uuid.Nil, "sports")
		if err != nil {
			t.Fatal(err)
		}
		return len(got.Shareable)
	}
	socket := f.Connect(t, maya)
	for _, step := range []struct {
		action string
		paused bool
		shared int
	}{{"pause", true, 0}, {"resume", false, 1}, {"pause", true, 0}} {
		a := testkit.Call[agent.Agent](t, f.Env, maya, "POST", "/v1/agent/"+step.action, nil, 200)
		if a.Paused != step.paused || shared() != step.shared {
			t.Fatalf("%s: %+v, %d shared", step.action, a, shared())
		}
		if x, y := socket.Next(t).Type, socket.Next(t).Type; x+y != "world.eventme.updated" {
			t.Fatal(x, y)
		}
		testkit.Call[agent.Agent](t, f.Env, maya, "POST", "/v1/agent/"+step.action, nil, 200) // repeated tap
		socket.Next(t)
	}
	if got := scalar[string](t, f, `SELECT string_agg(kind, ',' ORDER BY seq) FROM world_events`); got != "paused,resumed,paused" {
		t.Fatal(got)
	}
	if res := f.Do(t, noah, "POST", "/v1/agent/resume", nil); res.Status != 200 || !scalar[bool](t, f, `SELECT paused_at IS NOT NULL FROM agents WHERE profile_id = $1`, maya.ID) {
		t.Fatal("one member changed another's agent")
	}
}
