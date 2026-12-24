package seed_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"

	"alter/internal/app"
	"alter/internal/catalog"
	"alter/internal/peopletest"
	"alter/internal/platform/config"
	"alter/internal/platform/testkit"
	"alter/internal/seed"
)

type body = map[string]any

type item struct {
	ID             uuid.UUID
	Status         string
	NextStep       string     `json:"next_step"`
	ConversationID *uuid.UUID `json:"conversation_id"`
	Person         struct {
		FirstName string `json:"first_name"`
	}
}

type list struct{ Items []item }

// start is a development stack with every module and the test members.
func start(t *testing.T) (*testkit.Env, *seed.Service) {
	t.Helper()
	e := testkit.New(t)
	e.Deps.Config.Env, e.Deps.Config.SeedMembers, e.Deps.Config.SeedAutopilot = config.Development, true, true
	modules := app.Modules(e.Deps)
	peopletest.CaptureMail(t, modules)
	e.Use(modules...)
	s := modules[len(modules)-1].(*seed.Service)
	if err := s.Seed(context.Background()); err != nil {
		t.Fatal(err)
	}
	return e, s
}

func answer(t *testing.T, e *testkit.Env, s *seed.Service, wait time.Duration) {
	t.Helper()
	e.Clock.Advance(wait)
	if err := s.Answer(context.Background()); err != nil {
		t.Fatal(err)
	}
	e.WorkJobs(t)
}

func count(t *testing.T, e *testkit.Env, sql string, args ...any) (n int) {
	t.Helper()
	if err := e.Deps.DB.QueryRow(context.Background(), sql, args...).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// person is a real member in Toronto who starts one search.
func person(t *testing.T, e *testkit.Env, in body) testkit.Member {
	t.Helper()
	m := e.MemberWithAgent(t, "Ana", "Milo")
	e.Exec(t, `UPDATE profiles SET location = 'SRID=4326;POINT(-79.38 43.65)', area_label = 'Toronto', languages = '{en}', dating_opt_in_at = now() WHERE id = $1`, m.ID)
	i := testkit.Call[item](t, e, m, "POST", "/v1/intentions", in, 201)
	testkit.Call[any](t, e, m, "POST", "/v1/intentions/"+i.ID.String()+"/activate", nil, 200)
	e.WorkJobs(t)
	return m
}

func TestMembersAreValidAndLabelled(t *testing.T) {
	cat, err := catalog.Load()
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]int{}
	for _, p := range seed.Members() {
		_, avatar := cat.Avatar(p.Avatar)
		_, personality := cat.Personality(p.Personality)
		if !avatar || !personality {
			t.Errorf("%s: unknown avatar or personality", p.Name)
		}
		for _, x := range p.Topics {
			if _, ok := cat.Topic(x); !ok {
				t.Errorf("%s: unknown topic %s", p.Name, x)
			}
		}
		seen[p.Category]++
	}
	for _, c := range cat.Categories() {
		if seen[c.ID] == 0 {
			t.Errorf("nobody for %s", c.ID)
		}
	}
	e, s := start(t)
	if err := s.Seed(context.Background()); err != nil { // repeating adds nobody
		t.Fatal(err)
	}
	if n := count(t, e, `SELECT count(*) FROM profiles`); n != len(seed.Members()) || n != count(t, e, `SELECT count(*) FROM profiles WHERE synthetic`) {
		t.Errorf("%d profiles", n)
	}
	e.WorkJobs(t)
	if count(t, e, `SELECT count(*) FROM investigations`) != 0 {
		t.Error("test members must not meet each other")
	}
}

func TestOnlyInDevelopment(t *testing.T) {
	for _, env := range []string{config.Test, config.Staging, config.Production} {
		e := testkit.New(t)
		e.Deps.Config.Env, e.Deps.Config.SeedMembers, e.Deps.Config.SeedAutopilot = env, true, true
		s := seed.New(e.Deps, nil)
		if s.Seed(context.Background()) == nil || len(s.Schedules()) != 0 {
			t.Errorf("%s: test members are not refused", env)
		}
	}
	for url, want := range map[string]bool{"http://auth:9999": true, "http://localhost:8088/auth/v1": true, "https://abc.supabase.co/auth/v1": false, "https://auth.example.com": false} {
		if seed.LocalAuth(url) != want {
			t.Errorf("%s", url)
		}
	}
}

