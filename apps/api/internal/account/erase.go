package account

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/riverqueue/river"

	"alter/internal/platform/auth"
	"alter/internal/platform/db"
	"alter/internal/platform/realtime"
)

// eraseArgs names the two accounts to remove. ProfileID is zero when the
// application data is already gone.
type eraseArgs struct {
	ProfileID uuid.UUID `json:"profile_id"`
	Subject   string    `json:"subject"`
}

func (eraseArgs) Kind() string { return "account.erase" }

// eraseFilesArgs removes files again once every signed upload link has expired.
type eraseFilesArgs struct {
	ProfileID uuid.UUID `json:"profile_id"`
}

func (eraseFilesArgs) Kind() string { return "account.erase_files" }

type sweepArgs struct{}

func (sweepArgs) Kind() string { return "account.sweep" }

const (
	// uploadsExpire is longer than the life of a signed upload link.
	uploadsExpire = 15 * time.Minute
	// recordsKept is how long a finished deletion is remembered. Tokens and
	// backups of the sign-in service are long gone by then.
	recordsKept = 30 * 24 * time.Hour
)

func (s *Service) enqueue(ctx context.Context, tx pgx.Tx, args eraseArgs) error {
	_, err := s.Jobs.InsertTx(ctx, tx, args, &river.InsertOpts{MaxAttempts: 25})
	return err
}

// erase can stop anywhere and run again: each step does nothing when it is
// already done. Data and sign-in are erased independently, so an outage of one
// service never delays the other.
func (s *Service) erase(ctx context.Context, a eraseArgs) error {
	dataErr := s.eraseData(ctx, a.ProfileID)
	authErr := s.eraseSignIn(ctx, a.Subject)
	if err := errors.Join(dataErr, authErr); err != nil {
		return err
	}
	_, err := s.DB.Exec(ctx, `UPDATE account_deletions SET completed_at = COALESCE(completed_at, $2) WHERE auth_subject = $1`,
		a.Subject, s.Clock())
	return err
}

func (s *Service) eraseData(ctx context.Context, id uuid.UUID) error {
	if id == uuid.Nil {
		return nil
	}
	// Files first: their location is known only while the profile id is.
	if err := s.Files.DeleteOwner(ctx, id); err != nil {
		return fmt.Errorf("delete files: %w", err)
	}
	return db.Tx(ctx, s.DB, func(tx pgx.Tx) error {
		var email string
		err := tx.QueryRow(ctx, `SELECT email FROM profiles WHERE id = $1 AND deleted_at IS NOT NULL FOR UPDATE`, id).Scan(&email)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		if s.CloseBilling != nil {
			if err := s.CloseBilling(ctx, tx, id); err != nil {
				return err
			}
		}
		if err := s.tellOthers(ctx, tx, id); err != nil {
			return err
		}
		if err := auth.KeepBlocks(ctx, tx, s.Config.Auth, id, email, s.Clock()); err != nil {
			return err
		}
		for _, q := range []string{
			// Queued work about the member or anything they own. Billing's own closing job stays.
			`DELETE FROM river_job j WHERE j.state <> 'running' AND j.kind NOT IN ('account.erase', 'billing.close')
				AND EXISTS (SELECT 1 FROM (
					SELECT $1::uuid AS id
					UNION ALL SELECT id FROM intentions WHERE profile_id = $1
					UNION ALL SELECT id FROM reminders WHERE profile_id = $1
					UNION ALL SELECT id FROM notifications WHERE profile_id = $1
					UNION ALL SELECT id FROM discoveries WHERE profile_id = $1 OR other_id = $1
					UNION ALL SELECT encounter_id FROM island_seats WHERE profile_id = $1
 UNION ALL SELECT id FROM investigations WHERE seeker_id = $1 OR candidate_id = $1) x
				WHERE strpos(j.args::text, x.id::text) > 0)`,
			// A group outlives its owner: the member who joined first takes over.
			`UPDATE groups g SET owner_id = m.profile_id FROM (
					SELECT DISTINCT ON (group_id) group_id, profile_id FROM group_members
					WHERE state = 'joined' AND profile_id <> $1
					  AND profile_id IN (SELECT id FROM profiles WHERE deleted_at IS NULL)
					ORDER BY group_id, decided_at NULLS LAST, invited_at, profile_id) m
				WHERE g.owner_id = $1 AND m.group_id = g.id`,
			// Reports stay for their retention period without saying whom they were about.
			`UPDATE reports SET subject_ref = NULL WHERE subject_id = $1 OR reporter_id = $1 OR subject_ref = $1`,
			`DELETE FROM island_encounters WHERE id IN (SELECT encounter_id FROM island_seats WHERE profile_id=$1)`,
			// Everything else goes with this row. Group messages stay without a sender.
			`DELETE FROM profiles WHERE id = $1`,
		} {
			if _, err := tx.Exec(ctx, q, id); err != nil {
				return err
			}
		}
		_, err = s.Jobs.InsertTx(ctx, tx, eraseFilesArgs{id}, &river.InsertOpts{ScheduledAt: s.Clock().Add(uploadsExpire), MaxAttempts: 25})
		return err
	})
}

