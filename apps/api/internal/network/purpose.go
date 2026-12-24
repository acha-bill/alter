package network

import (
	"cmp"
	"context"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"alter/internal/llm"
	"alter/internal/match"
)

// A reservation binds the selected request on each seat. The only text leaving
// this layer is a catalog label or a question its author approved for speech.
type islandGoal struct {
	id                           uuid.UUID
	revision                     int64
	label, personality, followup string
	topics, questions            []string
}
type purpose struct {
	category   string
	goals      map[uuid.UUID]islandGoal
	rank       float64
	unresolved bool
}
type intentRef struct {
	ID, Owner uuid.UUID
	Revision  int64
}

// Compare every relevant pair before committing to one context. A walker
// without a request can still be approached for a cleared, matching interest.
// A failed comparison never falls through to a scenery chat.
func (s *Service) rankPurposes(ctx context.Context, tx pgx.Tx, ids []uuid.UUID, now time.Time) ([]purpose, bool, error) {
	var ranked []purpose
	rows, err := tx.Query(ctx, `SELECT id,profile_id,match_revision FROM intentions
 WHERE profile_id=ANY($1) AND status='active' AND (expires_at IS NULL OR expires_at>$2)
 ORDER BY id`, ids, now)
	if err != nil {
		return nil, false, err
	}
	refs, err := pgx.CollectRows(rows, pgx.RowToStructByPos[intentRef])
	if err != nil || len(refs) == 0 {
		return nil, false, err
	}
	if len(ids) != 2 {
		return nil, true, nil
	}
	byID := map[uuid.UUID]intentRef{}
	for _, ref := range refs {
		byID[ref.ID] = ref
	}
	for _, ref := range refs {
		w, active, err := match.LoadWant(ctx, tx, ref.ID, now)
		if missing(err) || !active && err == nil {
			continue
		}
		if err != nil {
			return nil, true, err
		}
		peer := ids[0]
		var candidates []match.Candidate
		// Check each pair once, in a stable order regardless of who arrived first.
		if ref.Owner == ids[0] {
			peer = ids[1]
		}
		if slices.Compare(ref.Owner[:], peer[:]) < 0 {
			candidates, err = match.Counterparts(ctx, tx, w, now, &peer, len(refs))
			if err != nil {
				return nil, true, err
			}
		}
		if len(candidates) == 0 && w.Category != "dating" {
			candidates, err = match.OpenTo(ctx, tx, w, now, &peer, 1)
			if err != nil {
				return nil, true, err
			}
		}
		for _, candidate := range candidates {
			var other intentRef
			if candidate.WantID != nil {
				other = byID[*candidate.WantID]
				if other.Owner != peer {
					continue
				}
			}
			next, err := s.comparePurpose(ctx, tx, ref, other, peer, candidate.Metres)
			if err != nil {
				return nil, true, err
			}
			if len(next.goals) > 0 {
				ranked = append(ranked, next)
			}
		}
	}
	slices.SortStableFunc(ranked, func(a, b purpose) int { return cmp.Compare(b.rank, a.rank) })
	return ranked, true, nil
}

