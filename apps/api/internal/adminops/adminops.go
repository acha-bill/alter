// Package adminops implements admin-only operations. Register this mux exclusively
// behind the admin service's Access, session, CSRF and step-up middleware.
package adminops

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"alter/internal/account"
	"alter/internal/chat"
	"alter/internal/entitlement"
	"alter/internal/notify"
	"alter/internal/platform"
	"alter/internal/platform/config"
	"alter/internal/platform/db"
	"alter/internal/platform/httpx"
	"alter/internal/platform/jobs"
	"alter/internal/safety"
)

type object = map[string]any

type service struct {
	platform.Deps
	actor    func(*http.Request) uuid.UUID
	audit    func(context.Context, pgx.Tx, uuid.UUID, string, string, any) error
	notes    *notify.Service
	plans    *entitlement.Service
	safety   *safety.Service
	accounts *account.Service
}

// Register adds operations to the private admin mux. It starts no workers.
func Register(mux *http.ServeMux, pool *pgxpool.Pool, actor func(*http.Request) uuid.UUID, audit func(context.Context, pgx.Tx, uuid.UUID, string, string, any) error) {
	registry, err := jobs.New(pool, slog.Default(), jobs.Options{})
	if err != nil {
		panic("admin: could not initialize job client")
	}
	deps := platform.Deps{DB: pool, Jobs: registry.Client, Log: slog.Default(), Clock: func() time.Time { return time.Now().UTC() }, Config: config.Config{PublicURL: strings.TrimRight(os.Getenv("PUBLIC_URL"), "/")}}
	deps.Config.Email.Disabled = os.Getenv("ADMIN_EMAIL_ENABLED") != "true"
	notes := notify.New(deps)
	notes.QueueWebPush = os.Getenv("ADMIN_PUSH_ENABLED") == "true"
	chats := chat.New(deps, nil, nil)
	accounts := account.New(deps)
	notes.Workers(registry.Workers)
	chats.Workers(registry.Workers)
	accounts.Workers(registry.Workers)
	s := &service{Deps: deps, actor: actor, audit: audit, notes: notes, plans: entitlement.New(deps), safety: safety.New(deps, chats, notes, nil), accounts: accounts}
	for pattern, handler := range map[string]httpx.Func{
		"GET /admin-api/overview":                s.overview,
		"GET /admin-api/members":                 s.members,
		"GET /admin-api/members/{id}":            s.member,
		"POST /admin-api/members/{id}/actions":   s.memberAction,
		"GET /admin-api/reports":                 s.reports,
		"POST /admin-api/reports/{id}/actions":   s.reportAction,
		"GET /admin-api/notifications":           s.notifications,
		"POST /admin-api/notifications/test":     s.testNotice,
		"POST /admin-api/notifications/preview":  s.preview,
		"POST /admin-api/notifications/announce": s.announce,
		"GET /admin-api/health":                  s.health,
		"POST /admin-api/jobs/{id}/retry":        s.retry,
	} {
		mux.Handle(pattern, s.wrap(handler))
	}
}

func (s *service) wrap(handler httpx.Func) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		r.Body = http.MaxBytesReader(w, r.Body, 16<<10)
		result, err := s.handle(r, handler)
		if err != nil {
			var problem httpx.Error
			var tooLarge *http.MaxBytesError
			if errors.As(err, &tooLarge) {
				problem = httpx.Error{Status: http.StatusRequestEntityTooLarge, Code: "too_large", Message: "This request is too large."}
			} else if !errors.As(err, &problem) {
				problem = httpx.Error{Status: 500, Code: "internal", Message: "Could not complete this operation. Refresh and try again."}
				// Never log member details, report content, request bodies or raw DB errors.
				s.Log.Error("admin operation failed", "route", r.Pattern, "type", errorCode(err))
			}
			w.WriteHeader(problem.Status)
			result = object{"error": object{"code": problem.Code, "message": problem.Message}}
		}
		_ = json.NewEncoder(w).Encode(result)
	})
}

func errorCode(err error) string {
	var state interface{ SQLState() string }
	if errors.As(err, &state) {
		return state.SQLState()
	}
	return "internal"
}

func (s *service) handle(r *http.Request, handler httpx.Func) (any, error) {
	ctx := r.Context()
	if err := requireAdmin(ctx, s.DB, s.actor(r), false); err != nil {
		return nil, err
	}
	return handler(ctx, r)
}

func requireAdmin(ctx context.Context, q db.Querier, actor uuid.UUID, lock bool) error {
	query := `SELECT 1 FROM admin_grants g JOIN profiles p ON p.id=g.profile_id
 WHERE g.profile_id=$1 AND g.revoked_at IS NULL AND p.suspended_at IS NULL AND p.deleted_at IS NULL AND NOT p.synthetic
 AND p.email_verified_at IS NOT NULL AND g.identity_hash=sha256(convert_to(p.auth_subject||':'||lower(p.email),'UTF8'))`
	if lock {
		query += " FOR SHARE OF g"
	}
	var ok int
	err := q.QueryRow(ctx, query, actor).Scan(&ok)
	if errors.Is(err, pgx.ErrNoRows) {
		return httpx.NotFound("Not found.")
	}
	return err
}

func (s *service) change(ctx context.Context, r *http.Request, action, target string, meta object, fn func(pgx.Tx) error) (any, error) {
	actor := s.actor(r)
	err := db.Tx(ctx, s.DB, func(tx pgx.Tx) error {
		if err := requireAdmin(ctx, tx, actor, true); err != nil {
			return err
		}
		if err := fn(tx); err != nil {
			return err
		}
		return s.audit(ctx, tx, actor, action, target, meta)
	})
	return object{"ok": true}, err
}

func days(r *http.Request) (int, error) {
	switch r.URL.Query().Get("days") {
	case "", "7":
		return 7, nil
	case "1":
		return 1, nil
	case "30":
		return 30, nil
	case "90":
		return 90, nil
	}
	return 0, httpx.Invalid("Choose 1, 7, 30 or 90 days.")
}

func paging(r *http.Request) (int, int, error) {
	q := r.URL.Query()
	offset, err := strconv.Atoi(q.Get("offset"))
	if q.Get("offset") != "" && (err != nil || offset < 0 || offset > 10000000) {
		return 0, 0, httpx.Invalid("Choose a valid page.")
	}
	limit := 30
	if q.Get("limit") != "" {
		limit, err = strconv.Atoi(q.Get("limit"))
		if err != nil || limit < 1 || limit > 100 {
			return 0, 0, httpx.Invalid("Choose between 1 and 100 items.")
		}
	}
	return offset, limit, nil
}

func valid(s string, min, max int) bool {
	n := utf8.RuneCountInString(s)
	return n >= min && n <= max && !strings.ContainsRune(s, 0)
}

func singleJSON(ctx context.Context, q db.Querier, sql string, args ...any) (json.RawMessage, error) {
	var data json.RawMessage
	err := q.QueryRow(ctx, sql, args...).Scan(&data)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, httpx.NotFound("This record could not be found.")
	}
	return data, err
}
