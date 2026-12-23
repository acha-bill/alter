// Package connection lists the people a member has met and ends contact.
package connection

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"alter/internal/chat"
	"alter/internal/plan"
	"alter/internal/platform"
	"alter/internal/platform/auth"
	"alter/internal/platform/db"
	"alter/internal/platform/httpx"
	"alter/internal/profile"
)

// EndContact is network.EndContact.
type EndContact func(ctx context.Context, tx pgx.Tx, a, b uuid.UUID) error

type Service struct {
	platform.Deps
	people     chat.People
	chat       *chat.Service
	endContact EndContact
}

func New(d platform.Deps, people chat.People, chats *chat.Service, end EndContact) *Service {
	return &Service{d, people, chats, end}
}

func (s *Service) Routes(r httpx.Router) {
	r.Handle("GET /v1/connections", httpx.Handle(s.list))
	r.Handle("GET /v1/connections/{id}", httpx.Handle(s.get))
	r.Handle("DELETE /v1/connections/{id}", httpx.Handle(s.end))
}

// Connection is the contract's Connection.
type Connection struct {
	ID             uuid.UUID      `json:"id"`
	Person         profile.Person `json:"person"`
	Category       string         `json:"category"`
	Summary        string         `json:"summary"`
	ConnectedAt    time.Time      `json:"connected_at"`
	ConversationID uuid.UUID      `json:"conversation_id"`
	LastActivity   *plan.Activity `json:"last_activity"`

	other uuid.UUID
}

var notFound = httpx.NotFound("We could not find that connection.")

func (s *Service) load(ctx context.Context, me uuid.UUID, only *uuid.UUID) ([]Connection, error) {
	rows, err := s.DB.Query(ctx, `
		SELECT k.id, k.category, k.summary, k.created_at, c.id, p.id
		FROM connections k JOIN conversations c ON c.connection_id = k.id
		JOIN profiles p ON p.id = CASE WHEN k.a_id = $1 THEN k.b_id ELSE k.a_id END
		WHERE $1 IN (k.a_id, k.b_id) AND k.ended_at IS NULL AND ($2::uuid IS NULL OR k.id = $2)
		  AND p.suspended_at IS NULL AND p.deleted_at IS NULL AND NOT is_blocked($1, p.id)
		ORDER BY k.created_at DESC, k.id LIMIT 500`, me, only)
	if err != nil {
		return nil, err
	}
	found, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (c Connection, err error) {
		err = row.Scan(&c.ID, &c.Category, &c.Summary, &c.ConnectedAt, &c.ConversationID, &c.other)
		return c, err
	})
	if err != nil {
		return nil, err
	}
	out := []Connection{}
	for _, c := range found {
		c.Person, err = s.people.Person(ctx, s.DB, me, c.other)
		if errors.Is(err, profile.ErrNoPerson) {
			continue // blocked or closed a moment ago
		}
		if err != nil {
			return nil, err
		}
		if c.LastActivity, err = plan.Latest(ctx, s.DB, me, c.ConversationID); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, nil
}

func (s *Service) list(ctx context.Context, _ *http.Request) (any, error) {
	items, err := s.load(ctx, auth.Profile(ctx).ID, nil)
	return map[string]any{"items": items}, err
}

func (s *Service) get(ctx context.Context, r *http.Request) (any, error) {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		return nil, err
	}
	list, err := s.load(ctx, auth.Profile(ctx).ID, &id)
	if err != nil {
		return nil, err
	}
	if len(list) == 0 {
		return nil, notFound
	}
	return list[0], nil
}

// end closes contact for both. The chat stays readable; nothing says who ended it.
func (s *Service) end(ctx context.Context, r *http.Request) (any, error) {
	me := auth.Profile(ctx).ID
	id, err := httpx.PathID(r, "id")
	if err != nil {
		return nil, err
	}
	return nil, db.Tx(ctx, s.DB, func(tx pgx.Tx) error {
		var other uuid.UUID
		err := tx.QueryRow(ctx, `SELECT CASE WHEN a_id = $2 THEN b_id ELSE a_id END FROM connections
			WHERE id = $1 AND $2 IN (a_id, b_id) AND ended_at IS NULL`, id, me).Scan(&other)
		if errors.Is(err, pgx.ErrNoRows) {
			return notFound
		}
		if err != nil {
			return err
		}
		if err := chat.LockContact(ctx, tx, me, other); err != nil {
			return err
		}
		if err := s.endContact(ctx, tx, me, other); err != nil {
			return err
		}
		return s.chat.CloseBetween(ctx, tx, me, other)
	})
}
