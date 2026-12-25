package testkit

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"

	"alter/internal/platform"
	"alter/internal/platform/auth"
	"alter/internal/platform/config"
	"alter/internal/platform/httpx"
	"alter/internal/platform/jobs"
	"alter/internal/platform/realtime"
	"alter/internal/platform/storage"
)

// Env is a complete backend for one test: database, routes, jobs and realtime.
type Env struct {
	Deps  platform.Deps
	Clock *Clock
	Auth  *auth.Service

	mux         *httpx.Mux
	registry    *jobs.Registry
	databaseURL string
	server      *httptest.Server
	owner       testing.TB // the server outlives a subtest that starts it
}

// Clock starts at the real time and moves only forward, with Advance.
type Clock struct{ offset atomic.Int64 }

func (c *Clock) Now() time.Time {
	return time.Now().UTC().Add(time.Duration(c.offset.Load())).Truncate(time.Microsecond)
}

func (c *Clock) Advance(d time.Duration) { c.offset.Add(int64(d)) }

// New builds an Env. Register the packages under test with Use.
func New(t testing.TB) *Env {
	t.Helper()
	pool, address := newDB(t)
	cfg, err := config.From(func(key string) string {
		return map[string]string{"APP_ENV": config.Test, "DATABASE_URL": address}[key]
	})
	if err != nil {
		t.Fatalf("testkit: %v", err)
	}
	log := slog.New(slog.NewTextHandler(testWriter{t}, &slog.HandlerOptions{Level: slog.LevelWarn}))
	clock := &Clock{}
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	verifier, err := auth.New(ctx, cfg.Auth, pool, clock.Now)
	if err != nil {
		t.Fatalf("testkit: %v", err)
	}
	files, err := storage.New(cfg.S3)
	if err != nil {
		t.Fatalf("testkit: %v", err)
	}
	registry, err := jobs.New(pool, log, jobs.Options{Concurrency: 4, AnyKind: true, Test: true})
	if err != nil {
		t.Fatalf("testkit: %v", err)
	}
	return &Env{
		owner: t, Clock: clock, Auth: verifier, registry: registry, databaseURL: address,
		mux: httpx.New(httpx.Options{Log: log, Authenticate: verifier.Middleware}),
		Deps: platform.Deps{DB: pool, Jobs: registry.Client, Files: files, Config: cfg, Log: log,
			Clock: clock.Now},
	}
}

// Use registers the routes and workers of the packages under test.
func (e *Env) Use(modules ...platform.Module) {
	for _, m := range modules {
		m.Routes(e.mux)
		if w, ok := m.(platform.Workers); ok {
			w.Workers(e.registry.Workers)
		}
	}
}

// Router allows a test to add a route of its own.
func (e *Env) Router() httpx.Router { return e.mux }

// Member is a signed-in test person.
type Member struct {
	ID      uuid.UUID
	Subject string
	Email   string
	Token   string // valid for 30 days of Clock time
}

// Member creates an adult who has finished onboarding but has no agent yet.
func (e *Env) Member(t testing.TB, firstName string) Member {
	t.Helper()
	m := Member{Subject: uuid.NewString()}
	m.Email = strings.ToLower(firstName) + "." + m.Subject[:8] + "@example.test"
	err := e.Deps.DB.QueryRow(context.Background(), `
		INSERT INTO profiles (auth_subject, email, first_name, birth_date, onboarding_step, email_verified_at)
		VALUES ($1, $2, $3, '1990-05-01', 'done', $4) RETURNING id`,
		m.Subject, m.Email, firstName, e.Clock.Now()).Scan(&m.ID)
	if err != nil {
		t.Fatalf("testkit: create member: %v", err)
	}
	m.Token = e.Token(m.Subject, m.Email, nil)
	return m
}

// MemberWithAgent also creates the member's agent.
func (e *Env) MemberWithAgent(t testing.TB, firstName, agentName string) Member {
	t.Helper()
	m := e.Member(t, firstName)
	e.Exec(t, `INSERT INTO agents (profile_id, name, avatar_id, personality_id) VALUES ($1, $2, 'moss', 'warm_encourager')`, m.ID, agentName)
	return m
}

