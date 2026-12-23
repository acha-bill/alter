package httpx

import (
	"context"
	"log/slog"
	"net/http"
	"net/netip"
	"runtime"
	"runtime/debug"
	"strings"
	"time"

	"github.com/google/uuid"
)

// Router is what a domain package registers its routes on. Patterns use the
// standard form, such as "GET /v1/intentions/{id}".
type Router interface {
	// Handle requires a signed-in member. auth.Profile(ctx) is always set.
	Handle(pattern string, h http.Handler)
	// Public needs no token. Use it only for paths the contract marks public.
	Public(pattern string, h http.Handler)
}

type Options struct {
	Log *slog.Logger
	// Authenticate verifies the caller and stores it in the context.
	Authenticate   func(http.Handler) http.Handler
	TrustedProxies []netip.Prefix
	MaxBody        int64 // bytes; 1 MiB when zero
	PerIP          Rate  // applied to every request, before authentication
	PerProfile     Rate  // applied to signed-in requests
	HTTPS          bool  // sends Strict-Transport-Security
}

// Mux is the Router used by the server.
type Mux struct {
	opt        Options
	mux        *http.ServeMux
	perIP      *limiter
	perProfile *limiter
}

func New(opt Options) *Mux {
	if opt.MaxBody == 0 {
		opt.MaxBody = 1 << 20
	}
	m := &Mux{opt: opt, mux: http.NewServeMux(), perIP: newLimiter(opt.PerIP), perProfile: newLimiter(opt.PerProfile)}
	m.Public("/", Handle(func(context.Context, *http.Request) (any, error) {
		return nil, NotFound("There is nothing at this address.")
	}))
	return m
}

func (m *Mux) Handle(pattern string, h http.Handler) {
	limited := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !m.perProfile.allow(w, r, stateOf(r.Context()).caller) {
			return
		}
		h.ServeHTTP(w, r)
	})
	m.Public(pattern, m.opt.Authenticate(limited))
}

func (m *Mux) Public(pattern string, h http.Handler) {
	m.mux.HandleFunc(pattern, func(w http.ResponseWriter, r *http.Request) {
		stateOf(r.Context()).route = pattern
		h.ServeHTTP(w, r)
	})
}

// state follows one request so that the access log can describe it.
type state struct {
	id, route, caller, code string
	err                     error
}

type stateKey struct{}

func stateOf(ctx context.Context) *state {
	if s, ok := ctx.Value(stateKey{}).(*state); ok {
		return s
	}
	return &state{}
}

// SetCaller records who is calling, for rate limits and logs. Only auth calls it.
func SetCaller(ctx context.Context, id string) { stateOf(ctx).caller = id }

// RequestID returns the id sent in X-Request-Id.
func RequestID(ctx context.Context) string { return stateOf(ctx).id }

func (m *Mux) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	start := time.Now()
	st := &state{id: uuid.NewString()}
	r = r.WithContext(context.WithValue(r.Context(), stateKey{}, st))
	rec := &recorder{ResponseWriter: w}

	h := rec.Header()
	h.Set("X-Request-Id", st.id)
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("X-Frame-Options", "DENY")
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("Content-Security-Policy", "default-src 'none'; frame-ancestors 'none'")
	h.Set("Cache-Control", "no-store")
	if m.opt.HTTPS {
		h.Set("Strict-Transport-Security", "max-age=31536000; includeSubDomains")
	}

	defer func() {
		if p := recover(); p != nil {
			if p == http.ErrAbortHandler {
				panic(p)
			}
			// A panic value can contain member content. Runtime errors cannot.
			attrs := []any{"request_id", st.id, "route", st.route, "stack", string(debug.Stack())}
			if e, ok := p.(runtime.Error); ok {
				attrs = append(attrs, "panic", e.Error())
			}
			m.opt.Log.Error("panic", attrs...)
			if rec.status == 0 {
				st.code = internalError.Code
				write(rec, r, internalError.Status, envelope(internalError))
			}
		}
		m.log(r, rec, st, time.Since(start))
	}()

	r.Body = http.MaxBytesReader(rec, r.Body, m.opt.MaxBody)
	if !m.perIP.allow(rec, r, clientIP(r, m.opt.TrustedProxies)) {
		return
	}
	m.mux.ServeHTTP(rec, r)
}

// log never includes the URL, query, headers or bodies: only the route pattern.
func (m *Mux) log(r *http.Request, rec *recorder, st *state, took time.Duration) {
	level := slog.LevelInfo
	attrs := []any{"request_id", st.id, "method", r.Method, "route", st.route, "status", rec.status,
		"bytes", rec.bytes, "ms", took.Milliseconds()}
	if st.caller != "" {
		attrs = append(attrs, "profile_id", st.caller)
	}
	if st.code != "" {
		attrs = append(attrs, "code", st.code)
	}
	switch {
	case st.err != nil && r.Context().Err() != nil:
		attrs = append(attrs, "client_gone", true)
	case st.err != nil:
		level = slog.LevelError
		attrs = append(attrs, "error", describe(st.err))
	case st.route == "GET /healthz" || st.route == "GET /readyz":
		level = slog.LevelDebug
	}
	m.opt.Log.Log(context.WithoutCancel(r.Context()), level, "request", attrs...)
}

type recorder struct {
	http.ResponseWriter
	status int
	bytes  int
}

func (r *recorder) WriteHeader(status int) {
	if r.status == 0 {
		r.status = status
	}
	r.ResponseWriter.WriteHeader(status)
}

func (r *recorder) Write(b []byte) (int, error) {
	if r.status == 0 {
		r.status = http.StatusOK
	}
	n, err := r.ResponseWriter.Write(b)
	r.bytes += n
	return n, err
}

// Unwrap lets WebSockets and http.ResponseController reach the connection.
func (r *recorder) Unwrap() http.ResponseWriter { return r.ResponseWriter }

// clientIP trusts X-Forwarded-For only from known proxies, and then takes the
// nearest address that is not one of them, which a client cannot forge.
func clientIP(r *http.Request, trusted []netip.Prefix) string {
	peer, err := netip.ParseAddrPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	ip := peer.Addr().Unmap()
	isTrusted := func(a netip.Addr) bool {
		for _, p := range trusted {
			if p.Contains(a) {
				return true
			}
		}
		return false
	}
	hops := strings.Split(strings.Join(r.Header.Values("X-Forwarded-For"), ","), ",")
	for i := len(hops) - 1; i >= 0 && isTrusted(ip); i-- {
		next, err := netip.ParseAddr(strings.TrimSpace(hops[i]))
		if err != nil {
			break
		}
		ip = next.Unmap()
	}
	if ip.Is6() {
		// One household usually controls a whole /64.
		if p, err := ip.Prefix(64); err == nil {
			return p.String()
		}
	}
	return ip.String()
}
