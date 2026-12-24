package safety

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"alter/internal/chat"
	"alter/internal/notify"
	"alter/internal/platform/auth"
	"alter/internal/platform/db"
	"alter/internal/platform/httpx"
	"alter/internal/platform/realtime"
	"alter/internal/profile"
)

// Action is one step a moderator took.
type Action struct {
	Action    string    `json:"action"`
	Note      string    `json:"note"`
	Moderator string    `json:"moderator"`
	CreatedAt time.Time `json:"created_at"`
}

// Report is the contract's Report. It never says who filed it.
type Report struct {
	ID               uuid.UUID       `json:"id"`
	Reason           string          `json:"reason"`
	Details          string          `json:"details"`
	State            string          `json:"state"`
	Subject          *profile.Person `json:"subject"`
	SubjectSuspended bool            `json:"subject_suspended"`
	PreviousReports  int             `json:"previous_reports"`
	CreatedAt        time.Time       `json:"created_at"`
	Actions          []Action        `json:"actions"`

	subject *uuid.UUID
}

func (s *Service) reports(ctx context.Context, q db.Querier, state string, only *uuid.UUID) ([]Report, error) {
	rows, err := q.Query(ctx, `
		SELECT r.id, r.reason, r.details, r.state, r.subject_id, COALESCE(p.suspended_at IS NOT NULL, false),
		  (SELECT count(*) FROM reports o WHERE o.subject_id = r.subject_id AND o.id <> r.id AND o.created_at <= r.created_at)::int,
		  r.created_at,
		  COALESCE((SELECT jsonb_agg(jsonb_build_object('action', a.action, 'note', a.note,
				'moderator', COALESCE(m.first_name, 'Former moderator'), 'created_at', a.created_at) ORDER BY a.created_at, a.id)
			FROM moderation_actions a LEFT JOIN profiles m ON m.id = a.moderator_id WHERE a.report_id = r.id), '[]')
		FROM reports r LEFT JOIN profiles p ON p.id = r.subject_id
		WHERE ($1 = '' OR r.state = $1) AND ($2::uuid IS NULL OR r.id = $2)
		ORDER BY CASE WHEN r.state IN ('open', 'reviewing') THEN 0 ELSE 1 END,
		  CASE WHEN r.state IN ('open', 'reviewing') THEN r.created_at END, r.created_at DESC LIMIT 200`, state, only)
	if err != nil {
		return nil, err
	}
	out, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (r Report, err error) {
		err = row.Scan(&r.ID, &r.Reason, &r.Details, &r.State, &r.subject, &r.SubjectSuspended, &r.PreviousReports, &r.CreatedAt, &r.Actions)
		return r, err
	})
	if err != nil {
		return nil, err
	}
	for i := range out {
		if out[i].subject != nil {
			p, err := chat.Card(ctx, q, *out[i].subject)
			if err != nil {
				return nil, err
			}
			out[i].Subject = &p
		}
	}
	return out, nil
}

func (s *Service) queue(ctx context.Context, r *http.Request) (any, error) {
	state := r.URL.Query().Get("state")
	switch state {
	case "", "open", "reviewing", "actioned", "dismissed":
	default:
		return nil, httpx.Invalid("Choose open, reviewing, actioned or dismissed.")
	}
	items, err := s.reports(ctx, s.DB, state, nil)
	return map[string]any{"items": items}, err
}

