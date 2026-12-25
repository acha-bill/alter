// Package networktest builds the whole introduction flow on a real database, with
// the real privacy, plan, notice and chat packages behind it.
package networktest

import (
	"context"
	"log/slog"
	"os"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"alter/internal/agentchat"
	"alter/internal/analytics"
	"alter/internal/catalog"
	"alter/internal/chat"
	"alter/internal/discovery"
	"alter/internal/entitlement"
	"alter/internal/goallink"
	"alter/internal/intention"
	"alter/internal/llm"
	"alter/internal/match"
	"alter/internal/memory"
	"alter/internal/network"
	"alter/internal/notify"
	"alter/internal/peopletest"
	"alter/internal/plan"
	"alter/internal/platform/db"
	"alter/internal/platform/testkit"
	"alter/internal/profile"
	"alter/internal/world"
)

// Env is testkit.Env with the packages this area is made of.
type Env struct {
	*testkit.Env
	Cat       *catalog.Catalog
	Engine    llm.Engine
	Rules     *llm.Rules
	People    *profile.Service
	Memories  *memory.Service
	Plans     *entitlement.Service
	Events    *analytics.Service
	Notes     *notify.Service
	Chats     *chat.Service
	Network   *network.Service
	Discovery *discovery.Service
	Intention *intention.Service
}

// New builds an Env that uses the engine without a model.
func New(t testing.TB) *Env { return build(t, nil, nil) }

// WithEngine is New with another language engine.
func WithEngine(t testing.TB, engine llm.Engine) *Env { return build(t, engine, nil) }

// WithLog is New with the packages logging to log.
func WithLog(t testing.TB, log *slog.Logger) *Env { return build(t, nil, log) }

func build(t testing.TB, engine llm.Engine, log *slog.Logger) *Env {
	t.Helper()
	cat, err := catalog.Load()
	if err != nil {
		t.Fatal(err)
	}
	words, err := llm.FromCatalog(cat)
	if err != nil {
		t.Fatal(err)
	}
	rules := llm.NewRules(words)
	if engine == nil {
		engine = rules
	}
	e := &Env{Env: testkit.New(t), Cat: cat, Engine: engine, Rules: rules}
	if log != nil {
		e.Deps.Log = log
	}
	d := e.Deps
	policy, err := entitlement.PolicyFrom(os.Getenv)
	if err != nil {
		t.Fatal(err)
	}
	e.People, e.Plans, e.Events, e.Notes = profile.New(d), entitlement.NewWithPolicy(d, policy), analytics.New(d), notify.New(d)
	e.Notes.Mailer = &peopletest.Mailbox{}
	e.Memories = memory.New(d, e.People)
	e.Chats = chat.New(d, e.People, e.Events)
	e.Network = network.New(d, cat, engine, rules, e.Memories, e.Plans, e.Notes, e.Events)
	e.Memories.Decided = e.Network.Queue
	e.Discovery = discovery.New(d, cat, e.Network, e.People, e.Chats, e.Plans, e.Memories, e.Notes, e.Events)
	e.Intention = intention.New(d, cat, engine, rules, e.Network, e.Discovery, e.Plans, e.Events)
	plans := plan.New(d, cat, e.Chats, e.Notes, e.Memories, engine, e.Events)
	island := world.New(d, cat, e.People)
	e.Network.Island = island
	e.Use(e.People, e.Memories, e.Notes, e.Chats, e.Network, e.Discovery, e.Intention, plans, island,
		goallink.New(d, cat, rules, e.Intention, e.Network, e.Plans, e.Events),
		agentchat.New(d, engine, e.Memories, e.Intention, e.Discovery, plans, e.Plans, e.Events, island))
	return e
}

// Toronto is where Person puts people.
const Toronto = "SRID=4326;POINT(-79.38 43.65)"

// Person is a finished member with an agent, in Toronto.
func (e *Env) Person(t testing.TB, name string) testkit.Member {
	t.Helper()
	m := e.MemberWithAgent(t, name, name+"bot")
	e.Exec(t, `UPDATE profiles SET location = $2::geography, area_label = 'Toronto', languages = '{en}' WHERE id = $1`, m.ID, Toronto)
	return m
}