// Token mints a signed access token. change edits the claims before signing.
func (e *Env) Token(subject, email string, change func(jwt.MapClaims)) string {
	c := jwt.MapClaims{
		"sub": subject, "email": email, "role": "authenticated", "aud": e.Deps.Config.Auth.Audience,
		"iss": e.Deps.Config.Auth.Issuer, "iat": e.Clock.Now().Unix(), "exp": e.Clock.Now().AddDate(0, 0, 30).Unix(),
	}
	if change != nil {
		change(c)
	}
	token, err := jwt.NewWithClaims(jwt.SigningMethodHS256, c).SignedString([]byte(e.Deps.Config.Auth.JWTSecret))
	if err != nil {
		panic(err)
	}
	return token
}

// Exec runs SQL to arrange a test.
func (e *Env) Exec(t testing.TB, sql string, args ...any) {
	t.Helper()
	if _, err := e.Deps.DB.Exec(context.Background(), sql, args...); err != nil {
		t.Fatalf("testkit: %v", err)
	}
}

// Response is what a route answered.
type Response struct {
	Status int
	Header http.Header
	Body   []byte
}

// ErrorCode returns error.code, or "" when the body is not an error.
func (r Response) ErrorCode() string {
	var v struct{ Error struct{ Code string } }
	json.Unmarshal(r.Body, &v)
	return v.Error.Code
}

// Do calls a route as m. body may be nil, a string of raw JSON, or a value to encode.
func (e *Env) Do(t testing.TB, m Member, method, path string, body any) Response {
	t.Helper()
	return e.DoToken(t, m.Token, method, path, body)
}

// DoToken calls a route with any token. An empty one sends no Authorization header.
func (e *Env) DoToken(t testing.TB, token, method, path string, body any) Response {
	t.Helper()
	var reader io.Reader = http.NoBody
	switch b := body.(type) {
	case nil:
	case string:
		reader = strings.NewReader(b)
	default:
		raw, err := json.Marshal(b)
		if err != nil {
			t.Fatalf("testkit: encode body: %v", err)
		}
		reader = bytes.NewReader(raw)
	}
	r := httptest.NewRequest(method, path, reader)
	if token != "" {
		r.Header.Set("Authorization", "Bearer "+token)
	}
	w := httptest.NewRecorder()
	e.mux.ServeHTTP(w, r)
	return Response{w.Code, w.Header(), w.Body.Bytes()}
}

// Call is Do for the common case: it fails the test unless the status matches, then
// decodes the body into T.
func Call[T any](t testing.TB, e *Env, m Member, method, path string, body any, status int) T {
	t.Helper()
	res := e.Do(t, m, method, path, body)
	if res.Status != status {
		t.Fatalf("%s %s: status %d, want %d: %s", method, path, res.Status, status, res.Body)
	}
	var v T
	if len(res.Body) > 0 {
		if err := json.Unmarshal(res.Body, &v); err != nil {
			t.Fatalf("%s %s: %v: %s", method, path, err, res.Body)
		}
	}
	return v
}

// WorkJobs runs every job that is due by Clock, including jobs those jobs insert,
// and fails the test if one fails.
func (e *Env) WorkJobs(t testing.TB) {
	t.Helper()
	for _, failure := range e.TryJobs(t) {
		t.Errorf("job failed: %s", failure)
	}
}

