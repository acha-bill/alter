package adminops

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"alter/internal/notify"
	"alter/internal/platform/httpx"
)

func (s *service) reports(ctx context.Context, r *http.Request) (any, error) {
	offset, limit, err := paging(r)
	if err != nil {
		return nil, err
	}
	state := r.URL.Query().Get("state")
	switch state {
	case "":
		state = "open"
	case "all", "open", "reviewing", "actioned", "dismissed":
	default:
		return nil, httpx.Invalid("Choose a report status.")
	}
	// Only the reporter's submitted description and staff decisions belong here.
	// Do not join reporters, member messages, or private agent histories.
	return singleJSON(ctx, s.DB, `WITH page AS (
 SELECT r.id,r.subject_kind,r.reason,r.details,r.created_at,r.state,
 p.id AS subject_id,p.first_name AS subject_name,p.suspended_at IS NOT NULL AS subject_suspended,
 (`+historySQL+` WHERE h.report_id=r.id) AS history
 FROM reports r LEFT JOIN profiles p ON p.id=r.subject_id AND p.deleted_at IS NULL
 WHERE ($1::text='all' OR r.state=$1) ORDER BY r.created_at DESC,r.id LIMIT $2 OFFSET $3)
 SELECT jsonb_build_object('items',coalesce((SELECT jsonb_agg(page ORDER BY created_at DESC,id) FROM page),'[]'),
 'total',(SELECT count(*) FROM reports WHERE $1='all' OR state=$1),'limit',$2::int,'offset',$3::int)`, state, limit, offset)
}

func (s *service) reportAction(ctx context.Context, r *http.Request) (any, error) {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		return nil, err
	}
	in, err := httpx.Decode[struct{ Action, Note string }](r)
	if err != nil {
		return nil, err
	}
	in.Note = strings.TrimSpace(in.Note)
	next := map[string]string{"review": "reviewing", "dismiss": "dismissed", "warn": "actioned", "suspend": "actioned", "reinstate": "actioned"}[in.Action]
	if next == "" || !valid(in.Note, 3, 1000) {
		return nil, httpx.Invalid("Choose a report action and give a reason in 3 to 1,000 characters.")
	}
	actor := s.actor(r)
	return s.change(ctx, r, "report."+in.Action, id.String(), object{"state": next}, func(tx pgx.Tx) error {
		var subject *uuid.UUID
		var state string
		err := tx.QueryRow(ctx, `SELECT subject_id,state FROM reports WHERE id=$1 FOR UPDATE`, id).Scan(&subject, &state)
		if errors.Is(err, pgx.ErrNoRows) {
			return httpx.NotFound("This report could not be found.")
		}
		if err != nil {
			return err
		}
		if subject != nil && *subject == actor {
			return httpx.Conflict("own_report", "Another administrator must handle reports about you.")
		}
		if state == "dismissed" || (state == "actioned" && in.Action != "reinstate") || (state == "reviewing" && in.Action == "review") {
			return httpx.Conflict("report_changed", "This report has already been handled. Refresh to see its status.")
		}
		if next == "actioned" {
			if subject == nil {
				return httpx.Conflict("deleted", "That account was deleted. Dismiss the report instead.")
			}
			if _, err := lockMember(ctx, tx, *subject); err != nil {
				return err
			}
			switch in.Action {
			case "warn":
				err = s.notes.Send(ctx, tx, *subject, notify.Notice{Kind: notify.Safety, Title: "A message from the Say Hi For Me safety team",
					Body: "We reviewed a report about your conduct. Please be respectful and honest with the people you meet. A further issue may lead to suspension.",
					Link: "/notifications", DedupeKey: "warning/" + id.String()})
			case "suspend":
				err = s.safety.Suspend(ctx, tx, *subject)
			case "reinstate":
				err = s.safety.Reinstate(ctx, tx, *subject)
			}
			if err != nil {
				return err
			}
		}
		if _, err = tx.Exec(ctx, `INSERT INTO moderation_actions(report_id,moderator_id,action,note) VALUES($1,$2,$3,$4)`, id, actor, in.Action, in.Note); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `UPDATE reports SET state=$2 WHERE id=$1`, id, next)
		return err
	})
}
