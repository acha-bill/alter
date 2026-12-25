package network

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"alter/internal/match"
	"alter/internal/memory"
	"alter/internal/notify"
	"alter/internal/platform/realtime"
)

// answerTime is how long an introduction waits for the answers it can do without.
const answerTime = 24 * time.Hour

// askQuestions puts every question on either goal to the other member before the two
// are introduced. Whether an answer must fit decides nothing about asking: it only
// decides whether the introduction can go ahead without one. The answers are compared
// in Go and never told to the other side. waiting is true while the pair should wait.
func (s *Service) askQuestions(ctx context.Context, tx pgx.Tx, v investigation, a, b match.Side, res match.Result) (waiting bool, err error) {
	label := s.categoryLabel(v.Category)
	for _, x := range []struct {
		asker, owner match.Side
		pending      []match.Pending
	}{{a, b, res.A.Pending}, {b, a, res.B.Pending}} {
		var must, all []uuid.UUID
		for _, q := range x.pending {
			id, err := s.mem.Ask(ctx, tx, memory.Question{Owner: x.owner.ID, Recipient: x.asker.ID, Investigation: v.ID, Category: v.Category,
				Match: true, Question: q.Question,
				Purpose: "To see whether you and " + x.asker.Name + " fit. The subject is " + strings.ToLower(label[:1]) + label[1:] + "."})
			if errors.Is(err, memory.ErrNotAskable) {
				continue
			}
			if err != nil {
				return false, err
			}
			all = append(all, id)
			if q.Required {
				must = append(must, id)
			}
		}
		if len(all) == 0 {
			continue
		}
		var hold bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM disclosure_requests
			WHERE id = ANY($1) AND state = 'pending' AND (id = ANY($2) OR created_at > $3))`,
			all, must, s.Clock().Add(-answerTime)).Scan(&hold); err != nil {
			return false, err
		}
		waiting = waiting || hold
		// One notice covers every question for this pair.
		if err := s.notes.Send(ctx, tx, x.owner.ID, notify.Notice{Kind: notify.Clarification, Title: "Someone's agent has a question for you",
			Body: "Answer it or skip it. They don't see your answer.", Link: "/approvals", DedupeKey: "match/" + v.ID.String() + "/" + x.owner.ID.String()}); err != nil {
			return false, err
		}
	}
	return waiting, nil
}

// dropQuestions withdraws questions that no longer matter to this pair.
func (s *Service) dropQuestions(ctx context.Context, tx pgx.Tx, investigation uuid.UUID) error {
	rows, err := tx.Query(ctx, `UPDATE disclosure_requests SET state = 'revoked', decided_at = $2
		WHERE investigation_id = $1 AND kind = 'match' AND state = 'pending' RETURNING owner_id`, investigation, s.Clock())
	if err != nil {
		return err
	}
	owners, err := pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
	if err != nil {
		return err
	}
	told := map[uuid.UUID]bool{}
	for _, id := range owners {
		if told[id] {
			continue
		}
		told[id] = true
		if err := s.Realtime.Publish(ctx, tx, id, realtime.MeUpdated, nil); err != nil { // the badge
			return err
		}
	}
	return nil
}
