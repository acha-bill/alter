package intention

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"alter/internal/match"
	"alter/internal/platform/auth"
	"alter/internal/platform/db"
	"alter/internal/platform/httpx"
)

// Resolve only a question that was actually offered on the member's seat.
// Lock and merge against the latest intention so a stale form can't replace
// other criteria. This writes no dialogue, memory, or peer-facing response.
func (s *Service) matchAnswer(ctx context.Context, r *http.Request) (any, error) {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		return nil, err
	}
	in, err := httpx.Decode[struct {
		Answer field[string] `json:"answer"`
	}](r)
	if err != nil {
		return nil, err
	}
	if !in.Answer.set || in.Answer.value != nil && strings.TrimSpace(*in.Answer.value) == "" {
		return nil, httpx.Invalid("Write an answer or choose Skip.")
	}
	me := auth.Profile(ctx).ID
	err = db.Tx(ctx, s.DB, func(tx pgx.Tx) error {
		var question string
		var goal uuid.UUID
		err := tx.QueryRow(ctx, `SELECT mine.match_followup, mine.goal_id
    FROM island_seats mine JOIN visible_island_encounters e ON e.id=mine.encounter_id
    JOIN intentions i ON i.id=mine.goal_id AND i.profile_id=mine.profile_id
    WHERE mine.encounter_id=$1 AND mine.profile_id=$2 AND e.state='closed'
      AND mine.match_followup IS NOT NULL AND i.status='active'
      AND (i.expires_at IS NULL OR i.expires_at>$3)
      AND EXISTS (SELECT 1 FROM island_seats other JOIN intentions peer
          ON peer.id=other.goal_id AND peer.profile_id=other.profile_id
          WHERE other.encounter_id=e.id AND other.profile_id<>$2 AND peer.status='active'
          AND (peer.expires_at IS NULL OR peer.expires_at>$3)
          AND mine.match_followup=ANY(allowed_intent_questions(peer.match_questions)))
    FOR NO KEY UPDATE OF i, mine`, id, me, s.Clock()).Scan(&question, &goal)
		if errors.Is(err, pgx.ErrNoRows) {
			return httpx.NotFound("This question is no longer available.")
		}
		if err != nil {
			return err
		}
		if _, err = tx.Exec(ctx, `UPDATE island_seats SET match_followup=NULL WHERE encounter_id=$1 AND profile_id=$2`, id, me); err != nil {
			return err
		}
		if _, err = tx.Exec(ctx, `UPDATE notifications SET read_at=COALESCE(read_at,$3)
		  WHERE profile_id=$1 AND dedupe_key=$2`, me, "intent-question/"+id.String()+"/"+me.String(), s.Clock()); err != nil {
			return err
		}
		if in.Answer.value == nil {
			return nil
		}
		i, err := s.lock(ctx, tx, me, goal)
		if err != nil {
			return err
		}
		if i.Status != "active" {
			return httpx.Conflict("not_active", "This intention is no longer active.")
		}
		extra := match.Question{Question: question, Answer: *in.Answer.value, Acceptable: []string{}, AnswerOnly: true}
		found := false
		for j, existing := range i.MatchQuestions {
			if existing.Key() != extra.Key() {
				continue
			}
			if existing.AnswerKnown() {
				return httpx.Conflict("already_answered", "You already answered this question. Edit your intention to change it.")
			}
			i.MatchQuestions[j].Answer = extra.Answer
			found = true
		}
		if !found {
			i.MatchQuestions = append(i.MatchQuestions, extra)
		}
		if err := s.check(ctx, &i); err != nil {
			return err
		}
		if err := s.ready(ctx, tx, me, i); err != nil {
			return err
		}
		if _, err = s.store(ctx, tx, me, goal, i, ""); err != nil {
			return err
		}
		if err = s.net.StopIntention(ctx, tx, goal); err != nil {
			return err
		}
		return s.net.Explore(ctx, tx, goal)
	})
	return nil, err
}

// A member can also supply an answer by editing the intention, or through
// another meeting. Retire equivalent prompts without losing unrelated ones.
func resolveAnswered(ctx context.Context, tx pgx.Tx, me, goal uuid.UUID, questions []match.Question) error {
	answered := make(map[string]bool)
	for _, q := range questions {
		if q.AnswerKnown() {
			answered[q.Key()] = true
		}
	}
	if len(answered) == 0 {
		return nil
	}
	rows, err := tx.Query(ctx, `SELECT DISTINCT match_followup FROM island_seats
        WHERE profile_id=$1 AND goal_id=$2 AND match_followup IS NOT NULL`, me, goal)
	if err != nil {
		return err
	}
	pending, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return err
	}
	var resolved []string
	for _, text := range pending {
		q := match.Question{Question: text}
		if answered[q.Key()] {
			resolved = append(resolved, text)
		}
	}
	if len(resolved) == 0 {
		return nil
	}
	_, err = tx.Exec(ctx, `WITH cleared AS (
      UPDATE island_seats SET match_followup=NULL
      WHERE profile_id=$1 AND goal_id=$2 AND match_followup=ANY($3::text[])
      RETURNING encounter_id)
      UPDATE notifications SET read_at=now() FROM cleared
      WHERE profile_id=$1 AND read_at IS NULL AND dedupe_key='intent-question/'||cleared.encounter_id::text||'/'||$1::uuid::text`, me, goal, resolved)
	return err
}
