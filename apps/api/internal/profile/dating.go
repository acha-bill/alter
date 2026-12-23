package profile

import (
	"context"
	"net/http"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"alter/internal/platform/httpx"
	"alter/internal/platform/realtime"
)

// setDating records the choice. Turning dating off stops its intentions and
// investigations at once. People already connected stay connected.
func (s *Service) setDating(ctx context.Context, tx pgx.Tx, me Me, on bool) error {
	if on {
		if !me.EmailVerified {
			return errEmailFirst
		}
		if !s.isAdult(me) {
			return errUnderAge
		}
		_, err := tx.Exec(ctx, `UPDATE profiles SET dating_opt_in_at = $2 WHERE id = $1`, me.ID, s.Clock())
		return err
	}
	if _, err := tx.Exec(ctx, `UPDATE profiles SET dating_opt_in_at = NULL WHERE id = $1`, me.ID); err != nil {
		return err
	}
	rows, err := tx.Query(ctx, `UPDATE intentions SET status = 'paused', next_explore_at = NULL, updated_at = $2,
			status_reason = 'Paused because you turned dating off.'
		WHERE profile_id = $1 AND category = 'dating' AND status IN ('active', 'needs_input') RETURNING id`, me.ID, s.Clock())
	if err != nil {
		return err
	}
	paused, err := pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
	if err != nil {
		return err
	}
	for _, id := range paused {
		if err := s.Realtime.Publish(ctx, tx, me.ID, realtime.IntentionUpdated, realtime.Payload{"id": id}); err != nil {
			return err
		}
	}
	return s.closeDating(ctx, tx, me.ID)
}

// closeDating ends every dating investigation that has not led to a connection.
// The other person sees a closed discovery and no reason.
func (s *Service) closeDating(ctx context.Context, tx pgx.Tx, id uuid.UUID) error {
	now := s.Clock()
	rows, err := tx.Query(ctx, `SELECT id FROM investigations i WHERE category = 'dating' AND state <> 'closed'
			AND (seeker_id = $1 OR candidate_id = $1)
			AND NOT EXISTS (SELECT 1 FROM introductions WHERE investigation_id = i.id AND connection_id IS NOT NULL)
		ORDER BY id FOR UPDATE`, id)
	if err != nil {
		return err
	}
	open, err := pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
	if err != nil || len(open) == 0 {
		return err
	}
	for _, q := range []string{
		`UPDATE investigations SET state = 'closed', closed_reason = 'dating_off', updated_at = $2 WHERE id = ANY($1)`,
		`UPDATE disclosure_requests SET state = 'revoked', decided_at = $2
			WHERE investigation_id = ANY($1) AND state IN ('pending', 'approved')`,
		`UPDATE introductions SET updated_at = $2,
			a_decision = CASE WHEN a_decision IN ('pending', 'accepted') THEN 'withdrawn' ELSE a_decision END,
			b_decision = CASE WHEN b_decision IN ('pending', 'accepted') THEN 'withdrawn' ELSE b_decision END
			WHERE investigation_id = ANY($1)`,
	} {
		if _, err := tx.Exec(ctx, q, open, now); err != nil {
			return err
		}
	}
	rows, err = tx.Query(ctx, `UPDATE discoveries SET status = 'closed', updated_at = $2
		WHERE investigation_id = ANY($1) AND status NOT IN ('closed', 'passed') RETURNING id, profile_id`, open, now)
	if err != nil {
		return err
	}
	type card struct{ ID, Owner uuid.UUID }
	cards, err := pgx.CollectRows(rows, pgx.RowToStructByPos[card])
	if err != nil {
		return err
	}
	for _, c := range cards {
		if err := s.Realtime.Publish(ctx, tx, c.Owner, realtime.DiscoveryUpdated, realtime.Payload{"id": c.ID}); err != nil {
			return err
		}
	}
	return nil
}

var (
	errUnderAge = httpx.Error{Status: http.StatusForbidden, Code: "under_age",
		Message: "Alter is only for people aged 18 or over. We have not saved your birth date."}
	errEmailFirst = httpx.Error{Status: http.StatusForbidden, Code: "email_unverified",
		Message: "Confirm your email address first. Open the link we sent you, then try again."}
)
