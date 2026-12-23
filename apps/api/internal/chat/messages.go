package chat

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"alter/internal/analytics"
	"alter/internal/platform/auth"
	"alter/internal/platform/db"
	"alter/internal/platform/httpx"
	"alter/internal/platform/realtime"
)

const maxBody = 4000

// ErrClosed is the same whether contact ended, someone blocked or an account
// closed, so that it reveals nothing.
var ErrClosed = httpx.Conflict("conversation_closed", closedText)

const closedText = "This conversation is closed. You can still read it, but new messages cannot be sent."

// Message is the contract's Message.
type Message struct {
	Seq            int64      `json:"seq"`
	ID             uuid.UUID  `json:"id"`
	ConversationID uuid.UUID  `json:"conversation_id"`
	SenderID       *uuid.UUID `json:"sender_id"`
	ClientID       uuid.UUID  `json:"client_id"`
	Body           string     `json:"body"`
	CreatedAt      time.Time  `json:"created_at"`
}

const messageColumns = `seq, id, conversation_id, sender_id, client_id, body, created_at`

func (s *Service) send(ctx context.Context, r *http.Request) (any, error) {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		return nil, err
	}
	in, err := httpx.Decode[struct {
		ClientID uuid.UUID `json:"client_id"`
		Body     string    `json:"body"`
	}](r)
	if err != nil {
		return nil, err
	}
	var m Message
	err = db.Tx(ctx, s.DB, func(tx pgx.Tx) (err error) {
		m, err = s.Post(ctx, tx, id, auth.Profile(ctx).ID, in.ClientID, in.Body)
		return err
	})
	if err != nil {
		return nil, err
	}
	return httpx.Created(m), nil
}

// Post writes a message from sender. Repeating a client id returns the first
// message. The conversation stays locked until tx ends, which keeps seq in
// commit order: a reader who has seen seq n has seen everything before it.
func (s *Service) Post(ctx context.Context, tx pgx.Tx, conversation, sender, clientID uuid.UUID, body string) (Message, error) {
	var m Message
	body = strings.TrimSpace(body)
	switch n := utf8.RuneCountInString(body); {
	case clientID == uuid.Nil:
		return m, httpx.Invalid("client_id is required so that a message is never sent twice.")
	case n == 0:
		return m, httpx.Invalid("Write a message first.")
	case n > maxBody:
		return m, httpx.Invalid("That message is too long. Keep it under 4,000 characters.")
	case strings.ContainsRune(body, 0):
		return m, httpx.Invalid("That message contains a character we cannot send.")
	}
	c, err := s.lock(ctx, tx, conversation, sender)
	if err != nil {
		return m, err
	}
	scan := func(row pgx.Row) error {
		return row.Scan(&m.Seq, &m.ID, &m.ConversationID, &m.SenderID, &m.ClientID, &m.Body, &m.CreatedAt)
	}
	// A retry after a lost answer succeeds even if the chat has closed since.
	err = scan(tx.QueryRow(ctx, `SELECT `+messageColumns+` FROM messages
		WHERE conversation_id = $1 AND sender_id = $2 AND client_id = $3`, conversation, sender, clientID))
	if !errors.Is(err, pgx.ErrNoRows) {
		return m, err
	}
	if !c.open {
		return m, ErrClosed
	}
	if err := scan(tx.QueryRow(ctx, `INSERT INTO messages (conversation_id, sender_id, client_id, body, created_at)
		VALUES ($1, $2, $3, $4, $5) RETURNING `+messageColumns, conversation, sender, clientID, body, s.Clock())); err != nil {
		return m, err
	}
	// Writing means having read what came before.
	if _, err := tx.Exec(ctx, `UPDATE conversation_members SET last_read_seq = $3
		WHERE conversation_id = $1 AND profile_id = $2`, conversation, sender, m.Seq); err != nil {
		return m, err
	}
	if err := s.notes.Clear(ctx, tx, sender, noticeKey(conversation)); err != nil {
		return m, err
	}
	if err := s.watchNew(ctx, tx, conversation, sender, m.Seq); err != nil {
		return m, err
	}
	if err := s.events.Track(ctx, tx, sender, analytics.MessageSent, map[string]any{"chat": c.kind}); err != nil {
		return m, err
	}
	return m, s.tellAll(ctx, tx, conversation, realtime.MessageCreated,
		realtime.Payload{"conversation_id": conversation, "id": m.ID, "seq": m.Seq})
}

func (s *Service) messages(ctx context.Context, r *http.Request) (any, error) {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		return nil, err
	}
	limit, _, err := httpx.Page(r, new(struct{}))
	if err != nil {
		return nil, err
	}
	number := func(name string) (*int64, error) {
		v := r.URL.Query().Get(name)
		if v == "" {
			return nil, nil
		}
		n, err := strconv.ParseInt(v, 10, 64)
		if err != nil || n < 0 {
			return nil, httpx.Invalid(name + " must be a message number.")
		}
		return &n, nil
	}
	before, err := number("before")
	if err != nil {
		return nil, err
	}
	after, err := number("after")
	if err != nil {
		return nil, err
	}
	if before != nil && after != nil {
		return nil, httpx.Invalid("Use either before or after, not both.")
	}
	var joined time.Time
	err = s.DB.QueryRow(ctx, `SELECT joined_at FROM conversation_members
		WHERE conversation_id = $1 AND profile_id = $2 AND left_at IS NULL`, id, auth.Profile(ctx).ID).Scan(&joined)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, notFound
	}
	if err != nil {
		return nil, err
	}
	order := "DESC"
	if after != nil {
		order = "ASC"
	}
	// The membership is checked again here, so leaving between the two statements
	// still returns nothing.
	rows, err := s.DB.Query(ctx, `SELECT `+messageColumns+` FROM messages
		WHERE conversation_id = $1 AND created_at >= $2
		  AND ($3::bigint IS NULL OR seq < $3) AND ($4::bigint IS NULL OR seq > $4)
		  AND EXISTS (SELECT 1 FROM conversation_members WHERE conversation_id = $1 AND profile_id = $6 AND left_at IS NULL)
		ORDER BY seq `+order+` LIMIT $5`, id, joined, before, after, limit+1, auth.Profile(ctx).ID)
	if err != nil {
		return nil, err
	}
	items, err := pgx.CollectRows(rows, pgx.RowToStructByPos[Message])
	if err != nil {
		return nil, err
	}
	more := len(items) > limit
	if more {
		items = items[:limit]
	}
	if after == nil {
		slices.Reverse(items)
	}
	if items == nil {
		items = []Message{}
	}
	return struct {
		Items   []Message `json:"items"`
		HasMore bool      `json:"has_more"`
	}{items, more}, nil
}
