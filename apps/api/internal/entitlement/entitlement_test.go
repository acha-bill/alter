package entitlement_test

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"alter/internal/entitlement"
	"alter/internal/platform/db"
	"alter/internal/platform/httpx"
	"alter/internal/platform/testkit"
)

var ctx = context.Background()

func consume(e *testkit.Env, s *entitlement.Service, who uuid.UUID, kind, ref string) error {
	return db.Tx(ctx, e.Deps.DB, func(tx pgx.Tx) error { return s.Consume(ctx, tx, who, kind, ref) })
}

func used(t *testing.T, e *testkit.Env, s *entitlement.Service, who uuid.UUID, kind string) entitlement.Allowance {
	t.Helper()
	a, err := s.Allowance(ctx, e.Deps.DB, who, kind)
	if err != nil {
		t.Fatal(err)
	}
	return a
}

func intention(t *testing.T, e *testkit.Env, who uuid.UUID, status string, priority int, touched time.Time) uuid.UUID {
	t.Helper()
	id := uuid.New()
	e.Exec(t, `INSERT INTO intentions (id, profile_id, category, objective, status, priority, updated_at, activated_at)
		VALUES ($1, $2, 'sports', 'Play tennis', $3, $4, $5, $5)`, id, who, status, priority, touched)
	return id
}

// parallel runs fn n times at once and returns how many succeeded and hit the limit.
func parallel(n int, fn func(i int) error) (ok, limited int, other error) {
	var good, full atomic.Int32
	var bad atomic.Value
	var wg sync.WaitGroup
	start := make(chan struct{})
	for i := range n {
		wg.Go(func() {
			<-start
			switch err := fn(i); {
			case err == nil:
				good.Add(1)
			case entitlement.LimitReached(err):
				full.Add(1)
			default:
				bad.Store(err)
			}
		})
	}
	close(start)
	wg.Wait()
	other, _ = bad.Load().(error)
	return int(good.Load()), int(full.Load()), other
}

func TestLastFollowUpGoesToOne(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	s := entitlement.New(e.Deps)
	me, other := e.Member(t, "Maya").ID, e.Member(t, "Noah").ID
	for i := range 9 {
		if err := consume(e, s, me, entitlement.Investigation, fmt.Sprint("early", i)); err != nil {
			t.Fatal(err)
		}
	}
	ok, limited, err := parallel(100, func(i int) error {
		return consume(e, s, me, entitlement.Investigation, fmt.Sprint("race", i))
	})
	if ok != 1 || limited != 99 || err != nil {
		t.Fatalf("ok=%d limited=%d err=%v", ok, limited, err)
	}
	if a := used(t, e, s, me, entitlement.Investigation); a.Used != 10 || *a.Limit != 10 {
		t.Fatalf("%+v", a)
	}
	if a := used(t, e, s, other, entitlement.Investigation); a.Used != 0 {
		t.Fatal("someone else was charged")
	}
}

func TestDiscoveryUsageIsUncappedAndIdempotentOnBothPlans(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	s := entitlement.New(e.Deps)
	for _, plan := range []string{entitlement.Free, entitlement.Premium} {
		me := e.Member(t, plan).ID
		if plan == entitlement.Premium {
			e.Exec(t, `INSERT INTO subscriptions (profile_id, status) VALUES ($1, 'active')`, me)
		}
		e.Exec(t, `INSERT INTO usage_counters VALUES ($1, 'proactive_discovery', date_trunc('month', $2::timestamptz AT TIME ZONE 'UTC')::date, 300)`, me, e.Clock.Now())
		ok, limited, err := parallel(20, func(i int) error {
			return consume(e, s, me, entitlement.ProactiveDiscovery, fmt.Sprint(i%5))
		})
		if ok != 20 || limited != 0 || err != nil {
			t.Fatal(plan, ok, limited, err)
		}
		if a := used(t, e, s, me, entitlement.ProactiveDiscovery); a.Limit != nil || a.ResetsAt != nil || a.Used != 305 {
			t.Fatalf("%s discoveries: %+v", plan, a)
		}
		// The monthly report starts fresh, but retrying last month's receipt
		// must not make an old introduction look new.
		e.Clock.Advance(32 * 24 * time.Hour)
		for _, ref := range []string{"0", "new"} {
			if err := consume(e, s, me, entitlement.ProactiveDiscovery, ref); err != nil {
				t.Fatal(plan, err)
			}
		}
		if a := used(t, e, s, me, entitlement.ProactiveDiscovery); a.Limit != nil || a.ResetsAt != nil || a.Used != 1 {
			t.Fatalf("%s new month: %+v", plan, a)
		}
	}
}

