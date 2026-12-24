// Package auth verifies Supabase access tokens and maps them to profiles.
// Supabase owns credentials and sessions; everything a member may do is decided here.
package auth

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/MicahParks/keyfunc/v3"
	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/time/rate"

	"alter/internal/platform/config"
	"alter/internal/platform/httpx"
)

var (
	ErrUnauthenticated = httpx.Error{Status: http.StatusUnauthorized, Code: "unauthenticated", Message: "Sign in to continue."}
	ErrDeleted         = httpx.Error{Status: http.StatusUnauthorized, Code: "account_deleted", Message: "This account was deleted."}
	ErrSuspended       = httpx.Error{Status: http.StatusForbidden, Code: "account_suspended", Message: "This account is suspended. Contact support if you think that is a mistake."}
)

// Caller is the verified member making a request.
type Caller struct {
	ID             uuid.UUID
	Subject        string // Supabase user id; only account deletion needs it
	Email          string // verified
	FirstName      string
	Role           string // member or moderator
	OnboardingStep string
	Timezone       string
	Synthetic      bool
}

func (c Caller) IsModerator() bool { return c.Role == "moderator" }

type callerKey struct{}

// Profile returns the verified caller. It panics on a route registered as Public,
// because continuing without a caller would be worse than a 500.
func Profile(ctx context.Context) Caller {
	c, ok := ctx.Value(callerKey{}).(Caller)
	if !ok {
		panic(errors.New("auth.Profile used on a public route"))
	}
	return c
}

// Moderator limits a route to moderators. Everyone else sees a 404.
func Moderator(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !Profile(r.Context()).IsModerator() {
			httpx.WriteError(w, r, httpx.NotFound("There is nothing at this address."))
			return
		}
		h.ServeHTTP(w, r)
	})
}

type Service struct {
	cfg    config.Auth
	pool   *pgxpool.Pool
	now    func() time.Time
	jwks   jwt.Keyfunc
	parser *jwt.Parser
}

// New prepares token verification. ctx ends the background refresh of signing keys.
func New(ctx context.Context, cfg config.Auth, pool *pgxpool.Pool, now func() time.Time) (*Service, error) {
	s := &Service{cfg: cfg, pool: pool, now: now}
	var methods []string
	if cfg.JWTSecret != "" {
		methods = append(methods, "HS256")
	}
	if cfg.JWKSURL != "" {
		methods = append(methods, "RS256", "ES256")
		keys, err := keyfunc.NewDefaultOverrideCtx(ctx, []string{cfg.JWKSURL}, keyfunc.Override{
			HTTPTimeout: 10 * time.Second,
			// A made-up key id may cause one refresh every ten seconds, no more.
			RefreshUnknownKID: rate.NewLimiter(rate.Every(10*time.Second), 1),
			RateLimitWaitMax:  time.Second,
		})
		if err != nil {
			return nil, fmt.Errorf("load signing keys: %w", err)
		}
		s.jwks = keys.Keyfunc
	}
	if len(methods) == 0 {
		return nil, errors.New("auth needs SUPABASE_JWT_SECRET or SUPABASE_JWKS_URL")
	}
	s.parser = jwt.NewParser(
		jwt.WithValidMethods(methods), // refuses "none" and any algorithm without a key
		jwt.WithIssuer(cfg.Issuer),
		jwt.WithAudience(cfg.Audience),
		jwt.WithExpirationRequired(),
		jwt.WithTimeFunc(now),
	)
	return s, nil
}

type claims struct {
	jwt.RegisteredClaims
	SessionID string `json:"session_id"`
	Email     string `json:"email"`
	Role      string `json:"role"`
	Anonymous bool   `json:"is_anonymous"`
}

// key picks the key by algorithm family, so a public key can never be used as an
// HMAC secret.
func (s *Service) key(t *jwt.Token) (any, error) {
	if _, ok := t.Method.(*jwt.SigningMethodHMAC); ok {
		return []byte(s.cfg.JWTSecret), nil
	}
	return s.jwks(t)
}

func (s *Service) verify(token string) (claims, error) {
	var c claims
	if _, err := s.parser.ParseWithClaims(token, &c, s.key); err != nil {
		return c, ErrUnauthenticated
	}
	// Service and anonymous tokens are signed with the same key. Neither is a member.
	if _, err := uuid.Parse(c.Subject); err != nil || c.Role != "authenticated" || c.Anonymous || c.Email == "" {
		return c, ErrUnauthenticated
	}
	c.Email = strings.ToLower(c.Email)
	return c, nil
}

