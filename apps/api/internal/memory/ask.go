package memory

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"alter/internal/platform/auth"
	"alter/internal/platform/db"
	"alter/internal/platform/httpx"
	"alter/internal/platform/realtime"
	"alter/internal/profile"
)

const (
	// askLife is how long a question waits, and how long an approval then lasts.
	askLife = 7 * 24 * time.Hour
	// answerLife is how long an answer to a match question is used for the member's
	// other matches in the same category, so nobody is asked the same thing each time.
	answerLife = 30 * 24 * time.Hour
	maxAnswer  = 120 // the same as an answer on a goal
)

// ErrNotAskable means the fact may not be asked about in this investigation.
var ErrNotAskable = errors.New("memory: that fact may not be asked about here")

// Question asks a member to share one fact with one person for one purpose. A match
// question asks for an answer that is only compared, and never told to that person.
type Question struct {
	Owner, Recipient, Investigation uuid.UUID
	Category                        string     // the investigation's category
	Memory                          *uuid.UUID // nil when the member has to type the answer
	Question, Purpose               string     // plain sentences the owner will read
	Match                           bool
}

// Ask creates the request and tells the owner's open screens. Asking again about
// the same fact, or the same question without a fact, returns the first request
// whatever its state, so nobody is asked twice. A match question the matcher still
// needs is open again if its earlier request ended without a usable answer.
func (s *Service) Ask(ctx context.Context, tx pgx.Tx, a Question) (uuid.UUID, error) {
	if strings.TrimSpace(a.Question) == "" || strings.TrimSpace(a.Purpose) == "" {
		return uuid.Nil, errors.New("memory: a request needs a question and a purpose")
	}
	// Two jobs asking at once take turns here.
	if _, err := tx.Exec(ctx, `SELECT 1 FROM investigations WHERE id = $1 FOR UPDATE`, a.Investigation); err != nil {
		return uuid.Nil, err
	}
	kind := "share"
	if a.Match {
		kind = "match"
	}
	now := s.Clock()
	var id uuid.UUID
	var waiting bool
	err := tx.QueryRow(ctx, `SELECT id, state = 'pending' AND expires_at > $7 FROM disclosure_requests
		WHERE investigation_id = $1 AND owner_id = $2 AND recipient_id = $3 AND memory_id IS NOT DISTINCT FROM $4
		  AND ($4::uuid IS NOT NULL OR question = $5) AND kind = $6
		ORDER BY created_at LIMIT 1`, a.Investigation, a.Owner, a.Recipient, a.Memory, a.Question, kind, now).Scan(&id, &waiting)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return uuid.Nil, err
	}
	if err == nil && (waiting || !a.Match) {
		return id, nil
	}
	if a.Investigation == uuid.Nil {
		return uuid.Nil, ErrNotAskable
	}
	if a.Memory == nil {
		open, err := mayTalk(ctx, tx, a.Owner, a.Recipient, a.Investigation, a.Category, s.Clock())
		if err != nil {
			return uuid.Nil, err
		}
		if !open {
			return uuid.Nil, ErrNotAskable
		}
	} else {
		facts, err := s.Cleared(ctx, tx, a.Owner, a.Recipient, a.Investigation, a.Category)
		if err != nil {
			return uuid.Nil, err
		}
		if !slices.ContainsFunc(facts.AskFirst, func(f Fact) bool { return f.ID == *a.Memory }) {
			return uuid.Nil, ErrNotAskable
		}
	}
	if err := tx.QueryRow(ctx, `
		INSERT INTO disclosure_requests (owner_id, recipient_id, investigation_id, memory_id, question, purpose, expires_at, created_at, kind)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
		ON CONFLICT ON CONSTRAINT disclosure_requests_once DO UPDATE SET purpose = EXCLUDED.purpose, state = 'pending',
			answer = NULL, decided_at = NULL, expires_at = EXCLUDED.expires_at, created_at = EXCLUDED.created_at
			WHERE disclosure_requests.kind = 'match'
		RETURNING id`,
		a.Owner, a.Recipient, a.Investigation, a.Memory, a.Question, a.Purpose, now.Add(askLife), now, kind).Scan(&id); err != nil {
		return uuid.Nil, err
	}
	return id, s.Realtime.Publish(ctx, tx, a.Owner, realtime.DisclosureRequested, realtime.Payload{"id": id})
}

