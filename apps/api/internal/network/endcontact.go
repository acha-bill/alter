// Package network runs agents' searches and investigations.
package network

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"alter/internal/platform/realtime"
)

// EndContact closes every open investigation, discovery, question and
// introduction between two members. It joins the caller's transaction, is safe to
// repeat, and says nothing to either side about why.
func EndContact(ctx context.Context, tx pgx.Tx, a, b uuid.UUID) error {
	// A block ends the entire shared conversation, including in a trio.
	rows, err := tx.Query(ctx, `UPDATE island_encounters e SET state='cancelled' WHERE e.id IN (
 SELECT x.encounter_id FROM island_seats x JOIN island_seats y USING(encounter_id) WHERE x.profile_id=$1 AND y.profile_id=$2)
 RETURNING e.id`, a, b)
	if err != nil {
		return err
	}
	encounters, err := pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
	if err != nil {
		return err
	}
	for _, id := range encounters {
		rows, err = tx.Query(ctx, `UPDATE island_seats SET active=false WHERE encounter_id=$1 RETURNING profile_id`, id)
		if err != nil {
			return err
		}
		viewers, err := pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
		if err != nil {
			return err
		}
		for _, p := range viewers {
			if err = (realtime.Publisher{}).Publish(ctx, tx, p, realtime.WorldEvent, realtime.Payload{"id": id}); err != nil {
				return err
			}
		}
	}
	// Lock in a fixed order, the same as every other writer, so none deadlocks.
	rows, err = tx.Query(ctx, `SELECT id FROM investigations
		WHERE (seeker_id = $1 AND candidate_id = $2) OR (seeker_id = $2 AND candidate_id = $1)
		ORDER BY id FOR UPDATE`, a, b)
	if err != nil {
		return err
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
	if err != nil {
		return err
	}
	for _, id := range ids {
		if err := closeInvestigation(ctx, tx, id, "contact_ended"); err != nil {
			return err
		}
	}
	return nil
}

// closeInvestigation expects the investigation row to be locked by the caller.
func closeInvestigation(ctx context.Context, tx pgx.Tx, id uuid.UUID, reason string) error {
	for _, q := range []string{
		`UPDATE investigations SET state = 'closed', closed_reason = $2, updated_at = now()
			WHERE id = $1 AND state <> 'closed'`,
		`UPDATE disclosure_requests SET state = 'revoked', decided_at = now()
			WHERE investigation_id = $1 AND (state = 'pending' OR state = 'approved' AND kind = 'share') AND $2 <> ''`,
		`UPDATE introductions SET
			a_decision = CASE a_decision WHEN 'pending' THEN 'withdrawn' WHEN 'accepted' THEN 'withdrawn' ELSE a_decision END,
			b_decision = CASE b_decision WHEN 'pending' THEN 'withdrawn' WHEN 'accepted' THEN 'withdrawn' ELSE b_decision END,
			updated_at = now()
			WHERE investigation_id = $1 AND connection_id IS NULL AND $2 <> ''`,
		// A stopped check may start again, so an invitation goes back to waiting for it.
		`UPDATE goal_invites SET state = CASE WHEN $2 = 'stopped' THEN state ELSE 'none' END,
			investigation_id = CASE WHEN $2 = 'stopped' THEN NULL ELSE investigation_id END, updated_at = now()
			WHERE investigation_id = $1 AND state = 'sent'`,
	} {
		if _, err := tx.Exec(ctx, q, id, reason); err != nil {
			return err
		}
	}
	rows, err := tx.Query(ctx, `UPDATE discoveries SET status = 'closed', updated_at = now()
		WHERE investigation_id = $1 AND status NOT IN ('closed', 'passed') RETURNING id, profile_id`, id)
	if err != nil {
		return err
	}
	type closed struct{ ID, Profile uuid.UUID }
	list, err := pgx.CollectRows(rows, pgx.RowToStructByPos[closed])
	if err != nil {
		return err
	}
	for _, d := range list {
		if err := (realtime.Publisher{}).Publish(ctx, tx, d.Profile, realtime.DiscoveryUpdated, realtime.Payload{"id": d.ID}); err != nil {
			return err
		}
	}
	return nil
}
