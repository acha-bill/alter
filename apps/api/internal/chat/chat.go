// Package chat owns conversations between people: who may read and write them,
// message order, read state and each member's choice to let their agent read.
package chat

import (
	"context"
	"errors"
	"slices"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/riverqueue/river"

	"alter/internal/notify"
	"alter/internal/platform"
	"alter/internal/platform/httpx"
	"alter/internal/platform/realtime"
)

type Service struct {
	platform.Deps
	people People
	events Tracker
	notes  *notify.Service
	wait   time.Duration // before an unread message is worth a notification
}

// Tracker is the analytics package.
type Tracker interface {
	Track(ctx context.Context, tx pgx.Tx, profile uuid.UUID, name string, props map[string]any) error
}

func New(d platform.Deps, people People, events Tracker) *Service {
	return &Service{d, people, events, notify.New(d), noticeDelay(d)}
}

func (s *Service) Workers(w *river.Workers) { river.AddWorker(w, river.WorkFunc(s.unread)) }

func (s *Service) Routes(r httpx.Router) {
	r.Handle("GET /v1/conversations", httpx.Handle(s.list))
	r.Handle("GET /v1/conversations/{id}", httpx.Handle(s.get))
	r.Handle("PATCH /v1/conversations/{id}", httpx.Handle(s.update))
	r.Handle("GET /v1/conversations/{id}/messages", httpx.Handle(s.messages))
	// Slows spam without getting in the way of a fast typist.
	r.Handle("POST /v1/conversations/{id}/messages", httpx.Limit(httpx.Rate{Count: 40, Per: time.Minute}, httpx.Handle(s.send)))
}

// LockContact serialises changes to who may be in contact. Take it before any
// other lock whenever a transaction brings people together or separates them, so
// a block and an acceptance can never both miss each other.
func LockContact(ctx context.Context, tx pgx.Tx, profiles ...uuid.UUID) error {
	ids := slices.Clone(profiles)
	slices.SortFunc(ids, func(a, b uuid.UUID) int { return slices.Compare(a[:], b[:]) })
	for _, id := range slices.Compact(ids) {
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended('alter.contact:' || $1::text, 0))`, id); err != nil {
			return err
		}
	}
	return nil
}

// OpenDirect opens the chat of a connection, or reopens it when the two people
// connect again, and returns the conversation id. Call it once both accepted. It
// refuses with a neutral conflict when either person has blocked the other.
func (s *Service) OpenDirect(ctx context.Context, tx pgx.Tx, connection, a, b uuid.UUID, context string) (uuid.UUID, error) {
	if a == b {
		return uuid.Nil, errors.New("chat: a direct conversation needs two people")
	}
	if err := LockContact(ctx, tx, a, b); err != nil {
		return uuid.Nil, err
	}
	var blocked bool
	if err := tx.QueryRow(ctx, `SELECT is_blocked($1, $2)`, a, b).Scan(&blocked); err != nil {
		return uuid.Nil, err
	}
	if blocked {
		return uuid.Nil, httpx.Conflict("introduction_closed", "This introduction is closed.")
	}
	var id uuid.UUID
	if err := tx.QueryRow(ctx, `
		INSERT INTO conversations (kind, connection_id, context, created_at) VALUES ('direct', $1, $2, $3)
		ON CONFLICT (connection_id) DO UPDATE SET context = EXCLUDED.context RETURNING id`,
		connection, context, s.Clock()).Scan(&id); err != nil {
		return uuid.Nil, err
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO conversation_members (conversation_id, profile_id, joined_at)
		VALUES ($1, $2, $4), ($1, $3, $4)
		ON CONFLICT (conversation_id, profile_id) DO UPDATE SET left_at = NULL`, id, a, b, s.Clock()); err != nil {
		return uuid.Nil, err
	}
	if err := s.review(ctx, tx, id, a, b); err != nil {
		return uuid.Nil, err
	}
	return id, s.tell(ctx, tx, realtime.ConversationUpdated, realtime.Payload{"conversation_id": id}, a, b)
}

// CloseBetween ends direct contact between two people: the connection ends, their
// chat becomes read-only, and open plans and reminders about each other are
// dropped. It does nothing when they were never connected.
func (s *Service) CloseBetween(ctx context.Context, tx pgx.Tx, a, b uuid.UUID) error {
	if err := LockContact(ctx, tx, a, b); err != nil {
		return err
	}
	var id uuid.UUID
	// The row lock waits for a message being sent. Later ones see the ended connection.
	err := tx.QueryRow(ctx, `
		SELECT c.id FROM conversations c JOIN connections k ON k.id = c.connection_id
		WHERE k.a_id = LEAST($1::uuid, $2::uuid) AND k.b_id = GREATEST($1::uuid, $2::uuid)
		FOR UPDATE OF c`, a, b).Scan(&id)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	tag, err := tx.Exec(ctx, `UPDATE connections SET ended_at = $3
		WHERE a_id = LEAST($1::uuid, $2::uuid) AND b_id = GREATEST($1::uuid, $2::uuid) AND ended_at IS NULL`, a, b, s.Clock())
	if err != nil || tag.RowsAffected() == 0 || id == uuid.Nil {
		return err
	}
	for _, sql := range []string{
		`UPDATE conversation_members SET agent_access = false WHERE conversation_id = $1`,
		`UPDATE activities SET state = 'cancelled' WHERE conversation_id = $1 AND state IN ('proposed', 'confirmed')`,
		`DELETE FROM reminders WHERE sent_at IS NULL AND connection_id = (SELECT connection_id FROM conversations WHERE id = $1)`,
	} {
		if _, err := tx.Exec(ctx, sql, id); err != nil {
			return err
		}
	}
	if err := s.review(ctx, tx, id, a, b); err != nil {
		return err
	}
	return s.tell(ctx, tx, realtime.ConversationUpdated, realtime.Payload{"conversation_id": id}, a, b)
}

func (s *Service) tell(ctx context.Context, tx pgx.Tx, event string, p realtime.Payload, to ...uuid.UUID) error {
	for _, who := range to {
		if err := s.Realtime.Publish(ctx, tx, who, event, p); err != nil {
			return err
		}
	}
	return nil
}