// Authenticate verifies token and returns its profile, creating the profile on the
// first request. It also returns when the token expires.
//
// The email claim counts as verified: Supabase starts a session only for a
// confirmed address, so email confirmation must stay on in every environment.
// user_metadata.email_verified is ignored because a member can edit it.
func (s *Service) Authenticate(ctx context.Context, token string) (Caller, time.Time, error) {
	c, err := s.verify(token)
	if err != nil {
		return Caller{}, time.Time{}, err
	}
	// Both HTTP and WebSocket handshakes (including refresh) pass this gate.
	// Do not load, update or provision a profile until the session is verified.
	if s.cfg.TurnstileSecret != "" {
		id, err := sessionID(c)
		if err != nil {
			return Caller{}, time.Time{}, err
		}
		var verified bool
		if err := s.pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM verified_sessions WHERE session_id = $1)`, id).Scan(&verified); err != nil {
			return Caller{}, time.Time{}, err
		}
		if !verified {
			return Caller{}, time.Time{}, errVerificationRequired
		}
	}
	caller, err := s.load(ctx, c)
	if errors.Is(err, pgx.ErrNoRows) {
		err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error { return s.create(ctx, tx, c) })
		if err != nil && !errors.Is(err, pgx.ErrNoRows) { // no rows: deleted, or another request was first
			return Caller{}, time.Time{}, err
		}
		caller, err = s.load(ctx, c)
		if errors.Is(err, pgx.ErrNoRows) {
			err = ErrDeleted
		}
	}
	return caller, c.ExpiresAt.Time, err
}

func (s *Service) load(ctx context.Context, token claims) (Caller, error) {
	c := Caller{Subject: token.Subject}
	var suspended, deleted bool
	var seen, verified *time.Time
	err := s.pool.QueryRow(ctx, `
		SELECT id, email, first_name, role, onboarding_step, timezone, synthetic,
		       suspended_at IS NOT NULL, deleted_at IS NOT NULL, last_seen_at, email_verified_at
		FROM profiles WHERE auth_subject = $1`, token.Subject).
		Scan(&c.ID, &c.Email, &c.FirstName, &c.Role, &c.OnboardingStep, &c.Timezone, &c.Synthetic, &suspended, &deleted, &seen, &verified)
	switch {
	case err != nil:
		return Caller{}, err
	case deleted:
		return Caller{}, ErrDeleted
	case suspended:
		return Caller{}, ErrSuspended
	}
	now := s.now()
	// Another device may still hold a token from before the address changed. Only
	// a token issued since then may change it again. Tokens count whole seconds.
	newer := verified == nil || token.IssuedAt != nil && !token.IssuedAt.Time.Before(verified.Truncate(time.Second))
	if c.Email != token.Email && newer {
		if _, err := s.pool.Exec(ctx, `UPDATE profiles SET email = $2, email_verified_at = $3, updated_at = $3 WHERE id = $1`, c.ID, token.Email, now); err != nil {
			return Caller{}, err
		}
		c.Email = token.Email
	}
	if seen == nil || now.Sub(*seen) > 5*time.Minute {
		if _, err := s.pool.Exec(ctx, `UPDATE profiles SET last_seen_at = $2 WHERE id = $1`, c.ID, now); err != nil {
			return Caller{}, err
		}
	}
	return c, nil
}

// Active reports whether the account may still be connected.
func (s *Service) Active(ctx context.Context, id uuid.UUID) (bool, error) {
	var ok bool
	err := s.pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM profiles
		WHERE id = $1 AND suspended_at IS NULL AND deleted_at IS NULL)`, id).Scan(&ok)
	return ok, err
}

func bearer(r *http.Request) string {
	scheme, token, _ := strings.Cut(r.Header.Get("Authorization"), " ")
	if !strings.EqualFold(scheme, "Bearer") {
		return ""
	}
	return strings.TrimSpace(token)
}

// Middleware authenticates HTTP requests from the Authorization header only.
func (s *Service) Middleware(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		token := bearer(r)
		if token == "" {
			w.Header().Set("WWW-Authenticate", "Bearer")
			httpx.WriteError(w, r, ErrUnauthenticated)
			return
		}
		caller, _, err := s.Authenticate(r.Context(), token)
		if err != nil {
			if errors.Is(err, ErrUnauthenticated) {
				w.Header().Set("WWW-Authenticate", `Bearer error="invalid_token"`)
			}
			httpx.WriteError(w, r, err)
			return
		}
		httpx.SetCaller(r.Context(), caller.ID.String())
		h.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), callerKey{}, caller)))
	})
}
