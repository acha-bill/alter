package ops

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"alter/internal/platform/config"
	"alter/internal/platform/db"
	"alter/migrations"
)

// Limits past which a person should look.
const (
	lateJob      = 5 * time.Minute  // a job that is due starts within seconds
	stuckJob     = 10 * time.Minute // a job is stopped after two minutes
	silentWorker = 5 * time.Minute  // a scheduled job finishes every 15 seconds
	lateErasure  = 24 * time.Hour   // the promise to members is 30 days
	lateReport   = 24 * time.Hour
	budgetShare  = 80 // percent of the monthly cap
)

// Queue describes background work without its contents.
type Queue struct {
	Waiting, Running, Stuck, Retrying, Later, GivenUp int
	Oldest, SinceFinished                             time.Duration // zero when there is none
	EverFinished                                      bool
	Failing                                           []KindCount // kinds that retry or gave up, most first
}

type KindCount struct {
	Kind string
	N    int
}

// ReadQueue counts jobs. "Given up" covers the last 24 hours.
func ReadQueue(ctx context.Context, q db.Querier) (Queue, error) {
	var out Queue
	var oldest float64
	var finished *float64
	err := q.QueryRow(ctx, `
		WITH due AS (SELECT scheduled_at FROM river_job WHERE state IN ('available', 'pending', 'scheduled', 'retryable') AND scheduled_at <= now())
		SELECT (SELECT count(*) FROM due), COALESCE((SELECT extract(epoch FROM now() - min(scheduled_at)) FROM due), 0)::float8,
			count(*) FILTER (WHERE state = 'running'),
			count(*) FILTER (WHERE state = 'running' AND attempted_at < now() - make_interval(secs => $1)),
			count(*) FILTER (WHERE state = 'retryable'),
			count(*) FILTER (WHERE state = 'scheduled' AND scheduled_at > now()),
			count(*) FILTER (WHERE state = 'discarded' AND finalized_at > now() - interval '24 hours'),
			extract(epoch FROM now() - max(finalized_at) FILTER (WHERE state = 'completed'))::float8
		FROM river_job`, stuckJob.Seconds()).
		Scan(&out.Waiting, &oldest, &out.Running, &out.Stuck, &out.Retrying, &out.Later, &out.GivenUp, &finished)
	if err != nil {
		return out, err
	}
	out.Oldest = seconds(oldest)
	if finished != nil {
		out.EverFinished, out.SinceFinished = true, seconds(*finished)
	}
	rows, err := q.Query(ctx, `SELECT kind, count(*)::int FROM river_job
		WHERE state = 'retryable' OR (state = 'discarded' AND finalized_at > now() - interval '24 hours')
		GROUP BY kind ORDER BY 2 DESC, 1 LIMIT 5`)
	if err != nil {
		return out, err
	}
	out.Failing, err = pgx.CollectRows(rows, pgx.RowToStructByPos[KindCount])
	return out, err
}

func seconds(s float64) time.Duration { return max(0, time.Duration(s*float64(time.Second))) }

// LogQueue writes the state of the queue every interval until ctx ends.
func LogQueue(ctx context.Context, pool *pgxpool.Pool, log *slog.Logger, every time.Duration) {
	tick := time.NewTicker(every)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
		q, err := ReadQueue(ctx, pool)
		if err != nil {
			if ctx.Err() == nil {
				log.Warn("the job queue could not be measured")
			}
			continue
		}
		level := slog.LevelInfo
		if q.GivenUp > 0 || q.Stuck > 0 || q.Oldest > lateJob {
			level = slog.LevelWarn
		}
		log.Log(ctx, level, "metrics", "kind", "queue", "waiting", q.Waiting, "oldest_seconds", int(q.Oldest.Seconds()),
			"running", q.Running, "stuck", q.Stuck, "retrying", q.Retrying, "given_up_24h", q.GivenUp)
	}
}

// Report is the health summary. Every figure is a count, a time or an amount.
type Report struct {
	Env, Engine, Billing string

	Database                         string // size, such as "27 MB"
	Migrations, Expected             int
	Files                            error
	Queue                            Queue
	CallsDay, FailedDay              int
	CostDay, CostMonth, Cap          float64 // US dollars
	EmailsSent, EmailsFailed         int
	Erasures                         int
	OldestErasure                    time.Duration
	Reports, TestMembers, Moderators int
	OldestReport                     time.Duration
}

