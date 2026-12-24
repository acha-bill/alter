// Package profile owns the member's own details: eligibility, onboarding, photo,
// place and dating choice. Service.Person is the only view of one member that
// another member may receive.
package profile

import (
	"context"
	"net/http"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/riverqueue/river"

	"alter/internal/platform"
	"alter/internal/platform/auth"
	"alter/internal/platform/db"
	"alter/internal/platform/httpx"
	"alter/internal/platform/jobs"
)

// Service serves /v1/me. The app sets the functions that other packages provide.
type Service struct {
	platform.Deps

	// Plan returns "free" or "premium". Everyone is on "free" when it is nil.
	Plan func(ctx context.Context, q db.Querier, profile uuid.UUID) (string, error)
	// Note keeps a fact the member gave as a memory. An empty body forgets it.
	Note func(ctx context.Context, tx pgx.Tx, profile uuid.UUID, category, key, body string) error
	// Welcome queues the welcome email in the first completed setup transaction.
	Welcome func(ctx context.Context, tx pgx.Tx, profile uuid.UUID) error
	// Seen counts a visit, which GET /v1/me stands for. Optional.
	Seen func(ctx context.Context, q db.Querier, profile uuid.UUID) error
}

func New(d platform.Deps) *Service { return &Service{Deps: d} }

func (s *Service) Routes(r httpx.Router) {
	r.Public("GET /v1/places", http.HandlerFunc(placeDirectory))
	r.Handle("GET /v1/me", httpx.Handle(s.me))
	r.Handle("PATCH /v1/me", httpx.Handle(s.update))
	r.Handle("POST /v1/me/eligibility", httpx.Handle(s.confirmEligibility))
	r.Handle("POST /v1/me/onboarding", httpx.Handle(s.completeStep))
	r.Handle("POST /v1/me/photo", httpx.Limit(httpx.Rate{Count: 20, Per: time.Hour}, httpx.Handle(Named(s.newPhoto))))
	r.Handle("PUT /v1/me/photo", httpx.Limit(httpx.Rate{Count: 20, Per: time.Hour}, httpx.Handle(Named(s.confirmPhoto))))
	r.Handle("DELETE /v1/me/photo", httpx.Handle(s.deletePhoto))
}

func (s *Service) Workers(w *river.Workers) {
	river.AddWorker(w, river.WorkFunc(func(ctx context.Context, _ *river.Job[cleanFilesArgs]) error { return s.cleanFiles(ctx) }))
}

func (s *Service) Schedules() []*river.PeriodicJob {
	return []*river.PeriodicJob{jobs.Every(24*time.Hour, cleanFilesArgs{})}
}

var errNameFirst = httpx.Error{Status: http.StatusForbidden, Code: "eligibility_required",
	Message: "Enter your first name to continue."}

// Named requires the initial verified-email and first-name step.
func Named(fn httpx.Func) httpx.Func {
	return func(ctx context.Context, r *http.Request) (any, error) {
		if auth.Profile(ctx).OnboardingStep == "eligibility" {
			return nil, errNameFirst
		}
		return fn(ctx, r)
	}
}
