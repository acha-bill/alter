// Package peopletest assembles the people packages for their tests, with the
// real services behind them.
package peopletest

import (
	"context"
	"sync"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"alter/internal/analytics"
	"alter/internal/catalog"
	"alter/internal/chat"
	"alter/internal/connection"
	"alter/internal/group"
	"alter/internal/llm"
	"alter/internal/memory"
	"alter/internal/network"
	"alter/internal/notify"
	"alter/internal/plan"
	"alter/internal/platform"
	"alter/internal/platform/db"
	"alter/internal/platform/testkit"
	"alter/internal/profile"
	"alter/internal/safety"
)

// Env is a testkit environment with every people package registered.
type Env struct {
	*testkit.Env
	Chat   *chat.Service
	Group  *group.Service
	Notify *notify.Service
	Safety *safety.Service
	Plan   *plan.Service
	Mail   *Mailbox
	Engine *Engine
}

func New(t testing.TB) *Env {
	t.Helper()
	e := testkit.New(t)
	cat, err := catalog.Load()
	if err != nil {
		t.Fatal(err)
	}
	engine, err := llm.New(e.Deps, cat, func(string) string { return "" })
	if err != nil {
		t.Fatal(err)
	}
	people, events, spy := profile.New(e.Deps), analytics.New(e.Deps), &Engine{Engine: engine}
	v := &Env{Env: e, Mail: &Mailbox{}, Engine: spy, Notify: notify.New(e.Deps)}
	v.Notify.Mailer = v.Mail
	v.Chat = chat.New(e.Deps, people, events)
	v.Group = group.New(e.Deps, cat, people, v.Chat, v.Notify, events)
	v.Plan = plan.New(e.Deps, cat, v.Chat, v.Notify, memory.New(e.Deps, people), spy, events)
	v.Safety = safety.New(e.Deps, v.Chat, v.Notify, events)
	e.Use(v.Notify, v.Chat, v.Group, v.Plan, v.Safety, connection.New(e.Deps, people, v.Chat, network.EndContact))
	return v
}

