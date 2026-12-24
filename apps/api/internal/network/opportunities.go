package network

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"alter/internal/platform/db"
)

// changes drains durable signals, not a calendar. Remove each signal and enqueue
// its work in one transaction so a restart cannot lose a member's changes.
func (s *Service) changes(ctx context.Context) error {
	return db.Tx(ctx, s.DB, func(tx pgx.Tx) error {
		now := s.Clock()
		rows, err := tx.Query(ctx, `WITH changed AS (
			DELETE FROM discovery_changes WHERE profile_id IN (
				SELECT profile_id FROM discovery_changes d
				WHERE NOT EXISTS (SELECT 1 FROM island_seats x WHERE x.profile_id=d.profile_id AND x.active)
				ORDER BY changed_at,profile_id
				LIMIT 100 FOR UPDATE SKIP LOCKED
			) RETURNING profile_id
		)
		SELECT p.id,p.discoverable,
			p.discoverable AND a.autonomy<>'selective' AND COALESCE(c.serendipity_enabled,true)
			AND EXISTS (SELECT 1 FROM memories m WHERE m.profile_id=p.id AND m.visibility='shareable'
			AND m.category IN ('interests','background','objectives','experiences')),
			ARRAY(SELECT i.id FROM intentions i WHERE i.profile_id=p.id AND i.status='active'
				AND (i.expires_at IS NULL OR i.expires_at>$1) ORDER BY i.priority DESC,i.id)
		FROM changed d JOIN profiles p ON p.id=d.profile_id JOIN agents a ON a.profile_id=p.id
		LEFT JOIN discovery_controls c ON c.profile_id=p.id
		WHERE p.onboarding_step='done' AND p.deleted_at IS NULL AND p.suspended_at IS NULL
			AND a.paused_at IS NULL AND (NOT p.synthetic OR p.test_cohort IS NOT NULL)
			AND p.email NOT LIKE 'e2e-%@alter.test'`, now)
		if err != nil {
			return err
		}
		type change struct {
			ID         uuid.UUID
			Visible    bool
			Wander     bool
			Intentions []uuid.UUID
		}
		people, err := pgx.CollectRows(rows, pgx.RowToStructByPos[change])
		if err != nil {
			return err
		}
		for _, p := range people {
			for _, id := range p.Intentions {
				if _, err := s.Jobs.InsertTx(ctx, tx, ExploreArgs{IntentionID: id, Background: true}, nil); err != nil {
					return err
				}
			}
			if p.Visible {
				if _, err := s.Jobs.InsertTx(ctx, tx, NewcomerArgs{p.ID}, nil); err != nil {
					return err
				}
			}
			if p.Wander {
				if _, err := s.Jobs.InsertTx(ctx, tx, WanderArgs{p.ID}, nil); err != nil {
					return err
				}
			}
		}
		return nil
	})
}

// Cross paths with a bounded set of nearby agents only when someone arrives.
// The venue is a reason to check, never evidence that the two people fit.
// Normal matching still checks geography, permissions, prior decisions and
// both people's requirements. Give actual chats first use of each seat.
func (s *Service) crossPaths(ctx context.Context, stops map[string][]walker, arrived []uuid.UUID, taken map[uuid.UUID]bool) error {
	fresh := make(map[uuid.UUID]bool, len(arrived))
	for _, id := range arrived {
		fresh[id] = true
	}
	var owners, peers []uuid.UUID
	for _, group := range stops {
		for i, w := range group {
			if w.PassiveSeed || taken[w.ID] {
				continue
			}
			for k := 1; k <= min(6, len(group)-1); k++ {
				other := group[(i+k)%len(group)]
				if taken[other.ID] || !(fresh[w.Agent] || fresh[other.Agent]) {
					continue
				}
				owners = append(owners, w.ID)
				peers = append(peers, other.ID)
			}
		}
	}
	if len(owners) == 0 {
		return nil
	}
	rows, err := s.DB.Query(ctx, `SELECT i.id,x.peer FROM unnest($1::uuid[],$2::uuid[]) x(owner,peer)
		JOIN intentions i ON i.profile_id=x.owner
		WHERE i.status='active' AND (i.expires_at IS NULL OR i.expires_at>$3)
		AND (EXISTS (SELECT 1 FROM intentions j WHERE j.profile_id=x.peer AND j.status='active' AND j.category=i.category)
		OR EXISTS (SELECT 1 FROM memories m WHERE m.profile_id=x.peer AND m.visibility IN ('matching','shareable','ask')
			AND split_part(m.key,'.',2)=ANY(i.topics)))
		ORDER BY i.priority DESC,i.id`, owners, peers, s.Clock())
	if err != nil {
		return err
	}
	type opportunity struct{ Intention, Peer uuid.UUID }
	pairs, err := pgx.CollectRows(rows, pgx.RowToStructByPos[opportunity])
	if err != nil {
		return err
	}
	for _, pair := range pairs {
		if _, err := s.Jobs.Insert(ctx, ExploreArgs{IntentionID: pair.Intention, Only: &pair.Peer}, once(0)); err != nil {
			return err
		}
	}
	return nil
}
