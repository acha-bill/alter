package admin

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"alter/internal/platform/db"
)

const grantSQL = `INSERT INTO admin_grants(profile_id,identity_hash)
 SELECT id,sha256(convert_to(auth_subject||':'||lower(email),'UTF8')) FROM profiles WHERE id=$1
 ON CONFLICT(profile_id) DO UPDATE SET granted_at=now(),revoked_at=NULL,identity_hash=excluded.identity_hash
 WHERE admin_grants.revoked_at IS NOT NULL`

// Bootstrap is deliberately not called by normal server startup. The tombstone
// remains after revocation or deletion, so restarting a deployment cannot grant access.
func Bootstrap(ctx context.Context, pool *pgxpool.Pool, subject uuid.UUID, email string) error {
	if subject == uuid.Nil || email == "" {
		return errors.New("an existing verified account is required")
	}
	return db.Tx(ctx, pool, func(tx pgx.Tx) error {
		result, err := tx.Exec(ctx, "INSERT INTO admin_bootstrap DEFAULT VALUES ON CONFLICT DO NOTHING")
		if err != nil || result.RowsAffected() == 0 {
			return err
		}
		var id uuid.UUID
		err = tx.QueryRow(ctx, `SELECT id FROM profiles WHERE auth_subject=$1 AND lower(email)=lower($2)
 AND NOT synthetic AND suspended_at IS NULL AND deleted_at IS NULL AND email_verified_at IS NOT NULL FOR UPDATE`, subject.String(), email).Scan(&id)
		if errors.Is(err, pgx.ErrNoRows) {
			return errors.New("bootstrap identity does not match an active verified profile")
		}
		if err != nil {
			return err
		}
		if _, err = tx.Exec(ctx, grantSQL, id); err != nil {
			return err
		}
		return Audit(ctx, tx, id, "admin.bootstrap", id.String(), object{"role": "admin"})
	})
}
func (s *server) admins(w http.ResponseWriter, r *http.Request) {
	rows, err := s.pool.Query(r.Context(), `SELECT p.id::text,p.first_name AS name,p.email,a.granted_at FROM admin_grants a JOIN profiles p ON p.id=a.profile_id WHERE a.revoked_at IS NULL AND p.deleted_at IS NULL ORDER BY granted_at,p.id`)
	if err != nil {
		failure(w, err)
		return
	}
	items, err := pgx.CollectRows(rows, pgx.RowToMap)
	if err != nil {
		failure(w, err)
		return
	}
	respond(w, 200, object{"items": items})
}

// Keep the actor grant locked until the write and audit record commit.
func lockOperator(ctx context.Context, tx pgx.Tx, actor uuid.UUID) error {
	var one int
	return tx.QueryRow(ctx, `SELECT 1 FROM admin_grants g JOIN profiles p ON p.id=g.profile_id
 WHERE g.profile_id=$1 AND g.revoked_at IS NULL AND NOT p.synthetic AND p.deleted_at IS NULL
 AND p.suspended_at IS NULL AND p.email_verified_at IS NOT NULL
 AND g.identity_hash=sha256(convert_to(p.auth_subject||':'||lower(p.email),'UTF8')) FOR SHARE OF g`, actor).Scan(&one)
}

func (s *server) grant(w http.ResponseWriter, r *http.Request) {
	var body struct {
		ProfileID uuid.UUID `json:"profile_id"`
		Reason    string    `json:"reason"`
	}
	if !decode(r, &body) {
		problem(w, 400, "Provide a profile and reason.")
		return
	}
	body.Reason = strings.TrimSpace(body.Reason)
	if n := utf8.RuneCountInString(body.Reason); n < 5 || n > 300 {
		problem(w, 422, "Give a reason in 5 to 300 characters.")
		return
	}
	revoke := r.Method == http.MethodDelete
	if revoke {
		body.ProfileID, _ = uuid.Parse(r.PathValue("id"))
	}
	id, actor := body.ProfileID, Actor(r)
	if id == uuid.Nil || id == actor {
		problem(w, 409, "Choose another verified member. You can’t change your own access.")
		return
	}
	ctx := r.Context()
	err := db.Tx(ctx, s.pool, func(tx pgx.Tx) error {
		// Serialize role changes and re-check the acting admin under the lock.
		if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(728212)"); err != nil {
			return err
		}
		if err := lockOperator(ctx, tx, actor); err != nil {
			return err
		}
		var row uuid.UUID
		if err := tx.QueryRow(ctx, `SELECT id FROM profiles WHERE id=$1 AND NOT synthetic AND deleted_at IS NULL
 AND ($2 OR (suspended_at IS NULL AND email_verified_at IS NOT NULL)) FOR UPDATE`, id, revoke).Scan(&row); err != nil {
			return err
		}
		statement, action := grantSQL, "admin.grant"
		if revoke {
			statement = "UPDATE admin_grants SET revoked_at=now() WHERE profile_id=$1 AND revoked_at IS NULL"
			action = "admin.revoke"
		}
		tag, err := tx.Exec(ctx, statement, id)
		if err != nil {
			return err
		}
		if tag.RowsAffected() != 1 {
			return pgx.ErrNoRows
		}
		return Audit(ctx, tx, actor, action, id.String(), object{"reason": body.Reason})
	})
	if errors.Is(err, pgx.ErrNoRows) {
		problem(w, 409, "This account is unavailable or its role has already changed.")
		return
	}
	if err != nil {
		failure(w, err)
		return
	}
	respond(w, 200, object{"ok": true})
}

func (s *server) history(w http.ResponseWriter, r *http.Request) {
	page, _ := strconv.Atoi(r.URL.Query().Get("page"))
	if page < 1 || page > 1000000 {
		page = 1
	}
	ctx := r.Context()
	var total int
	if err := s.pool.QueryRow(ctx, "SELECT count(*) FROM admin_audit").Scan(&total); err != nil {
		failure(w, err)
		return
	}
	rows, err := s.pool.Query(ctx, `SELECT a.id::text,coalesce(nullif(p.first_name,''),CASE WHEN p.id IS NULL THEN 'Former administrator' ELSE 'Administrator '||left(p.id::text,8) END) AS actor,a.action,a.target,a.details,a.created_at
 FROM admin_audit a LEFT JOIN profiles p ON p.id=a.actor_id ORDER BY a.id DESC LIMIT 30 OFFSET $1`, (page-1)*30)
	if err != nil {
		failure(w, err)
		return
	}
	items, err := pgx.CollectRows(rows, pgx.RowToMap)
	if err != nil {
		failure(w, err)
		return
	}
	respond(w, 200, object{"items": items, "total": total, "page": page})
}
