package adminops

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"alter/internal/chat"
	"alter/internal/platform/httpx"
	"alter/internal/platform/realtime"
)

// Match the entitlement service's grace period for reporting and audience filters.
// Stripe-linked accounts are never edited by the complimentary plan controls.
const planSQL = `CASE WHEN (s.status IN ('active','trialing') AND
 (s.current_period_end IS NULL OR s.current_period_end + interval '3 days'>now()))
 OR (s.status='past_due' AND s.current_period_end>now()) THEN 'premium' ELSE 'free' END`

const memberSQL = `SELECT p.id, p.first_name AS name, p.email, p.created_at, p.last_seen_at,
 CASE WHEN g.profile_id IS NOT NULL THEN 'admin' ELSE p.role END AS role,
 CASE WHEN p.suspended_at IS NULL THEN 'active' ELSE 'suspended' END AS status,
 p.email_verified_at IS NOT NULL AS verified,p.onboarding_step='done' AS onboarded,
 a.name AS agent_name,a.paused_at IS NOT NULL AS agent_paused,
 ` + planSQL + ` AS plan, s.stripe_subscription_id IS NOT NULL OR s.stripe_customer_id IS NOT NULL AS paid
 FROM profiles p LEFT JOIN agents a ON a.profile_id=p.id LEFT JOIN subscriptions s ON s.profile_id=p.id
 LEFT JOIN admin_grants g ON g.profile_id=p.id AND g.revoked_at IS NULL
 WHERE NOT p.synthetic AND p.deleted_at IS NULL`

const memberCounts = `SELECT m.*, m.plan='premium' AND NOT m.paid AS complimentary,
 (SELECT count(*) FROM intentions WHERE profile_id=m.id AND status='active') AS active_intents,
 (SELECT count(*) FROM connections WHERE m.id IN (a_id,b_id) AND ended_at IS NULL) AS connections,
 (SELECT count(*) FROM introductions WHERE m.id IN (a_id,b_id) AND 'accepted' IN (a_decision,b_decision)) AS introductions`

const historySQL = `SELECT coalesce(jsonb_agg(jsonb_build_object('action',h.action,'note',h.note,
 'created_at',h.created_at) ORDER BY h.created_at DESC),'[]') FROM moderation_actions h`

func (s *service) members(ctx context.Context, r *http.Request) (any, error) {
	offset, limit, err := paging(r)
	if err != nil {
		return nil, err
	}
	query := r.URL.Query()
	q, status, plan := strings.TrimSpace(query.Get("q")), query.Get("status"), query.Get("plan")
	if !valid(q, 0, 200) || (status != "" && status != "all" && status != "active" && status != "suspended") ||
		(plan != "" && plan != "all" && plan != "free" && plan != "premium") {
		return nil, httpx.Invalid("Check your search and filters.")
	}
	return singleJSON(ctx, s.DB, `WITH matches AS (SELECT * FROM (`+memberSQL+`
 AND ($1::text='' OR p.id::text=lower($1) OR strpos(lower(p.first_name),lower($1))>0
 OR strpos(lower(p.email),lower($1))>0 OR strpos(lower(a.name),lower($1))>0)) people
 WHERE ($2::text IN ('','all') OR status=$2) AND ($3::text IN ('','all') OR plan=$3)),
 page AS (`+memberCounts+` FROM (SELECT * FROM matches ORDER BY created_at DESC,id LIMIT $4 OFFSET $5) m)
 SELECT jsonb_build_object('items',coalesce((SELECT jsonb_agg(page ORDER BY created_at DESC,id) FROM page),'[]'),
 'total',(SELECT count(*) FROM matches),'limit',$4::int,'offset',$5::int)`, q, status, plan, limit, offset)
}

func (s *service) member(ctx context.Context, r *http.Request) (any, error) {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		return nil, err
	}
	return singleJSON(ctx, s.DB, `SELECT to_jsonb(detail) FROM (`+memberCounts+`, (`+historySQL+`
 JOIN reports r ON r.id=h.report_id WHERE r.subject_id=m.id) AS history
 FROM (`+memberSQL+` AND p.id=$1) m) detail`, id)
}

type accountTarget struct{ subject, email string }