func TestOnePersonCanTryItAll(t *testing.T) {
	e, s := start(t)
	ana := person(t, e, body{"category": "sports", "objective": "Find a tennis partner", "topics": []string{"tennis"},
		"requirements": []body{{"label": "Owns a racket"}}})
	if n := len(testkit.Call[list](t, e, ana, "GET", "/v1/discoveries", nil, 200).Items); n != 0 {
		t.Fatalf("%d cards before Priya was asked", n)
	}
	answer(t, e, s, 5*time.Second) // too soon
	if count(t, e, `SELECT count(*) FROM disclosure_requests WHERE state = 'pending'`) != 1 {
		t.Fatal("no request, or answered at once")
	}
	answer(t, e, s, 30*time.Second)
	cards := testkit.Call[list](t, e, ana, "GET", "/v1/discoveries", nil, 200).Items
	if len(cards) != 1 || cards[0].Person.FirstName != "Priya" {
		t.Fatalf("%+v", cards)
	}
	path := "/v1/discoveries/" + cards[0].ID.String()
	testkit.Call[any](t, e, ana, "POST", path+"/accept", nil, 200)
	answer(t, e, s, 30*time.Second)
	d := testkit.Call[item](t, e, ana, "GET", path, nil, 200)
	if d.Status != "connected" || d.ConversationID == nil {
		t.Fatalf("%+v", d)
	}
	chat := "/v1/conversations/" + d.ConversationID.String()
	testkit.Call[any](t, e, ana, "POST", chat+"/messages", body{"client_id": uuid.New(), "body": "Hi Priya!"}, 201)
	for range 3 { // one answer to one message
		answer(t, e, s, 10*time.Second)
	}
	if n := count(t, e, `SELECT count(*) FROM messages`); n != 2 {
		t.Errorf("%d messages", n)
	}
	testkit.Call[any](t, e, ana, "POST", chat+"/activities", body{"title": "Tennis", "starts_at": e.Clock.Now().Add(48 * time.Hour)}, 201)
	answer(t, e, s, 30*time.Second)
	if count(t, e, `SELECT count(*) FROM activities WHERE state = 'confirmed'`) != 1 {
		t.Error("the plan was not agreed")
	}
	connection := testkit.Call[struct {
		Items []struct{ ID uuid.UUID }
	}](t, e, ana, "GET", "/v1/connections", nil, 200).Items[0].ID
	testkit.Call[any](t, e, ana, "POST", "/v1/groups", body{"name": "Doubles", "purpose": "Play doubles on weekends", "category": "sports", "cadence": "once",
		"target_size": 4, "invite_connection_ids": []uuid.UUID{connection}}, 201)
	answer(t, e, s, 30*time.Second)
	if count(t, e, `SELECT count(*) FROM group_members WHERE state = 'joined'`) != 2 {
		t.Error("the invitation was not answered")
	}
}

func TestSomebodySaysNo(t *testing.T) {
	e, s := start(t)
	ana := person(t, e, body{"category": "shared_activities", "objective": "Find someone for a pottery class", "topics": []string{"pottery"}})
	var wes *item
	for _, c := range testkit.Call[list](t, e, ana, "GET", "/v1/discoveries", nil, 200).Items {
		if c.Person.FirstName == "Wes" {
			wes = &c
		}
	}
	if wes == nil {
		t.Fatal("Wes was not found")
	}
	path := "/v1/discoveries/" + wes.ID.String()
	testkit.Call[any](t, e, ana, "POST", path+"/accept", nil, 200)
	answer(t, e, s, 30*time.Second)
	e.Clock.Advance(11 * time.Minute)
	e.WorkJobs(t)
	if d := testkit.Call[item](t, e, ana, "GET", path, nil, 200); d.Status != "closed" {
		t.Errorf("%+v", d)
	}
}

// A test member a person signs in as is found, and never answered for.
func TestPlayedMembersAreLeftAlone(t *testing.T) {
	e, s := start(t)
	e.Exec(t, `UPDATE profiles SET discoverable = false WHERE email <> 'alex@alter.test'`)
	e.Exec(t, `INSERT INTO intentions (profile_id, category, objective, topics, status, activated_at)
		SELECT id, 'sports', 'Find a tennis partner', '{tennis}', 'active', now() FROM profiles WHERE email = 'alex@alter.test'`)
	ana := person(t, e, body{"category": "sports", "objective": "Find a tennis partner", "topics": []string{"tennis"}})
	cards := testkit.Call[list](t, e, ana, "GET", "/v1/discoveries", nil, 200).Items
	if len(cards) != 1 {
		t.Fatalf("%d cards", len(cards))
	}
	testkit.Call[any](t, e, ana, "POST", "/v1/discoveries/"+cards[0].ID.String()+"/accept", nil, 200)
	answer(t, e, s, time.Minute)
	if count(t, e, `SELECT count(*) FROM connections`) != 0 {
		t.Error("the autopilot answered for a member somebody plays")
	}
}

// Every category finds somebody when a member asks for the obvious thing.
func TestEveryCategoryFindsSomebody(t *testing.T) {
	for _, in := range []body{
		{"category": "friendship", "objective": "Make friends for board games", "topics": []string{"board_games"}},
		{"category": "dating", "objective": "Meet someone who likes hiking", "topics": []string{"hiking"}},
		{"category": "professional_networking", "objective": "Meet product managers", "topics": []string{"product_management"}},
		{"category": "mentorship", "objective": "Find a product management mentor", "topics": []string{"product_management"}},
		{"category": "travel", "objective": "Visit Portugal and meet a local", "topics": []string{"portugal"}},
		{"category": "entertainment", "objective": "Find a cinema buddy", "topics": []string{"cinema"}},
		{"category": "community", "objective": "Meet Cameroonians nearby", "topics": []string{"cameroonian"}},
		{"category": "learning", "objective": "Find a study partner for data science", "topics": []string{"data_science"}, "remote_ok": true},
		{"category": "parenthood", "objective": "Meet parents of toddlers", "topics": []string{"toddlers"}},
		{"category": "creative_collaboration", "objective": "Find someone to write songs with", "topics": []string{"songwriting"}},
		{"category": "fitness", "objective": "Find a running partner", "topics": []string{"running"}},
		{"category": "volunteering", "objective": "Volunteer at a food bank with someone", "topics": []string{"food_banks"}},
		{"category": "general", "objective": "Find someone who knows old cars", "topics": []string{"cars"}},
	} {
		t.Run(in["category"].(string), func(t *testing.T) {
			t.Parallel()
			e, _ := start(t)
			ana := person(t, e, in)
			if len(testkit.Call[list](t, e, ana, "GET", "/v1/discoveries", nil, 200).Items) == 0 {
				t.Error("nobody was found")
			}
		})
	}
}
