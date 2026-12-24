package network

import (
	"context"
	"net/http"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"alter/internal/match"
	"alter/internal/platform/auth"
	"alter/internal/platform/db"
	"alter/internal/platform/httpx"
	"alter/internal/platform/realtime"
)

// A private question only authorizes a closer look. Neither this request
// nor a model decision can accept an introduction for either person.
func (s *Service) decideQuestion(ctx context.Context, r *http.Request) (any, error) {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		return nil, err
	}
	in, err := httpx.Decode[struct {
		Decision string `json:"decision"`
	}](r)
	if err != nil {
		return nil, err
	}
	if in.Decision != "investigate" && in.Decision != "dismiss" {
		return nil, httpx.Invalid("Choose whether to look into this or leave it here.")
	}
	me := auth.Profile(ctx).ID
	return nil, db.Tx(ctx, s.DB, func(tx pgx.Tx) error {
		var prior *string
		err := tx.QueryRow(ctx, `SELECT x.owner_answer FROM island_seats x JOIN island_encounters e ON e.id=x.encounter_id
  WHERE e.id=$1 AND x.profile_id=$2 AND x.owner_question IS NOT NULL AND e.state='closed'
   AND EXISTS(SELECT 1 FROM visible_island_encounters WHERE id=e.id)
   AND (NOT x.goal_required OR EXISTS(SELECT 1 FROM intentions i WHERE i.id=x.goal_id AND i.profile_id=$2
     AND i.status='active' AND (i.expires_at IS NULL OR i.expires_at>$3)))
  FOR UPDATE OF e,x`, id, me, s.Clock()).Scan(&prior)
		if missing(err) {
			return httpx.NotFound("This question is no longer available.")
		}
		if err != nil {
			return err
		}
		if prior != nil {
			if *prior == in.Decision {
				return nil
			}
			return httpx.Conflict("already_decided", "You already answered this question.")
		}
		if _, err = tx.Exec(ctx, `UPDATE island_seats SET owner_answer=$3 WHERE encounter_id=$1 AND profile_id=$2`, id, me, in.Decision); err != nil {
			return err
		}
		if in.Decision == "investigate" {
			if err = s.followMeeting(ctx, tx, id, me); err != nil {
				return err
			}
		}
		if _, err = tx.Exec(ctx, `UPDATE notifications SET read_at=COALESCE(read_at,$3) WHERE profile_id=$1 AND dedupe_key=$2`, me, "walk/"+id.String(), s.Clock()); err != nil {
			return err
		}
		return s.Realtime.Publish(ctx, tx, me, realtime.WorldEvent, realtime.Payload{"id": id})
	})
}

// Only the proposing seat can refer this pair. The agent's reference is a
// hint, never proof. Re-run eligibility and matching from current permissions.
func (s *Service) followMeeting(ctx context.Context, tx pgx.Tx, id, me uuid.UUID) error {
	var peer uuid.UUID
	var goal, otherGoal *uuid.UUID
	var category, topic string
	err := tx.QueryRow(ctx, `SELECT other.profile_id,x.goal_id,other.goal_id,e.category,COALESCE(e.topic,'')
 FROM visible_island_encounters e JOIN island_seats x ON x.encounter_id=e.id
 JOIN island_seats other ON other.encounter_id=e.id AND other.profile_id<>x.profile_id
 WHERE e.id=$1 AND x.profile_id=$2 AND e.state='closed' AND NOT e.interrupted
 AND x.proposed AND (x.owner_question IS NULL OR x.owner_answer='investigate')
 AND (NOT x.goal_required OR x.goal_id IS NOT NULL) AND e.investigation_id IS NULL
 AND (SELECT count(*) FROM island_seats WHERE encounter_id=e.id)=2
 AND NOT EXISTS(SELECT 1 FROM island_seats z JOIN agents a ON a.profile_id=z.profile_id
  LEFT JOIN discovery_controls c ON c.profile_id=z.profile_id
  WHERE z.encounter_id=e.id AND (a.paused_at IS NOT NULL OR a.autonomy='selective'
    OR NOT COALESCE(c.serendipity_enabled,true) OR NOT COALESCE(c.spontaneous_enabled,true)))`, id, me).Scan(&peer, &goal, &otherGoal, &category, &topic)
	if missing(err) {
		return nil
	}
	if err != nil {
		return err
	}
	if goal == nil {
		if topic == "" || otherGoal != nil || category == "dating" {
			return nil
		}
		return s.considerMeeting(ctx, tx, id, []uuid.UUID{me, peer}, category, topic)
	}
	now := s.Clock()
	want, active, err := match.LoadWant(ctx, tx, *goal, now)
	if missing(err) {
		return nil
	}
	if err != nil || !active || want.ProfileID != me {
		return err
	}
	cat, ok := s.cat.Category(want.Category)
	if !ok || want.Category != category || cat.Sensitive && (category != "dating" || otherGoal == nil) {
		return nil
	}
	var allowed bool
	err = tx.QueryRow(ctx, `SELECT NOT EXISTS(SELECT 1 FROM discovery_controls WHERE profile_id IN ($1,$2)
 AND (excluded_topics && $3::text[] OR $4=ANY(excluded_categories) OR
 (cardinality(serendipity_categories)>0 AND NOT $4=ANY(serendipity_categories))))`, me, peer, want.Topics, want.Category).Scan(&allowed)
	if err != nil || !allowed {
		return err
	}
	candidates, err := match.Counterparts(ctx, tx, want, now, &peer, compared)
	if err != nil {
		return err
	}
	if len(candidates) == 0 && otherGoal == nil && category != "dating" {
		candidates, err = match.OpenTo(ctx, tx, want, now, &peer, 1)
		if err != nil {
			return err
		}
	}
	for _, other := range candidates {
		if otherGoal != nil && (other.WantID == nil || *other.WantID != *otherGoal) || otherGoal == nil && other.WantID != nil {
			continue
		}
		res, err := s.compare(ctx, tx, want.Category, me, peer, uuid.Nil, &want, other.WantID, other.Metres)
		if err != nil {
			return err
		}
		if !res.OK {
			continue
		}
		inv, err := s.open(ctx, tx, "intentional", want.Category, me, peer, goal, other.WantID, res)
		if err != nil || inv == uuid.Nil {
			return err
		}
		_, err = tx.Exec(ctx, `UPDATE island_encounters SET investigation_id=$2 WHERE id=$1`, id, inv)
		return err
	}
	return nil
}