// SeedBlock recreates the state of an existing block for privacy regressions.
// New blocks cannot be created through the member API.
func (e *Env) SeedBlock(t testing.TB, a, b testkit.Member) {
	t.Helper()
	ctx := t.Context()
	if err := db.Tx(ctx, e.Deps.DB, func(tx pgx.Tx) error {
		if err := chat.LockContact(ctx, tx, a.ID, b.ID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO blocks (blocker_id, blocked_id, created_at) VALUES ($1, $2, $3)`, a.ID, b.ID, e.Clock.Now()); err != nil {
			return err
		}
		if err := network.EndContact(ctx, tx, a.ID, b.ID); err != nil {
			return err
		}
		if err := e.Chat.CloseBetween(ctx, tx, a.ID, b.ID); err != nil {
			return err
		}
		if err := e.Group.Separate(ctx, tx, a.ID, b.ID); err != nil {
			return err
		}
		return e.Notify.ForgetBetween(ctx, tx, a.ID, b.ID)
	}); err != nil {
		t.Errorf("seed existing block: %v", err)
	}
}

// Connect introduces two members as an accepted introduction does.
func (e *Env) Introduce(t testing.TB, a, b testkit.Member, category string) (connection, conversation uuid.UUID) {
	t.Helper()
	ctx := context.Background()
	e.Tx(t, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, `INSERT INTO connections (a_id, b_id, category, created_at)
			VALUES (LEAST($1::uuid, $2::uuid), GREATEST($1::uuid, $2::uuid), $3, $4) RETURNING id`, a.ID, b.ID, category, e.Clock.Now()).Scan(&connection); err != nil {
			return err
		}
		var err error
		conversation, err = e.Chat.OpenDirect(ctx, tx, connection, a.ID, b.ID, "You both like tennis.")
		return err
	})
	return connection, conversation
}

// Discover gives a a discovery about b and returns the discovery id.
func (e *Env) Discover(t testing.TB, a, b testkit.Member, category string) (discovery uuid.UUID) {
	t.Helper()
	ctx := context.Background()
	e.Tx(t, func(tx pgx.Tx) error {
		var investigation uuid.UUID
		if err := tx.QueryRow(ctx, `INSERT INTO investigations (category, seeker_id, candidate_id, pair_key, state)
			VALUES ($3, $1, $2, gen_random_uuid()::text, 'ready') RETURNING id`, a.ID, b.ID, category).Scan(&investigation); err != nil {
			return err
		}
		return tx.QueryRow(ctx, `INSERT INTO discoveries (profile_id, other_id, investigation_id, direction, headline, message)
			VALUES ($1, $2, $3, 'outgoing', 'h', 'm') RETURNING id`, a.ID, b.ID, investigation).Scan(&discovery)
	})
	return discovery
}

func (e *Env) Tx(t testing.TB, fn func(pgx.Tx) error) {
	t.Helper()
	if err := db.Tx(context.Background(), e.Deps.DB, fn); err != nil {
		t.Fatal(err)
	}
}

// Count reads one number.
func (e *Env) Count(t testing.TB, sql string, args ...any) (n int) {
	t.Helper()
	if err := e.Deps.DB.QueryRow(context.Background(), sql, args...).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// CaptureMail keeps integration tests with the full module list off the network.
func CaptureMail(t testing.TB, modules []platform.Module) *Mailbox {
	t.Helper()
	for _, module := range modules {
		if notices, ok := module.(*notify.Service); ok {
			box := &Mailbox{}
			notices.Mailer = box
			return box
		}
	}
	t.Fatal("missing notification service")
	return nil
}

// Mailbox records email instead of sending it.
type Mailbox struct {
	mu   sync.Mutex
	sent []notify.Email
	Fail error // returned instead of accepting
}

func (m *Mailbox) Send(_ context.Context, e notify.Email) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.Fail != nil {
		return "", m.Fail
	}
	m.sent = append(m.sent, e)
	return "test", nil
}

// Take returns and forgets what was sent.
func (m *Mailbox) Take() []notify.Email {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := m.sent
	m.sent = nil
	return out
}

// Engine records what the language engine was given.
type Engine struct {
	llm.Engine
	Last llm.ActivityInput
}

func (e *Engine) SuggestActivities(ctx context.Context, in llm.ActivityInput) ([]llm.ActivitySuggestion, error) {
	e.Last = in
	return e.Engine.SuggestActivities(ctx, in)
}

// Until reads events until one has the type, and returns everything it read.
func Until(t testing.TB, s *testkit.Socket, eventType string) []testkit.Event {
	t.Helper()
	var seen []testkit.Event
	for {
		ev := s.Next(t)
		seen = append(seen, ev)
		if ev.Type == eventType {
			return seen
		}
	}
}

// Drain returns the events already on their way to a member. Events keep their
// order, so everything published before the marker arrives before it.
func (e *Env) Drain(t testing.TB, m testkit.Member, s *testkit.Socket) []testkit.Event {
	t.Helper()
	if err := e.Deps.Realtime.Publish(context.Background(), e.Deps.DB, m.ID, "world.event", nil); err != nil {
		t.Fatal(err)
	}
	seen := Until(t, s, "world.event")
	return seen[:len(seen)-1]
}

// Has reports whether an event of the type is in the list.
func Has(events []testkit.Event, eventType string) bool {
	for _, ev := range events {
		if ev.Type == eventType {
			return true
		}
	}
	return false
}

// RunJob runs a recurring job once, with everything else that is due.
func (e *Env) RunJob(t testing.TB, kind string) {
	t.Helper()
	if _, err := e.Deps.Jobs.Insert(context.Background(), named(kind), nil); err != nil {
		t.Fatal(err)
	}
	e.WorkJobs(t)
}

type named string

func (n named) Kind() string                 { return string(n) }
func (n named) MarshalJSON() ([]byte, error) { return []byte(`{}`), nil }