// Answers returns what the owner has said to match questions in one category, for the
// matcher alone. An answer lasts until it runs out or is taken back. An empty answer
// means the owner was asked for this person's agent and did not answer.
func (s *Service) Answers(ctx context.Context, q db.Querier, owner, asker uuid.UUID, category string) (map[string]string, error) {
	now := s.Clock()
	rows, err := q.Query(ctx, `SELECT DISTINCT ON (r.question) r.question, CASE r.state WHEN 'approved' THEN r.answer ELSE '' END
		FROM disclosure_requests r JOIN investigations v ON v.id = r.investigation_id
		WHERE r.owner_id = $1 AND r.kind = 'match' AND v.category = $3
		  AND (r.state = 'approved' AND r.expires_at > $4
		    OR r.recipient_id = $2 AND (r.state = 'denied' OR r.state = 'revoked' AND r.answer IS NOT NULL) AND r.decided_at > $5
		    OR r.recipient_id = $2 AND r.answer IS NULL AND r.state IN ('pending', 'expired') AND r.expires_at <= $4 AND r.expires_at > $5)
		ORDER BY r.question, r.recipient_id = $2 DESC, r.created_at DESC`, owner, asker, category, now, now.Add(-answerLife))
	if err != nil {
		return nil, err
	}
	out := map[string]string{}
	var question, answer string
	_, err = pgx.ForEachRow(rows, []any{&question, &answer}, func() error { out[question] = answer; return nil })
	return out, err
}

// Request is the contract's DisclosureRequest.
type Request struct {
	ID        uuid.UUID      `json:"id"`
	Kind      string         `json:"kind"`
	Question  string         `json:"question"`
	Purpose   string         `json:"purpose"`
	Fact      *string        `json:"fact"` // the exact words that would be shared
	Recipient profile.Person `json:"recipient"`
	State     string         `json:"state"`
	ExpiresAt time.Time      `json:"expires_at"`

	recipient, investigation uuid.UUID
	memory                   *uuid.UUID
}

const requestColumns = `r.id, r.kind, r.question, r.purpose, COALESCE(r.answer, m.body),
	CASE WHEN r.state IN ('pending', 'approved') AND r.expires_at <= $2 THEN 'expired' ELSE r.state END,
	r.expires_at, r.recipient_id, r.investigation_id, r.memory_id
	FROM disclosure_requests r LEFT JOIN memories m ON m.id = r.memory_id`

func scanRequest(row pgx.CollectableRow) (Request, error) {
	var r Request
	err := row.Scan(&r.ID, &r.Kind, &r.Question, &r.Purpose, &r.Fact, &r.State, &r.ExpiresAt, &r.recipient, &r.investigation, &r.memory)
	return r, err
}

func (s *Service) requests(ctx context.Context, _ *http.Request) (any, error) {
	me := auth.Profile(ctx)
	rows, err := s.DB.Query(ctx, `SELECT `+requestColumns+`
		WHERE r.owner_id = $1 AND (r.state = 'pending' OR r.created_at > $2::timestamptz - interval '30 days'
			OR r.kind = 'match' AND r.state = 'approved' AND r.expires_at > $2)
		ORDER BY (r.state = 'pending' AND r.expires_at > $2) DESC, r.created_at DESC, r.id LIMIT 100`, me.ID, s.Clock())
	if err != nil {
		return nil, err
	}
	all, err := pgx.CollectRows(rows, scanRequest)
	if err != nil {
		return nil, err
	}
	items := []Request{}
	for _, r := range all {
		r.Recipient, err = s.people.Person(ctx, s.DB, me.ID, r.recipient)
		if errors.Is(err, profile.ErrNoPerson) {
			continue // blocked, suspended or gone: there is nothing left to decide
		}
		if err != nil {
			return nil, err
		}
		items = append(items, r)
	}
	return map[string]any{"items": items}, nil
}

