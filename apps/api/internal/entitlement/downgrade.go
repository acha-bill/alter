package entitlement

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"alter/internal/platform/realtime"
)

// PausedByPlan is the status_reason of an intention that no longer fits the plan.
const PausedByPlan = "Paused because your plan has fewer active intentions."

// Enforce pauses the active intentions that no longer fit the plan and returns them.
// It keeps the highest priority, then the most recently used. Nothing is deleted, and
// the member can swap by pausing the one that stayed and starting another.
// Chats, connections, memories and customisation are never touched.
func (s *Service) Enforce(ctx context.Context, tx pgx.Tx, profile uuid.UUID) ([]uuid.UUID, error) {
	if err := lock(ctx, tx, profile); err != nil {
		return nil, err
	}
	plan, err := s.Plan(ctx, tx, profile)
	if err != nil {
		return nil, err
	}
	rows, err := tx.Query(ctx, `
		UPDATE intentions SET status = 'paused', status_reason = $3, updated_at = $4
		WHERE status = 'active' AND id IN (
			SELECT id FROM intentions WHERE profile_id = $1 AND status = 'active'
			ORDER BY priority DESC, GREATEST(updated_at, activated_at) DESC, id
			OFFSET $2)
		RETURNING id`, profile, s.policy.cap(plan, Intention), PausedByPlan, s.Clock())
	if err != nil {
		return nil, err
	}
	paused, err := pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
	if err != nil {
		return nil, err
	}
	for _, id := range paused {
		if err := s.Realtime.Publish(ctx, tx, profile, realtime.IntentionUpdated, realtime.Payload{"id": id}); err != nil {
			return nil, err
		}
	}
	return paused, nil
}

// Overfull returns up to limit members who hold more active intentions than Free
// allows, for a sweep that calls Enforce on each.
func (s *Service) Overfull(ctx context.Context, limit int) ([]uuid.UUID, error) {
	rows, err := s.DB.Query(ctx, `
		SELECT i.profile_id FROM intentions i WHERE i.status = 'active' GROUP BY i.profile_id
		HAVING count(*) > CASE WHEN EXISTS (SELECT 1 FROM subscriptions s WHERE s.profile_id = i.profile_id AND `+premiumSQL+`)
			THEN $3::int ELSE $1::int END
		LIMIT $4`, s.policy.Free.ActiveIntentions, s.Clock(), s.policy.Premium.ActiveIntentions, limit)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
}