// tellOthers refreshes the open screens of people who shared a chat, a group or
// a discovery with the member.
func (s *Service) tellOthers(ctx context.Context, tx pgx.Tx, id uuid.UUID) error {
	rows, err := tx.Query(ctx, `
		SELECT o.profile_id, 'conversation.updated', 'conversation_id', o.conversation_id
		FROM conversation_members m JOIN conversation_members o USING (conversation_id)
		WHERE m.profile_id = $1 AND o.profile_id <> $1 AND o.left_at IS NULL
		UNION SELECT o.profile_id,'world.event','id',o.encounter_id FROM island_seats m JOIN island_seats o USING(encounter_id)
 WHERE m.profile_id=$1 AND o.profile_id<>$1
 UNION SELECT o.profile_id, 'group.updated', 'id', o.group_id
		FROM group_members m JOIN group_members o USING (group_id)
		WHERE m.profile_id = $1 AND o.profile_id <> $1 AND o.state IN ('joined', 'invited')
		UNION SELECT profile_id, 'discovery.updated', 'id', id FROM discoveries WHERE other_id = $1`, id)
	if err != nil {
		return err
	}
	type event struct {
		To        uuid.UUID
		Type, Key string
		ID        uuid.UUID
	}
	events, err := pgx.CollectRows(rows, pgx.RowToStructByPos[event])
	if err != nil {
		return err
	}
	for _, e := range events {
		if err := s.Realtime.Publish(ctx, tx, e.To, e.Type, realtime.Payload{e.Key: e.ID}); err != nil {
			return err
		}
	}
	return nil
}

// eraseSignIn removes the Supabase Auth user. One that is already gone counts as removed.
func (s *Service) eraseSignIn(ctx context.Context, subject string) error {
	cfg := s.Config.Auth
	req, err := http.NewRequestWithContext(ctx, http.MethodDelete, cfg.AdminURL+"/admin/users/"+url.PathEscape(subject), http.NoBody)
	if err != nil {
		return err
	}
	cfg.SignAdmin(req)
	res, err := s.http.Do(req)
	if err != nil {
		return errors.New("delete sign-in: the auth service did not answer") // the cause would name the member's id
	}
	defer res.Body.Close()
	io.Copy(io.Discard, io.LimitReader(res.Body, 64<<10))
	if res.StatusCode == http.StatusNotFound || res.StatusCode/100 == 2 {
		return nil
	}
	return fmt.Errorf("delete sign-in: the auth service answered %d", res.StatusCode)
}

// sweep restarts erasures whose job was lost or gave up, and forgets finished ones
// and former blocks once their time is over.
func (s *Service) sweep(ctx context.Context) error {
	return db.Tx(ctx, s.DB, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `DELETE FROM account_deletions WHERE completed_at < $1`, s.Clock().Add(-recordsKept)); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM former_blocks WHERE delete_after <= $1`, s.Clock()); err != nil {
			return err
		}
		rows, err := tx.Query(ctx, `SELECT COALESCE(p.id, '00000000-0000-0000-0000-000000000000'), d.auth_subject
			FROM account_deletions d LEFT JOIN profiles p USING (auth_subject)
			WHERE d.completed_at IS NULL AND NOT EXISTS (SELECT 1 FROM river_job j WHERE j.kind = 'account.erase'
				AND j.args->>'subject' = d.auth_subject AND j.state IN ('available', 'pending', 'running', 'retryable', 'scheduled'))
			ORDER BY d.requested_at LIMIT 100`)
		if err != nil {
			return err
		}
		lost, err := pgx.CollectRows(rows, pgx.RowToStructByPos[eraseArgs])
		if err != nil {
			return err
		}
		for _, a := range lost {
			if err := s.enqueue(ctx, tx, a); err != nil {
				return err
			}
		}
		return nil
	})
}
