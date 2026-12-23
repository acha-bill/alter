package db_test

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"alter/internal/platform/db"
	"alter/internal/platform/testkit"
)

func TestMigrations(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	pool := testkit.DB(t) // migrated from an empty database by the test kit
	quiet := slog.New(slog.DiscardHandler)

	var tables int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM information_schema.tables WHERE table_schema = 'public'
		AND table_name IN ('profiles', 'messages', 'river_job', 'schema_migrations')`).Scan(&tables); err != nil || tables != 4 {
		t.Fatalf("found %d of 4 tables, err %v", tables, err)
	}
	if err := db.Migrate(ctx, pool, quiet); err != nil {
		t.Fatalf("running migrations again: %v", err)
	}
	if _, err := pool.Exec(ctx, `UPDATE schema_migrations SET checksum = 'other' WHERE version = 1`); err != nil {
		t.Fatal(err)
	}
	if err := db.Migrate(ctx, pool, quiet); err == nil || !strings.Contains(err.Error(), "changed after it was applied") {
		t.Fatalf("an edited migration was accepted: %v", err)
	}
}

func TestTxRollsBack(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	pool := testkit.DB(t)
	boom := errors.New("boom")
	err := db.Tx(ctx, pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `INSERT INTO profiles (auth_subject, email) VALUES ('s', 'e')`); err != nil {
			return err
		}
		return boom
	})
	if !errors.Is(err, boom) {
		t.Fatal(err)
	}
	var n int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM profiles`).Scan(&n); err != nil || n != 0 {
		t.Fatalf("%d rows survived the rollback, err %v", n, err)
	}
}