func (s *Service) comparePurpose(ctx context.Context, tx pgx.Tx, ref, other intentRef, peer uuid.UUID, metres *float64) (purpose, error) {
	var none purpose
	now := s.Clock()
	a, active, err := match.LoadWant(ctx, tx, ref.ID, now)
	if missing(err) {
		return none, nil
	}
	if err != nil || !active || a.ProfileID != ref.Owner {
		return none, err
	}
	cat, ok := s.cat.Category(a.Category)
	if !ok || cat.Sensitive && a.Category != "dating" {
		return none, nil
	}
	var b *match.Want
	if other.ID != uuid.Nil {
		w, active, err := match.LoadWant(ctx, tx, other.ID, now)
		if missing(err) {
			return none, nil
		}
		if err != nil || !active || w.ProfileID != peer || w.Category != a.Category || w.Mode != a.Mode {
			return none, err
		}
		b = &w
	} else if a.Category == "dating" {
		return none, nil
	}
	topics := slices.Clone(a.Topics)
	if b != nil {
		topics = append(topics, b.Topics...)
	}
	var allowed bool
	err = tx.QueryRow(ctx, `SELECT NOT EXISTS (SELECT 1 FROM profiles p LEFT JOIN discovery_controls dc ON dc.profile_id=p.id
 WHERE p.id IN ($1,$2) AND (($3='dating' AND p.email_verified_at IS NULL) OR $3=ANY(dc.excluded_categories)
 OR dc.excluded_topics && $4::text[] OR cardinality(dc.serendipity_categories)>0 AND NOT $3=ANY(dc.serendipity_categories)))`, ref.Owner, peer, a.Category, topics).Scan(&allowed)
	if err != nil || !allowed {
		return none, err
	}
	if b == nil {
		available, err := s.approvedInterests(ctx, tx, peer, []uuid.UUID{ref.Owner, peer}, a.Category, now)
		if err != nil || !slices.ContainsFunc(a.Topics, func(k string) bool { return available[k] != uuid.Nil }) {
			return none, err
		}
	}
	left, err := s.side(ctx, tx, ref.Owner, peer, uuid.Nil, a.Category, &a)
	if err != nil {
		return none, err
	}
	right, err := s.side(ctx, tx, peer, ref.Owner, uuid.Nil, a.Category, b)
	if err != nil {
		return none, err
	}
	res := s.matcher.CompareForEncounter(a.Category, left, right, metres)
	// Don't spend a meeting on a required answer that cannot be requested.
	if !res.OK || res.A.PendingRequired && res.A.PendingQuestion == "" || res.B.PendingRequired && res.B.PendingQuestion == "" {
		return none, nil
	}
	out := purpose{category: a.Category, goals: map[uuid.UUID]islandGoal{}, rank: res.Score, unresolved: res.A.PendingRequired || res.B.PendingRequired}
	bind := func(w match.Want, r intentRef, v match.View) {
		g := islandGoal{id: w.ID, revision: r.Revision, label: cat.Label, personality: w.PersonalityID, questions: v.Questions, followup: v.PendingQuestion}
		var labels []string
		for _, key := range w.Topics {
			if x, ok := s.cat.Topic(key); ok && !x.Sensitive && x.Group != "communities" && x.Group != "parenting" && !strings.Contains(x.Label, ", ") {
				labels = append(labels, x.Label)
				g.topics = append(g.topics, key)
			}
			if len(labels) == 3 {
				break
			}
		}
		if len(labels) > 0 {
			g.label += " · " + strings.Join(labels, ", ")
		}
		out.goals[r.Owner] = g
		// An explicit priority helps distinguish similarly compatible pairs.
		out.rank += 0.08 * float64(w.Priority)
	}
	bind(a, ref, res.A)
	if b != nil {
		bind(*b, other, res.B)
		// Prefer a reciprocal request over a one-sided profile overlap.
		out.rank += 1
	}
	return out, nil
}

// Re-evaluate just the chosen pair. A question is never exported to the
// other seat, and a changed answer or a paused request cannot swap contexts.
func (s *Service) boundPurpose(ctx context.Context, tx pgx.Tx, c chatState) (purpose, error) {
	rows, err := tx.Query(ctx, `SELECT s.goal_id,s.profile_id,s.goal_revision FROM island_seats s
 JOIN intentions i ON i.id=s.goal_id AND i.profile_id=s.profile_id AND i.match_revision=s.goal_revision
 WHERE s.encounter_id=$1 AND s.goal_revision IS NOT NULL ORDER BY s.profile_id`, c.ID)
	if err != nil {
		return purpose{}, err
	}
	refs, err := pgx.CollectRows(rows, pgx.RowToStructByPos[intentRef])
	if err != nil {
		return purpose{}, err
	}
	if len(refs) == 0 && c.Category != "dating" {
		return purpose{}, nil
	}
	if len(c.Participants) != 2 || len(refs) == 0 {
		return purpose{}, llm.ErrInput
	}
	peer := c.Participants[0]
	if peer == refs[0].Owner {
		peer = c.Participants[1]
	}
	var other intentRef
	if len(refs) == 2 {
		other = refs[1]
	}
	metres, err := metresBetween(ctx, tx, refs[0].Owner, peer)
	if err != nil {
		return purpose{}, err
	}
	p, err := s.comparePurpose(ctx, tx, refs[0], other, peer, metres)
	if err != nil {
		return purpose{}, err
	}
	if p.category != c.Category {
		return purpose{}, llm.ErrInput
	}
	return p, nil
}
