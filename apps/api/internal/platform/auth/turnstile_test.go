package auth_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"

	"alter/internal/platform/auth"
	"alter/internal/platform/config"
	"alter/internal/platform/httpx"
	"alter/internal/platform/realtime"
	"alter/internal/platform/testkit"
)

type verifyTransport func(*http.Request) (*http.Response, error)

func (f verifyTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestTurnstileConfig(t *testing.T) {
	env := map[string]string{"APP_ENV": "test", "PUBLIC_URL": "https://app.example:3040", "TURNSTILE_ENABLED": "true"}
	get := func(k string) string { return env[k] }
	if _, err := config.From(get); err == nil || !strings.Contains(err.Error(), "TURNSTILE_SECRET") {
		t.Fatal("enabled challenge started without a key")
	}
	env["TURNSTILE_SECRET"] = "synthetic-key"
	delete(env, "TURNSTILE_ENABLED")
	c, err := config.From(get)
	if err != nil || c.Auth.TurnstileHost != "app.example" || c.Auth.TurnstileSecret == "" {
		t.Fatal("the secret alone must enable the challenge on the public hostname")
	}
}

func TestVerifySessionBeforeProvisioning(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	count := func(query string) int {
		t.Helper()
		var n int
		if err := e.Deps.DB.QueryRow(t.Context(), query).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	cfg := e.Deps.Config.Auth
	cfg.TurnstileSecret, cfg.TurnstileHost = "synthetic-key", "app.example"
	service, err := auth.New(t.Context(), cfg, e.Deps.DB, e.Clock.Now)
	if err != nil {
		t.Fatal(err)
	}
	subject, session := uuid.NewString(), uuid.NewString()
	token := func(sid string) string {
		return e.Token(subject, "member@example.test", func(c jwt.MapClaims) {
			if sid != "" {
				c["session_id"] = sid
			}
			c["jti"] = uuid.NewString()
		})
	}
	signed := token(session)
	const good = `{"success":true,"hostname":"app.example","action":"google_login"}`
	calls := 0
	transport := verifyTransport(func(r *http.Request) (*http.Response, error) {
		calls++
		if r.Method != "POST" || r.URL.String() != "https://challenges.cloudflare.com/turnstile/v0/siteverify" || r.PostFormValue("secret") != cfg.TurnstileSecret || r.Header.Get("Authorization") != "" {
			t.Fatal("unexpected verification request")
		}
		body, status := good, 200
		switch r.PostFormValue("response") {
		case "expired":
			body = strings.Replace(good, "true", "false", 1)
		case "host":
			body = strings.Replace(good, "app.example", "other.example", 1)
		case "action":
			body = strings.Replace(good, "google_login", "registration", 1)
		case "malformed":
			body = good + "garbage"
		case "unavailable":
			status = 503
		case "network":
			return nil, context.DeadlineExceeded
		case "valid":
		default:
			t.Fatal("unexpected proof")
		}
		return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(body))}, nil
	})
	mux := httpx.New(httpx.Options{Log: e.Deps.Log, Authenticate: service.Middleware})
	mux.Public("POST /v1/auth/verify", service.SessionVerifier(transport))
	mux.Handle("GET /v1/me", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if auth.Profile(r.Context()).Subject != subject {
			t.Error("wrong member")
		}
		w.WriteHeader(200)
	}))
	check := func(jwtToken, proof string, want int) {
		t.Helper()
		method, path := "POST", "/v1/auth/verify"
		if proof == "protected" {
			method, path = "GET", "/v1/me"
		}
		body, _ := json.Marshal(map[string]string{"token": proof})
		req := httptest.NewRequest(method, path, strings.NewReader(string(body)))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer "+jwtToken)
		res := httptest.NewRecorder()
		mux.ServeHTTP(res, req)
		if res.Code != want {
			t.Fatalf("wanted %d got %d", want, res.Code)
		}
	}
	for _, bad := range []string{"", "not-a-jwt", token(""), token("invalid"), token(uuid.Nil.String())} {
		check(bad, "valid", 401)
		check(bad, "protected", 401)
	}
	e.Auth = service // the real WebSocket hub authenticates frames with this service
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	conn, _, err := websocket.Dial(ctx, e.Serve(t).URL+"/v1/realtime", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.CloseNow()
	socket := &testkit.Socket{Conn: conn}
	socket.Send(t, map[string]string{"type": "auth", "token": signed})
	if _, _, err := conn.Read(ctx); websocket.CloseStatus(err) != realtime.CloseUnauthorized {
		t.Fatal("unverified session reached realtime")
	}
	check(signed, "protected", 403)
	check(signed, "", 403)
	check(signed, strings.Repeat("x", 2049), 403)
	if calls != 0 {
		t.Fatal("invalid input reached Cloudflare")
	}
	for _, bad := range []string{"host", "action", "expired", "unavailable", "network", "malformed"} {
		check(signed, bad, 403)
	}
	if count(`SELECT count(*) FROM profiles`) != 0 || count(`SELECT count(*) FROM verified_sessions`) != 0 {
		t.Fatal("failed checks left account or session records")
	}
	check(signed, "valid", 204)
	if count(`SELECT count(*) FROM profiles`) != 0 || count(`SELECT count(*) FROM verified_sessions`) != 1 {
		t.Fatal("verification must record only the session")
	}
	e.Connect(t, testkit.Member{Token: token(session)})
	check(token(session), "protected", 200)
	check(token(uuid.NewString()), "protected", 403)
	if count(`SELECT count(*) FROM profiles`) != 1 {
		t.Fatal("unexpected profile count")
	}
}
