package ops

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"alter/internal/platform/config"
	"alter/internal/platform/testkit"
)

func TestMeterSummary(t *testing.T) {
	t.Parallel()
	var out bytes.Buffer
	plain := slog.New(slog.NewJSONHandler(&out, nil))
	m := NewMeter(plain.Handler())
	log := slog.New(m).With("process", "api")
	ctx := context.Background()
	for i := range 100 {
		log.Info("request", "route", "GET /v1/me", "status", 200, "ms", int64(i+1))
	}
	log.Info("request", "route", "GET /v1/realtime", "status", 101, "ms", int64(900_000))
	log.Error("request", "route", "GET /v1/world", "status", 500, "ms", int64(1))
	log.Error("request", "route", "GET /v1/me", "status", 500, "ms", int64(1), "client_gone", true)
	log.Info("request", "route", "GET /v1/me", "status", 429, "ms", int64(1))
	log.Info("llm call", "outcome", "ok", "cost_micros", int64(120))
	log.Warn("llm call", "outcome", "invalid", "cost_micros", int64(0))
	log.Warn("llm call", "outcome", "budget", "cost_micros", int64(0))
	log.Log(ctx, slog.LevelInfo, "something else", "status", 500)

	out.Reset()
	m.Flush(log)
	var lines []map[string]any
	for dec := json.NewDecoder(&out); dec.More(); {
		var l map[string]any
		if err := dec.Decode(&l); err != nil {
			t.Fatal(err)
		}
		lines = append(lines, l)
	}
	if len(lines) != 2 {
		t.Fatalf("%d lines: %v", len(lines), lines)
	}
	for key, want := range map[string]any{"process": "api", "kind": "http", "requests": 104.0, "errors_5xx": 1.0,
		"rate_limited": 1.0, "refused_4xx": 0.0, "most_errors": "GET /v1/world", "p95_ms": 95.0} {
		if lines[0][key] != want {
			t.Errorf("http %s: %v, want %v", key, lines[0][key], want)
		}
	}
	for key, want := range map[string]any{"kind": "llm", "calls": 2.0, "fallbacks": 2.0, "cost_micros": 120.0} {
		if lines[1][key] != want {
			t.Errorf("llm %s: %v, want %v", key, lines[1][key], want)
		}
	}
	out.Reset()
	if m.Flush(log); out.Len() > 0 {
		t.Errorf("a quiet interval wrote %s", out.String())
	}
}

func TestStatus(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	ctx := context.Background()
	m := e.Member(t, "Zebulon")
	cfg := e.Deps.Config
	cfg.OpenAI.APIKey, cfg.S3.Endpoint = "sk-hidden-value", "http://127.0.0.1:1"

	e.Exec(t, `INSERT INTO river_job (kind, args, state, max_attempts, scheduled_at) VALUES ('late.job', '{"body":"hidden text"}', 'available', 3, now() - interval '20 minutes')`)
	e.Exec(t, `INSERT INTO river_job (kind, args, state, max_attempts, finalized_at) VALUES ('broken.job', '{}', 'discarded', 3, now()), ('old.job', '{}', 'discarded', 3, now() - interval '3 days')`)
	e.Exec(t, `INSERT INTO inference_usage (profile_id, purpose, model, input_tokens, output_tokens, cost_micros, ok) VALUES ($1, 'chat', 'x', 1, 1, 9000000, true)`, m.ID)
	e.Exec(t, `INSERT INTO account_deletions (auth_subject, requested_at) VALUES ('x', now() - interval '3 days')`)
	r, err := Read(ctx, e.Deps.DB, cfg, 10)
	if err != nil {
		t.Fatal(err)
	}
	if q := r.Queue; q.Waiting != 1 || q.GivenUp != 1 || q.Oldest < 19*time.Minute || len(q.Failing) != 1 || q.Failing[0].Kind != "broken.job" {
		t.Errorf("queue: %+v", q)
	}
	var out bytes.Buffer
	if err := r.Print(&out); err != nil {
		t.Fatal(err)
	}
	text := out.String()
	for _, want := range []string{"broken.job: 1", "File storage does not answer", "due job has waited 20 minutes", "1 jobs gave up",
		"unfinished for 3 days", "90% of this month's cap", "US$9.00 this month"} {
		if !strings.Contains(text, want) {
			t.Errorf("missing %q in:\n%s", want, text)
		}
	}
	for _, private := range []string{"Zebulon", "@", "hidden", m.ID.String()} {
		if strings.Contains(text, private) {
			t.Errorf("the summary contains %q", private)
		}
	}
}

