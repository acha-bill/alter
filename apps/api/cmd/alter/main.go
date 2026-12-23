// Command alter is the whole backend: one image, one subcommand per process.
package main

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"alter/internal/app"
	"alter/internal/platform/config"
	"alter/internal/platform/db"
)

const usage = `usage: alter <command>

  api          serve REST and WebSockets
  worker       run background jobs
  migrate      apply database migrations, then seed when SEED_MEMBERS=true
  seed         create test members (APP_ENV=development only)
  healthcheck  exit 0 when the process on PORT is ready
`

func main() {
	if len(os.Args) != 2 {
		fmt.Fprint(os.Stderr, usage)
		os.Exit(2)
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	if err := run(ctx, os.Args[1]); err != nil {
		fmt.Fprintf(os.Stderr, "alter %s: %v\n", os.Args[1], err)
		os.Exit(1)
	}
}

func run(ctx context.Context, command string) error {
	if command == "healthcheck" {
		return healthcheck(ctx)
	}
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	log := app.NewLogger(cfg).With("process", command)

	switch command {
	case "api", "worker":
		concurrency := 0
		if command == "worker" {
			concurrency = 10
		}
		a, err := app.New(ctx, cfg, log, concurrency)
		if err != nil {
			return err
		}
		defer a.Close()
		if command == "worker" {
			return a.RunWorker(ctx)
		}
		return a.RunAPI(ctx)
	case "migrate":
		pool, err := db.Open(ctx, cfg.DatabaseURL)
		if err != nil {
			return err
		}
		err = db.Migrate(ctx, pool, log)
		pool.Close()
		if err != nil || !cfg.SeedMembers {
			return err
		}
		fallthrough
	case "seed":
		a, err := app.New(ctx, cfg, log, 0)
		if err != nil {
			return err
		}
		defer a.Close()
		return a.Seed(ctx)
	}
	return fmt.Errorf("unknown command\n%s", usage)
}

func healthcheck(ctx context.Context) error {
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	r, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://127.0.0.1:"+port+"/readyz", nil)
	if err != nil {
		return err
	}
	res, err := http.DefaultClient.Do(r)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("not ready: %d", res.StatusCode)
	}
	return nil
}