// TryJobs is WorkJobs for tests that expect failures, which it returns. Calling it
// again retries them at once. Jobs whose worker was not registered are ignored.
func (e *Env) TryJobs(t testing.TB) []string {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	// River counts a snooze from the real time, which Clock may be hours ahead of.
	// Count it from Clock, once, or the job looks due again at once and never rests.
	snoozed := func() {
		e.Exec(t, `UPDATE river_job SET scheduled_at = scheduled_at + ($1 - clock_timestamp()),
				metadata = metadata || jsonb_build_object('testkit_snoozes', metadata->'snoozes')
			WHERE state = 'scheduled' AND metadata->'snoozes' IS DISTINCT FROM metadata->'testkit_snoozes'`, e.Clock.Now())
	}
	due := func() {
		snoozed()
		e.Exec(t, `UPDATE river_job SET state = 'available', scheduled_at = now()
			WHERE state = 'scheduled' AND scheduled_at <= $1`, e.Clock.Now())
	}
	e.Exec(t, `UPDATE river_job SET state = 'available', scheduled_at = now() WHERE state = 'retryable'`)
	var before time.Time
	if err := e.Deps.DB.QueryRow(ctx, `SELECT clock_timestamp()`).Scan(&before); err != nil {
		t.Fatalf("testkit: %v", err)
	}
	if err := e.registry.Client.Start(ctx); err != nil {
		t.Fatalf("testkit: start jobs: %v", err)
	}
	for {
		due() // a job may have scheduled another one for the current Clock time
		var busy bool
		if err := e.Deps.DB.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM river_job
			WHERE state IN ('available', 'running'))`).Scan(&busy); err != nil {
			t.Fatalf("testkit: jobs did not finish: %v", err)
		}
		if !busy {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if err := e.registry.Client.Stop(ctx); err != nil {
		t.Fatalf("testkit: stop jobs: %v", err)
	}
	snoozed() // before the test moves Clock
	rows, err := e.Deps.DB.Query(ctx, `
		SELECT kind || ': ' || (errors[cardinality(errors)]->>'error') FROM river_job
		WHERE state IN ('retryable', 'discarded', 'cancelled') AND attempted_at >= $1
		  AND errors[cardinality(errors)]->>'error' NOT LIKE '%not registered%' ORDER BY id`, before)
	if err != nil {
		t.Fatalf("testkit: %v", err)
	}
	defer rows.Close()
	var failures []string
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			t.Fatalf("testkit: %v", err)
		}
		failures = append(failures, s)
	}
	return failures
}

// Socket is a member's realtime connection.
type Socket struct{ *websocket.Conn }

// Event is a realtime message.
type Event struct {
	Type    string         `json:"type"`
	Payload map[string]any `json:"payload"`
}

// Serve starts a real server, needed only for realtime.
func (e *Env) Serve(t testing.TB) *httptest.Server {
	t.Helper()
	if e.server != nil {
		return e.server
	}
	hub := realtime.NewHub(e.databaseURL, e.Deps.Config.PublicURL, e.Deps.DB, e.Auth, e.Deps.Log, e.Clock.Now)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { hub.Run(ctx); close(done) }()
	e.mux.Public("GET /v1/realtime", hub)
	e.server = httptest.NewServer(e.mux)
	e.owner.Cleanup(func() { cancel(); <-done; e.server.Close() })
	for deadline := time.Now().Add(10 * time.Second); !hub.Listening(); time.Sleep(5 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("testkit: realtime did not start")
		}
	}
	return e.server
}

// Connect opens a realtime connection and waits until it is ready.
func (e *Env) Connect(t testing.TB, m Member) *Socket {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	conn, _, err := websocket.Dial(ctx, e.Serve(t).URL+"/v1/realtime", nil)
	if err != nil {
		t.Fatalf("testkit: %v", err)
	}
	t.Cleanup(func() { conn.CloseNow() })
	s := &Socket{conn}
	s.Send(t, map[string]string{"type": "auth", "token": m.Token})
	if ev := s.Next(t); ev.Type != "ready" {
		t.Fatalf("testkit: first event was %q", ev.Type)
	}
	return s
}

func (s *Socket) Send(t testing.TB, v any) {
	t.Helper()
	raw, _ := json.Marshal(v)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := s.Write(ctx, websocket.MessageText, raw); err != nil {
		t.Fatalf("testkit: %v", err)
	}
}

// Next waits up to five seconds for an event.
func (s *Socket) Next(t testing.TB) Event {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_, raw, err := s.Read(ctx)
	if err != nil {
		t.Fatalf("testkit: no event: %v", err)
	}
	var ev Event
	if err := json.Unmarshal(raw, &ev); err != nil {
		t.Fatalf("testkit: %v", err)
	}
	return ev
}

type testWriter struct{ t testing.TB }

func (w testWriter) Write(p []byte) (int, error) {
	defer func() { recover() }() // a background log line after the test ended
	w.t.Log(strings.TrimRight(string(p), "\n"))
	return len(p), nil
}
