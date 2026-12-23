package network

import (
	"context"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"alter/internal/entitlement"
	"alter/internal/match"
	"alter/internal/platform/db"
)

// Conversation is free. A suggestion needs the same reciprocal evidence,
// frequency, plan allowance and ultimately two decisions as other discoveries.
func (s *Service) considerMeeting(ctx context.Context, tx pgx.Tx, id uuid.UUID, ids []uuid.UUID, category, topic string) error {
	a, b := ids[0], ids[1]
	now := s.Clock()
	var km int
	var frequency string
	err := tx.QueryRow(ctx, `SELECT COALESCE(c.max_distance_km,25),COALESCE(c.frequency,'weekly') FROM profiles p LEFT JOIN discovery_controls c ON c.profile_id=p.id WHERE p.id=$1`, a).Scan(&km, &frequency)
	if err != nil {
		return err
	}
	every, err := s.plans.ExploreEvery(ctx, tx, a)
	if err != nil {
		return err
	}
	recent, err := s.suggested(ctx, tx, a, period(frequency, every, now))
	if err != nil || recent {
		return err
	}
	left, err := s.plans.Allowance(ctx, tx, a, entitlement.ProactiveDiscovery)
	if err != nil || left.Limit != nil && left.Used >= *left.Limit {
		return err
	}
	candidates, err := match.OpenTo(ctx, tx, match.Want{ProfileID: a, Category: category, Topics: []string{topic}, MaxDistanceKM: km}, now, &b, 1)
	if err != nil || len(candidates) == 0 {
		return err
	}
	x, y, err := s.sides(ctx, tx, category, a, b, uuid.Nil, nil, nil)
	if err != nil {
		return err
	}
	if err = s.meetingFacts(ctx, tx, &x, &y); err != nil {
		return err
	}
	res := s.matcher.Compare(category, x, y, candidates[0].Metres)
	if !res.OK {
		return nil
	}
	inv, err := s.open(ctx, tx, "serendipitous", category, a, b, nil, nil, res)
	if err != nil || inv == uuid.Nil {
		return err
	}
	_, err = tx.Exec(ctx, `UPDATE island_encounters SET investigation_id=$2 WHERE id=$1`, id, inv)
	return err
}

func (s *Service) suggested(ctx context.Context, q db.Querier, id uuid.UUID, current string) (bool, error) {
	var pending bool
	var last *time.Time
	err := q.QueryRow(ctx, `SELECT COALESCE(bool_or(v.state IN ('open','waiting_approval')),false),max(d.created_at)
 FROM investigations v LEFT JOIN discoveries d ON d.investigation_id=v.id AND d.profile_id=v.seeker_id
 WHERE v.seeker_id=$1 AND v.kind='serendipitous'`, id).Scan(&pending, &last)
	if err != nil || pending || last == nil {
		return pending, err
	}
	t := last.UTC()
	return current == period("daily", 0, t) || current == period("weekly", 0, t) || current == period("monthly", 0, t), nil
}

// Only confirmed, non-sensitive, mutually permitted catalogue interests may
// support this kind of introduction. Do not quote the underlying memory body.
func (s *Service) meetingFacts(ctx context.Context, q db.Querier, a, b *match.Side) error {
	var excluded []string
	if err := q.QueryRow(ctx, `SELECT ARRAY(SELECT unnest(excluded_topics) FROM discovery_controls WHERE profile_id IN ($1,$2))`, a.ID, b.ID).Scan(&excluded); err != nil {
		return err
	}
	for _, side := range []*match.Side{a, b} {
		var safe []match.Fact
		for _, fact := range side.Facts.Shareable {
			key, ok := strings.CutPrefix(fact.Key, "interest.")
			t, known := s.cat.Topic(key)
			if !ok || !known || fact.Category != "interests" || fact.Certainty != "confirmed" || t.Sensitive || t.Group == "communities" || t.Group == "parenting" || slices.Contains(excluded, key) {
				continue
			}
			fact.Body = t.Label
			safe = append(safe, fact)
		}
		side.Facts = match.Facts{Shareable: safe}
	}
	return nil
}