func lockMember(ctx context.Context, tx pgx.Tx, id uuid.UUID) (accountTarget, error) {
	var m accountTarget
	// Match the contact lock order used by suspension, invitations and chat.
	// The profile lock serializes this check with new administrator grants.
	if err := chat.LockContact(ctx, tx, id); err != nil {
		return m, err
	}
	err := tx.QueryRow(ctx, `SELECT auth_subject,email FROM profiles WHERE id=$1 AND NOT synthetic AND deleted_at IS NULL FOR UPDATE`, id).Scan(&m.subject, &m.email)
	if errors.Is(err, pgx.ErrNoRows) {
		return m, httpx.NotFound("That member is no longer available.")
	}
	if err != nil {
		return m, err
	}
	var admin bool
	if err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM admin_grants WHERE profile_id=$1 AND revoked_at IS NULL)`, id).Scan(&admin); err != nil {
		return m, err
	}
	if admin {
		return m, httpx.Conflict("protected_admin", "Administrator accounts are protected.")
	}
	return m, nil
}

func (s *service) memberAction(ctx context.Context, r *http.Request) (any, error) {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		return nil, err
	}
	in, err := httpx.Decode[struct{ Action, Reason, Confirm string }](r)
	if err != nil {
		return nil, err
	}
	in.Reason = strings.TrimSpace(in.Reason)
	if !valid(in.Reason, 3, 500) {
		return nil, httpx.Invalid("Give a reason in 3 to 500 characters.")
	}
	return s.change(ctx, r, "member."+in.Action, id.String(), object{"reason": in.Reason}, func(tx pgx.Tx) error {
		m, err := lockMember(ctx, tx, id)
		if err != nil {
			return err
		}
		var affected int64
		switch in.Action {
		case "suspend":
			return s.safety.Suspend(ctx, tx, id)
		case "restore":
			return s.safety.Reinstate(ctx, tx, id)
		case "pause", "resume":
			tag, err := tx.Exec(ctx, `UPDATE agents SET paused_at=CASE WHEN $2 THEN now() END,updated_at=now()
 WHERE profile_id=$1 AND (paused_at IS NOT NULL)<>$2`, id, in.Action == "pause")
			if err != nil {
				return err
			}
			affected = tag.RowsAffected()
		case "grant_moderator", "revoke_moderator":
			role := "member"
			if in.Action == "grant_moderator" {
				role = "moderator"
			}
			tag, err := tx.Exec(ctx, `UPDATE profiles SET role=$2,updated_at=now() WHERE id=$1 AND role<>$2`, id, role)
			if err != nil {
				return err
			}
			affected = tag.RowsAffected()
		case "grant_premium", "revoke_premium":
			status := "none"
			if in.Action == "grant_premium" {
				status = "active"
			}
			tag, err := tx.Exec(ctx, `INSERT INTO subscriptions AS s (profile_id,status,updated_at)
 SELECT $1::uuid,$2::text,now() WHERE $2='active' OR EXISTS(SELECT 1 FROM subscriptions WHERE profile_id=$1)
 ON CONFLICT (profile_id) DO UPDATE SET status=$2,current_period_end=NULL,updated_at=now()
 WHERE s.stripe_subscription_id IS NULL AND s.stripe_customer_id IS NULL AND (`+planSQL+`='premium')<>($2='active')`, id, status)
			if err != nil {
				return err
			}
			affected = tag.RowsAffected()
			if affected == 1 && status == "none" {
				if _, err := s.plans.Enforce(ctx, tx, id); err != nil {
					return err
				}
			}
		case "delete":
			if m.email == "" || in.Confirm != m.email {
				return httpx.Invalid("Type the member’s email to confirm deletion.")
			}
			var linked bool
			if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM subscriptions WHERE profile_id=$1
 AND (stripe_subscription_id IS NOT NULL OR stripe_customer_id IS NOT NULL) FOR UPDATE)`, id).Scan(&linked); err != nil {
				return err
			}
			if linked {
				return httpx.Conflict("linked_billing", "This account is linked to Stripe. Resolve billing first.")
			}
			return s.accounts.RequestErasure(ctx, tx, id, m.subject)
		default:
			return httpx.Invalid("Choose a member action.")
		}
		if affected != 1 {
			return httpx.Conflict("unchanged", "This change is unavailable. Refresh the member and check the current status.")
		}
		return s.Realtime.Publish(ctx, tx, id, realtime.MeUpdated, nil)
	})
}
