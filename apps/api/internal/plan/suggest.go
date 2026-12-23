package plan

import (
	"context"
	"net/http"
	"slices"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"alter/internal/llm"
	"alter/internal/memory"
	"alter/internal/platform/auth"
	"alter/internal/platform/db"
	"alter/internal/platform/httpx"
)

const chatExcerpt = 30 // messages an agent may read when its member allows it

// suggest is a private answer from the caller's own agent. It uses only what both
// people already share with each other, and the chat only if the caller lets their
// agent read it. Nothing is stored and nobody else is told.
func (s *Service) suggest(ctx context.Context, r *http.Request) (any, error) {
	me := auth.Profile(ctx)
	id, err := httpx.PathID(r, "id")
	if err != nil {
		return nil, err
	}
	in := llm.ActivityInput{ProfileID: me.ID.String(), Now: s.Clock(), Member: llm.Member{FirstName: me.FirstName, Timezone: me.Timezone}}
	// The model is called after the transaction, never inside it.
	err = db.Tx(ctx, s.DB, func(tx pgx.Tx) error {
		if _, err := s.chat.Lock(ctx, tx, id, me.ID); err != nil {
			return err
		}
		var other *uuid.UUID
		if err := tx.QueryRow(ctx, `
			SELECT COALESCE(g.name, p.first_name), COALESCE(g.category, k.category), p.id, m.agent_access,
			  ARRAY(SELECT unnest(x.topics) INTERSECT SELECT unnest(y.topics)),
			  ARRAY(SELECT unnest(x.availability) INTERSECT SELECT unnest(y.availability))
			FROM conversation_members m JOIN conversations c ON c.id = m.conversation_id
			LEFT JOIN groups g ON g.id = c.group_id LEFT JOIN connections k ON k.id = c.connection_id
			LEFT JOIN profiles p ON p.id = CASE WHEN k.a_id = $2 THEN k.b_id ELSE k.a_id END
			LEFT JOIN investigations i ON i.id = k.investigation_id
			LEFT JOIN intentions x ON x.id = i.seeker_intention_id LEFT JOIN intentions y ON y.id = i.candidate_intention_id
			WHERE c.id = $1 AND m.profile_id = $2 AND m.left_at IS NULL`, id, me.ID).
			Scan(&in.Person, &in.Category, &other, &in.ChatPermitted, &in.Topics, &in.Availability); err != nil {
			return err
		}
		if other != nil {
			mine, err := s.memories.Cleared(ctx, tx, me.ID, *other, uuid.Nil, in.Category)
			if err != nil {
				return err
			}
			theirs, err := s.memories.Cleared(ctx, tx, *other, me.ID, uuid.Nil, in.Category)
			if err != nil {
				return err
			}
			for _, topic := range s.topics(mine) {
				if slices.Contains(s.topics(theirs), topic) && !slices.Contains(in.Topics, topic) {
					in.Topics = append(in.Topics, topic)
				}
			}
			for _, f := range theirs.Shareable {
				if slices.ContainsFunc(mine.Shareable, func(m memory.Fact) bool { return m.Key == f.Key && m.Body == f.Body }) {
					in.Facts = append(in.Facts, llm.Fact{ID: f.ID.String(), Category: f.Category, Text: f.Body, Certainty: f.Certainty})
				}
			}
		}
		if !in.ChatPermitted {
			return nil
		}
		rows, err := tx.Query(ctx, `SELECT CASE WHEN m.sender_id = $2 THEN 'me' ELSE 'them' END, m.body FROM messages m
			JOIN conversation_members c ON c.conversation_id = m.conversation_id AND c.profile_id = $2
			WHERE m.conversation_id = $1 AND m.created_at >= c.joined_at AND c.agent_access AND c.left_at IS NULL
			ORDER BY m.seq DESC LIMIT $3`, id, me.ID, chatExcerpt)
		if err != nil {
			return err
		}
		in.Chat, err = pgx.CollectRows(rows, pgx.RowToStructByPos[llm.Turn])
		slices.Reverse(in.Chat)
		return err
	})
	if err != nil {
		return nil, err
	}
	items, err := s.engine.SuggestActivities(ctx, in)
	if err != nil {
		return nil, err
	}
	if items == nil {
		items = []llm.ActivitySuggestion{}
	}
	return map[string]any{"items": items}, nil
}

func (s *Service) topics(f memory.Facts) []string {
	var out []string
	for _, fact := range f.Shareable {
		for _, t := range s.catalog.MatchTopics(fact.Body) {
			out = append(out, t.ID)
		}
	}
	return out
}
