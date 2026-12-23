// Package entitlement decides what each plan includes and counts what is used.
//
// It never charges anyone and never ranks anyone: discovery must not read a plan
// to order candidates. Incoming introductions, messages between people and
// existing connections cost nothing, so there is no kind for them.
package entitlement

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"alter/internal/platform"
	"alter/internal/platform/db"
	"alter/internal/platform/httpx"
)

// What a member can use up.
const (
	// Intention is a place among the active intentions. It is held, not spent:
	// pausing or finishing an intention frees it.
	Intention = "intention"
	// AgentMessage is one message from a member to their own agent.
	AgentMessage = "agent_message"
	// ProactiveDiscovery is one discovery the agent went out and found. Consume it
	// for the seeker only. The other person's card is free.
	ProactiveDiscovery = "proactive_discovery"
	// Investigation is one follow-up question a member sends the agent to ask.
	Investigation = "investigation"
	// Exploration is one scheduled background search.
	Exploration = "exploration"
)

const (
	Free    = "free"
	Premium = "premium"
)

// Allowance is the contract's Allowance.
type Allowance struct {
	Used     int        `json:"used"`
	Limit    *int       `json:"limit"` // nil means no fixed limit
	ResetsAt *time.Time `json:"resets_at"`
}

// Service implements the entitlement functions in docs/architecture.md. Consumers
// declare the methods they need as an interface.
type Service struct {
	platform.Deps
	policy Policy
}

// New reads the limits from the environment and stops the process when one of them
// is not a number, because a mistyped limit would silently change what members get.
func New(d platform.Deps) *Service {
	p, err := PolicyFrom(os.Getenv)
	if err != nil {
		panic(err)
	}
	return NewWithPolicy(d, p)
}

// NewWithPolicy is New with explicit limits.
func NewWithPolicy(d platform.Deps, p Policy) *Service { return &Service{d, p} }

// Routes is empty: usage is shown by the packages that own each screen.
func (s *Service) Routes(httpx.Router) {}

// Plan returns "free" or "premium".
func (s *Service) Plan(ctx context.Context, q db.Querier, profile uuid.UUID) (string, error) {
	return s.PlanAt(ctx, q, profile, s.Clock())
}

// PlanAt reads the stored subscription as if the time were at. Billing uses it to
// notice a plan that ran out while nothing else happened.
func (s *Service) PlanAt(ctx context.Context, q db.Querier, profile uuid.UUID, at time.Time) (string, error) {
	var premium bool
	err := q.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM subscriptions s WHERE s.profile_id = $1 AND `+premiumSQL+`)`,
		profile, at).Scan(&premium)
	if err != nil {
		return "", err
	}
	if premium {
		return Premium, nil
	}
	return Free, nil
}

// premiumSQL is true for a row s of subscriptions that grants Premium at $2.
//
// For an active subscription current_period_end is the end of the paid period, with
// three days of slack in case Stripe's renewal event is late. For past_due, billing
// stores the end of the grace period there instead. A null end never lapses; only
// the development switch writes one.
const premiumSQL = `(
	(s.status IN ('active', 'trialing') AND (s.current_period_end IS NULL OR s.current_period_end + interval '3 days' > $2))
	OR (s.status = 'past_due' AND s.current_period_end > $2))`

// Consume counts one use of kind. The same ref is counted once however often it is
// retried, so pass the id of the thing being done. When the plan has no room it
// returns the contract's 402 and counts nothing.
//
// It runs in the caller's transaction: if that rolls back, nothing was used. Uses by
// one member wait for each other until commit, so keep model calls out of tx.
//
// For Intention, ref is the intention's id. Call it in the transaction that makes the
// intention active, before every such change.
func (s *Service) Consume(ctx context.Context, tx pgx.Tx, profile uuid.UUID, kind, ref string) error {
	if ref == "" {
		return errors.New("entitlement: ref is required")
	}
	if !known(kind) {
		return fmt.Errorf("entitlement: unknown kind %q", kind)
	}
	if err := lock(ctx, tx, profile); err != nil {
		return err
	}
	plan, err := s.Plan(ctx, tx, profile)
	if err != nil {
		return err
	}
	limit := s.policy.cap(plan, kind)

	if kind == Intention {
		id, err := uuid.Parse(ref)
		if err != nil {
			return errors.New("entitlement: the ref of an intention is its id")
		}
		others, err := active(ctx, tx, profile, id)
		if err != nil {
			return err
		}
		if others >= limit {
			return s.limitReached(plan, kind, others, limit)
		}
		return nil
	}

	var counted bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM usage_receipts WHERE profile_id = $1 AND kind = $2 AND ref = $3)`,
		profile, kind, ref).Scan(&counted); err != nil || counted {
		return err
	}
	start, _ := period(kind, s.Clock())
	n, err := used(ctx, tx, profile, kind, start)
	if err != nil {
		return err
	}
	if n >= limit {
		return s.limitReached(plan, kind, n, limit)
	}
	if _, err := tx.Exec(ctx, `INSERT INTO usage_receipts (profile_id, kind, ref, created_at) VALUES ($1, $2, $3, $4)`,
		profile, kind, ref, s.Clock()); err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `INSERT INTO usage_counters AS c (profile_id, kind, period, used) VALUES ($1, $2, $3, 1)
		ON CONFLICT (profile_id, kind, period) DO UPDATE SET used = c.used + 1`, profile, kind, start)
	return err
}

