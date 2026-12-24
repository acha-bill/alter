package world

import (
	"context"
	"net/http"
	"slices"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"alter/internal/match"
	"alter/internal/memory"
	"alter/internal/platform/auth"
	"alter/internal/platform/httpx"
)

// Conversation is the member's view of an agent exchange, never a human chat.
type Conversation struct {
	Ending           bool               `json:"ending,omitempty"`
	OwnerQuestion    *string            `json:"owner_question,omitempty"`
	OwnerAnswer      *string            `json:"owner_answer,omitempty"`
	Interrupted      bool               `json:"interrupted,omitempty"`
	Spontaneous      bool               `json:"spontaneous,omitempty"`
	Meetings         int                `json:"meetings,omitempty"`
	PreviousDistrict *string            `json:"previous_district,omitempty"`
	Participants     []look             `json:"participants,omitempty"`
	ID               uuid.UUID          `json:"id"`
	District         string             `json:"district"`
	Partner          look               `json:"partner"`
	Status           string             `json:"status"`
	DiscoveryID      *uuid.UUID         `json:"discovery_id"`
	UpdatedAt        time.Time          `json:"updated_at"`
	Checks           []match.Check      `json:"checks"`
	Exchange         []ConversationTurn `json:"exchange"`
}

// ConversationTurn is returned only by the participant transcript endpoint.
type ConversationTurn struct {
	Speaker   string    `json:"speaker,omitempty"`
	From      string    `json:"from"`
	Kind      string    `json:"kind"`
	Body      *string   `json:"body"`
	Certainty string    `json:"certainty"`
	CreatedAt time.Time `json:"created_at"`
}

// Rank by the last message, never a decision or a visit to the other person's
// card. Before a discovery, only the seeker and anyone asked for confirmation
// can see the activity. Only status and permitted checks are returned.
const historySQL = `
WITH visible AS (
	SELECT v.id, v.category, v.checks, v.seeker_id = $1 AS seeker,
	       CASE WHEN si.profile_id = $1 THEN si.objective WHEN ci.profile_id = $1 THEN ci.objective ELSE '' END AS own_objective,
	       a.name, a.avatar_id, a.accent, a.accessory, p.synthetic, d.id AS discovery_id,
	       CASE WHEN d.status = 'connected' THEN 'connected'
	            WHEN v.state = 'waiting_approval' OR d.status = 'investigating' OR req.pending THEN 'waiting'
	            WHEN d.id IS NOT NULL THEN 'ready' ELSE 'talking' END AS status,
	       last.created_at, v.seeker_id, v.candidate_id, GREATEST(v.created_at, si.created_at, ci.created_at) AS started_at
	FROM investigations v
	JOIN profiles me ON me.id = $1
	JOIN profiles p ON p.id = CASE WHEN v.seeker_id = $1 THEN v.candidate_id ELSE v.seeker_id END
	JOIN agents a ON a.profile_id = p.id
	-- The same pair may restart with new intentions after an unseen attempt.
	LEFT JOIN intentions si ON si.id = v.seeker_intention_id
	LEFT JOIN intentions ci ON ci.id = v.candidate_intention_id
	LEFT JOIN discoveries d ON d.investigation_id = v.id AND d.profile_id = $1 AND d.other_id = p.id
	CROSS JOIN LATERAL (
		SELECT EXISTS (SELECT 1 FROM disclosure_requests r WHERE r.investigation_id = v.id
			AND r.created_at >= GREATEST(v.created_at, si.created_at, ci.created_at)
			AND r.owner_id = $1 AND r.recipient_id = p.id AND r.state = 'pending' AND r.expires_at > $2) AS pending
	) req
	CROSS JOIN LATERAL (
		SELECT created_at FROM investigation_messages WHERE investigation_id = v.id
		  AND created_at >= GREATEST(v.created_at, si.created_at, ci.created_at)
		ORDER BY created_at DESC LIMIT 1
	) last
	WHERE $1 IN (v.seeker_id, v.candidate_id)
	  AND p.suspended_at IS NULL AND p.deleted_at IS NULL AND NOT is_blocked($1, p.id)
	  AND (v.category <> 'dating' OR (p.dating_opt_in_at IS NOT NULL AND me.dating_opt_in_at IS NOT NULL
	       AND p.email_verified_at IS NOT NULL AND me.email_verified_at IS NOT NULL))
	  AND ((v.state = 'ready' AND d.status IN ('new','seen','saved','investigating','accepted','connected'))
	    OR (v.state IN ('open','waiting_approval') AND d.id IS NULL
	        AND (v.seeker_id = $1 OR req.pending)
	        AND CASE WHEN v.seeker_id = $1 THEN p.discoverable ELSE me.discoverable END
	        AND (v.kind <> 'intentional' OR v.seeker_intention_id IS NOT NULL)
	        AND (si.id IS NULL OR (si.status IN ('active','paused') AND (si.expires_at IS NULL OR si.expires_at > $2)))
	        AND (ci.id IS NULL OR (ci.status IN ('active','paused') AND (ci.expires_at IS NULL OR ci.expires_at > $2)))))
	ORDER BY last.created_at DESC, v.id LIMIT 30
)
SELECT h.id, h.category, h.own_objective, h.checks, h.seeker, h.name, h.avatar_id, h.accent, h.accessory,
       h.synthetic, h.discovery_id, h.status, h.created_at, turns.redacted
FROM visible h
CROSS JOIN LATERAL (
	SELECT COALESCE(bool_or(NOT m.readable),false) AS redacted
	FROM (
		-- Check labels can reveal facts that are no longer shared.
		SELECT h.discovery_id IS NOT NULL AND ` + memory.DisclosureStillAllowedSQL + ` AS readable
		FROM investigation_messages t WHERE t.investigation_id = h.id AND t.created_at >= h.started_at
		ORDER BY t.created_at DESC, t.id DESC LIMIT 60
	) m
) turns
ORDER BY h.created_at DESC, h.id`

