// Package account exports everything stored about a member and erases it.
package account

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

// Service serves DELETE /v1/me and GET /v1/me/export.
type Service struct {
	platform.Deps
	http *http.Client

	// CloseBilling ends a subscription. It runs in the transaction that removes
	// the profile. Set by the app; optional.
	CloseBilling func(ctx context.Context, tx pgx.Tx, profile uuid.UUID) error
}

func New(d platform.Deps) *Service {
	return &Service{Deps: d, http: &http.Client{Timeout: 15 * time.Second}}
}

func (s *Service) Routes(r httpx.Router) {
	r.Handle("DELETE /v1/me", httpx.Handle(s.remove))
	r.Handle("GET /v1/me/export", httpx.Limit(httpx.Rate{Count: 10, Per: time.Hour}, httpx.Handle(s.export)))
}

func (s *Service) Workers(w *river.Workers) {
	river.AddWorker(w, river.WorkFunc(func(ctx context.Context, job *river.Job[eraseArgs]) error { return s.erase(ctx, job.Args) }))
	river.AddWorker(w, river.WorkFunc(func(ctx context.Context, job *river.Job[eraseFilesArgs]) error {
		return s.Files.DeleteOwner(ctx, job.Args.ProfileID)
	}))
	river.AddWorker(w, river.WorkFunc(func(ctx context.Context, _ *river.Job[sweepArgs]) error { return s.sweep(ctx) }))
}

func (s *Service) Schedules() []*river.PeriodicJob {
	return []*river.PeriodicJob{jobs.Every(time.Hour, sweepArgs{})}
}

// remove ends access and queues the erasure. From this commit every token is
// refused, open connections close and nobody can find the member.
func (s *Service) remove(ctx context.Context, r *http.Request) (any, error) {
	in, err := httpx.Decode[struct {
		Confirm string `json:"confirm"`
	}](r)
	if err != nil {
		return nil, err
	}
	if in.Confirm != "DELETE" {
		return nil, httpx.Invalid("Type DELETE to confirm. This cannot be undone.")
	}
	me := auth.Profile(ctx)
	err = db.Tx(ctx, s.DB, func(tx pgx.Tx) error {
		return s.RequestErasure(ctx, tx, me.ID, me.Subject)
	})
	if err != nil {
		return nil, err
	}
	return httpx.Accepted(nil), nil
}

// RequestErasure queues the same irreversible erasure for owner and staff actions.
// The caller authenticates and authorizes the request before opening the transaction.
func (s *Service) RequestErasure(ctx context.Context, tx pgx.Tx, id uuid.UUID, subject string) error {
	now := s.Clock()
	if _, err := tx.Exec(ctx, `SELECT 1 FROM profiles WHERE id = $1 FOR UPDATE`, id); err != nil {
		return err
	}
	tag, err := tx.Exec(ctx, `INSERT INTO account_deletions (auth_subject, requested_at) VALUES ($1, $2)
			ON CONFLICT (auth_subject) DO NOTHING`, subject, now)
	if err != nil || tag.RowsAffected() == 0 {
		return err // a second tap at the same moment: the first one does the work
	}
	if _, err := tx.Exec(ctx, `UPDATE profiles SET deleted_at = $2, discoverable = false, dating_opt_in_at = NULL,
			location = NULL WHERE id = $1`, id, now); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `UPDATE agents SET paused_at = COALESCE(paused_at, $2) WHERE profile_id = $1`, id, now); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM push_subscriptions WHERE profile_id = $1`, id); err != nil {
		return err
	}
	if err := s.Realtime.Disconnect(ctx, tx, id); err != nil {
		return err
	}
	return s.enqueue(ctx, tx, eraseArgs{ProfileID: id, Subject: subject})
}
