package plan

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/riverqueue/river"

	"alter/internal/notify"
	"alter/internal/platform/db"
)

type followUpArgs struct{}

func (followUpArgs) Kind() string { return "plan.follow_up" }

type quiet struct {
	Me, Other, Connection, Conversation uuid.UUID
	Agent, Name                         string
}

// followUp offers to help when two connected people have been out of touch for 30
// days. It knows when they last wrote, never what. A member hears about one
// person at most every 30 days, about anyone at most once a week, and not at all
// after two offers they did not take up.
func (s *Service) followUp(ctx context.Context, _ *river.Job[followUpArgs]) error {
	now := s.Clock()
	month, week := now.AddDate(0, 0, -30), now.AddDate(0, 0, -7)
	rows, err := s.DB.Query(ctx, `
		SELECT DISTINCT ON (pair.me) pair.me, pair.other, k.id, c.id, a.name, o.first_name
		FROM connections k JOIN conversations c ON c.connection_id = k.id
		CROSS JOIN LATERAL (VALUES (k.a_id, k.b_id), (k.b_id, k.a_id)) pair (me, other)
		JOIN profiles p ON p.id = pair.me AND p.suspended_at IS NULL AND p.deleted_at IS NULL AND NOT p.synthetic
		JOIN profiles o ON o.id = pair.other AND o.suspended_at IS NULL AND o.deleted_at IS NULL
		JOIN agents a ON a.profile_id = pair.me AND a.paused_at IS NULL
		CROSS JOIN LATERAL (SELECT GREATEST(k.created_at,
			(SELECT max(created_at) FROM messages WHERE conversation_id = c.id),
			(SELECT max(GREATEST(starts_at, created_at)) FROM activities WHERE conversation_id = c.id)) AS at) last
		WHERE k.ended_at IS NULL AND NOT is_blocked(pair.me, pair.other) AND last.at < $1
		  AND NOT EXISTS (SELECT 1 FROM notifications n WHERE n.profile_id = pair.me AND starts_with(n.dedupe_key, 'followup/') AND n.created_at > $2)
		  AND NOT EXISTS (SELECT 1 FROM notifications n WHERE n.profile_id = pair.me AND starts_with(n.dedupe_key, 'followup/' || k.id || '/') AND n.created_at > $1)
		  AND (SELECT count(*) FROM notifications n WHERE n.profile_id = pair.me AND starts_with(n.dedupe_key, 'followup/' || k.id || '/') AND n.created_at > last.at) < 2
		ORDER BY pair.me, last.at DESC, k.id`, month, week)
	if err != nil {
		return err
	}
	list, err := pgx.CollectRows(rows, pgx.RowToStructByPos[quiet])
	if err != nil {
		return err
	}
	for _, f := range list {
		if err := db.Tx(ctx, s.DB, func(tx pgx.Tx) error {
			if _, err := s.chat.Lock(ctx, tx, f.Conversation, f.Me); err != nil {
				return nil // contact ended since the list was read
			}
			return s.notices.Send(ctx, tx, f.Me, notify.Notice{Kind: notify.FollowUp, Title: f.Agent + ": an idea for you and " + f.Name,
				Body: "If you'd like to do something with " + f.Name + ", open your chat and I can suggest a few ideas. If not, that's fine too.",
				Link: "/chats/" + f.Conversation.String(), DedupeKey: "followup/" + f.Connection.String() + "/" + f.Other.String() + "/" + now.Format(time.DateOnly)})
		}); err != nil {
			return err
		}
	}
	return nil
}