// Read collects a Report. monthlyCap is LLM_MONTHLY_USD.
func Read(ctx context.Context, pool *pgxpool.Pool, cfg config.Config, monthlyCap float64) (Report, error) {
	r := Report{Env: cfg.Env, Engine: cfg.AgentEngine(), Billing: billing(cfg), Cap: monthlyCap}
	files, err := fs.Glob(migrations.Files, "*.sql")
	if err != nil {
		return r, err
	}
	r.Expected = len(files)
	var ready bool
	if err := pool.QueryRow(ctx, `SELECT to_regclass('schema_migrations') IS NOT NULL AND to_regclass('river_job') IS NOT NULL`).Scan(&ready); err != nil {
		return r, err
	}
	if !ready {
		return r, errors.New("the database is empty: run `alter migrate` first")
	}
	var erasure, report float64
	err = pool.QueryRow(ctx, `SELECT
		pg_size_pretty(pg_database_size(current_database())),
		(SELECT count(*) FROM schema_migrations),
		(SELECT count(*) FROM inference_usage WHERE created_at > now() - interval '24 hours'),
		(SELECT count(*) FROM inference_usage WHERE created_at > now() - interval '24 hours' AND NOT ok),
		(SELECT COALESCE(sum(cost_micros), 0)::float8 / 1e6 FROM inference_usage WHERE created_at > now() - interval '24 hours'),
		(SELECT COALESCE(sum(cost_micros), 0)::float8 / 1e6 FROM inference_usage WHERE created_at >= date_trunc('month', now(), 'UTC')),
		(SELECT count(*) FROM email_deliveries WHERE state = 'sent' AND updated_at > now() - interval '24 hours'),
		(SELECT count(*) FROM email_deliveries WHERE state = 'failed' AND updated_at > now() - interval '24 hours'),
		(SELECT count(*) FROM account_deletions WHERE completed_at IS NULL),
		(SELECT COALESCE(extract(epoch FROM now() - min(requested_at)), 0)::float8 FROM account_deletions WHERE completed_at IS NULL),
		(SELECT count(*) FROM reports WHERE state IN ('open', 'reviewing')),
		(SELECT COALESCE(extract(epoch FROM now() - min(created_at)), 0)::float8 FROM reports WHERE state = 'open'),
		(SELECT count(*) FROM profiles WHERE synthetic),
		(SELECT count(*) FROM profiles WHERE role = 'moderator' AND deleted_at IS NULL AND suspended_at IS NULL)`).
		Scan(&r.Database, &r.Migrations, &r.CallsDay, &r.FailedDay, &r.CostDay, &r.CostMonth, &r.EmailsSent, &r.EmailsFailed,
			&r.Erasures, &erasure, &r.Reports, &report, &r.TestMembers, &r.Moderators)
	if err != nil {
		return r, err
	}
	r.OldestErasure, r.OldestReport = seconds(erasure), seconds(report)
	if r.Queue, err = ReadQueue(ctx, pool); err != nil {
		return r, err
	}
	r.Files = reachable(ctx, cfg.S3)
	return r, nil
}

func billing(cfg config.Config) string {
	switch key := cfg.Stripe.SecretKey; {
	case key == "":
		return "off"
	case strings.HasPrefix(key, "sk_live_"), strings.HasPrefix(key, "rk_live_"):
		return "live"
	}
	return "test mode"
}