// Allowance reports what is used and left, for display. Only Consume decides.
func (s *Service) Allowance(ctx context.Context, q db.Querier, profile uuid.UUID, kind string) (Allowance, error) {
	if !known(kind) {
		return Allowance{}, fmt.Errorf("entitlement: unknown kind %q", kind)
	}
	plan, err := s.Plan(ctx, q, profile)
	if err != nil {
		return Allowance{}, err
	}
	a := Allowance{Limit: s.policy.shown(plan, kind)}
	if kind == Intention {
		a.Used, err = active(ctx, q, profile, uuid.Nil)
		return a, err
	}
	start, end := period(kind, s.Clock())
	a.ResetsAt = &end
	a.Used, err = used(ctx, q, profile, kind, start)
	return a, err
}

// ExploreEvery is how long to wait between background searches for one intention.
func (s *Service) ExploreEvery(ctx context.Context, q db.Querier, profile uuid.UUID) (time.Duration, error) {
	plan, err := s.Plan(ctx, q, profile)
	return s.policy.limits(plan).ExploreEvery, err
}

// LimitReached reports whether err is a 402 from Consume. A job should stop quietly
// on it and try again next period.
func LimitReached(err error) bool {
	var e httpx.Error
	return errors.As(err, &e) && e.Code == limitCode
}

const limitCode = "limit_reached"

func (s *Service) limitReached(plan, kind string, used, limit int) error {
	a := Allowance{Used: used, Limit: &limit}
	if kind != Intention {
		_, end := period(kind, s.Clock())
		a.ResetsAt = &end
	}
	return httpx.Error{Status: http.StatusPaymentRequired, Code: limitCode, Message: s.policy.message(plan, kind, limit, s.Clock()), Allowance: a}
}

// lock makes one member's uses and plan changes take turns until the transaction ends.
func lock(ctx context.Context, tx pgx.Tx, profile uuid.UUID) error {
	_, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended('alter.entitlement:' || $1::text, 0))`, profile)
	return err
}

func active(ctx context.Context, q db.Querier, profile, except uuid.UUID) (n int, err error) {
	err = q.QueryRow(ctx, `SELECT count(*) FROM intentions WHERE profile_id = $1 AND status = 'active' AND id <> $2`,
		profile, except).Scan(&n)
	return n, err
}

func used(ctx context.Context, q db.Querier, profile uuid.UUID, kind string, start time.Time) (n int, err error) {
	err = q.QueryRow(ctx, `SELECT COALESCE(sum(used), 0) FROM usage_counters WHERE profile_id = $1 AND kind = $2 AND period = $3`,
		profile, kind, start).Scan(&n)
	return n, err
}

// period returns the UTC period that contains now: a week from Monday for
// explorations and a calendar month for everything else.
func period(kind string, now time.Time) (start, end time.Time) {
	now = now.UTC()
	if kind == Exploration {
		day := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
		start = day.AddDate(0, 0, -(int(day.Weekday())+6)%7)
		return start, start.AddDate(0, 0, 7)
	}
	start = time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC)
	return start, start.AddDate(0, 1, 0)
}