func (s *Service) conversations(ctx context.Context, _ *http.Request) (any, error) {
	rows, err := s.DB.Query(ctx, historySQL, auth.Profile(ctx).ID, s.Clock())
	if err != nil {
		return nil, err
	}
	items, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (c Conversation, err error) {
		var category, objective string
		var seeker, redacted bool
		p := &c.Partner
		if err = row.Scan(&c.ID, &category, &objective, &c.Checks, &seeker, &p.Name, &p.AvatarID, &p.Accent, &p.Accessory,
			&p.TestMember, &c.DiscoveryID, &c.Status, &c.UpdatedAt, &redacted); err != nil {
			return c, err
		}
		c.District = s.cat.Destination(category, objective)
		role := "candidate"
		if seeker {
			role = "seeker"
		}
		c.Checks = slices.DeleteFunc(c.Checks, func(ch match.Check) bool {
			return ch.For != "" && ch.For != role
		})
		c.Exchange = []ConversationTurn{}
		if c.Checks == nil || c.DiscoveryID != nil && redacted || !seeker && c.DiscoveryID == nil {
			c.Checks = []match.Check{}
		}
		for i := range c.Checks {
			c.Checks[i].For = ""
		}
		return c, nil
	})
	if err != nil {
		return nil, err
	}
	walks, err := s.encounters(ctx, auth.Profile(ctx).ID, false)
	if err != nil {
		return nil, err
	}
	for _, e := range walks {
		items = append(items, e.Conversation)
	}
	// Keep the live island chat and outstanding questions reachable even
	// when a member has more than thirty recent investigations.
	priority := func(c Conversation) int {
		if c.Spontaneous && c.Status == "talking" {
			return 2
		}
		if c.OwnerQuestion != nil && c.OwnerAnswer == nil {
			return 1
		}
		return 0
	}
	slices.SortFunc(items, func(a, b Conversation) int {
		if d := priority(b) - priority(a); d != 0 {
			return d
		}
		if a.UpdatedAt.Equal(b.UpdatedAt) {
			return slices.Compare(a.ID[:], b.ID[:])
		}
		return b.UpdatedAt.Compare(a.UpdatedAt)
	})
	items = items[:min(30, len(items))]
	if items == nil {
		items = []Conversation{}
	}
	return map[string]any{"items": items}, nil
}

// Check participation, closure and current sharing permissions in the same
// snapshot as the published turns. A known ID never grants access by itself.
func (s *Service) transcript(ctx context.Context, r *http.Request) (any, error) {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		return nil, err
	}
	rows, err := s.DB.Query(ctx, `SELECT a.name,
		CASE WHEN t.speaker_id=mine.profile_id THEN 'mine' ELSE 'theirs' END,
		CASE WHEN right(rtrim(t.body),1)='?' THEN 'question' ELSE 'statement' END,
		t.body, 'unknown', t.published_at
	FROM island_seats mine
	JOIN visible_island_encounters e ON e.id=mine.encounter_id
	JOIN island_turns t ON t.encounter_id=e.id
	JOIN agents a ON a.profile_id=t.speaker_id
	WHERE mine.profile_id=$1 AND e.id=$2 AND e.state='closed' AND t.published_at<=$3
	ORDER BY t.ordinal`, auth.Profile(ctx).ID, id, s.Clock())
	if err != nil {
		return nil, err
	}
	items, err := pgx.CollectRows(rows, pgx.RowToStructByPos[ConversationTurn])
	if err != nil {
		return nil, err
	}
	if len(items) == 0 {
		return nil, httpx.NotFound("This conversation is unavailable.")
	}
	return map[string]any{"items": items}, nil
}
