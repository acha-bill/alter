package notify

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"alter/internal/platform/auth"
	"alter/internal/platform/db"
	"alter/internal/platform/httpx"
	"alter/internal/platform/realtime"
)

// Item is the contract's Notification.
type Item struct {
	ID        uuid.UUID `json:"id"`
	Kind      string    `json:"kind"`
	Title     string    `json:"title"`
	Body      string    `json:"body"`
	Link      string    `json:"link"`
	Read      bool      `json:"read"`
	CreatedAt time.Time `json:"created_at"`
}

type cursor struct {
	At time.Time
	ID uuid.UUID
}

func (s *Service) list(ctx context.Context, r *http.Request) (any, error) {
	me := auth.Profile(ctx).ID
	var after cursor
	limit, more, err := httpx.Page(r, &after)
	if err != nil {
		return nil, err
	}
	rows, err := s.DB.Query(ctx, `SELECT id, kind, title, body, link, read_at IS NOT NULL, created_at FROM notifications
		WHERE profile_id = $1 AND (NOT $2 OR (created_at, id) < ($3, $4))
		ORDER BY created_at DESC, id DESC LIMIT $5`, me, more, after.At, after.ID, limit+1)
	if err != nil {
		return nil, err
	}
	items, err := pgx.CollectRows(rows, pgx.RowToStructByPos[Item])
	if err != nil {
		return nil, err
	}
	out := struct {
		httpx.List[Item]
		Unread int `json:"unread"`
	}{List: httpx.Paginate(items, limit, func(x Item) any { return cursor{x.CreatedAt, x.ID} })}
	err = s.DB.QueryRow(ctx, `SELECT count(*) FROM notifications WHERE profile_id = $1 AND read_at IS NULL`, me).Scan(&out.Unread)
	return out, err
}

func (s *Service) read(ctx context.Context, r *http.Request) (any, error) {
	me := auth.Profile(ctx).ID
	in, err := httpx.Decode[struct {
		IDs []uuid.UUID `json:"ids"`
		All bool        `json:"all"`
	}](r)
	if err != nil {
		return nil, err
	}
	if !in.All && len(in.IDs) == 0 {
		return nil, httpx.Invalid("Choose which notifications to mark as read.")
	}
	return nil, db.Tx(ctx, s.DB, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `UPDATE notifications SET read_at = $4
			WHERE profile_id = $1 AND read_at IS NULL AND ($2 OR id = ANY ($3))`, me, in.All, in.IDs, s.Clock())
		if err != nil || tag.RowsAffected() == 0 {
			return err
		}
		return s.Realtime.Publish(ctx, tx, me, realtime.MeUpdated, nil)
	})
}

// Preferences is the contract's NotificationPreferences.
type Preferences struct {
	EmailEnabled bool     `json:"email_enabled"`
	EmailMode    string   `json:"email_mode"`
	MutedKinds   []string `json:"muted_kinds"`
	QuietStart   *string  `json:"quiet_start"`
	QuietEnd     *string  `json:"quiet_end"`
	HideContent  bool     `json:"hide_content"`
}

func loadPreferences(ctx context.Context, q db.Querier, profile uuid.UUID) (Preferences, error) {
	p := Preferences{EmailMode: "summary", MutedKinds: []string{}, HideContent: true}
	err := q.QueryRow(ctx, `SELECT email_enabled, email_mode, muted_kinds, to_char(quiet_start, 'HH24:MI'),
		to_char(quiet_end, 'HH24:MI'), hide_content FROM notification_preferences WHERE profile_id = $1`, profile).
		Scan(&p.EmailEnabled, &p.EmailMode, &p.MutedKinds, &p.QuietStart, &p.QuietEnd, &p.HideContent)
	if errors.Is(err, pgx.ErrNoRows) {
		err = nil
	}
	return p, err
}

