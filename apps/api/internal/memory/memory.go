// Package memory owns what an agent knows about its member and who else may
// learn it. Other packages use these methods of Service:
//
//	Remember, Forget  keep or drop one of the member's own facts
//	Cleared           the only way to read another member's facts
//	Ask               request permission for an ask-first fact
package memory

import (
	"context"
	"net/http"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/riverqueue/river"

	"alter/internal/platform"
	"alter/internal/platform/httpx"
	"alter/internal/platform/jobs"
	"alter/internal/profile"
)

// Service serves /v1/memories and /v1/disclosure.
type Service struct {
	platform.Deps
	people *profile.Service

	// Decided is called in the same transaction when a request is approved,
	// denied, revoked or expires, so that the waiting investigation can continue.
	// Set by the app; optional.
	Decided func(ctx context.Context, tx pgx.Tx, investigation uuid.UUID) error
}

func New(d platform.Deps, people *profile.Service) *Service { return &Service{Deps: d, people: people} }

func (s *Service) Routes(r httpx.Router) {
	adult := func(fn httpx.Func) http.Handler { return httpx.Handle(profile.Named(fn)) }
	r.Handle("GET /v1/memories", httpx.Handle(s.list))
	r.Handle("POST /v1/memories", adult(s.add))
	r.Handle("PATCH /v1/memories/{id}", adult(s.update))
	r.Handle("DELETE /v1/memories/{id}", httpx.Handle(s.remove))
	r.Handle("GET /v1/disclosure", httpx.Handle(s.disclosure))
	r.Handle("PUT /v1/disclosure", adult(s.saveDisclosure))
	r.Handle("GET /v1/disclosure/preview", httpx.Handle(s.preview))
	r.Handle("GET /v1/disclosure/requests", httpx.Handle(s.requests))
	r.Handle("POST /v1/disclosure/requests/{id}", adult(s.decide))
}

type expireArgs struct{}

func (expireArgs) Kind() string { return "memory.expire_requests" }

func (s *Service) Workers(w *river.Workers) {
	river.AddWorker(w, river.WorkFunc(func(ctx context.Context, _ *river.Job[expireArgs]) error {
		return s.expire(ctx)
	}))
}

func (s *Service) Schedules() []*river.PeriodicJob {
	return []*river.PeriodicJob{jobs.Every(15*time.Minute, expireArgs{})}
}