func (s *Service) decide(ctx context.Context, r *http.Request) (any, error) {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		return nil, err
	}
	in, err := httpx.Decode[struct {
		Decision string  `json:"decision"`
		Answer   *string `json:"answer"`
	}](r)
	if err != nil {
		return nil, err
	}
	var out Request
	err = db.Tx(ctx, s.DB, func(tx pgx.Tx) error {
		out, err = s.apply(ctx, tx, auth.Profile(ctx).ID, id, in.Decision, in.Answer)
		return err
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

func (s *Service) apply(ctx context.Context, tx pgx.Tx, me, id uuid.UUID, decision string, answer *string) (Request, error) {
	missing := httpx.NotFound("We could not find that request.")
	target := map[string]string{"approve": "approved", "deny": "denied", "revoke": "revoked"}[decision]
	if target == "" {
		return Request{}, httpx.Invalid("Choose approve, deny or revoke.")
	}
	if _, err := tx.Exec(ctx, `SELECT 1 FROM investigations WHERE id = (SELECT investigation_id FROM disclosure_requests
		WHERE id = $1 AND owner_id = $2) FOR UPDATE`, id, me); err != nil {
		return Request{}, err
	}
	if _, err := tx.Exec(ctx, `SELECT 1 FROM memories WHERE id = (SELECT memory_id FROM disclosure_requests
		WHERE id = $1 AND owner_id = $2) FOR SHARE`, id, me); err != nil {
		return Request{}, err
	}
	rows, err := tx.Query(ctx, `SELECT `+requestColumns+` WHERE r.owner_id = $1 AND r.id = $3 FOR UPDATE OF r`, me, s.Clock(), id)
	if err != nil {
		return Request{}, err
	}
	req, err := pgx.CollectExactlyOneRow(rows, scanRequest)
	if errors.Is(err, pgx.ErrNoRows) {
		return Request{}, missing
	}
	if err != nil {
		return Request{}, err
	}
	req.Recipient, err = s.people.Person(ctx, tx, me, req.recipient)
	if errors.Is(err, profile.ErrNoPerson) {
		return Request{}, missing
	}
	if err != nil {
		return Request{}, err
	}
	if req.State == target {
		return req, nil // a repeated tap
	}

	switch {
	case req.State == "expired":
		return Request{}, httpx.Conflict("request_expired", "This request has expired. Nothing was shared.")
	case decision != "revoke" && req.State != "pending":
		return Request{}, httpx.Conflict("already_decided", "You already answered this request.")
	case decision == "revoke" && req.State != "approved":
		return Request{}, httpx.Conflict("not_approved", "There is no approval to take back. Nothing was shared.")
	}
	switch decision {
	case "revoke":
		var shared bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM investigation_messages
			WHERE investigation_id = $1 AND sender_id = $2 AND (memory_ids && array_remove(ARRAY[$3, $4]::uuid[], NULL)))`,
			req.investigation, me, req.ID, req.memory).Scan(&shared); err != nil {
			return Request{}, err
		}
		if shared {
			return Request{}, httpx.Conflict("already_shared", "This was already shared, so it cannot be taken back.")
		}
	case "approve":
		var open bool
		if err := tx.QueryRow(ctx, `SELECT state NOT IN ('rejected', 'closed') FROM investigations WHERE id = $1`,
			req.investigation).Scan(&open); err != nil {
			return Request{}, err
		}
		if !open {
			return Request{}, httpx.Conflict("investigation_closed", "Your agents have finished talking, so there is nothing to share.")
		}
		limit, life := maxBody, askLife
		if req.Kind == "match" {
			limit, life = maxAnswer, answerLife
		}
		if answer != nil {
			text := strings.TrimSpace(*answer)
			if text == "" || utf8.RuneCountInString(text) > limit || strings.ContainsRune(text, 0) {
				return Request{}, httpx.Invalid(fmt.Sprintf("Write an answer of up to %d characters.", limit))
			}
			answer, req.Fact = &text, &text
		}
		if req.Fact == nil && req.Kind == "match" {
			return Request{}, httpx.Invalid("Choose your answer or skip the question.")
		}
		if req.Fact == nil {
			return Request{}, httpx.Invalid("Write the answer you want to share.")
		}
		if profile.TooPrecise(*req.Fact) {
			return Request{}, httpx.Invalid("Leave out addresses, links and contact details. You can share those yourself once you are chatting.")
		}
		req.ExpiresAt = s.Clock().Add(life)
	}
	if decision != "approve" {
		answer = nil
	}
	req.State = target
	if _, err := tx.Exec(ctx, `UPDATE disclosure_requests SET state = $2, answer = COALESCE($3, answer), expires_at = $4, decided_at = $5
		WHERE id = $1`, req.ID, target, answer, req.ExpiresAt, s.Clock()); err != nil {
		return Request{}, err
	}
	if err := s.Realtime.Publish(ctx, tx, me, realtime.MeUpdated, nil); err != nil { // the approvals badge
		return Request{}, err
	}
	return req, s.decided(ctx, tx, req.investigation)
}

func (s *Service) decided(ctx context.Context, tx pgx.Tx, investigation uuid.UUID) error {
	if s.Decided == nil {
		return nil
	}
	return s.Decided(ctx, tx, investigation)
}

// expire marks requests and approvals that ran out. Cleared already ignores
// them; this lets the waiting investigations move on.
func (s *Service) expire(ctx context.Context) error {
	for more := true; more; {
		err := db.Tx(ctx, s.DB, func(tx pgx.Tx) error {
			rows, err := tx.Query(ctx, `SELECT id FROM investigations WHERE id IN (
					SELECT investigation_id FROM disclosure_requests WHERE state IN ('pending', 'approved') AND expires_at <= $1)
				ORDER BY id LIMIT 200 FOR UPDATE SKIP LOCKED`, s.Clock())
			if err != nil {
				return err
			}
			ids, err := pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
			if err != nil {
				return err
			}
			more = len(ids) == 200
			rows, err = tx.Query(ctx, `UPDATE disclosure_requests SET state = 'expired'
				WHERE investigation_id = ANY($1) AND state IN ('pending', 'approved') AND expires_at <= $2
				RETURNING owner_id, investigation_id`, ids, s.Clock())
			if err != nil {
				return err
			}
			return s.ended(ctx, tx, rows)
		})
		if err != nil {
			return err
		}
	}
	return nil
}