// Move puts a member km kilometres north of Toronto.
func (e *Env) Move(t testing.TB, m testkit.Member, km float64) {
	t.Helper()
	e.Exec(t, `UPDATE profiles SET location = ST_Project($2::geography, $3::float8, 0::float8) WHERE id = $1`, m.ID, Toronto, km*1000)
}

// Live sets a member's place the way Settings does. An empty label forgets it.
func (e *Env) Live(t testing.TB, m testkit.Member, label string) {
	t.Helper()
	testkit.Call[profile.Me](t, e.Env, m, "PATCH", "/v1/me", map[string]string{"area_label": label}, 200)
}

// Fact stores a memory the way the product does.
func (e *Env) Fact(t testing.TB, m testkit.Member, visibility, key, body string) uuid.UUID {
	t.Helper()
	category := map[string]string{"interest": "interests", "background": "background", "experience": "experiences", "preference": "preferences",
		"identity": "identity", "objective": "objectives", "relationship": "relationships", "boundary": "boundaries"}[before(key)]
	var id uuid.UUID
	e.Tx(t, func(tx pgx.Tx) error {
		var err error
		id, err = e.Memories.Remember(context.Background(), tx, m.ID, memory.NewFact{Category: category, Key: key, Body: body,
			Visibility: visibility, Source: memory.FromManual})
		return err
	})
	return id
}

func before(key string) string {
	for i := range key {
		if key[i] == '.' {
			return key[:i]
		}
	}
	return key
}

// Tx runs fn in a transaction and fails the test on an error.
func (e *Env) Tx(t testing.TB, fn func(tx pgx.Tx) error) {
	t.Helper()
	if err := db.Tx(context.Background(), e.Deps.DB, fn); err != nil {
		t.Fatal(err)
	}
}

// Want is an active intention with sensible defaults for whatever is empty.
func (e *Env) Want(t testing.TB, m testkit.Member, w match.Want) uuid.UUID {
	t.Helper()
	if w.Objective == "" {
		w.Objective = "Find someone"
	}
	if w.MaxDistanceKM == 0 {
		w.MaxDistanceKM = 25
	}
	terms := func(ts []match.Term) []match.Term {
		if ts == nil {
			return []match.Term{}
		}
		return ts
	}
	list := func(xs []string) []string {
		if xs == nil {
			return []string{}
		}
		return xs
	}
	var level *string
	if w.Level != "" {
		level = &w.Level
	}
	id, now := uuid.New(), e.Clock.Now()
	if w.MatchQuestions == nil {
		w.MatchQuestions = []match.Question{}
	}
	e.Exec(t, `INSERT INTO intentions (id, profile_id, category, objective, description, topics, level, remote_ok, max_distance_km, availability,
			requirements, preferences, exclusions, status, activated_at, created_at, personality_id, match_questions)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, 'active', $14, $14,$15,$16)`,
		id, m.ID, w.Category, w.Objective, w.Description, list(w.Topics), level, w.RemoteOK, w.MaxDistanceKM, list(w.Availability),
		terms(w.Requirements), terms(w.Preferences), terms(w.Exclusions), now, w.PersonalityID, w.MatchQuestions)
	return id
}

// Explore searches for an intention and runs everything that follows.
func (e *Env) Explore(t testing.TB, intention uuid.UUID) {
	t.Helper()
	e.Tx(t, func(tx pgx.Tx) error { return e.Network.Explore(context.Background(), tx, intention) })
	e.WorkJobs(t)
}

// Count runs a counting query.
func (e *Env) Count(t testing.TB, sql string, args ...any) int {
	t.Helper()
	var n int
	if err := e.Deps.DB.QueryRow(context.Background(), sql, args...).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// Cards are a member's discoveries on one tab.
func (e *Env) Cards(t testing.TB, m testkit.Member, view string) []discovery.Summary {
	t.Helper()
	return testkit.Call[discovery.Page](t, e.Env, m, "GET", "/v1/discoveries?view="+view, nil, 200).Items
}