func TestRetriesCountOnce(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	s := entitlement.New(e.Deps)
	me := e.Member(t, "Maya").ID
	ok, _, err := parallel(20, func(int) error { return consume(e, s, me, entitlement.AgentMessage, "same") })
	if ok != 20 || err != nil {
		t.Fatal(ok, err)
	}
	// A failed action is not used up.
	db.Tx(ctx, e.Deps.DB, func(tx pgx.Tx) error {
		if err := s.Consume(ctx, tx, me, entitlement.AgentMessage, "rolled back"); err != nil {
			t.Error(err)
		}
		return fmt.Errorf("the action failed")
	})
	if a := used(t, e, s, me, entitlement.AgentMessage); a.Used != 1 {
		t.Fatalf("used %d", a.Used)
	}
	// At the limit, a retry of something already counted still succeeds, and a refusal
	// leaves nothing behind even when the caller commits.
	e.Exec(t, `UPDATE usage_counters SET used = 100`)
	if err := consume(e, s, me, entitlement.AgentMessage, "same"); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		db.Tx(ctx, e.Deps.DB, func(tx pgx.Tx) error {
			if err := s.Consume(ctx, tx, me, entitlement.AgentMessage, "new"); !entitlement.LimitReached(err) {
				t.Errorf("got %v", err)
			} else if !strings.Contains(err.Error(), "100 messages") || strings.Contains(err.Error(), "Premium") || !strings.Contains(err.Error(), "resets on") {
				t.Error(err)
			}
			return nil
		})
	}
	if err := consume(e, s, me, "coffee", "x"); err == nil || entitlement.LimitReached(err) {
		t.Fatal("an unknown kind was accepted")
	}
}

func TestMonthlyLimitResetsInUTC(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	now := time.Date(2027, 1, 31, 23, 59, 59, 0, time.UTC)
	e.Deps.Clock = func() time.Time { return now }
	s := entitlement.New(e.Deps)
	me := e.Member(t, "Maya").ID
	for i := range 10 {
		if err := consume(e, s, me, entitlement.Investigation, fmt.Sprint(i)); err != nil {
			t.Fatal(err)
		}
	}
	if err := consume(e, s, me, entitlement.Investigation, "11"); !entitlement.LimitReached(err) || !strings.Contains(err.Error(), "10 follow-up questions") || !strings.Contains(err.Error(), "February 1") || strings.Contains(err.Error(), "Premium") {
		t.Fatal(err)
	}
	february := time.Date(2027, 2, 1, 0, 0, 0, 0, time.UTC)
	if a := used(t, e, s, me, entitlement.Investigation); !a.ResetsAt.Equal(february) {
		t.Fatalf("investigation limit resets %v", a.ResetsAt)
	}
	now = february
	if err := consume(e, s, me, entitlement.Investigation, "11"); err != nil {
		t.Fatal(err)
	}
	if a := used(t, e, s, me, entitlement.Investigation); a.Used != 1 {
		t.Fatalf("investigations used %d", a.Used)
	}
	// A retry after midnight of something counted before it stays counted once.
	if err := consume(e, s, me, entitlement.Investigation, "0"); err != nil || used(t, e, s, me, entitlement.Investigation).Used != 1 {
		t.Fatal("a late retry was counted again")
	}
}

func TestOneActiveIntentionOnFree(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	s := entitlement.New(e.Deps)
	me := e.Member(t, "Maya").ID
	ids := make([]uuid.UUID, 30)
	for i := range ids {
		ids[i] = intention(t, e, me, "draft", 2, e.Clock.Now())
	}
	activate := func(i int) error {
		return db.Tx(ctx, e.Deps.DB, func(tx pgx.Tx) error {
			if err := s.Consume(ctx, tx, me, entitlement.Intention, ids[i].String()); err != nil {
				return err
			}
			_, err := tx.Exec(ctx, `UPDATE intentions SET status = 'active' WHERE id = $1`, ids[i])
			return err
		})
	}
	if ok, limited, err := parallel(30, activate); ok != 1 || limited != 29 || err != nil {
		t.Fatal(ok, limited, err)
	}
	extra := intention(t, e, me, "draft", 2, e.Clock.Now())
	if err := consume(e, s, me, entitlement.Intention, extra.String()); !entitlement.LimitReached(err) || !strings.Contains(err.Error(), "Pause or finish") || strings.Contains(err.Error(), "Premium") {
		t.Fatalf("expected a way to free an intent slot: %v", err)
	}
	e.Exec(t, `INSERT INTO subscriptions (profile_id, status) VALUES ($1, 'active')`, me)
	if ok, _, err := parallel(30, activate); ok < 10 || err != nil {
		t.Fatal(ok, err)
	}
	if a := used(t, e, s, me, entitlement.Intention); a.Used != 10 || *a.Limit != 10 || a.ResetsAt != nil {
		t.Fatalf("%+v", a)
	}
}

