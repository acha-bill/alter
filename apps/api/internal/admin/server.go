// Package admin serves the separate operator origin. The member router never registers these routes.
package admin

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"mime"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/MicahParks/keyfunc/v3"
	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/time/rate"

	"alter/internal/catalog"
)

type object = map[string]any
type principal struct {
	ID      uuid.UUID `json:"id"`
	Name    string    `json:"name"`
	Email   string    `json:"email"`
	CSRF    string    `json:"csrf"`
	Expires time.Time `json:"expires_at"`
}
type accessClaims struct {
	jwt.RegisteredClaims
	Email string `json:"email"`
	Type  string `json:"type"`
}
type actorKey struct{}

func Actor(r *http.Request) uuid.UUID { return r.Context().Value(actorKey{}).(principal).ID }

type server struct {
	pool   *pgxpool.Pool
	cat    *catalog.Catalog
	origin string
	parse  *jwt.Parser
	key    jwt.Keyfunc
	limit  *rate.Limiter
}

func New(ctx context.Context, pool *pgxpool.Pool, issuer, aud, origin string, routes *http.ServeMux) (http.Handler, error) {
	org, e := url.Parse(issuer)
	site, err := url.Parse(origin)
	if e != nil || err != nil || org.Scheme != "https" || !strings.HasSuffix(org.Hostname(), ".cloudflareaccess.com") || issuer != "https://"+org.Hostname() || aud == "" || site.Scheme != "https" || site.Hostname() == "" || origin != "https://"+site.Hostname() {
		return nil, errors.New("invalid admin authentication configuration")
	}
	keys, err := keyfunc.NewDefaultOverrideCtx(ctx, []string{issuer + "/cdn-cgi/access/certs"}, keyfunc.Override{HTTPTimeout: 8 * time.Second, RefreshUnknownKID: rate.NewLimiter(rate.Every(15*time.Second), 1), RateLimitWaitMax: time.Second})
	if err != nil {
		return nil, errors.New("cannot load Access signing keys")
	}
	return handler(pool, issuer, aud, origin, keys.Keyfunc, routes)
}
func handler(pool *pgxpool.Pool, issuer, aud, origin string, key jwt.Keyfunc, routes *http.ServeMux) (http.Handler, error) {
	cat, err := catalog.Load()
	if err != nil {
		return nil, err
	}
	s := server{pool: pool, cat: cat, origin: origin, key: key, limit: rate.NewLimiter(20, 100), parse: jwt.NewParser(jwt.WithValidMethods([]string{"RS256"}), jwt.WithAudience(aud), jwt.WithIssuer(issuer), jwt.WithExpirationRequired(), jwt.WithIssuedAt(), jwt.WithLeeway(5*time.Second))}
	routes.HandleFunc("GET /admin-api/check", func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(204) })
	routes.HandleFunc("GET /admin-api/session", func(w http.ResponseWriter, r *http.Request) { respond(w, 200, r.Context().Value(actorKey{})) })
	routes.HandleFunc("GET /admin-api/audit", s.history)
	routes.HandleFunc("GET /admin-api/admins", s.admins)
	routes.HandleFunc("POST /admin-api/admins", s.grant)
	routes.HandleFunc("DELETE /admin-api/admins/{id}", s.grant)
	routes.HandleFunc("GET /admin-api/world", s.world)
	for _, path := range []string{"PUT /admin-api/world", "POST /admin-api/residents", "PUT /admin-api/residents/{id}", "DELETE /admin-api/residents/{id}"} {
		routes.HandleFunc(path, s.changeWorld)
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /readyz", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()
		var ready bool
		if err := pool.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM admin_world)").Scan(&ready); err != nil || !ready {
			w.WriteHeader(503)
			return
		}
		w.WriteHeader(200)
		_, _ = w.Write([]byte("ok"))
	})
	mux.Handle("/admin-api/", s.protect(routes))
	return mux, nil
}
func (s *server) protect(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "private, no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		if !s.limit.Allow() {
			problem(w, 429, "Please wait a moment and try again.")
			return
		}
		raw := r.Header.Get("Cf-Access-Jwt-Assertion")
		var c accessClaims
		_, err := s.parse.ParseWithClaims(raw, &c, s.key)
		if err != nil || c.Type != "app" || c.Subject == "" || c.Email == "" || c.IssuedAt == nil || c.ExpiresAt == nil || time.Since(c.IssuedAt.Time) > 31*time.Minute {
			problem(w, 401, "Sign in with Cloudflare Access.")
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
		defer cancel()
		var u principal
		// Do not use an address supplied by a browser header or a member session.
		err = s.pool.QueryRow(ctx, `SELECT p.id,p.first_name,p.email FROM profiles p JOIN admin_grants a ON p.id=a.profile_id
 WHERE lower(p.email)=lower($1) AND p.email_verified_at IS NOT NULL AND NOT p.synthetic AND p.deleted_at IS NULL
 AND p.suspended_at IS NULL AND a.revoked_at IS NULL AND a.identity_hash=sha256(convert_to(p.auth_subject||':'||lower(p.email),'UTF8'))
 AND NOT EXISTS(SELECT 1 FROM profiles other WHERE other.id<>p.id AND other.deleted_at IS NULL AND lower(other.email)=lower(p.email))`, c.Email).Scan(&u.ID, &u.Name, &u.Email)
		if errors.Is(err, pgx.ErrNoRows) {
			problem(w, 403, "This account does not have administrator access.")
			return
		}
		if err != nil {
			failure(w, err)
			return
		}
		hash := sha256.Sum256([]byte("sayhi-admin-csrf:" + raw))
		u.CSRF = base64.RawURLEncoding.EncodeToString(hash[:])
		u.Expires = c.ExpiresAt.Time
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			media, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
			if media != "application/json" || r.Header.Get("Origin") != s.origin || subtle.ConstantTimeCompare([]byte(u.CSRF), []byte(r.Header.Get("X-CSRF-Token"))) != 1 {
				problem(w, 403, "Refresh the page before saving.")
				return
			}
			if time.Since(c.IssuedAt.Time) > 10*time.Minute && !(r.URL.Path == "/admin-api/world" || strings.HasPrefix(r.URL.Path, "/admin-api/residents") || r.URL.Path == "/admin-api/notifications/preview") {
				problem(w, 428, "Sign in again before making this change.")
				return
			}
			r.Body = http.MaxBytesReader(w, r.Body, 32<<10)
		}
		next.ServeHTTP(w, r.WithContext(context.WithValue(ctx, actorKey{}, u)))
	})
}

func respond(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
func problem(w http.ResponseWriter, status int, message string) {
	respond(w, status, object{"error": message})
}
func failure(w http.ResponseWriter, err error) {
	var e *pgconn.PgError
	code := "internal"
	if errors.As(err, &e) {
		code = e.Code
	}
	slog.Error("admin request failed", "sqlstate", code)
	problem(w, 500, "Could not complete this operation. Please try again.")
}
func decode(r *http.Request, v any) bool {
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	return dec.Decode(v) == nil && dec.Decode(new(any)) == io.EOF
}
func Audit(ctx context.Context, tx pgx.Tx, actor uuid.UUID, action, target string, details any) error {
	_, err := tx.Exec(ctx, "INSERT INTO admin_audit(actor_id,action,target,details) VALUES($1,$2,$3,$4::jsonb)", actor, action, target, details)
	return err
}
