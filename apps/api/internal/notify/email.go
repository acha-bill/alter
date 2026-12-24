package notify

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/riverqueue/river"

	"alter/internal/platform/db"
)

const (
	emailAttempts = 5
	emailMaxAge   = 3 * 24 * time.Hour // older news is not worth an email
	digestItems   = 20
)

type emailArgs struct {
	NotificationID uuid.UUID `json:"notification_id"`
}

func (emailArgs) Kind() string { return "notify.email" }

type digestArgs struct {
	ProfileID uuid.UUID `json:"profile_id"`
	Due       string    `json:"due"` // one summary per member and moment
}

func (digestArgs) Kind() string { return "notify.digest" }

// emailSettings returns disabled preferences if the member cannot receive email.
func (s *Service) emailSettings(ctx context.Context, tx pgx.Tx, profile uuid.UUID) (Preferences, *time.Location, error) {
	if s.Config.Email.Disabled {
		return Preferences{}, nil, nil
	}
	var tz string
	var needsPreferences bool
	err := tx.QueryRow(ctx, `
		SELECT p.timezone, np.profile_id IS NULL
		FROM profiles p LEFT JOIN notification_preferences np ON np.profile_id = p.id
		WHERE p.id = $1 AND NOT p.synthetic AND p.email_verified_at IS NOT NULL
			AND p.suspended_at IS NULL AND p.deleted_at IS NULL`, profile).Scan(&tz, &needsPreferences)
	if errors.Is(err, pgx.ErrNoRows) {
		return Preferences{}, nil, nil
	}
	if err != nil {
		return Preferences{}, nil, err
	}
	if needsPreferences {
		// The first email needs a stable unsubscribe token. A concurrent settings change wins.
		if _, err := tx.Exec(ctx, `INSERT INTO notification_preferences (profile_id) VALUES ($1)
			ON CONFLICT (profile_id) DO NOTHING`, profile); err != nil {
			return Preferences{}, nil, err
		}
	}
	p, err := loadPreferences(ctx, tx, profile)
	return p, zone(tz), err
}

