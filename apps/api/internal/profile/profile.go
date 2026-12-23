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
	// Seen counts a visit, which GET /v1/me stands for. Optional.
	Seen func(ctx context.Context, q db.Querier, profile uuid.UUID) error
}

func New(d platform.Deps) *Service { return &Service{Deps: d} }

func (s *Service) Routes(r httpx.Router) {
	r.Handle("GET /v1/me", httpx.Handle(s.me))
	r.Handle("PATCH /v1/me", httpx.Handle(s.update))
	r.Handle("POST /v1/me/eligibility", httpx.Handle(s.confirmEligibility))
	r.Handle("POST /v1/me/onboarding", httpx.Handle(s.completeStep))
	r.Handle("POST /v1/me/photo", httpx.Limit(httpx.Rate{Count: 20, Per: time.Hour}, httpx.Handle(Adult(s.newPhoto))))
	r.Handle("PUT /v1/me/photo", httpx.Limit(httpx.Rate{Count: 20, Per: time.Hour}, httpx.Handle(Adult(s.confirmPhoto))))
	r.Handle("DELETE /v1/me/photo", httpx.Handle(s.deletePhoto))
}

func (s *Service) Workers(w *river.Workers) {
	river.AddWorker(w, river.WorkFunc(func(ctx context.Context, _ *river.Job[cleanFilesArgs]) error { return s.cleanFiles(ctx) }))
}

func (s *Service) Schedules() []*river.PeriodicJob {
	return []*river.PeriodicJob{jobs.Every(24*time.Hour, cleanFilesArgs{})}
}

var errAgeFirst = httpx.Error{Status: http.StatusForbidden, Code: "eligibility_required",
	Message: "Confirm your name and birth date first."}

// Adult wraps a handler that stores something about the member. Nothing is
// stored about anyone who has not confirmed that they are 18 or over.
func Adult(fn httpx.Func) httpx.Func {
	return func(ctx context.Context, r *http.Request) (any, error) {
		if auth.Profile(ctx).OnboardingStep == "eligibility" {
			return nil, errAgeFirst
		}
		return fn(ctx, r)
	}
}
