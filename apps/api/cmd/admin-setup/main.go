// One-off offline provisioning job. Never starts a web listener.
package main

import (
	"context"
	_ "embed"
	"errors"
	"log/slog"
	"os"
	"regexp"
	"time"

	"alter/internal/admin"
	"alter/internal/platform/db"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

//go:embed grants.sql
var grants string

func main() {
	if err := run(); err != nil {
		var pg *pgconn.PgError
		code := "setup"
		if errors.As(err, &pg) {
			code = pg.Code
		}
		slog.Error("provisioning failed", "code", code)
		os.Exit(1)
	}
}
func run() error {
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	id, err := uuid.Parse(os.Getenv("BOOTSTRAP_ADMIN_ID"))
	pass := os.Getenv("ADMIN_DB_PASSWORD")
	if err != nil || !regexp.MustCompile("^[a-f0-9]{64}$").MatchString(pass) || os.Getenv("ADMIN_SETUP_URL") == "" || os.Getenv("BOOTSTRAP_ADMIN_EMAIL") == "" {
		return errors.New("invalid provisioning parameters")
	}
	pool, err := db.Open(ctx, os.Getenv("ADMIN_SETUP_URL"))
	if err != nil {
		return err
	}
	defer pool.Close()
	if err = db.Migrate(ctx, pool, slog.Default()); err != nil {
		return err
	}
	slog.Info("schema verified")
	if err = admin.Bootstrap(ctx, pool, id, os.Getenv("BOOTSTRAP_ADMIN_EMAIL")); err != nil {
		slog.Error("check verified bootstrap identity")
		return err
	}
	slog.Info("administrator initialized")
	err = db.Tx(ctx, pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "SELECT set_config('admin.provision_password',$1,true)", pass); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `DO $$
 BEGIN
 IF NOT EXISTS(SELECT FROM pg_roles WHERE rolname='sayhi_admin') THEN
 EXECUTE format('CREATE ROLE sayhi_admin LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOINHERIT CONNECTION LIMIT 16 PASSWORD %L',current_setting('admin.provision_password'));
 END IF;
 END $$;`+grants)
		return err
	})
	if err == nil {
		slog.Info("restricted administrator role provisioned")
	}
	return err
}