func (s *Service) queueEmail(ctx context.Context, tx pgx.Tx, profile, id uuid.UUID, kind string, now time.Time) error {
	p, loc, err := s.emailSettings(ctx, tx, profile)
	if err != nil || !p.EmailEnabled || slices.Contains(p.MutedKinds, kind) {
		return err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO email_deliveries (notification_id, updated_at) VALUES ($1, $2)`, id, now); err != nil {
		return err
	}
	if p.EmailMode == "summary" {
		return s.queueDigest(ctx, tx, profile, p.nextDigest(now, loc))
	}
	_, err = s.Jobs.InsertTx(ctx, tx, emailArgs{id}, &river.InsertOpts{ScheduledAt: p.afterQuiet(now, loc), MaxAttempts: emailAttempts})
	return err
}

func (s *Service) queueDigest(ctx context.Context, tx pgx.Tx, profile uuid.UUID, at time.Time) error {
	_, err := s.Jobs.InsertTx(ctx, tx, digestArgs{profile, at.Format(time.RFC3339)}, &river.InsertOpts{
		ScheduledAt: at, MaxAttempts: emailAttempts, UniqueOpts: river.UniqueOpts{ByArgs: true}})
	return err
}

// pending is an unsent email with everything needed to decide whether to send it.
type pending struct {
	ID        uuid.UUID
	Kind      string
	Title     string
	Body      string
	Link      string
	Drop      bool // read, outdated or no longer true
	Sensitive bool // about dating, so the subject must not say so
}

type recipient struct {
	ID       uuid.UUID
	Email    string
	Timezone string
	Active   bool
	Token    uuid.UUID
	Preferences
}

func (s *Service) recipient(ctx context.Context, q db.Querier, id uuid.UUID) (recipient, error) {
	r := recipient{ID: id}
	err := q.QueryRow(ctx, `
		SELECT p.email, p.timezone, p.suspended_at IS NULL AND p.deleted_at IS NULL
			AND NOT p.synthetic AND p.email_verified_at IS NOT NULL AND np.email_enabled, np.unsubscribe_token
		FROM profiles p JOIN notification_preferences np ON np.profile_id = p.id WHERE p.id = $1`, id).
		Scan(&r.Email, &r.Timezone, &r.Active, &r.Token)
	if errors.Is(err, pgx.ErrNoRows) {
		return r, nil // not active
	}
	if err == nil {
		r.Preferences, err = loadPreferences(ctx, q, id)
	}
	return r, err
}

// queued reads unsent emails and works out, from the current state of what each
// one links to, whether it should still go out.
func (s *Service) queued(ctx context.Context, q db.Querier, r recipient, only *uuid.UUID) ([]pending, error) {
	rows, err := q.Query(ctx, `
		SELECT n.id, n.kind, n.title, n.body, n.link,
		  n.read_at IS NOT NULL OR n.created_at < $3 OR (n.kind <> 'safety' AND n.kind = ANY ($4))
		  OR CASE split_part(n.link, '/', 2)
			WHEN 'discoveries' THEN NOT EXISTS (SELECT 1 FROM discoveries d JOIN profiles o ON o.id = d.other_id
				WHERE d.id = ref.id AND d.profile_id = n.profile_id AND d.status NOT IN ('passed', 'closed')
				  AND o.suspended_at IS NULL AND o.deleted_at IS NULL AND NOT is_blocked(d.profile_id, d.other_id))
			WHEN 'chats' THEN ref.id IS NOT NULL AND NOT EXISTS (
				SELECT 1 FROM conversation_members m JOIN conversations c ON c.id = m.conversation_id
				LEFT JOIN connections k ON k.id = c.connection_id LEFT JOIN groups g ON g.id = c.group_id
				LEFT JOIN profiles o ON o.id = CASE WHEN k.a_id = m.profile_id THEN k.b_id ELSE k.a_id END
				WHERE c.id = ref.id AND m.profile_id = n.profile_id AND m.left_at IS NULL
				  AND (g.state <> 'closed' OR (k.ended_at IS NULL AND o.suspended_at IS NULL AND o.deleted_at IS NULL
				       AND o.id IS NOT NULL AND NOT is_blocked(o.id, n.profile_id))))
			WHEN 'groups' THEN NOT EXISTS (SELECT 1 FROM group_members m JOIN groups g ON g.id = m.group_id
				WHERE g.id = ref.id AND m.profile_id = n.profile_id AND m.state IN ('invited', 'joined') AND g.state <> 'closed')
			ELSE false END,
		  n.title ~* '\m(date|dates|dating|romance|romantic|relationship)\M'
		  OR EXISTS (SELECT 1 FROM discoveries d JOIN investigations i ON i.id = d.investigation_id WHERE d.id = ref.id AND i.category = 'dating')
		  OR EXISTS (SELECT 1 FROM conversations c JOIN connections k ON k.id = c.connection_id WHERE c.id = ref.id AND k.category = 'dating')
		  OR EXISTS (SELECT 1 FROM intentions i WHERE i.id = ref.id AND i.category = 'dating')
		FROM notifications n JOIN email_deliveries e ON e.notification_id = n.id
		CROSS JOIN LATERAL (SELECT `+linkID+` AS id) ref
		WHERE n.profile_id = $1 AND e.state = 'queued' AND ($2::uuid IS NULL OR n.id = $2)
		ORDER BY n.created_at, n.id`, r.ID, only, s.Clock().Add(-emailMaxAge), r.MutedKinds)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[pending])
}

func (s *Service) email(ctx context.Context, job *river.Job[emailArgs]) error {
	if s.Config.Email.Disabled {
		// Finish jobs queued before the switch without sending or retrying.
		return s.settle(ctx, []uuid.UUID{job.Args.NotificationID}, "suppressed", "")
	}
	var profile uuid.UUID
	err := s.DB.QueryRow(ctx, `SELECT n.profile_id FROM notifications n JOIN email_deliveries e ON e.notification_id = n.id
		WHERE n.id = $1 AND e.state = 'queued'`, job.Args.NotificationID).Scan(&profile)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil // already sent, dropped or taken back
	}
	if err != nil {
		return err
	}
	r, err := s.recipient(ctx, s.DB, profile)
	if err != nil {
		return err
	}
	now := s.Clock()
	if r.Active {
		if r.EmailMode == "summary" { // changed since it was queued
			return db.Tx(ctx, s.DB, func(tx pgx.Tx) error {
				return s.queueDigest(ctx, tx, profile, r.nextDigest(now, zone(r.Timezone)))
			})
		}
		if at := r.afterQuiet(now, zone(r.Timezone)); at.After(now) {
			return river.JobSnooze(at.Sub(now))
		}
	}
	return s.deliver(ctx, r, &job.Args.NotificationID, "notification/"+job.Args.NotificationID.String(), false, job.Attempt >= job.MaxAttempts)
}

func (s *Service) digest(ctx context.Context, job *river.Job[digestArgs]) error {
	if s.Config.Email.Disabled {
		return s.dropEmails(ctx, s.DB, job.Args.ProfileID)
	}
	r, err := s.recipient(ctx, s.DB, job.Args.ProfileID)
	if err != nil {
		return err
	}
	now := s.Clock()
	if at := r.afterQuiet(now, zone(r.Timezone)); r.Active && at.After(now) {
		return river.JobSnooze(at.Sub(now))
	}
	return s.deliver(ctx, r, nil, "digest/"+job.Args.ProfileID.String()+"/"+job.Args.Due, true, job.Attempt >= job.MaxAttempts)
}

// deliver sends one email for the queued notifications that still hold. key is the
// same on every attempt, so a provider that already accepted it sends nothing more.
func (s *Service) deliver(ctx context.Context, r recipient, only *uuid.UUID, key string, digest, last bool) error {
	items, err := s.queued(ctx, s.DB, r, only)
	if err != nil {
		return err
	}
	var send []pending
	var drop, ids []uuid.UUID
	for _, p := range items {
		if !r.Active || p.Drop {
			drop = append(drop, p.ID)
		} else {
			send, ids = append(send, p), append(ids, p.ID)
		}
	}
	if err := s.settle(ctx, drop, "suppressed", ""); err != nil || len(send) == 0 {
		return err
	}
	if _, err := s.DB.Exec(ctx, `UPDATE email_deliveries SET attempts = attempts + 1, updated_at = $2
		WHERE notification_id = ANY ($1)`, ids, s.Clock()); err != nil {
		return err
	}
	m, err := s.compose(r, send, digest)
	if err != nil {
		return err
	}
	m.Key = key
	provider, err := s.Mailer.Send(ctx, m)
	if err == nil {
		return s.settle(ctx, ids, "sent", provider)
	}
	var permanent Permanent
	if errors.As(err, &permanent) || last {
		s.Log.Error("email given up", "delivery", key, "error", err)
		return s.settle(ctx, ids, "failed", "")
	}
	return fmt.Errorf("send email: %w", err)
}

func (s *Service) settle(ctx context.Context, ids []uuid.UUID, state, provider string) error {
	if len(ids) == 0 {
		return nil
	}
	_, err := s.DB.Exec(ctx, `UPDATE email_deliveries SET state = $2, provider_id = NULLIF($3, ''), updated_at = $4
		WHERE notification_id = ANY ($1) AND state = 'queued'`, ids, state, provider, s.Clock())
	return err
}
