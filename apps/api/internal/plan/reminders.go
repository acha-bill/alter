package plan

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/riverqueue/river"

	"alter/internal/notify"
	"alter/internal/platform/auth"
	"alter/internal/platform/db"
	"alter/internal/platform/httpx"
)

const maxReminders = 100 // waiting at one time

// Reminder is the contract's Reminder. Only its owner ever sees it.
type Reminder struct {
	ID           uuid.UUID  `json:"id"`
	ConnectionID *uuid.UUID `json:"connection_id"`
	Body         string     `json:"body"`
	DueAt        time.Time  `json:"due_at"`
	Sent         bool       `json:"sent"`
}

func (s *Service) reminders(ctx context.Context, _ *http.Request) (any, error) {
	rows, err := s.DB.Query(ctx, `SELECT id, connection_id, body, due_at, sent_at IS NOT NULL FROM reminders
		WHERE profile_id = $1 ORDER BY sent_at IS NOT NULL, CASE WHEN sent_at IS NULL THEN due_at END, due_at DESC LIMIT 200`, auth.Profile(ctx).ID)
	if err != nil {
		return nil, err
	}
	items, err := pgx.CollectRows(rows, pgx.RowToStructByPos[Reminder])
	return map[string]any{"items": items}, err
}

func (s *Service) addReminder(ctx context.Context, r *http.Request) (any, error) {
	in, err := httpx.Decode[struct {
		ConnectionID *uuid.UUID `json:"connection_id"`
		Body         string     `json:"body"`
		DueAt        time.Time  `json:"due_at"`
	}](r)
	if err != nil {
		return nil, err
	}
	var out Reminder
	err = db.Tx(ctx, s.DB, func(tx pgx.Tx) (err error) {
		out, err = s.Remind(ctx, tx, auth.Profile(ctx).ID, in.ConnectionID, in.Body, in.DueAt)
		return err
	})
	if err != nil {
		return nil, err
	}
	return httpx.Created(out), nil
}

// Remind sets a reminder for a member, optionally about one of their connections.
func (s *Service) Remind(ctx context.Context, tx pgx.Tx, profile uuid.UUID, connection *uuid.UUID, body string, due time.Time) (Reminder, error) {
	body = strings.TrimSpace(body)
	now := s.Clock()
	switch {
	case body == "" || utf8.RuneCountInString(body) > 200 || strings.ContainsRune(body, 0):
		return Reminder{}, httpx.Invalid("Say what to remind you about in up to 200 characters.")
	case !due.After(now):
		return Reminder{}, httpx.Invalid("Choose a time in the future.")
	case due.After(now.AddDate(2, 0, 0)):
		return Reminder{}, httpx.Invalid("Choose a time within the next two years.")
	}
	// The lock makes the count exact when several are added at once.
	if _, err := tx.Exec(ctx, `SELECT 1 FROM profiles WHERE id = $1 FOR NO KEY UPDATE`, profile); err != nil {
		return Reminder{}, err
	}
	var waiting int
	var mine bool
	if err := tx.QueryRow(ctx, `SELECT (SELECT count(*) FROM reminders WHERE profile_id = $1 AND sent_at IS NULL),
		$2::uuid IS NULL OR EXISTS (SELECT 1 FROM connections WHERE id = $2 AND $1 IN (a_id, b_id) AND ended_at IS NULL)`,
		profile, connection).Scan(&waiting, &mine); err != nil {
		return Reminder{}, err
	}
	if !mine {
		return Reminder{}, httpx.NotFound("We could not find that connection.")
	}
	if waiting >= maxReminders {
		return Reminder{}, httpx.Conflict("too_many_reminders", "You have 100 reminders waiting. Delete one to add another.")
	}
	out := Reminder{ConnectionID: connection, Body: body, DueAt: due.UTC()}
	if err := tx.QueryRow(ctx, `INSERT INTO reminders (profile_id, connection_id, body, due_at, created_at)
		VALUES ($1, $2, $3, $4, $5) RETURNING id`, profile, connection, body, due, now).Scan(&out.ID); err != nil {
		return out, err
	}
	_, err := s.Jobs.InsertTx(ctx, tx, remindArgs{out.ID}, &river.InsertOpts{ScheduledAt: due})
	return out, err
}

func (s *Service) deleteReminder(ctx context.Context, r *http.Request) (any, error) {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		return nil, err
	}
	tag, err := s.DB.Exec(ctx, `DELETE FROM reminders WHERE id = $1 AND profile_id = $2`, id, auth.Profile(ctx).ID)
	if err == nil && tag.RowsAffected() == 0 {
		err = httpx.NotFound("We could not find that reminder.")
	}
	return nil, err
}

type remindArgs struct {
	ReminderID uuid.UUID `json:"reminder_id"`
}

func (remindArgs) Kind() string { return "plan.remind" }

func (s *Service) remind(ctx context.Context, job *river.Job[remindArgs]) error {
	return db.Tx(ctx, s.DB, func(tx pgx.Tx) error {
		var who uuid.UUID
		var body, link string
		// Ending contact deletes reminders about that person, so one that still
		// exists may be delivered.
		err := tx.QueryRow(ctx, `UPDATE reminders r SET sent_at = $2 WHERE id = $1 AND sent_at IS NULL
			RETURNING profile_id, body, COALESCE('/chats/' || (SELECT id FROM conversations WHERE connection_id = r.connection_id), '/world')`,
			job.Args.ReminderID, s.Clock()).Scan(&who, &body, &link)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		voice, err := loadAgent(ctx, tx, who)
		if err != nil {
			return err
		}
		return s.notices.Send(ctx, tx, who, notify.Notice{Kind: notify.FollowUp, Title: voice.Name + ": your reminder", Body: body,
			Link: link, DedupeKey: "reminder/" + job.Args.ReminderID.String(), Requested: true})
	})
}