func TestPremiumDependsOnStatusAndTime(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	s := entitlement.New(e.Deps)
	me := e.Member(t, "Maya").ID
	e.Exec(t, `INSERT INTO subscriptions (profile_id) VALUES ($1)`, me)
	day := 24 * time.Hour
	for _, c := range []struct {
		status string
		end    time.Duration
		want   string
	}{
		{"none", day, "free"}, {"active", day, "premium"}, {"active", -2 * day, "premium"}, {"active", -4 * day, "free"},
		{"trialing", day, "premium"}, {"past_due", day, "premium"}, {"past_due", -time.Minute, "free"}, {"canceled", day, "free"},
		{"incomplete", day, "free"}, {"incomplete_expired", day, "free"}, {"unpaid", day, "free"}, {"paused", day, "free"},
	} {
		e.Exec(t, `UPDATE subscriptions SET status = $1, current_period_end = $2`, c.status, e.Clock.Now().Add(c.end))
		if got, err := s.Plan(ctx, e.Deps.DB, me); got != c.want || err != nil {
			t.Errorf("%s %v: %s %v", c.status, c.end, got, err)
		}
	}
}

func TestEnforceKeepsMostRecentlyUpdatedIgnoringLegacyPriority(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	s := entitlement.New(e.Deps)
	me := e.Member(t, "Maya").ID
	now := e.Clock.Now()
	keep := intention(t, e, me, "active", 1, now.Add(-3*time.Hour))
	e.Exec(t, `UPDATE intentions SET updated_at=$1 WHERE id=$2`, now, keep)
	intention(t, e, me, "active", 3, now.Add(-2*time.Hour))
	intention(t, e, me, "active", 3, now.Add(-time.Hour))
	intention(t, e, me, "completed", 3, now)
	if over, err := s.Overfull(ctx, 10); err != nil || len(over) != 1 {
		t.Fatal(over, err)
	}
	enforce := func() (n int) {
		if err := db.Tx(ctx, e.Deps.DB, func(tx pgx.Tx) error {
			paused, err := s.Enforce(ctx, tx, me)
			n = len(paused)
			return err
		}); err != nil {
			t.Fatal(err)
		}
		return n
	}
	if n := enforce(); n != 2 {
		t.Fatal(n)
	}
	var left uuid.UUID
	if err := e.Deps.DB.QueryRow(ctx, `SELECT id FROM intentions WHERE status = 'active'`).Scan(&left); err != nil || left != keep {
		t.Fatal(left, err)
	}
	if n := enforce(); n != 0 {
		t.Fatal("not repeatable")
	}
}

func TestPolicyFromEnvironment(t *testing.T) {
	env := map[string]string{"FREE_ACTIVE_INTENTIONS": "5", "PREMIUM_INVESTIGATIONS": "200"}
	p, err := entitlement.PolicyFrom(func(k string) string { return env[k] })
	if err != nil || p.Free.ActiveIntentions != 5 || p.Premium.Investigations != 200 || p.Free.AgentMessages != 100 {
		t.Fatal(p, err)
	}
	for _, bad := range []string{"many", "-1", "1.5"} {
		if _, err := entitlement.PolicyFrom(func(k string) string {
			if k == "FREE_AGENT_MESSAGES" {
				return bad
			}
			return ""
		}); err == nil {
			t.Error(bad, "accepted")
		}
	}
}

func TestLimitReachedCarriesTheAllowance(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	s := entitlement.New(e.Deps)
	who := e.Member(t, "Maya").ID
	for i := range 10 {
		if err := consume(e, s, who, entitlement.Investigation, fmt.Sprint(i)); err != nil {
			t.Fatal(err)
		}
	}
	var got httpx.Error
	if err := consume(e, s, who, entitlement.Investigation, "11"); !errors.As(err, &got) {
		t.Fatalf("got %v", err)
	}
	a, ok := got.Allowance.(entitlement.Allowance)
	if !ok || a.Used != 10 || a.Limit == nil || *a.Limit != 10 || a.ResetsAt == nil {
		t.Fatalf("%+v", got.Allowance)
	}
	if errors.Is(got, httpx.Error{Code: "other"}) {
		t.Fatal("must not match another error")
	}
}
