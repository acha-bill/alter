package httpx

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"
	"time"
)

func newTestMux(log *bytes.Buffer, opt Options) *Mux {
	opt.Log = slog.New(slog.NewJSONHandler(log, nil))
	opt.Authenticate = func(h http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			SetCaller(r.Context(), r.Header.Get("Test-Caller"))
			h.ServeHTTP(w, r)
		})
	}
	return New(opt)
}

func do(h http.Handler, method, path, body string, header ...string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	for i := 0; i < len(header); i += 2 {
		r.Header.Set(header[i], header[i+1])
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

func code(t *testing.T, w *httptest.ResponseRecorder) string {
	t.Helper()
	var v struct {
		Error struct{ Code, Message string }
	}
	if err := json.Unmarshal(w.Body.Bytes(), &v); err != nil {
		t.Fatalf("not an error envelope: %s", w.Body)
	}
	return v.Error.Code
}

func TestResponsesAndPrivateLogs(t *testing.T) {
	var log bytes.Buffer
	m := newTestMux(&log, Options{MaxBody: 64})
	type in struct{ Body string }
	m.Handle("POST /v1/echo/{id}", Handle(func(ctx context.Context, r *http.Request) (any, error) { return Decode[in](r) }))
	m.Handle("GET /v1/boom", Handle(func(context.Context, *http.Request) (any, error) { panic("panic-secret") }))
	m.Handle("GET /v1/fail", Handle(func(context.Context, *http.Request) (any, error) { return nil, errors.New("cause") }))
	m.Handle("GET /v1/none", Handle(func(context.Context, *http.Request) (any, error) { return nil, nil }))
	m.Handle("GET /v1/made", Handle(func(context.Context, *http.Request) (any, error) { return Created(map[string]int{"n": 1}), nil }))

	for _, tc := range []struct {
		method, path, body string
		status             int
		code               string
	}{
		{"POST", "/v1/echo/path-secret?q=query-secret", `{"Body":"body-secret"}`, 200, ""},
		{"POST", "/v1/echo/1", `{"Other":1}`, 400, "invalid_json"},
		{"POST", "/v1/echo/1", `{"Body":"a"}{}`, 400, "invalid_json"},
		{"POST", "/v1/echo/1", `{"Body":"` + strings.Repeat("x", 100) + `"}`, 413, "too_large"},
		{"GET", "/v1/boom", "", 500, "internal"},
		{"GET", "/v1/fail", "", 500, "internal"},
		{"GET", "/v1/none", "", 204, ""},
		{"GET", "/v1/made", "", 201, ""},
		{"GET", "/v1/unknown", "", 404, "not_found"},
	} {
		w := do(m, tc.method, tc.path, tc.body, "Authorization", "Bearer token-secret")
		if w.Code != tc.status {
			t.Errorf("%s %s: status %d, want %d (%s)", tc.method, tc.path, w.Code, tc.status, w.Body)
		}
		if tc.code != "" && code(t, w) != tc.code {
			t.Errorf("%s: code %q, want %q", tc.path, code(t, w), tc.code)
		}
		if w.Header().Get("X-Request-Id") == "" || w.Header().Get("X-Content-Type-Options") != "nosniff" {
			t.Errorf("%s: missing security headers", tc.path)
		}
	}
	if strings.Contains(log.String(), "-secret") {
		t.Fatalf("the log contains request content:\n%s", log.String())
	}
	if !strings.Contains(log.String(), "cause") || !strings.Contains(log.String(), "POST /v1/echo/{id}") {
		t.Fatalf("the log is missing the cause or route:\n%s", log.String())
	}
}

func TestRateLimits(t *testing.T) {
	var log bytes.Buffer
	m := newTestMux(&log, Options{PerIP: Rate{5, time.Minute}, PerProfile: Rate{2, time.Minute}})
	m.Handle("GET /v1/x", Handle(func(context.Context, *http.Request) (any, error) { return nil, nil }))
	get := func(caller, addr string) int {
		r := httptest.NewRequest("GET", "/v1/x", nil)
		r.RemoteAddr = addr
		r.Header.Set("Test-Caller", caller)
		w := httptest.NewRecorder()
		m.ServeHTTP(w, r)
		if w.Code == 429 && w.Header().Get("Retry-After") == "" {
			t.Error("429 without Retry-After")
		}
		return w.Code
	}
	got := []int{get("a", "1.1.1.1:1"), get("a", "1.1.1.1:2"), get("a", "1.1.1.1:3"), get("b", "1.1.1.1:4"), get("b", "1.1.1.1:5"), get("c", "1.1.1.1:6"), get("c", "2.2.2.2:1")}
	want := []int{204, 204, 429, 204, 204, 429, 204}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("got %v, want %v", got, want)
		}
	}
}

func TestClientIPCannotBeForged(t *testing.T) {
	trusted := []netip.Prefix{netip.MustParsePrefix("10.0.0.0/8")}
	for _, tc := range []struct{ peer, forwarded, want string }{
		{"9.9.9.9:1", "1.2.3.4", "9.9.9.9"},
		{"10.0.0.1:1", "1.2.3.4", "1.2.3.4"},
		{"10.0.0.1:1", "6.6.6.6, 1.2.3.4, 10.0.0.9", "1.2.3.4"},
		{"10.0.0.1:1", "", "10.0.0.1"},
		{"10.0.0.1:1", "2001:db8::1", "2001:db8::/64"},
	} {
		r := httptest.NewRequest("GET", "/", nil)
		r.RemoteAddr = tc.peer
		r.Header.Set("X-Forwarded-For", tc.forwarded)
		if got := clientIP(r, trusted); got != tc.want {
			t.Errorf("%+v: got %s", tc, got)
		}
	}
}

func TestPagination(t *testing.T) {
	type key struct{ N int }
	first := Paginate([]int{5, 4, 3}, 2, func(n int) any { return key{n} })
	if len(first.Items) != 2 || first.NextCursor == nil {
		t.Fatalf("unexpected page %+v", first)
	}
	var after key
	limit, more, err := Page(httptest.NewRequest("GET", "/?limit=2&cursor="+*first.NextCursor, nil), &after)
	if err != nil || !more || limit != 2 || after.N != 4 {
		t.Fatalf("limit=%d more=%v after=%+v err=%v", limit, more, after, err)
	}
	if _, _, err := Page(httptest.NewRequest("GET", "/?cursor=!!", nil), &after); err == nil {
		t.Fatal("a broken cursor was accepted")
	}
	last := Paginate[int](nil, 2, nil)
	if raw, _ := json.Marshal(last); string(raw) != `{"items":[],"next_cursor":null}` {
		t.Fatalf("got %s", raw)
	}
}
