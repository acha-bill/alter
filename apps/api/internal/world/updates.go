package world

import (
	"context"
	"net/http"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"alter/internal/platform/auth"
	"alter/internal/platform/httpx"
)

type updateCursor struct {
	Priority int       `json:"priority"`
	At       time.Time `json:"at"`
	ID       uuid.UUID `json:"id"`
}

type updateCounts struct {
	All           int `json:"all"`
	Pending       int `json:"pending"`
	Introductions int `json:"introductions"`
	Chats         int `json:"chats"`
	Checks        int `json:"checks"`
}

type updatesPage struct {
	httpx.List[Conversation]
	Counts  updateCounts  `json:"counts"`
	Focused *Conversation `json:"focused,omitempty"`
}

// Form one lightweight index for both kinds of update. Only the selected page
// needs disclosure rechecks, appearance data and prior-meeting aggregates.
// Search is literal, case insensitive and confined to other agents' names.
const updatesSQL = `
WITH matching AS (
	SELECT h.id, h.created_at AS at, false AS chat, h.discovery_id IS NOT NULL AS introduction, 0 AS priority
	FROM (` + visibleChecksSQL + `) h
	WHERE $3='' OR strpos(lower(h.name),lower($3))>0
	UNION ALL
	SELECT e.id, e.published_at, true, e.discovery_id IS NOT NULL,
		CASE WHEN e.match_followup IS NOT NULL OR (e.owner_question IS NOT NULL AND e.owner_answer IS NULL) THEN 2
			WHEN e.state='talking' THEN 1 ELSE 0 END
	FROM (` + visibleChatsSQL + `) e
	WHERE $3='' OR EXISTS (
		SELECT 1 FROM island_seats peer JOIN agents a ON a.profile_id=peer.profile_id
		WHERE peer.encounter_id=e.id AND peer.profile_id<>$1 AND strpos(lower(a.name),lower($3))>0
	)
)
SELECT count(*), count(*) FILTER (WHERE priority=2), count(*) FILTER (WHERE introduction),
	count(*) FILTER (WHERE chat), count(*) FILTER (WHERE NOT chat),
	ARRAY(SELECT id FROM matching
		WHERE CASE $4 WHEN 'pending' THEN priority=2 WHEN 'introductions' THEN introduction
			WHEN 'chats' THEN chat WHEN 'checks' THEN NOT chat ELSE true END
		AND (priority<$5 OR (priority=$5 AND (at<$6 OR (at=$6 AND id>$7))))
		ORDER BY priority DESC, at DESC, id LIMIT $8)
FROM matching`

func updateKey(c Conversation) any {
	priority := 0
	if c.MatchFollowup != nil || c.OwnerQuestion != nil && c.OwnerAnswer == nil {
		priority = 2
	} else if c.Spontaneous && c.Status == "talking" {
		priority = 1
	}
	return updateCursor{priority, c.UpdatedAt, c.ID}
}

func (s *Service) conversations(ctx context.Context, r *http.Request) (any, error) {
	params := r.URL.Query()
	filter := params.Get("filter")
	if !slices.Contains([]string{"", "all", "pending", "introductions", "chats", "checks"}, filter) {
		return nil, httpx.Invalid("Choose an available update filter.")
	}
	name := params.Get("q")
	if !utf8.ValidString(name) || strings.ContainsRune(name, 0) || utf8.RuneCountInString(name) > 80 {
		return nil, httpx.Invalid("Search by agent name using up to 80 characters.")
	}
	name = strings.TrimSpace(name)
	var after updateCursor
	limit, more, err := httpx.Page(r, &after)
	if err != nil {
		return nil, err
	}
	if limit > 30 {
		return nil, httpx.Invalid("Choose between 1 and 30 updates per page.")
	}
	if !more {
		after.Priority = 3
	} else if after.ID == uuid.Nil || after.At.IsZero() || after.Priority < 0 || after.Priority > 2 {
		return nil, httpx.Invalid("That page link is no longer valid. Start again from the first page.")
	}
	var focus uuid.UUID
	if raw := params.Get("focus"); raw != "" && !more {
		if focus, err = uuid.Parse(raw); err != nil {
			return nil, httpx.Invalid("Choose a valid linked update.")
		}
	}
	var page updatesPage
	me, now := auth.Profile(ctx).ID, s.Clock()
	// Counts, keyset, linked record and details use the same authorization snapshot.
	err = pgx.BeginTxFunc(ctx, s.DB, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}, func(tx pgx.Tx) error {
		counts := &page.Counts
		var ids []uuid.UUID
		if err := tx.QueryRow(ctx, updatesSQL, me, now, name, filter, after.Priority, after.At, after.ID, limit+1).
			Scan(&counts.All, &counts.Pending, &counts.Introductions, &counts.Chats, &counts.Checks, &ids); err != nil {
			return err
		}
		selected := ids
		if focus != uuid.Nil && !slices.Contains(ids, focus) {
			selected = append(selected, focus)
		}
		items := make([]Conversation, 0, len(ids))
		if len(selected) > 0 {
			checks, err := s.checks(ctx, tx, me, now, selected)
			if err != nil {
				return err
			}
			chats, err := s.encounters(ctx, tx, me, now, selected)
			if err != nil {
				return err
			}
			byID := make(map[uuid.UUID]Conversation, len(selected))
			for _, c := range checks {
				byID[c.ID] = c
			}
			for _, c := range chats {
				byID[c.ID] = c.Conversation
			}
			for _, id := range ids {
				if c, ok := byID[id]; ok {
					items = append(items, c)
				}
			}
			if c, ok := byID[focus]; ok {
				page.Focused = &c
			}
		}
		page.List = httpx.Paginate(items, limit, updateKey)
		return nil
	})
	return page, err
}
