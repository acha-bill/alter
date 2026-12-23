// Package testkit runs domain tests against real PostgreSQL. Each test gets its
// own migrated database, copied from a template in well under a second.
package testkit

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"log/slog"
	"net/url"
	"os"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"alter/internal/platform/config"
	"alter/internal/platform/db"
)

const testPrefix = "altertest_"

// template is prepared once per test process.
var template = sync.OnceValues(prepareTemplate)

// DB returns a pool on a fresh database that is dropped when the test ends. It
// uses TEST_DATABASE_URL, or the compose database when that is unset.
func DB(t testing.TB) *pgxpool.Pool {
	t.Helper()
	pool, _ := newDB(t)
	return pool
}

func adminURL() string {
	if u := os.Getenv("TEST_DATABASE_URL"); u != "" {
		return u
	}
	return config.DevDatabaseURL
}

func newDB(t testing.TB) (*pgxpool.Pool, string) {
	t.Helper()
	tmpl, err := template()
	if err != nil {
		t.Fatalf("testkit: %v\nStart PostgreSQL with `docker compose up -d --wait db`, or set TEST_DATABASE_URL.", err)
	}
	// The creation time lets a later run remove databases a killed test left behind.
	random := make([]byte, 6)
	rand.Read(random)
	name := fmt.Sprintf("%s%d_%s", testPrefix, time.Now().Unix(), hex.EncodeToString(random))

	ctx := context.Background()
	if err := admin(ctx, func(c *pgx.Conn) error {
		_, err := c.Exec(ctx, "CREATE DATABASE "+name+" TEMPLATE "+tmpl)
		return err
	}); err != nil {
		t.Fatalf("testkit: create test database: %v", err)
	}
	t.Cleanup(func() {
		if err := admin(ctx, func(c *pgx.Conn) error {
			_, err := c.Exec(ctx, "DROP DATABASE IF EXISTS "+name+" WITH (FORCE)")
			return err
		}); err != nil {
			t.Logf("testkit: drop %s: %v", name, err)
		}
	})

	address := withDatabase(adminURL(), name)
	pool, err := db.Open(ctx, address+"&pool_max_conns=8")
	if err != nil {
		t.Fatalf("testkit: %v", err)
	}
	t.Cleanup(pool.Close)
	return pool, address
}

func admin(ctx context.Context, fn func(*pgx.Conn) error) error {
	c, err := pgx.Connect(ctx, adminURL())
	if err != nil {
		return err
	}
	defer c.Close(ctx)
	return fn(c)
}

func withDatabase(raw, name string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return raw
	}
	u.Path = "/" + name
	q := u.Query()
	q.Set("timezone", "UTC")
	u.RawQuery = q.Encode()
	return u.String()
}

// prepareTemplate migrates a template once per version of the migrations. The lock
// makes parallel test processes wait for the first one.
func prepareTemplate() (string, error) {
	version, err := db.Fingerprint()
	if err != nil {
		return "", err
	}
	name := "altertmpl_" + version
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	err = admin(ctx, func(c *pgx.Conn) error {
		if _, err := c.Exec(ctx, "SELECT pg_advisory_lock(727002)"); err != nil {
			return err
		}
		dropLeftovers(ctx, c)
		var ready bool
		if err := c.QueryRow(ctx, "SELECT EXISTS (SELECT 1 FROM pg_database WHERE datname = $1)", name).Scan(&ready); err != nil || ready {
			return err
		}
		// Build under another name so that a crash never leaves a half-made template.
		building := name + "_new"
		if _, err := c.Exec(ctx, "DROP DATABASE IF EXISTS "+building+" WITH (FORCE)"); err != nil {
			return err
		}
		if _, err := c.Exec(ctx, "CREATE DATABASE "+building); err != nil {
			return err
		}
		pool, err := db.Open(ctx, withDatabase(adminURL(), building))
		if err != nil {
			return err
		}
		err = db.Migrate(ctx, pool, slog.New(slog.DiscardHandler))
		pool.Close()
		if err != nil {
			return err
		}
		_, err = c.Exec(ctx, "ALTER DATABASE "+building+" RENAME TO "+name)
		return err
	})
	return name, err
}

// dropLeftovers removes test databases more than an hour old.
func dropLeftovers(ctx context.Context, c *pgx.Conn) {
	rows, _ := c.Query(ctx, "SELECT datname FROM pg_database WHERE datname LIKE 'altertest\\_%'")
	names, _ := pgx.CollectRows(rows, pgx.RowTo[string])
	for _, name := range names {
		var created string
		if _, err := fmt.Sscanf(name, testPrefix+"%10s", &created); err != nil {
			continue
		}
		at, err := strconv.ParseInt(created, 10, 64)
		if err == nil && time.Since(time.Unix(at, 0)) > time.Hour {
			c.Exec(ctx, "DROP DATABASE IF EXISTS "+pgx.Identifier{name}.Sanitize()+" WITH (FORCE)")
		}
	}
}
