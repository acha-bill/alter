// Package platform holds what every domain package receives. See README.md.
package platform

import (
	"context"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"

	"alter/internal/platform/config"
	"alter/internal/platform/httpx"
	"alter/internal/platform/jobs"
	"alter/internal/platform/realtime"
	"alter/internal/platform/storage"
)

// Deps is passed to New in each domain package.
type Deps struct {
	DB       *pgxpool.Pool
	Jobs     *jobs.Client       // InsertTx(ctx, tx, args, nil)
	Realtime realtime.Publisher // Publish(ctx, tx, profileID, type, payload)
	Files    *storage.Files
	Config   config.Config
	Log      *slog.Logger
	Clock    func() time.Time // UTC. Never call time.Now in domain code.
}

// Module is a domain package's Service. It may also implement any of Workers,
// Schedules and Seeder.
type Module interface {
	Routes(r httpx.Router)
}

// Workers registers job workers with river.AddWorker.
type Workers interface {
	Workers(w *river.Workers)
}

// Schedules returns recurring jobs built with jobs.Every.
type Schedules interface {
	Schedules() []*river.PeriodicJob
}

// Seeder creates synthetic development data. It must be safe to repeat.
type Seeder interface {
	Seed(ctx context.Context) error
}
