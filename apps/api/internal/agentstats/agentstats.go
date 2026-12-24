// Package agentstats tracks agent uptime in the worker and exposes an
// owner-only activity series. No browser heartbeat or model call is required.
package agentstats

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/riverqueue/river"

	"alter/internal/platform"
	"alter/internal/platform/auth"
	"alter/internal/platform/config"
	"alter/internal/platform/httpx"
	"alter/internal/platform/jobs"
	"alter/internal/world"
)

// MemberMetricSQL limits both the activity report and its export to personal
// activity. Inference accounting is tracked separately.
const MemberMetricSQL = `metric NOT IN ('model_requests','model_successes','input_tokens','output_tokens','model_cost_micros','island_requests')`

type Service struct{ platform.Deps }

func New(d platform.Deps) *Service { return &Service{d} }

type TickArgs struct{}

func (TickArgs) Kind() string { return "agent.tick" }

func (s *Service) Schedules() []*river.PeriodicJob {
	return []*river.PeriodicJob{jobs.Every(20*time.Second, TickArgs{})}
}
func (s *Service) Workers(w *river.Workers) {
	river.AddWorker(w, river.WorkFunc(func(ctx context.Context, _ *river.Job[TickArgs]) error { return s.Tick(ctx) }))
}

// Only workers renew these leases. Serialise with pause, reject duplicate
// and delayed ticks, and never bridge a gap after a worker outage.
func (s *Service) Tick(ctx context.Context) error {
	now := s.Clock()
	_, err := s.DB.Exec(ctx, `INSERT INTO agent_runtime AS r(agent_id,started_at,last_tick)
		SELECT a.id,$1,$1 FROM agents a JOIN profiles p ON p.id=a.profile_id
		WHERE a.paused_at IS NULL AND p.deleted_at IS NULL AND p.suspended_at IS NULL
		  AND p.onboarding_step='done' AND (NOT $3::bool OR p.email NOT LIKE 'e2e-%@alter.test')
		ORDER BY a.id FOR SHARE OF a
		ON CONFLICT(agent_id) DO UPDATE SET last_tick=EXCLUDED.last_tick,
		  started_at=CASE WHEN r.last_tick <= $2 THEN EXCLUDED.last_tick ELSE r.started_at END
		WHERE r.last_tick < EXCLUDED.last_tick`, now, now.Add(-world.AgentHeartbeatTTL), s.Config.Env == config.Development)
	return err
}

func (s *Service) Routes(r httpx.Router) {
	r.Handle("GET /v1/agent/stats", httpx.Handle(s.stats))
}

type counts map[string]int64
type daily struct {
	Date   string `json:"date"`
	Counts counts `json:"counts"`
}
type report struct {
	Running      bool       `json:"running"`
	Paused       bool       `json:"paused"`
	LastTick     *time.Time `json:"last_tick"`
	RunningSince *time.Time `json:"running_since"`
	Current      counts     `json:"current"`
	Totals       counts     `json:"totals"`
	Daily        []daily    `json:"daily"`
}

func (s *Service) stats(ctx context.Context, r *http.Request) (any, error) {
	days := 30
	if q := r.URL.Query(); q.Has("days") {
		var err error
		if days, err = strconv.Atoi(q.Get("days")); err != nil || days < 1 || days > 365 {
			return nil, httpx.Invalid("Choose between 1 and 365 days.")
		}
	}
	me := auth.Profile(ctx).ID
	now := s.Clock().UTC()
	out := report{Totals: counts{}, Daily: make([]daily, days)}
	err := s.DB.QueryRow(ctx, `SELECT a.paused_at IS NOT NULL,r.last_tick,r.started_at,
		jsonb_build_object(
		  'memories',(SELECT count(*) FROM memories WHERE profile_id=$1),
		  'active_intentions',(SELECT count(*) FROM intentions WHERE profile_id=$1 AND status='active' AND (expires_at IS NULL OR expires_at>$2)),
		  'connections',(SELECT count(*) FROM connections WHERE $1 IN (a_id,b_id) AND ended_at IS NULL),
		  'agents_met',(SELECT count(DISTINCT peer.profile_id) FROM island_seats mine
		    JOIN island_seats peer USING(encounter_id) JOIN visible_island_encounters e ON e.id=mine.encounter_id
		    WHERE mine.profile_id=$1 AND peer.profile_id<>$1 AND EXISTS (
		      SELECT 1 FROM island_turns t WHERE t.encounter_id=e.id AND t.speaker_id=peer.profile_id)),
		  'pending_questions',(SELECT count(*) FROM island_seats x JOIN visible_island_encounters e ON e.id=x.encounter_id
		    WHERE x.profile_id=$1 AND x.owner_question IS NOT NULL AND x.owner_answer IS NULL AND e.state='closed'
		    AND NOT e.interrupted AND (NOT x.goal_required OR EXISTS (SELECT 1 FROM intentions i
		      WHERE i.id=x.goal_id AND i.profile_id=$1 AND i.status='active' AND (i.expires_at IS NULL OR i.expires_at>$2)))))
		FROM agents a LEFT JOIN agent_runtime r ON r.agent_id=a.id WHERE a.profile_id=$1`, me, now).
		Scan(&out.Paused, &out.LastTick, &out.RunningSince, &out.Current)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, httpx.NotFound("Create your agent first.")
	}
	if err != nil {
		return nil, err
	}
	out.Running = !out.Paused && out.LastTick != nil && out.LastTick.After(now.Add(-world.AgentHeartbeatTTL))
	if !out.Running {
		out.RunningSince = nil
	}
	start := now.Truncate(24*time.Hour).AddDate(0, 0, 1-days)
	for i := range out.Daily {
		out.Daily[i] = daily{Date: start.AddDate(0, 0, i).Format(time.DateOnly), Counts: counts{}}
	}
	// Older activity is folded into one row per metric on the server.
	rows, err := s.DB.Query(ctx, `SELECT GREATEST(day-$2::date,-1),metric,sum(amount)::bigint
		FROM agent_daily_stats($1) WHERE day<=$3::date
		AND `+MemberMetricSQL+`
		GROUP BY 1,2`, me, start, now)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var offset int
		var metric string
		var n int64
		if err := rows.Scan(&offset, &metric, &n); err != nil {
			return nil, err
		}
		out.Totals[metric] += n
		if offset >= 0 && offset < len(out.Daily) {
			out.Daily[offset].Counts[metric] = n
		}
	}
	return out, rows.Err()
}