func (s *Service) preferences(ctx context.Context, _ *http.Request) (any, error) {
	p, err := loadPreferences(ctx, s.DB, auth.Profile(ctx).ID)
	if s.Config.Email.Disabled {
		p.EmailEnabled = false
	}
	return p, err
}

func (s *Service) savePreferences(ctx context.Context, r *http.Request) (any, error) {
	me := auth.Profile(ctx).ID
	in, err := httpx.Decode[Preferences](r)
	if err != nil {
		return nil, err
	}
	if in.EmailEnabled && s.Config.Email.Disabled {
		return nil, httpx.Invalid("Notifications are available in Say Hi For Me only. Turn off email to save these preferences.")
	}
	if in.EmailMode != "immediate" && in.EmailMode != "summary" {
		return nil, httpx.Invalid("Choose emails right away or one daily summary.")
	}
	in.MutedKinds = slices.Compact(slices.Sorted(slices.Values(in.MutedKinds)))
	if in.MutedKinds == nil {
		in.MutedKinds = []string{}
	}
	for _, k := range in.MutedKinds {
		if !kinds[k] {
			return nil, httpx.Invalid("One of those notification types does not exist.")
		}
		if k == Safety {
			return nil, httpx.Invalid("Safety messages cannot be turned off.")
		}
	}
	if (in.QuietStart == nil) != (in.QuietEnd == nil) {
		return nil, httpx.Invalid("Choose both a start and an end for quiet hours, or neither.")
	}
	if in.QuietStart != nil {
		start, ok1 := minutes(*in.QuietStart)
		end, ok2 := minutes(*in.QuietEnd)
		if !ok1 || !ok2 {
			return nil, httpx.Invalid("Quiet hours need times such as 22:00 and 07:30.")
		}
		if start == end {
			return nil, httpx.Invalid("Quiet hours need a different start and end.")
		}
	}
	err = db.Tx(ctx, s.DB, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `
			INSERT INTO notification_preferences (profile_id, email_enabled, email_mode, muted_kinds, quiet_start, quiet_end, hide_content)
			VALUES ($1, $2, $3, $4, $5::text::time, $6::text::time, $7)
			ON CONFLICT (profile_id) DO UPDATE SET email_enabled = EXCLUDED.email_enabled, email_mode = EXCLUDED.email_mode,
				muted_kinds = EXCLUDED.muted_kinds, quiet_start = EXCLUDED.quiet_start, quiet_end = EXCLUDED.quiet_end,
				hide_content = EXCLUDED.hide_content`,
			me, in.EmailEnabled, in.EmailMode, in.MutedKinds, in.QuietStart, in.QuietEnd, in.HideContent); err != nil {
			return err
		}
		if !in.EmailEnabled {
			return s.dropEmails(ctx, tx, me)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return loadPreferences(ctx, s.DB, me)
}

// unsubscribe is public: the token in the email is the permission. Mail clients
// call it with a form body, which is not needed.
func (s *Service) unsubscribe(ctx context.Context, r *http.Request) (any, error) {
	token, err := httpx.PathID(r, "token")
	if err != nil {
		return nil, err
	}
	return nil, db.Tx(ctx, s.DB, func(tx pgx.Tx) error {
		var profile uuid.UUID
		err := tx.QueryRow(ctx, `UPDATE notification_preferences SET email_enabled = false
			WHERE unsubscribe_token = $1 RETURNING profile_id`, token).Scan(&profile)
		if errors.Is(err, pgx.ErrNoRows) {
			return httpx.NotFound("This unsubscribe link is not valid. You can turn emails off in Settings.")
		}
		if err != nil {
			return err
		}
		return s.dropEmails(ctx, tx, profile)
	})
}

func (s *Service) dropEmails(ctx context.Context, q db.Querier, profile uuid.UUID) error {
	_, err := q.Exec(ctx, `UPDATE email_deliveries d SET state = 'suppressed', updated_at = $2
		FROM notifications n WHERE n.id = d.notification_id AND n.profile_id = $1 AND d.state = 'queued'`, profile, s.Clock())
	return err
}
