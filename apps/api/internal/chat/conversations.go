package chat

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"alter/internal/platform/auth"
	"alter/internal/platform/db"
	"alter/internal/platform/httpx"
	"alter/internal/platform/realtime"
	"alter/internal/profile"
)

// Conversation is the contract's Conversation. Members leaves out the caller.
type Conversation struct {
	ID            uuid.UUID        `json:"id"`
	Kind          string           `json:"kind"`
	Title         string           `json:"title"`
	Context       string           `json:"context"`
	Members       []profile.Person `json:"members"`
	ConnectionID  *uuid.UUID       `json:"connection_id"`
	GroupID       *uuid.UUID       `json:"group_id"`
	LastMessage   *Message         `json:"last_message"`
	Unread        int              `json:"unread"`
	LastReadSeq   int64            `json:"last_read_seq"`
	AgentAccess   bool             `json:"agent_access"`
	AgentsReading []uuid.UUID      `json:"agents_reading"`
	CanSend       bool             `json:"can_send"`
	ClosedText    *string          `json:"closed_text"` // null while can_send is true

	others []uuid.UUID
}

var notFound = httpx.NotFound("We could not find that conversation.")

// writable is true while messages may be sent. It expects c (conversations), k
// (connections), g (groups) and me (the member) to be in scope, and reads the
// state of the other person at once, so a suspension needs no clean-up here.
const writable = `CASE c.kind WHEN 'group' THEN g.state <> 'closed' ELSE k.ended_at IS NULL AND EXISTS (
	SELECT 1 FROM profiles p WHERE p.id = CASE WHEN k.a_id = me.profile_id THEN k.b_id ELSE k.a_id END
	  AND p.suspended_at IS NULL AND p.deleted_at IS NULL AND NOT is_blocked(p.id, me.profile_id)) END`

// load returns the caller's conversations, newest first, or only the one named.
func (s *Service) load(ctx context.Context, q db.Querier, me uuid.UUID, only *uuid.UUID) ([]Conversation, error) {
	rows, err := q.Query(ctx, `
		SELECT c.id, c.kind, COALESCE(g.name, o.first_name, ''), c.context, c.connection_id, c.group_id,
		       me.last_read_seq, me.agent_access, `+writable+`,
		       ARRAY(SELECT m.profile_id FROM conversation_members m JOIN profiles p ON p.id = m.profile_id
		             WHERE m.conversation_id = c.id AND m.left_at IS NULL AND m.profile_id <> me.profile_id
		               AND (c.kind = 'direct' OR (p.suspended_at IS NULL AND p.deleted_at IS NULL))
		             ORDER BY m.joined_at, m.profile_id),
		       ARRAY(SELECT m.profile_id FROM conversation_members m
		             WHERE m.conversation_id = c.id AND m.left_at IS NULL AND m.agent_access ORDER BY m.joined_at, m.profile_id),
		       (SELECT count(*) FROM messages m WHERE m.conversation_id = c.id AND m.seq > me.last_read_seq
		          AND m.sender_id IS DISTINCT FROM me.profile_id AND m.created_at >= me.joined_at),
		       last.seq, last.id, last.sender_id, last.client_id, last.body, last.created_at
		FROM conversation_members me
		JOIN conversations c ON c.id = me.conversation_id
		LEFT JOIN connections k ON k.id = c.connection_id
		LEFT JOIN groups g ON g.id = c.group_id
		LEFT JOIN LATERAL (SELECT CASE WHEN p.suspended_at IS NULL AND p.deleted_at IS NULL THEN p.first_name ELSE $3 END AS first_name
			FROM profiles p WHERE p.id = CASE WHEN k.a_id = me.profile_id THEN k.b_id ELSE k.a_id END) o ON true
		LEFT JOIN LATERAL (SELECT m.* FROM messages m WHERE m.conversation_id = c.id AND m.created_at >= me.joined_at
			ORDER BY m.seq DESC LIMIT 1) last ON true
		WHERE me.profile_id = $1 AND me.left_at IS NULL AND ($2::uuid IS NULL OR c.id = $2)
		ORDER BY COALESCE(last.created_at, me.joined_at) DESC, c.id LIMIT 200`, me, only, FormerMember)
	if err != nil {
		return nil, err
	}
	out, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (Conversation, error) {
		var c Conversation
		var seq *int64
		var id, client *uuid.UUID
		var sender *uuid.UUID
		var body *string
		var at *time.Time
		err := row.Scan(&c.ID, &c.Kind, &c.Title, &c.Context, &c.ConnectionID, &c.GroupID, &c.LastReadSeq, &c.AgentAccess,
			&c.CanSend, &c.others, &c.AgentsReading, &c.Unread, &seq, &id, &sender, &client, &body, &at)
		if !c.CanSend {
			text := closedText
			c.ClosedText = &text
		}
		if seq != nil {
			c.LastMessage = &Message{*seq, *id, c.ID, sender, *client, *body, *at}
		}
		return c, err
	})
	if err != nil {
		return nil, err
	}
	for i := range out {
		c := &out[i]
		c.Members = make([]profile.Person, 0, len(c.others))
		for _, other := range c.others {
			p, err := Show(ctx, q, s.people, me, other)
			if err != nil {
				return nil, err
			}
			c.Members = append(c.Members, p)
		}
	}
	return out, nil
}

