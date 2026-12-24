package adminops

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"alter/internal/notify"
	"alter/internal/platform/db"
	"alter/internal/platform/httpx"
)

func (s *service) notifications(ctx context.Context, r *http.Request) (any, error) {
	d, err := days(r)
	if err != nil {
		return nil, err
	}
	previews, err := s.notes.Templates()
	if err != nil {
		return nil, err
	}
	return singleJSON(ctx, s.DB, `SELECT jsonb_build_object(
 'days',$1::int,'templates',$2::jsonb,
 'notifications',(SELECT count(*) FROM notifications WHERE created_at>=$3),
 'push_devices',(SELECT count(*) FROM push_subscriptions),
 'push_processed',(SELECT count(*) FROM notifications WHERE push_handled_at>=$3),
 'emails_sent',count(*) FILTER(WHERE state='sent'),
 'emails_failed',count(*) FILTER(WHERE state='failed'),
 'emails_suppressed',count(*) FILTER(WHERE state='suppressed'),
 'emails_queued',count(*) FILTER(WHERE state='queued'),
 'welcome_completed',(SELECT count(*) FROM river_job WHERE kind='notify.welcome' AND state='completed' AND finalized_at>=$3),
 'welcome_failed',(SELECT count(*) FROM river_job WHERE kind='notify.welcome' AND state='discarded' AND finalized_at>=$3),
 'jobs',(`+failuresSQL+` AND kind LIKE 'notify.%' AND finalized_at>=$3 `+limitSQL+`))
 FROM email_deliveries WHERE updated_at>=$3`, d, previews, s.Clock().Add(-24*time.Hour*time.Duration(d)))
}

func (s *service) testNotice(ctx context.Context, r *http.Request) (any, error) {
	if _, err := httpx.Decode[struct{}](r); err != nil {
		return nil, err
	}
	id := s.actor(r)
	return s.change(ctx, r, "notification.test", id.String(), object{}, func(tx pgx.Tx) error {
		return s.notes.Send(ctx, tx, id, notify.Notice{Kind: notify.Summary, Title: "Your test notification",
			Body: "Your Say Hi For Me test reached this inbox. Check your device or email according to your notification settings.",
			Link: "/notifications", Requested: true, DedupeKey: "admin-test/" + uuid.NewString()})
	})
}

type announcement struct {
	Audience string `json:"audience"`
	Title    string `json:"title"`
	Body     string `json:"body"`
}

func (a *announcement) validate() error {
	a.Title = strings.TrimSpace(a.Title)
	a.Body = strings.TrimSpace(a.Body)
	if !valid(a.Title, 1, 120) || strings.ContainsAny(a.Title, "\r\n") || !valid(a.Body, 1, 500) {
		return httpx.Invalid("Add a single-line title of up to 120 characters and a message of up to 500.")
	}
	switch a.Audience {
	case "all", "active", "free", "premium":
		return nil
	}
	return httpx.Invalid("Choose an audience.")
}

// The token binds the exact draft, administrator and recipient set. A changed
// audience requires a fresh preview, even if the total happens to be the same.
func (a announcement) recipients(ctx context.Context, tx pgx.Tx) ([]uuid.UUID, string, error) {
	rows, err := tx.Query(ctx, `SELECT p.id FROM profiles p
 LEFT JOIN subscriptions s ON s.profile_id=p.id
 LEFT JOIN notification_preferences n ON n.profile_id=p.id
 WHERE NOT p.synthetic AND p.deleted_at IS NULL AND p.suspended_at IS NULL
 AND p.onboarding_step='done' AND p.email_verified_at IS NOT NULL
 AND NOT 'summary'=ANY(coalesce(n.muted_kinds,'{}'))
 AND ($1::text='all' OR ($1='active' AND p.last_seen_at>=now()-interval '30 days')
 OR $1=`+planSQL+`) ORDER BY p.id`, a.Audience)
	if err != nil {
		return nil, "", err
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
	if err != nil {
		return nil, "", err
	}
	h := sha256.New()
	if err := json.NewEncoder(h).Encode(a); err != nil {
		return nil, "", err
	}
	for _, id := range ids {
		h.Write(id[:])
	}
	return ids, hex.EncodeToString(h.Sum(nil)), nil
}

func (s *service) preview(ctx context.Context, r *http.Request) (any, error) {
	a, err := httpx.Decode[announcement](r)
	if err != nil {
		return nil, err
	}
	if err = a.validate(); err != nil {
		return nil, err
	}
	actor, token := s.actor(r), uuid.New()
	var count int
	err = db.Tx(ctx, s.DB, func(tx pgx.Tx) error {
		if err := requireAdmin(ctx, tx, actor, true); err != nil {
			return err
		}
		ids, fingerprint, err := a.recipients(ctx, tx)
		if err != nil {
			return err
		}
		count = len(ids)
		if _, err = tx.Exec(ctx, `DELETE FROM admin_announcement_previews WHERE expires_at<=now()`); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `INSERT INTO admin_announcement_previews(token,actor_id,fingerprint,expires_at)
 VALUES($1,$2,$3,now()+interval '10 minutes')`, token, actor, fingerprint)
		return err
	})
	return object{"count": count, "token": token}, err
}

func (s *service) announce(ctx context.Context, r *http.Request) (any, error) {
	in, err := httpx.Decode[struct {
		announcement
		Token   uuid.UUID
		Confirm string
	}](r)
	if err != nil {
		return nil, err
	}
	if err = in.validate(); err != nil {
		return nil, err
	}
	if in.Confirm != "SEND" || in.Token == uuid.Nil {
		return nil, httpx.Invalid("Preview this message and type SEND to confirm.")
	}
	meta := object{"audience": in.Audience}
	return s.change(ctx, r, "notification.announce", in.Token.String(), meta, func(tx pgx.Tx) error {
		ids, fingerprint, err := in.recipients(ctx, tx)
		if err != nil {
			return err
		}
		tag, err := tx.Exec(ctx, `DELETE FROM admin_announcement_previews WHERE token=$1 AND actor_id=$2
 AND fingerprint=$3 AND expires_at>now()`, in.Token, s.actor(r), fingerprint)
		if err != nil {
			return err
		}
		if tag.RowsAffected() != 1 || len(ids) == 0 {
			return httpx.Conflict("preview_expired", "Preview the message and audience again before sending.")
		}
		meta["count"] = len(ids)
		n := notify.Notice{Kind: notify.Summary, Title: in.Title, Body: in.Body, Link: "/notifications", DedupeKey: "announcement/" + in.Token.String()}
		for _, id := range ids {
			if err = s.notes.Send(ctx, tx, id, n); err != nil {
				return err
			}
		}
		return nil
	})
}