// A restored backup contains a member who deleted their account after it was made.
func TestReapplyDeletions(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	ctx := context.Background()
	gone, kept := e.Member(t, "Gone"), e.Member(t, "Kept")
	subject := func(id uuid.UUID) (s string) {
		if err := e.Deps.DB.QueryRow(ctx, `SELECT auth_subject FROM profiles WHERE id = $1`, id).Scan(&s); err != nil {
			t.Fatal(err)
		}
		return s
	}
	never := uuid.NewString() // joined and left after the backup
	list, err := ReadDeletions(strings.NewReader(subject(gone.ID) + "\t2026-01-02T03:04:05Z\n" + never + "\t2026-01-02T03:04:05Z\n"))
	if err != nil {
		t.Fatal(err)
	}
	for range 2 {
		back, err := Reapply(ctx, e.Deps.DB, list)
		if err != nil || back != 1 {
			t.Fatalf("%d members had come back, err %v", back, err)
		}
	}
	count := func(sql string, args ...any) (n int) {
		if err := e.Deps.DB.QueryRow(ctx, sql, args...).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	if n := count(`SELECT count(*) FROM profiles WHERE deleted_at IS NOT NULL AND id = $1`, gone.ID); n != 1 {
		t.Error("the member is still active")
	}
	if n := count(`SELECT count(*) FROM profiles WHERE deleted_at IS NOT NULL AND id = $1`, kept.ID); n != 0 {
		t.Error("another member was removed")
	}
	// Exactly what account.sweep picks up, and nothing for somebody without a profile.
	if n := count(`SELECT count(*) FROM account_deletions WHERE completed_at IS NULL`); n != 1 {
		t.Errorf("%d erasures to do", n)
	}
	for _, bad := range []string{"nonsense", "a\tb", uuid.NewString()} {
		if _, err := ReadDeletions(strings.NewReader(bad)); err == nil {
			t.Errorf("accepted %q", bad)
		}
	}
}

func TestWithoutSignIn(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	ctx := context.Background()
	gone, kept := e.Member(t, "Gone"), e.Member(t, "Kept")
	var lost, there string
	e.Deps.DB.QueryRow(ctx, `SELECT auth_subject FROM profiles WHERE id = $1`, gone.ID).Scan(&lost)
	e.Deps.DB.QueryRow(ctx, `SELECT auth_subject FROM profiles WHERE id = $1`, kept.ID).Scan(&there)
	code := "user_not_found"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Errorf("%s changes the auth service", r.Method)
		}
		if strings.HasSuffix(r.URL.Path, there) {
			json.NewEncoder(w).Encode(map[string]string{"id": there})
			return
		}
		w.WriteHeader(404)
		json.NewEncoder(w).Encode(map[string]string{"error_code": code})
	}))
	defer srv.Close()
	auth := config.Auth{AdminURL: srv.URL, ServiceRoleKey: "k"}
	list, checked, err := WithoutSignIn(ctx, e.Deps.DB, auth, srv.Client())
	if err != nil || checked != 2 || len(list) != 1 || list[0].Subject != lost {
		t.Fatalf("list %v, checked %d, err %v", list, checked, err)
	}
	// A 404 that does not name a missing user is a wrong address, not a deletion.
	code = ""
	if _, _, err := WithoutSignIn(ctx, e.Deps.DB, auth, srv.Client()); err == nil {
		t.Fatal("a wrong address counted as a deletion")
	}
}

// A new secret key is refused in the Authorization header. A legacy one needs it.
func TestSecretKeyHeaders(t *testing.T) {
	t.Parallel()
	for key, authorization := range map[string]string{"sb_secret_made-up": "", "legacy.jwt": "Bearer legacy.jwt"} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Header.Get("apikey") != key || r.Header.Get("Authorization") != authorization {
				t.Errorf("%.6s: apikey sent %v, Authorization sent %v", key, r.Header.Get("apikey") != "", r.Header.Get("Authorization") != "")
			}
			json.NewEncoder(w).Encode(map[string]string{"id": "someone"})
		}))
		found, err := signInExists(context.Background(), config.Auth{AdminURL: srv.URL, ServiceRoleKey: key}, srv.Client(), "someone")
		srv.Close()
		if err != nil || !found {
			t.Error(found, err)
		}
	}
}

func TestDamagedAndUnsafeBackups(t *testing.T) {
	t.Parallel()
	for _, key := range []string{"../x", "/etc/x", "a/../../x"} {
		if _, err := inside(t.TempDir(), key); err == nil {
			t.Errorf("accepted %q", key)
		}
	}
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, objectsList), []byte("{broken"), 0o600)
	if _, err := readList(dir); err == nil {
		t.Error("accepted a damaged list")
	}
}
