package llm

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
)

// ErrBudget means a call would pass a spending limit, so it was not made.
var ErrBudget = errors.New("llm: budget exhausted")

// Spend describes one intended provider call.
type Spend struct {
	ProfileID     string
	Purpose       string
	Model         string
	EstimateMicro int64 // the most this call can cost, in millionths of a dollar
	Now           time.Time
	MemberDaily   int64
	GlobalMonthly int64
}

// Outcome is what a call really used.
type Outcome struct {
	InputTokens, OutputTokens int64
	CostMicro                 int64
	OK                        bool
}

// UsageStore keeps spending inside its limits. Reserve books the worst case
// before the call and Settle replaces it with the real cost, so parallel calls
// cannot pass a limit together and a crash counts as spent.
type UsageStore interface {
	Reserve(ctx context.Context, s Spend) (id int64, err error)
	Settle(ctx context.Context, id int64, o Outcome) error
}

// Beginner is the part of *pgxpool.Pool this package uses.
type Beginner interface {
	BeginTx(ctx context.Context, o pgx.TxOptions) (pgx.Tx, error)
}

// PGUsage stores usage in inference_usage.
type PGUsage struct{ DB Beginner }

// Reserve implements UsageStore.
func (p PGUsage) Reserve(ctx context.Context, s Spend) (int64, error) {
	var id int64
	err := pgx.BeginTxFunc(ctx, p.DB, pgx.TxOptions{}, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext('alter.llm.budget'))`); err != nil {
			return err
		}
		now := s.Now.UTC()
		day := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
		month := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC)
		var member, global int64
		err := tx.QueryRow(ctx, `
			SELECT COALESCE(sum(cost_micros) FILTER (WHERE profile_id = $1 AND created_at >= $2), 0)::bigint,
			       COALESCE(sum(cost_micros), 0)::bigint
			FROM inference_usage WHERE created_at >= $3`, nullable(s.ProfileID), day, month).Scan(&member, &global)
		if err != nil {
			return err
		}
		if member+s.EstimateMicro > s.MemberDaily || global+s.EstimateMicro > s.GlobalMonthly {
			return ErrBudget
		}
		return tx.QueryRow(ctx, `
			INSERT INTO inference_usage (profile_id, purpose, model, input_tokens, output_tokens, cost_micros, ok, created_at)
			VALUES ($1, $2, $3, 0, 0, $4, false, $5) RETURNING id`,
			nullable(s.ProfileID), s.Purpose, s.Model, s.EstimateMicro, now).Scan(&id)
	})
	return id, err
}

// Settle implements UsageStore.
func (p PGUsage) Settle(ctx context.Context, id int64, o Outcome) error {
	return pgx.BeginTxFunc(ctx, p.DB, pgx.TxOptions{}, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `UPDATE inference_usage SET input_tokens = $2, output_tokens = $3, cost_micros = $4, ok = $5 WHERE id = $1`,
			id, o.InputTokens, o.OutputTokens, o.CostMicro, o.OK)
		return err
	})
}

func nullable(s string) any {
	if s == "" {
		return nil
	}
	return s
}

// breaker stops calling a provider that keeps failing. After the cooldown one
// trial call decides whether to resume.
type breaker struct {
	mu        sync.Mutex
	threshold int
	cooldown  time.Duration
	failures  int
	openUntil time.Time
	trial     bool
}

func (b *breaker) allow(now time.Time) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.failures < b.threshold {
		return true
	}
	if now.Before(b.openUntil) || b.trial {
		return false
	}
	b.trial = true
	return true
}

func (b *breaker) record(now time.Time, ok bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.trial = false
	if ok {
		b.failures = 0
		return
	}
	b.failures++
	if b.failures >= b.threshold {
		b.openUntil = now.Add(b.cooldown)
	}
}

// release ends a trial that says nothing about the provider, such as one the
// caller cancelled.
func (b *breaker) release() {
	b.mu.Lock()
	b.trial = false
	b.mu.Unlock()
}
