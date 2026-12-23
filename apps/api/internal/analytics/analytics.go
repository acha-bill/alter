// Package analytics records what happened without recording what anyone said.
//
// Every event name, property and value is on the list in events.go. Anything else is
// refused, so names, emails, memories, message text and places cannot get in by
// mistake. The intention category is refused too, for every event: leaving it out for
// dating alone would reveal dating by its absence.
package analytics

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"slices"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/riverqueue/river"

	"alter/internal/platform"
	"alter/internal/platform/db"
	"alter/internal/platform/httpx"
	"alter/internal/platform/jobs"
)

type Service struct{ platform.Deps }

func New(d platform.Deps) *Service { return &Service{d} }

// Routes is empty: only the server records events.
func (s *Service) Routes(httpx.Router) {}

// Track records one event in the caller's transaction. An event that is not on the
// list is a programming mistake and returns an error, which the package's own test
// should catch. Test members are recorded and left out of every report.
func (s *Service) Track(ctx context.Context, tx pgx.Tx, profile uuid.UUID, name string, props map[string]any) error {
	raw, err := check(name, props)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `INSERT INTO analytics_events (profile_id, name, props, created_at) VALUES ($1, $2, $3, $4)`,
		nullable(profile), name, raw, s.Clock())
	return err
}

// Seen records that a member opened the app, once per UTC day. Retention depends on it.
func (s *Service) Seen(ctx context.Context, q db.Querier, profile uuid.UUID) error {
	now := s.Clock().UTC()
	day := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	_, err := q.Exec(ctx, `INSERT INTO analytics_events (profile_id, name, created_at)
		SELECT $1, $2, $3 WHERE NOT EXISTS (
			SELECT 1 FROM analytics_events WHERE name = $2 AND created_at >= $4 AND profile_id = $1)`,
		profile, AppOpened, now, day)
	return err
}

// keepDays is long enough to measure 90-day retention over a 30-day cohort.
const keepDays = 180

// PruneArgs deletes raw events older than keepDays.
type PruneArgs struct{}

func (PruneArgs) Kind() string { return "analytics.prune" }

func (s *Service) Workers(w *river.Workers) {
	river.AddWorker(w, river.WorkFunc(func(ctx context.Context, _ *river.Job[PruneArgs]) error {
		_, err := s.DB.Exec(ctx, `DELETE FROM analytics_events WHERE created_at < $1`, s.Clock().AddDate(0, 0, -keepDays))
		return err
	}))
}

func (s *Service) Schedules() []*river.PeriodicJob {
	return []*river.PeriodicJob{jobs.Every(24*time.Hour, PruneArgs{})}
}

func nullable(id uuid.UUID) *uuid.UUID {
	if id == uuid.Nil {
		return nil // nobody in particular
	}
	return &id
}

// check validates an event. Its errors never repeat a refused value, which may be
// private.
func check(name string, props map[string]any) ([]byte, error) {
	e, ok := events[name]
	if !ok {
		return nil, fmt.Errorf("analytics: the event name is not on the list in events.go")
	}
	clean := make(map[string]any, len(props))
	for key, v := range props {
		rule, ok := e.props[key]
		if !ok {
			return nil, fmt.Errorf("analytics: %s has a property that is not on the list in events.go", name)
		}
		value, ok := rule.accept(v)
		if !ok {
			return nil, fmt.Errorf("analytics: %s.%s has a value that is not allowed", name, key)
		}
		clean[key] = value
	}
	return json.Marshal(clean)
}

// rule describes one property: a fixed set of words, or a whole number up to max.
type rule struct {
	words []string
	max   int
}

func oneOf(words ...string) rule { return rule{words: words} }
func number(max int) rule        { return rule{max: max} }

func (r rule) accept(v any) (any, bool) {
	if r.words != nil {
		s, ok := v.(string)
		return s, ok && slices.Contains(r.words, s)
	}
	var n int64
	switch x := v.(type) {
	case int:
		n = int64(x)
	case int32:
		n = int64(x)
	case int64:
		n = x
	case float64:
		if x != math.Trunc(x) || math.Abs(x) > 1e9 {
			return nil, false
		}
		n = int64(x)
	default:
		return nil, false
	}
	return n, n >= 0 && n <= int64(r.max)
}
