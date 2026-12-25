package memory

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"alter/internal/platform/db"
	"alter/internal/profile"
)

// Visibility levels, as stored.
const (
	Private    = "private"    // never leaves the member's own agent
	Matching   = "matching"   // may change a score, never quoted
	AskFirst   = "ask"        // needs one approval per person and purpose
	Shareable  = "shareable"  // may be told to the other agent
	Restricted = "restricted" // not used at all while meeting others
)

// Fact is one thing an agent knows. Record its ID in
// investigation_messages.memory_ids whenever its words are disclosed: that is how
// a later revocation is refused as too late.
type Fact struct {
	ID        uuid.UUID // the memory, or the request when the member typed the answer
	Category  string
	Key       string
	Body      string
	Certainty string // "inferred" also when the fact is overdue for review
	Pending   bool   // ask-first only: the member has been asked and has not decided
}

// Facts is what one member's agent may use towards one recipient. Private and
// Restricted text is not in it, so a caller cannot leak it by mistake.
type Facts struct {
	Shareable []Fact // the words may be told to the recipient
	Matching  []Fact // may influence a score; never show or hint at the words
	AskFirst  []Fact // call Ask, and disclose nothing until it is approved
	Withheld  int    // how many facts exist that must be treated as unknown
}

// Cleared is the only way another member's facts leave this package. Read it
// again for every disclosure and inside the transaction that records it: it locks
// what it returns, so a member who changes or deletes a memory waits for that
// transaction and is obeyed by every later one. Never call a model while the
// transaction is open.
//
// investigation may be uuid.Nil while scoring a candidate. Then nothing asked
// about earlier is included.
//
// The result is empty when either person is blocked, suspended or deleted, when
// either agent is paused, and when the investigation has ended.
func (s *Service) Cleared(ctx context.Context, q db.Querier, owner, recipient, investigation uuid.UUID, category string) (Facts, error) {
	now := s.Clock()
	// Pausing, changing privacy levels and deleting the account lock this row, so
	// they too wait for a disclosure being recorded and are then obeyed.
	if _, err := q.Exec(ctx, `SELECT 1 FROM profiles WHERE id = $1 FOR KEY SHARE`, owner); err != nil {
		return Facts{}, err
	}
	open, err := mayTalk(ctx, q, owner, recipient, investigation, category, now)
	if err != nil || !open {
		return Facts{}, err
	}
	overrides, err := overridesFor(ctx, q, owner, category)
	if err != nil {
		return Facts{}, err
	}
	rows, err := q.Query(ctx, `SELECT id, category, key, body, certainty, visibility, review_after
		FROM memories WHERE profile_id = $1 ORDER BY category, key FOR SHARE`, owner)
	if err != nil {
		return Facts{}, err
	}
	type stored struct {
		ID                                         uuid.UUID
		Category, Key, Body, Certainty, Visibility string
		ReviewAfter                                *time.Time
	}
	memories, err := pgx.CollectRows(rows, pgx.RowToStructByPos[stored])
	if err != nil {
		return Facts{}, err
	}
	asked, answers, err := requestsFor(ctx, q, owner, recipient, investigation, now)
	if err != nil {
		return Facts{}, err
	}

	var out Facts
	for _, m := range memories {
		f := Fact{ID: m.ID, Category: m.Category, Key: m.Key, Body: m.Body, Certainty: m.Certainty}
		if m.ReviewAfter != nil && !m.ReviewAfter.After(now) {
			f.Certainty = "inferred"
		}
		switch effective(m.Visibility, overrides[m.Category], m.Body) {
		case Shareable:
			out.Shareable = append(out.Shareable, f)
		case Matching:
			out.Matching = append(out.Matching, f)
		case AskFirst:
			r, found := asked[m.ID]
			switch {
			case !found:
				out.AskFirst = append(out.AskFirst, f)
			case r.state == "pending":
				f.Pending = true
				out.AskFirst = append(out.AskFirst, f)
			case r.state == "approved":
				if r.answer != nil {
					f.Body, f.Certainty = *r.answer, "confirmed"
				}
				out.Shareable = append(out.Shareable, f)
			default: // denied, revoked or expired: one question per fact and person
				out.Withheld++
			}
		default:
			out.Withheld++
		}
	}
	out.Shareable = append(out.Shareable, answers...)
	return out, nil
}

// effective applies the member's override for the category being pursued. Every
// stored override was set by the member, so it may loosen as well as tighten.
// Restricted is never loosened, and exact places and contact details never leave.
func effective(visibility, override, body string) string {
	if visibility == Restricted || override == Restricted {
		return Restricted
	}
	if override != "" {
		visibility = override
	}
	if profile.TooPrecise(body) {
		return Private
	}
	return visibility
}

// ErrWrongInvestigation means the caller mixed up people or categories.
var ErrWrongInvestigation = errors.New("memory: the investigation is about other people or another category")