func (s *Service) one(ctx context.Context, q db.Querier, me, id uuid.UUID) (any, error) {
	found, err := s.load(ctx, q, me, &id)
	if err != nil {
		return nil, err
	}
	if len(found) == 0 {
		return nil, notFound
	}
	return found[0], nil
}

func (s *Service) list(ctx context.Context, _ *http.Request) (any, error) {
	items, err := s.load(ctx, s.DB, auth.Profile(ctx).ID, nil)
	if err != nil {
		return nil, err
	}
	return struct {
		Items []Conversation `json:"items"`
	}{items}, nil
}

func (s *Service) get(ctx context.Context, r *http.Request) (any, error) {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		return nil, err
	}
	return s.one(ctx, s.DB, auth.Profile(ctx).ID, id)
}

func (s *Service) update(ctx context.Context, r *http.Request) (any, error) {
	me := auth.Profile(ctx).ID
	id, err := httpx.PathID(r, "id")
	if err != nil {
		return nil, err
	}
	in, err := httpx.Decode[struct {
		LastReadSeq *int64 `json:"last_read_seq"`
		AgentAccess *bool  `json:"agent_access"`
	}](r)
	if err != nil {
		return nil, err
	}
	var out any
	err = db.Tx(ctx, s.DB, func(tx pgx.Tx) error {
		c, err := s.lock(ctx, tx, id, me)
		if err != nil {
			return err
		}
		if in.LastReadSeq != nil {
			// Read state only moves forward and never past the last message.
			var now int64
			if err := tx.QueryRow(ctx, `UPDATE conversation_members SET last_read_seq = GREATEST(last_read_seq,
				LEAST($3::bigint, (SELECT COALESCE(max(seq), 0) FROM messages WHERE conversation_id = $1)))
				WHERE conversation_id = $1 AND profile_id = $2 RETURNING last_read_seq`, id, me, *in.LastReadSeq).Scan(&now); err != nil {
				return err
			}
			if now > c.lastRead {
				if err := s.caughtUp(ctx, tx, id, me); err != nil {
					return err
				}
			}
			if err := s.tell(ctx, tx, realtime.ConversationUpdated, realtime.Payload{"conversation_id": id}, me); err != nil {
				return err
			}
		}
		if in.AgentAccess != nil && *in.AgentAccess != c.agentAccess {
			if *in.AgentAccess && !c.open {
				return ErrClosed
			}
			if _, err := tx.Exec(ctx, `UPDATE conversation_members SET agent_access = $3
				WHERE conversation_id = $1 AND profile_id = $2`, id, me, *in.AgentAccess); err != nil {
				return err
			}
			if err := s.tellAll(ctx, tx, id, realtime.ConversationUpdated, realtime.Payload{"conversation_id": id}); err != nil {
				return err
			}
		}
		out, err = s.one(ctx, tx, me, id)
		return err
	})
	return out, err
}

type locked struct {
	kind              string
	agentAccess, open bool
	lastRead          int64
}