// Problems lists what a person should look at, most urgent first.
func (r Report) Problems() (out []string) {
	add := func(bad bool, format string, args ...any) {
		if bad {
			out = append(out, fmt.Sprintf(format, args...))
		}
	}
	q := r.Queue
	add(r.Migrations < r.Expected, "%d migrations are missing. Run `alter migrate`.", r.Expected-r.Migrations)
	add(r.Files != nil, "File storage does not answer. Photos cannot be uploaded or shown.")
	add(!q.EverFinished || q.SinceFinished > silentWorker, "No background job has finished lately. Check that the worker is running.")
	add(q.Oldest > lateJob, "A due job has waited %s. The worker is stopped or overloaded.", short(q.Oldest))
	add(q.Stuck > 0, "%d jobs have run for more than %s.", q.Stuck, short(stuckJob))
	add(q.GivenUp > 0, "%d jobs gave up in the last 24 hours. Look for their kind in the worker's log.", q.GivenUp)
	add(r.Erasures > 0 && r.OldestErasure > lateErasure, "An account deletion has been unfinished for %s.", short(r.OldestErasure))
	add(r.Reports > 0 && r.OldestReport > lateReport, "A safety report has waited %s for a moderator.", short(r.OldestReport))
	add(r.EmailsFailed > 0, "%d emails could not be sent in the last 24 hours.", r.EmailsFailed)
	add(r.Engine == "openai" && r.CostMonth*100 >= r.Cap*budgetShare, "Language model spending has reached %.0f%% of this month's cap.", 100*r.CostMonth/r.Cap)
	add(r.CallsDay >= 10 && r.FailedDay*4 > r.CallsDay, "%d of %d language model calls failed in the last 24 hours.", r.FailedDay, r.CallsDay)
	add(r.Env != config.Development && r.TestMembers > 0, "This database contains %d test members. They belong in development only.", r.TestMembers)
	add(r.Env == config.Production && r.Moderators == 0, "Nobody is a moderator, so nobody sees safety reports.")
	return out
}

// Print writes the summary in plain sentences.
func (r Report) Print(w io.Writer) error {
	t := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	line := func(label, format string, args ...any) {
		fmt.Fprintf(t, "%s\t%s\n", label, fmt.Sprintf(format, args...))
	}
	q := r.Queue
	line("Environment", "%s", r.Env)
	line("Database", "answers, %s, %d of %d migrations", r.Database, r.Migrations, r.Expected)
	if r.Files == nil {
		line("File storage", "answers")
	} else {
		line("File storage", "DOES NOT ANSWER")
	}
	if q.EverFinished {
		line("Worker", "last finished a job %s ago", short(q.SinceFinished))
	} else {
		line("Worker", "has never finished a job")
	}
	if q.Waiting > 0 {
		line("Jobs due now", "%d waiting, the oldest for %s", q.Waiting, short(q.Oldest))
	} else {
		line("Jobs due now", "none waiting")
	}
	line("Jobs", "%d running, %d retrying after an error, %d planned for later, %d gave up in 24 hours", q.Running, q.Retrying, q.Later, q.GivenUp)
	for _, k := range q.Failing {
		line("  failing", "%s: %d", k.Kind, k.N)
	}
	if r.Engine == "openai" {
		line("Language model", "OpenAI, %d calls in 24 hours, %d failed and were answered by the built-in rules", r.CallsDay, r.FailedDay)
		line("  spending", "US$%.2f in 24 hours, US$%.2f this month of a US$%.2f cap", r.CostDay, r.CostMonth, r.Cap)
	} else {
		line("Language model", "built-in rules, no key set, no cost")
	}
	line("Email", "%d sent, %d failed in 24 hours", r.EmailsSent, r.EmailsFailed)
	line("Billing", "%s", r.Billing)
	if r.Erasures > 0 {
		line("Account deletions", "%d unfinished, the oldest for %s", r.Erasures, short(r.OldestErasure))
	} else {
		line("Account deletions", "none unfinished")
	}
	line("Safety reports", "%d not closed, %d moderators", r.Reports, r.Moderators)
	line("Test members", "%d", r.TestMembers)
	if err := t.Flush(); err != nil {
		return err
	}
	problems := r.Problems()
	if len(problems) == 0 {
		_, err := fmt.Fprintln(w, "\nNothing needs attention.")
		return err
	}
	fmt.Fprintln(w, "\nNeeds attention:")
	for _, p := range problems {
		fmt.Fprintln(w, "- "+p)
	}
	return nil
}

func short(d time.Duration) string {
	switch {
	case d < time.Minute:
		return fmt.Sprintf("%d seconds", int(d.Seconds()))
	case d < 2*time.Hour:
		return fmt.Sprintf("%d minutes", int(d.Minutes()))
	case d < 48*time.Hour:
		return fmt.Sprintf("%d hours", int(d.Hours()))
	}
	return fmt.Sprintf("%d days", int(d.Hours()/24))
}