func mayTalk(ctx context.Context, q db.Querier, owner, recipient, investigation uuid.UUID, category string, now time.Time) (bool, error) {
	if owner == recipient {
		return false, ErrWrongInvestigation
	}
	var ok bool
	err := q.QueryRow(ctx, `
		SELECT NOT is_blocked($1, $2)
		   AND (SELECT count(*) = 2 FROM profiles p JOIN agents a ON a.profile_id = p.id
		        WHERE p.id IN ($1, $2) AND p.deleted_at IS NULL AND p.suspended_at IS NULL AND a.paused_at IS NULL
		          AND ($3 <> 'dating' OR (p.email_verified_at IS NOT NULL AND EXISTS (
                    SELECT 1 FROM intentions i WHERE i.profile_id=p.id AND i.category='dating'
                    AND i.status='active' AND (i.expires_at IS NULL OR i.expires_at>$4)))))`,
		owner, recipient, category, now).Scan(&ok)
	if err != nil || !ok || investigation == uuid.Nil {
		return ok, err
	}
	var matches bool
	err = q.QueryRow(ctx, `
		SELECT state NOT IN ('rejected', 'closed'),
		       category = $4 AND ((seeker_id = $2 AND candidate_id = $3) OR (seeker_id = $3 AND candidate_id = $2))
		FROM investigations WHERE id = $1`, investigation, owner, recipient, category).Scan(&ok, &matches)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil // removed with a deleted account
	}
	if err == nil && !matches {
		err = ErrWrongInvestigation
	}
	return ok, err
}

func overridesFor(ctx context.Context, q db.Querier, owner uuid.UUID, category string) (map[string]string, error) {
	rows, err := q.Query(ctx, `SELECT memory_category, visibility FROM disclosure_overrides
		WHERE profile_id = $1 AND intention_category = $2`, owner, category)
	if err != nil {
		return nil, err
	}
	out := map[string]string{}
	var c, v string
	_, err = pgx.ForEachRow(rows, []any{&c, &v}, func() error { out[c] = v; return nil })
	return out, err
}

type askedFact struct {
	state  string
	answer *string
}

// requestsFor returns the decisions about the owner's memories, and approved
// answers the owner typed because no memory existed. An answer to a match question
// is never a fact: nothing may tell it to the other side.
func requestsFor(ctx context.Context, q db.Querier, owner, recipient, investigation uuid.UUID, now time.Time) (map[uuid.UUID]askedFact, []Fact, error) {
	if investigation == uuid.Nil {
		return nil, nil, nil
	}
	rows, err := q.Query(ctx, `
		SELECT id, memory_id, answer,
		       CASE WHEN state IN ('pending', 'approved') AND expires_at <= $4 THEN 'expired' ELSE state END
		FROM disclosure_requests WHERE owner_id = $1 AND recipient_id = $2 AND investigation_id = $3 AND kind = 'share'
		ORDER BY created_at, id FOR SHARE`, owner, recipient, investigation, now)
	if err != nil {
		return nil, nil, err
	}
	asked := map[uuid.UUID]askedFact{}
	var answers []Fact
	var id uuid.UUID
	var memory *uuid.UUID
	var r askedFact
	_, err = pgx.ForEachRow(rows, []any{&id, &memory, &r.answer, &r.state}, func() error {
		if memory != nil {
			asked[*memory] = r
		} else if r.state == "approved" && r.answer != nil {
			answers = append(answers, Fact{ID: id, Category: "preferences", Key: "answer." + id.String(),
				Body: *r.answer, Certainty: "confirmed"})
		}
		return nil
	})
	if err != nil {
		err = fmt.Errorf("read approvals: %w", err)
	}
	return asked, answers, err
}

// DisclosureStillAllowedSQL rechecks each fact referenced by an investigation
// message. The query supplies investigation h, message t and current time $2.
// An expired approval, a changed fact or a missing reference fails closed.
const DisclosureStillAllowedSQL = `NOT EXISTS (
	SELECT 1 FROM unnest(t.memory_ids) f(id)
	LEFT JOIN memories x ON x.id = f.id AND x.profile_id = t.sender_id
	LEFT JOIN disclosure_overrides o ON o.profile_id = x.profile_id
		AND o.memory_category = x.category AND o.intention_category = h.category
	LEFT JOIN disclosure_requests r ON r.investigation_id = h.id
		AND r.owner_id = t.sender_id AND r.recipient_id = CASE WHEN t.sender_id = h.seeker_id
			THEN h.candidate_id ELSE h.seeker_id END
		AND COALESCE(r.memory_id, r.id) = f.id AND r.state = 'approved' AND r.kind = 'share'
		AND r.decided_at <= t.created_at AND r.expires_at > $2
	WHERE (
		(x.updated_at <= t.created_at AND x.visibility <> 'restricted'
		 AND (COALESCE(o.visibility, x.visibility) = 'shareable'
		      OR (COALESCE(o.visibility, x.visibility) = 'ask' AND r.memory_id = x.id)))
		OR (r.id = f.id AND r.memory_id IS NULL AND r.answer IS NOT NULL)
	) IS NOT TRUE
)`
