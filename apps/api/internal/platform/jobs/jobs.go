// Package jobs runs background work with River, which stores jobs in PostgreSQL.
package jobs

import (
	"context"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/riverdriver/riverpgxv5"
	"github.com/riverqueue/river/rivertype"
)

// Client inserts jobs. Use InsertTx with the transaction that creates the work, so
// that both happen or neither does.
type Client = river.Client[pgx.Tx]

// Registry collects workers and schedules from the domain packages before the
// client starts.
type Registry struct {
	Workers *river.Workers
	Client  *Client
}

// Options for New. Concurrency zero gives a client that only inserts.
type Options struct {
	Concurrency int
	// AnyKind lets a test insert a job whose worker lives in another package.
	AnyKind bool
	Test    bool // skips the start-up delays River uses to spread load
}

// New prepares a client. Workers may be added to the returned registry until Start.
// Inserting a job that has no registered worker fails at once.
func New(pool *pgxpool.Pool, log *slog.Logger, opt Options) (*Registry, error) {
	workers := river.NewWorkers()
	river.AddWorker(workers, river.WorkFunc(func(context.Context, *river.Job[heartbeat]) error { return nil }))
	cfg := &river.Config{
		Workers:             workers,
		Logger:              log,
		JobTimeout:          2 * time.Minute,
		MaxAttempts:         8,
		SkipUnknownJobCheck: opt.AnyKind,
		TestOnly:            opt.Test,
	}
	if opt.Concurrency > 0 {
		cfg.Queues = map[string]river.QueueConfig{river.QueueDefault: {MaxWorkers: opt.Concurrency}}
		cfg.SoftStopTimeout = 20 * time.Second
	}
	client, err := river.NewClient(riverpgxv5.New(pool), cfg)
	if err != nil {
		return nil, err
	}
	return &Registry{Workers: workers, Client: client}, nil
}

// Every schedules args on a fixed interval. River elects one process to insert
// it, and the unique option keeps a slow run from piling up.
func Every(interval time.Duration, args river.JobArgs) *river.PeriodicJob {
	return river.NewPeriodicJob(river.PeriodicInterval(interval),
		func() (river.JobArgs, *river.InsertOpts) {
			return args, &river.InsertOpts{UniqueOpts: river.UniqueOpts{ByArgs: true, ByState: []rivertype.JobState{
				rivertype.JobStateAvailable, rivertype.JobStatePending, rivertype.JobStateRunning,
				rivertype.JobStateRetryable, rivertype.JobStateScheduled}}}
		}, &river.PeriodicJobOpts{RunOnStart: true})
}

// heartbeat exists because River needs at least one worker before the domains add
// theirs.
type heartbeat struct{}

func (heartbeat) Kind() string { return "platform.heartbeat" }