// lock holds the conversation until the transaction ends. Sending, leaving,
// closing and blocking all take it, so each sees the result of the one before.
func (s *Service) lock(ctx context.Context, tx pgx.Tx, id, me uuid.UUID) (locked, error) {
	var c locked
	if _, err := tx.Exec(ctx, `SELECT 1 FROM conversations WHERE id = $1 FOR UPDATE`, id); err != nil {
		return c, err
	}
	// A new statement, so it reads what the previous holder committed.
	err := tx.QueryRow(ctx, `SELECT c.kind, me.agent_access, me.last_read_seq, `+writable+`
		FROM conversation_members me JOIN conversations c ON c.id = me.conversation_id
		LEFT JOIN connections k ON k.id = c.connection_id LEFT JOIN groups g ON g.id = c.group_id
		WHERE c.id = $1 AND me.profile_id = $2 AND me.left_at IS NULL`, id, me).Scan(&c.kind, &c.agentAccess, &c.lastRead, &c.open)
	if errors.Is(err, pgx.ErrNoRows) {
		err = notFound
	}
	return c, err
}

// Lock lets another package change something inside a conversation, such as a
// plan, and returns its kind. It fails with 404 unless me is a member and with
// 409 once contact has ended.
func (s *Service) Lock(ctx context.Context, tx pgx.Tx, id, me uuid.UUID) (string, error) {
	c, err := s.lock(ctx, tx, id, me)
	if err == nil && !c.open {
		err = ErrClosed
	}
	return c.kind, err
}

// Members lists who can read the conversation now.
func Members(ctx context.Context, q db.Querier, id uuid.UUID) ([]uuid.UUID, error) {
	rows, err := q.Query(ctx, `SELECT m.profile_id FROM conversation_members m JOIN profiles p ON p.id = m.profile_id
		WHERE m.conversation_id = $1 AND m.left_at IS NULL AND p.suspended_at IS NULL AND p.deleted_at IS NULL
		ORDER BY m.profile_id`, id)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
}

func (s *Service) tellAll(ctx context.Context, tx pgx.Tx, id uuid.UUID, event string, p realtime.Payload) error {
	members, err := Members(ctx, tx, id)
	if err != nil {
		return err
	}
	return s.tell(ctx, tx, event, p, members...)
}

// Updated tells everyone in the conversation to reload it.
func (s *Service) Updated(ctx context.Context, tx pgx.Tx, id uuid.UUID) error {
	return s.tellAll(ctx, tx, id, realtime.ConversationUpdated, realtime.Payload{"conversation_id": id})
}

// OpenGroup opens the chat of a group, or returns the one it already has.
func (s *Service) OpenGroup(ctx context.Context, tx pgx.Tx, group uuid.UUID, context string) (uuid.UUID, error) {
	var id uuid.UUID
	err := tx.QueryRow(ctx, `INSERT INTO conversations (kind, group_id, context, created_at) VALUES ('group', $1, $2, $3)
		ON CONFLICT (group_id) DO UPDATE SET context = EXCLUDED.context RETURNING id`, group, context, s.Clock()).Scan(&id)
	return id, err
}

// Join adds a member, who sees only messages sent from now on.
func (s *Service) Join(ctx context.Context, tx pgx.Tx, id, who uuid.UUID) error {
	if _, err := tx.Exec(ctx, `SELECT 1 FROM conversations WHERE id = $1 FOR UPDATE`, id); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO conversation_members (conversation_id, profile_id, joined_at, last_read_seq)
		VALUES ($1, $2, $3, (SELECT COALESCE(max(seq), 0) FROM messages WHERE conversation_id = $1))
		ON CONFLICT (conversation_id, profile_id) DO UPDATE SET left_at = NULL, agent_access = false,
			joined_at = EXCLUDED.joined_at, last_read_seq = EXCLUDED.last_read_seq
		WHERE conversation_members.left_at IS NOT NULL`, id, who, s.Clock()); err != nil {
		return err
	}
	return s.Updated(ctx, tx, id)
}

// Leave removes a member's access to live messages and history at once.
func (s *Service) Leave(ctx context.Context, tx pgx.Tx, id, who uuid.UUID) error {
	if _, err := tx.Exec(ctx, `SELECT 1 FROM conversations WHERE id = $1 FOR UPDATE`, id); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `UPDATE conversation_members SET left_at = $3, agent_access = false
		WHERE conversation_id = $1 AND profile_id = $2 AND left_at IS NULL`, id, who, s.Clock()); err != nil {
		return err
	}
	if err := s.notes.Forget(ctx, tx, who, noticeKey(id)); err != nil {
		return err
	}
	if err := s.Updated(ctx, tx, id); err != nil {
		return err
	}
	return s.tell(ctx, tx, realtime.ConversationUpdated, realtime.Payload{"conversation_id": id}, who)
}
