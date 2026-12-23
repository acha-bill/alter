// Package plan owns what people do after they meet: activities, reminders,
// private suggestions from a member's agent and gentle follow-ups.
package plan

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/riverqueue/river"

	"alter/internal/catalog"
	"alter/internal/chat"
	"alter/internal/llm"
	"alter/internal/memory"
	"alter/internal/notify"
	"alter/internal/platform"
	"alter/internal/platform/db"
	"alter/internal/platform/httpx"
	"alter/internal/platform/jobs"
)

// Memories is the memory package.
type Memories interface {
	Remember(ctx context.Context, tx pgx.Tx, profile uuid.UUID, f memory.NewFact) (uuid.UUID, error)
	Forget(ctx context.Context, tx pgx.Tx, profile uuid.UUID, key string) error
	Cleared(ctx context.Context, q db.Querier, owner, recipient, investigation uuid.UUID, category string) (memory.Facts, error)
}

// Suggester is the part of llm.Engine used here.
type Suggester interface {
	SuggestActivities(ctx context.Context, in llm.ActivityInput) ([]llm.ActivitySuggestion, error)
}

type Service struct {
	platform.Deps
	catalog  *catalog.Catalog
	chat     *chat.Service
	notices  *notify.Service
	memories Memories
	engine   Suggester
	events   chat.Tracker
}

func New(d platform.Deps, c *catalog.Catalog, chats *chat.Service, notices *notify.Service, memories Memories, engine Suggester, events chat.Tracker) *Service {
	return &Service{d, c, chats, notices, memories, engine, events}
}

func (s *Service) Routes(r httpx.Router) {
	r.Handle("GET /v1/conversations/{id}/activities", httpx.Handle(s.list))
	r.Handle("POST /v1/conversations/{id}/activities", httpx.Limit(httpx.Rate{Count: 20, Per: time.Hour}, httpx.Handle(s.propose)))
	r.Handle("POST /v1/activities/{id}", httpx.Handle(s.respond))
	r.Handle("POST /v1/conversations/{id}/suggestions", httpx.Limit(httpx.Rate{Count: 20, Per: time.Hour}, httpx.Handle(s.suggest)))
	r.Handle("GET /v1/reminders", httpx.Handle(s.reminders))
	r.Handle("POST /v1/reminders", httpx.Handle(s.addReminder))
	r.Handle("DELETE /v1/reminders/{id}", httpx.Handle(s.deleteReminder))
}

func (s *Service) Workers(w *river.Workers) {
	river.AddWorker(w, river.WorkFunc(s.upcoming))
	river.AddWorker(w, river.WorkFunc(s.after))
	river.AddWorker(w, river.WorkFunc(s.remind))
	river.AddWorker(w, river.WorkFunc(s.followUp))
}

func (s *Service) Schedules() []*river.PeriodicJob {
	return []*river.PeriodicJob{jobs.Every(24*time.Hour, followUpArgs{})}
}

// agent is how a member's agent speaks to them.
type agent struct{ Name, Personality string }

func loadAgent(ctx context.Context, q db.Querier, profile uuid.UUID) (agent, error) {
	a := agent{}
	err := q.QueryRow(ctx, `SELECT COALESCE(a.name, 'Your agent'), COALESCE(a.personality_id, '')
		FROM profiles p LEFT JOIN agents a ON a.profile_id = p.id WHERE p.id = $1`, profile).Scan(&a.Name, &a.Personality)
	return a, err
}
