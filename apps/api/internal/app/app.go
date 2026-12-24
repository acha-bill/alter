// Package app composes the platform and the domain packages into processes.
package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"alter/internal/platform"
	"alter/internal/platform/auth"
	"alter/internal/platform/config"
	"alter/internal/platform/db"
	"alter/internal/platform/httpx"
	"alter/internal/platform/jobs"
	"alter/internal/platform/realtime"
	"alter/internal/platform/storage"
)

const shutdownGrace = 25 * time.Second

// App is one running process.
type App struct {
	Deps    platform.Deps
	Modules []platform.Module
	jobs    *jobs.Registry
}

// NewLogger writes JSON lines.
func NewLogger(cfg config.Config) *slog.Logger {
	var level slog.Level
	if err := level.UnmarshalText([]byte(cfg.LogLevel)); err != nil {
		level = slog.LevelInfo
	}
	return slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: level}))
}

// New connects everything. concurrency is the number of jobs to run at once; zero
// means this process only inserts jobs.
func New(ctx context.Context, cfg config.Config, log *slog.Logger, concurrency int) (*App, error) {
	pool, err := db.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		return nil, err
	}
	a, err := compose(cfg, log, pool, concurrency)
	if err != nil {
		pool.Close()
		return nil, err
	}
	return a, nil
}

func compose(cfg config.Config, log *slog.Logger, pool *pgxpool.Pool, concurrency int) (*App, error) {
	files, err := storage.New(cfg.S3)
	if err != nil {
		return nil, err
	}
	registry, err := jobs.New(pool, log, jobs.Options{Concurrency: concurrency})
	if err != nil {
		return nil, err
	}
	a := &App{jobs: registry, Deps: platform.Deps{
		DB: pool, Jobs: registry.Client, Files: files, Config: cfg, Log: log,
		Clock: func() time.Time { return time.Now().UTC().Truncate(time.Microsecond) },
	}}
	a.Modules = Modules(a.Deps)
	for _, m := range a.Modules {
		if w, ok := m.(platform.Workers); ok {
			w.Workers(registry.Workers)
		}
	}
	return a, nil
}

func (a *App) Close() { a.Deps.DB.Close() }

// Handler builds the API with every module's routes. hub serves /v1/realtime.
func (a *App) Handler(verifier *auth.Service, hub *realtime.Hub) http.Handler {
	cfg := a.Deps.Config
	mux := httpx.New(httpx.Options{
		Log: a.Deps.Log, Authenticate: verifier.Middleware, TrustedProxies: cfg.TrustedProxies,
		PerIP: httpx.Rate{Count: 1200, Per: time.Minute}, PerProfile: httpx.Rate{Count: 300, Per: time.Minute},
		HTTPS: cfg.Env == config.Staging || cfg.IsProduction(),
	})
	a.health(mux, hub.Listening)
	mux.Public("GET /v1/config", httpx.Handle(func(context.Context, *http.Request) (any, error) {
		return publicConfig{cfg.Env, cfg.AgentEngine(), cfg.BillingEnabled(), cfg.SeedMembers}, nil
	}))
	mux.Public("POST /v1/auth/verify", verifier.SessionVerifier(nil))
	mux.Public("GET /v1/realtime", hub)
	for _, m := range a.Modules {
		m.Routes(mux)
	}
	return mux
}

type publicConfig struct {
	Env            string `json:"env"`
	AgentEngine    string `json:"agent_engine"`
	BillingEnabled bool   `json:"billing_enabled"`
	TestMembers    bool   `json:"test_members"`
}

func (a *App) health(r httpx.Router, ready func() bool) {
	ok := map[string]string{"status": "ok"}
	r.Public("GET /healthz", httpx.Handle(func(context.Context, *http.Request) (any, error) { return ok, nil }))
	r.Public("GET /readyz", httpx.Handle(func(ctx context.Context, _ *http.Request) (any, error) {
		ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
		defer cancel()
		if err := a.Deps.DB.Ping(ctx); err != nil || !ready() {
			return nil, httpx.Error{Status: http.StatusServiceUnavailable, Code: "not_ready", Message: "The service is starting. Try again in a moment."}
		}
		return ok, nil
	}))
}

// RunAPI serves HTTP and WebSockets until ctx ends, then finishes open requests.
func (a *App) RunAPI(ctx context.Context) error {
	cfg := a.Deps.Config
	verifier, err := auth.New(ctx, cfg.Auth, a.Deps.DB, a.Deps.Clock)
	if err != nil {
		return err
	}
	hub := realtime.NewHub(cfg.DatabaseURL, cfg.PublicURL, a.Deps.DB, verifier, a.Deps.Log, a.Deps.Clock)
	hubDone := make(chan struct{})
	go func() { hub.Run(ctx); close(hubDone) }()
	err = a.serve(ctx, a.Handler(verifier, hub))
	<-hubDone
	return err
}

// RunWorker runs jobs until ctx ends, then lets running jobs finish.
func (a *App) RunWorker(ctx context.Context) error {
	for _, m := range a.Modules {
		if s, ok := m.(platform.Schedules); ok {
			if _, err := a.jobs.Client.PeriodicJobs().AddManySafely(s.Schedules()); err != nil {
				return fmt.Errorf("schedule jobs: %w", err)
			}
		}
	}
	// River gets its own context: cancelling it would abort jobs mid-way.
	if err := a.jobs.Client.Start(context.WithoutCancel(ctx)); err != nil {
		return err
	}
	mux := httpx.New(httpx.Options{Log: a.Deps.Log})
	a.health(mux, func() bool { return true })
	err := a.serve(ctx, mux)
	stop, cancel := context.WithTimeout(context.WithoutCancel(ctx), shutdownGrace)
	defer cancel()
	return errors.Join(err, a.jobs.Client.Stop(stop))
}

// Seed runs every module's seeder in order. It refuses outside development.
func (a *App) Seed(ctx context.Context) error {
	if a.Deps.Config.Env != config.Development {
		return errors.New("test members can only be created when APP_ENV=development")
	}
	for _, m := range a.Modules {
		if s, ok := m.(platform.Seeder); ok {
			if err := s.Seed(ctx); err != nil {
				return fmt.Errorf("seed %T: %w", m, err)
			}
		}
	}
	return nil
}

func (a *App) serve(ctx context.Context, h http.Handler) error {
	srv := &http.Server{
		Addr: net.JoinHostPort("", strconv.Itoa(a.Deps.Config.Port)), Handler: h,
		ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 30 * time.Second,
		WriteTimeout: 60 * time.Second, IdleTimeout: 2 * time.Minute,
		MaxHeaderBytes: 32 << 10,
		ErrorLog:       slog.NewLogLogger(a.Deps.Log.Handler(), slog.LevelWarn),
	}
	failed := make(chan error, 1)
	go func() { failed <- srv.ListenAndServe() }()
	a.Deps.Log.Info("listening", "port", a.Deps.Config.Port, "env", a.Deps.Config.Env)
	select {
	case err := <-failed:
		return err
	case <-ctx.Done():
	}
	stop, cancel := context.WithTimeout(context.WithoutCancel(ctx), shutdownGrace)
	defer cancel()
	return srv.Shutdown(stop)
}
