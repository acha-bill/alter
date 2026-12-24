package notify

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/riverqueue/river"
)

type welcomeArgs struct {
	ProfileID uuid.UUID `json:"profile_id"`
}

func (welcomeArgs) Kind() string { return "notify.welcome" }

// QueueWelcome runs in the transaction that first marks onboarding done. The
// profile transition prevents a later replay once River removes completed jobs.
func (s *Service) QueueWelcome(ctx context.Context, tx pgx.Tx, profile uuid.UUID) error {
	p, loc, err := s.emailSettings(ctx, tx, profile)
	if err != nil || !p.EmailEnabled {
		return err
	}
	_, err = s.Jobs.InsertTx(ctx, tx, welcomeArgs{profile}, &river.InsertOpts{
		ScheduledAt: p.afterQuiet(s.Clock(), loc), MaxAttempts: emailAttempts,
		UniqueOpts: river.UniqueOpts{ByArgs: true},
	})
	return err
}

func (s *Service) welcome(ctx context.Context, job *river.Job[welcomeArgs]) error {
	now := s.Clock()
	if s.Config.Email.Disabled || now.Sub(job.CreatedAt) >= emailMaxAge {
		return nil
	}
	r, err := s.recipient(ctx, s.DB, job.Args.ProfileID)
	if err != nil || !r.Active || !r.EmailEnabled {
		return err
	}
	if at := r.afterQuiet(now, zone(r.Timezone)); at.After(now) {
		return river.JobSnooze(at.Sub(now))
	}
	m, err := s.composeWelcome(r)
	if err != nil {
		return errors.New("could not render welcome email")
	}
	m.Key = "welcome/" + r.ID.String()
	_, err = s.Mailer.Send(ctx, m)
	if err == nil {
		return nil
	}
	var permanent Permanent
	if errors.As(err, &permanent) {
		return nil
	}
	// Never persist provider responses or message contents in River errors.
	return errors.New("could not send welcome email")
}