func (s *Service) moderate(ctx context.Context, r *http.Request) (any, error) {
	me := auth.Profile(ctx).ID
	id, err := httpx.PathID(r, "id")
	if err != nil {
		return nil, err
	}
	in, err := httpx.Decode[struct {
		Action string `json:"action"`
		Note   string `json:"note"`
	}](r)
	if err != nil {
		return nil, err
	}
	in.Note = strings.TrimSpace(in.Note)
	state := map[string]string{"review": "reviewing", "dismiss": "dismissed", "warn": "actioned", "suspend": "actioned", "reinstate": "actioned"}[in.Action]
	if state == "" {
		return nil, httpx.Invalid("Choose review, dismiss, warn, suspend or reinstate.")
	}
	if n := utf8.RuneCountInString(in.Note); n < 3 || n > 1000 || strings.ContainsRune(in.Note, 0) {
		return nil, httpx.Invalid("Write a note of 3 to 1,000 characters saying why.")
	}
	var out Report
	err = db.Tx(ctx, s.DB, func(tx pgx.Tx) error {
		var subject *uuid.UUID
		err := tx.QueryRow(ctx, `SELECT subject_id FROM reports WHERE id = $1 FOR UPDATE`, id).Scan(&subject)
		if errors.Is(err, pgx.ErrNoRows) {
			return httpx.NotFound("We could not find that report.")
		}
		if err != nil {
			return err
		}
		if subject != nil && *subject == me {
			return httpx.Conflict("own_report", "This report is about you, so another moderator has to handle it.")
		}
		now := s.Clock()
		var action uuid.UUID
		if err := tx.QueryRow(ctx, `INSERT INTO moderation_actions (report_id, moderator_id, action, note, created_at)
			VALUES ($1, $2, $3, $4, $5) RETURNING id`, id, me, in.Action, in.Note, now).Scan(&action); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE reports SET state = $2 WHERE id = $1`, id, state); err != nil {
			return err
		}
		if in.Action == "warn" || in.Action == "suspend" || in.Action == "reinstate" {
			if subject == nil {
				return httpx.Conflict("account_deleted", "That account was deleted, so there is nobody to act on. Dismiss the report instead.")
			}
			switch in.Action {
			case "warn":
				err = s.notices.Send(ctx, tx, *subject, notify.Notice{Kind: notify.Safety, Title: "A message from the Say Hi For Me safety team",
					Body: "Something you did was reported, and we reviewed it. Please be respectful and honest with the people you meet. Another problem may lead to suspension.",
					Link: "/notifications", DedupeKey: "warning/" + action.String()})
			case "suspend":
				err = s.Suspend(ctx, tx, *subject)
			case "reinstate":
				err = s.Reinstate(ctx, tx, *subject)
			}
			if err != nil {
				return err
			}
		}
		list, err := s.reports(ctx, tx, "", &id)
		if err != nil {
			return err
		}
		out = list[0]
		return nil
	})
	return out, err
}

// Suspend closes every open session of a member and hides them everywhere. All
// queries that show one member to another leave out suspended profiles, so this
// one column takes effect at once and Reinstate restores everything.
func (s *Service) Suspend(ctx context.Context, tx pgx.Tx, who uuid.UUID) error {
	if err := s.setSuspended(ctx, tx, who, true); err != nil {
		return err
	}
	return s.Realtime.Disconnect(ctx, tx, who)
}

func (s *Service) Reinstate(ctx context.Context, tx pgx.Tx, who uuid.UUID) error {
	return s.setSuspended(ctx, tx, who, false)
}

func (s *Service) setSuspended(ctx context.Context, tx pgx.Tx, who uuid.UUID, on bool) error {
	// The contact lock orders this with introductions and invitations.
	if err := chat.LockContact(ctx, tx, who); err != nil {
		return err
	}
	if on {
		// The grant path takes the same profile lock. Read the grant in a new
		// statement after waiting so a concurrent promotion cannot be missed.
		if _, err := tx.Exec(ctx, `SELECT id FROM profiles WHERE id=$1 FOR UPDATE`, who); err != nil {
			return err
		}
		var protected bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM admin_grants WHERE profile_id=$1 AND revoked_at IS NULL)`, who).Scan(&protected); err != nil {
			return err
		}
		if protected {
			return httpx.Conflict("protected_account", "This account cannot be suspended. Escalate the report for review.")
		}
	}
	rows, err := tx.Query(ctx, `SELECT c.id FROM conversations c JOIN conversation_members m ON m.conversation_id = c.id
		WHERE m.profile_id = $1 AND m.left_at IS NULL ORDER BY c.id FOR UPDATE OF c`, who)
	if err != nil {
		return err
	}
	conversations, err := pgx.CollectRows(rows, pgx.RowTo[uuid.UUID]) // waits for messages being sent
	if err != nil {
		return err
	}
	now := s.Clock()
	tag, err := tx.Exec(ctx, `UPDATE profiles SET suspended_at = CASE WHEN $2 THEN $3::timestamptz END, updated_at = $3
		WHERE id = $1 AND (suspended_at IS NOT NULL) <> $2`, who, on, now)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		if on {
			return httpx.Conflict("already_suspended", "This account is already suspended.")
		}
		return httpx.Conflict("not_suspended", "This account is not suspended.")
	}
	for _, id := range conversations {
		if err := s.chat.Recheck(ctx, tx, id); err != nil {
			return err
		}
	}
	// People with an open introduction or a shared group reload those too.
	for _, q := range []struct{ sql, event string }{
		{`SELECT profile_id, id FROM discoveries WHERE other_id = $1 AND status NOT IN ('passed', 'closed')`, realtime.DiscoveryUpdated},
		{`SELECT o.profile_id, o.group_id FROM group_members m JOIN group_members o ON o.group_id = m.group_id AND o.profile_id <> $1
			WHERE m.profile_id = $1 AND m.state = 'joined' AND o.state IN ('joined', 'invited')`, realtime.GroupUpdated},
	} {
		rows, err := tx.Query(ctx, q.sql, who)
		if err != nil {
			return err
		}
		type screen struct{ Profile, ID uuid.UUID }
		list, err := pgx.CollectRows(rows, pgx.RowToStructByPos[screen])
		if err != nil {
			return err
		}
		for _, x := range list {
			if err := s.Realtime.Publish(ctx, tx, x.Profile, q.event, realtime.Payload{"id": x.ID}); err != nil {
				return err
			}
		}
	}
	return nil
}
