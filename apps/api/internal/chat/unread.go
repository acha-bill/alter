package chat

import (
	"context"
	"errors"
	"os"
	"strconv"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/riverqueue/river"

	"alter/internal/notify"
	"alter/internal/platform"
	"alter/internal/platform/config"
	"alter/internal/platform/db"
)

// A member hears once about a conversation they have not read. A job follows the
// oldest unread message and speaks when that message has waited long enough.
// Reading, leaving or losing contact takes the notice back.

// noticeDelay is ten minutes. MESSAGE_NOTICE_DELAY, such as "5s", shortens it in
// development only.
func noticeDelay(d platform.Deps) time.Duration {
	if v := os.Getenv("MESSAGE_NOTICE_DELAY"); v != "" && d.Config.Env == config.Development {
		wait, err := time.ParseDuration(v)
		if err == nil && wait > 0 {
			return wait
		}
		d.Log.Warn("MESSAGE_NOTICE_DELAY is not a duration, using ten minutes")
	}
	return 10 * time.Minute
}

type unreadArgs struct {
	ConversationID uuid.UUID `json:"conversation_id"`
	ProfileID      uuid.UUID `json:"profile_id"`
}

func (unreadArgs) Kind() string { return "chat.unread" }

func noticeKey(conversation uuid.UUID) string { return "message/" + conversation.String() + "/" }

// waits selects the messages me has not read from people whose accounts are active.
const waits = ` FROM messages m JOIN profiles sender ON sender.id = m.sender_id
	WHERE m.conversation_id = me.conversation_id AND m.seq > me.last_read_seq AND m.sender_id <> me.profile_id
	  AND m.created_at >= me.joined_at AND sender.suspended_at IS NULL AND sender.deleted_at IS NULL`

type waiting struct {
	kind, name string
	lastRead   int64
	oldest     *time.Time // null when nothing waits
}

// waitingFor returns what a member has not read in a conversation that is still open.
func waitingFor(ctx context.Context, q db.Querier, id, who uuid.UUID) (waiting, error) {
	var w waiting
	err := q.QueryRow(ctx, `
		SELECT c.kind, COALESCE(g.name, o.first_name, ''), me.last_read_seq, (SELECT min(m.created_at)`+waits+`)
		FROM conversation_members me JOIN conversations c ON c.id = me.conversation_id
		LEFT JOIN connections k ON k.id = c.connection_id LEFT JOIN groups g ON g.id = c.group_id
		LEFT JOIN profiles o ON o.id = CASE WHEN k.a_id = me.profile_id THEN k.b_id ELSE k.a_id END
		WHERE c.id = $1 AND me.profile_id = $2 AND me.left_at IS NULL AND `+writable, id, who).
		Scan(&w.kind, &w.name, &w.lastRead, &w.oldest)
	if errors.Is(err, pgx.ErrNoRows) {
		err = nil
	}
	return w, err
}

func (s *Service) watch(ctx context.Context, tx pgx.Tx, id, who uuid.UUID) error {
	_, err := s.Jobs.InsertTx(ctx, tx, unreadArgs{id, who}, &river.InsertOpts{ScheduledAt: s.Clock().Add(s.wait)})
	return err
}

// watchNew starts a job for everyone whose first unread message this is. For the
// others a job is already waiting, or they have been told and have not read yet.
func (s *Service) watchNew(ctx context.Context, tx pgx.Tx, id, sender uuid.UUID, seq int64) error {
	rows, err := tx.Query(ctx, `SELECT me.profile_id FROM conversation_members me JOIN profiles p ON p.id = me.profile_id
		WHERE me.conversation_id = $1 AND me.profile_id <> $2 AND me.left_at IS NULL
		  AND p.suspended_at IS NULL AND p.deleted_at IS NULL AND NOT EXISTS (SELECT 1`+waits+` AND m.seq < $3)`, id, sender, seq)
	if err != nil {
		return err
	}
	first, err := pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
	if err != nil {
		return err
	}
	for _, who := range first {
		if err := s.watch(ctx, tx, id, who); err != nil {
			return err
		}
	}
	return nil
}

// caughtUp runs when a member has read further. Anything after that point starts
// a new wait.
func (s *Service) caughtUp(ctx context.Context, tx pgx.Tx, id, who uuid.UUID) error {
	if err := s.notes.Clear(ctx, tx, who, noticeKey(id)); err != nil {
		return err
	}
	w, err := waitingFor(ctx, tx, id, who)
	if err != nil || w.oldest == nil {
		return err
	}
	return s.watch(ctx, tx, id, who)
}

// review runs when contact opens or closes: notices about a chat that is closed, or
// holds nothing more to read, go away, and unread messages start a new wait.
func (s *Service) review(ctx context.Context, tx pgx.Tx, id uuid.UUID, members ...uuid.UUID) error {
	for _, who := range members {
		w, err := waitingFor(ctx, tx, id, who)
		if err != nil {
			return err
		}
		if w.oldest == nil {
			err = s.notes.Forget(ctx, tx, who, noticeKey(id))
		} else {
			err = s.watch(ctx, tx, id, who)
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// Recheck follows a member's suspension or return. The caller holds the conversation.
func (s *Service) Recheck(ctx context.Context, tx pgx.Tx, id uuid.UUID) error {
	members, err := Members(ctx, tx, id)
	if err != nil {
		return err
	}
	if err := s.review(ctx, tx, id, members...); err != nil {
		return err
	}
	return s.Updated(ctx, tx, id)
}

func (s *Service) unread(ctx context.Context, job *river.Job[unreadArgs]) error {
	var early time.Duration
	id, who := job.Args.ConversationID, job.Args.ProfileID
	err := db.Tx(ctx, s.DB, func(tx pgx.Tx) error {
		// Reading, blocking and leaving take the same lock, so none can slip between
		// this check and the notice.
		if _, err := tx.Exec(ctx, `SELECT 1 FROM conversations WHERE id = $1 FOR UPDATE`, id); err != nil {
			return err
		}
		w, err := waitingFor(ctx, tx, id, who)
		if err != nil || w.oldest == nil {
			return err
		}
		if early = w.oldest.Add(s.wait).Sub(s.Clock()); early > 0 {
			return nil // the messages before this one were read
		}
		// The text gives no number, because more may arrive before it is read.
		n := notify.Notice{Kind: notify.Message, Title: w.name + " wrote to you", Body: "Open the chat to read it and reply.",
			Link: "/chats/" + id.String(), DedupeKey: noticeKey(id) + strconv.FormatInt(w.lastRead, 10)}
		if w.kind == "group" {
			n.Title, n.Body = "New in the group chat “"+w.name+"”", "Open the chat to read what people wrote."
		}
		return s.notes.Send(ctx, tx, who, n)
	})
	if err == nil && early > 0 {
		return river.JobSnooze(early)
	}
	return err
}
