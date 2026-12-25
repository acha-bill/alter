package world

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"alter/internal/catalog"
	"alter/internal/platform/config"
)

// underWaySQL is a check the agent is busy with. Once only a person's answer to a match
// question is missing, which can take a day, the agent is free to walk and meet others.
const underWaySQL = `(v.state='open' OR v.state='waiting_approval' AND NOT EXISTS (
 SELECT 1 FROM disclosure_requests r WHERE r.investigation_id=v.id AND r.kind='match' AND r.state='pending'))`

// IdleWalkerSQL is an agent that is free to meet others. It keeps the worker from moving or
// seating a busy one. It has nothing to do with who is on the map: every active agent is.
// The query supplies profiles p, agents a and the current time as $1.
const IdleWalkerSQL = `p.onboarding_step='done' AND p.deleted_at IS NULL AND p.suspended_at IS NULL AND a.paused_at IS NULL
 AND NOT EXISTS (SELECT 1 FROM investigations v WHERE (v.seeker_id=p.id OR v.candidate_id=p.id) AND ` + underWaySQL + `)
 AND NOT EXISTS (SELECT 1 FROM discoveries d WHERE d.profile_id=p.id AND d.status='new' AND d.created_at>$1::timestamptz-interval '15 minutes')
 AND NOT EXISTS (SELECT 1 FROM intentions i WHERE i.profile_id=p.id AND i.status='active' AND (i.expires_at IS NULL OR i.expires_at>$1)
 AND GREATEST(i.last_explored_at,i.activated_at)>$1::timestamptz-interval '15 minutes')
 AND NOT EXISTS (SELECT 1 FROM island_seats s WHERE s.profile_id=p.id AND s.active)`

// visitor is what any member may see of any active agent: its look and its place. What it is
// looking for, and that it is busy with something private, is never part of the answer.
type visitor struct {
	Look         look   `json:"look"`
	District     string `json:"district"`
	Conversation string `json:"conversation,omitempty"`
	Speaking     bool   `json:"speaking,omitempty"`
}

// neighbour is the agent of someone this member is connected with.
type neighbour struct {
	ConnectionID uuid.UUID `json:"connection_id"`
	visitor
}

type walker struct {
	ID string `json:"id"`
	visitor
	Cohort bool `json:"cohort,omitempty"`
}

// maxVisitors is how many agents a phone can draw smoothly.
const maxVisitors = 80

// Every active agent is on the map, for every member. Pausing takes it off: it ends the
// heartbeat. Nothing else hides an agent, not a setting, a search or even a block. Blocks
// and settings decide who may meet, which the network package checks for itself.
//
// Read the seats, permissions and latest published speaker in one snapshot. A conversation
// shows only when everyone in it allows that. Otherwise its agents just appear on their walk.
// The viewer's own partners stand next to their agent already ($5 and $6), so they are left out.
// Don't select any turn text, interest, goal, or participant profile data.
const visitorsSQL = `
WITH active AS (
    SELECT a.id,p.id AS profile_id,a.name,a.avatar_id,a.accent,a.accessory,p.synthetic,
           p.test_cohort IS NOT NULL AS cohort,a.personality_id,p.timezone,s.encounter_id,s.seat,
           c.id AS connection_id,c.created_at AS connected_at
    FROM agent_runtime r JOIN agents a ON a.id=r.agent_id JOIN profiles p ON p.id=a.profile_id
    LEFT JOIN connections c ON c.a_id=LEAST($2,p.id) AND c.b_id=GREATEST($2,p.id) AND c.ended_at IS NULL AND NOT is_blocked($2,p.id)
    LEFT JOIN island_seats s ON s.profile_id=p.id AND s.active
    WHERE r.last_tick>$3 AND a.paused_at IS NULL AND p.onboarding_step='done' AND p.deleted_at IS NULL AND p.suspended_at IS NULL
      AND p.id<>$2 AND (NOT p.synthetic OR $4 OR c.id IS NOT NULL)
      AND NOT EXISTS (SELECT 1 FROM island_seats mine WHERE mine.encounter_id=$5 AND mine.profile_id=p.id)
      AND p.id IS DISTINCT FROM $6
), parties AS (
    SELECT e.id,e.district,count(g.id) AS size,
           CASE WHEN e.state='talking' THEN (
             SELECT t.speaker_id FROM island_turns t
             WHERE t.encounter_id=e.id AND t.published_at<=$1 ORDER BY t.ordinal DESC LIMIT 1
           ) END AS speaker
    FROM island_encounters e JOIN permitted_island_encounters allowed ON allowed.id=e.id
    JOIN island_seats member ON member.encounter_id=e.id
    LEFT JOIN active g ON g.profile_id=member.profile_id AND g.encounter_id=e.id
    WHERE e.live AND e.category <> 'dating' AND e.state IN ('preparing','talking') AND e.expires_at>$1
      AND NOT e.interrupted AND e.investigation_id IS NULL
    GROUP BY e.id
    HAVING bool_and(g.id IS NOT NULL OR (e.state='preparing' AND member.profile_id=$2))
)
SELECT g.id,g.name,g.avatar_id,g.accent,g.accessory,g.synthetic,g.cohort,g.personality_id,g.timezone,g.connection_id,
       c.id,COALESCE(c.district,''),COALESCE(c.size,1),
       c.speaker IS NOT NULL,COALESCE(c.speaker=g.profile_id,false)
FROM active g LEFT JOIN parties c ON c.id=g.encounter_id
ORDER BY max(g.connected_at) OVER (PARTITION BY COALESCE(c.id,g.id)) DESC NULLS LAST,
         c.id NULLS LAST,CASE WHEN c.id IS NOT NULL THEN g.seat END,g.cohort DESC,(g.id<$2),g.id LIMIT $7`

// publicStop is the place other members may see an agent at, or nothing if it is private.
func (s *Service) publicStop(id string) string {
	d, ok := s.cat.District(id)
	if !ok || d.OwnerOnly || d.ID == catalog.HomeDistrict || d.ID == "worship" {
		return ""
	}
	return d.ID
}

// visitors lists everyone else's active agents, those of connected people first.
func (s *Service) visitors(ctx context.Context, me uuid.UUID, mine activity, now time.Time) ([]neighbour, []walker, error) {
	rows, err := s.DB.Query(ctx, visitorsSQL, now, me, now.Add(-AgentHeartbeatTTL), s.Config.Env == config.Development,
		mine.EncounterID, mine.partner, maxVisitors*2)
	if err != nil {
		return nil, nil, err
	}
	type seen struct {
		visitor
		id               uuid.UUID
		connection, chat *uuid.UUID
		cohort           bool
		size             int
	}
	list, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (v seen, err error) {
		var voice, zone, venue string
		var published bool
		err = row.Scan(&v.id, &v.Look.Name, &v.Look.AvatarID, &v.Look.Accent, &v.Look.Accessory, &v.Look.TestMember, &v.cohort,
			&voice, &zone, &v.connection, &v.chat, &venue, &v.size, &published, &v.Speaking)
		if err != nil {
			return v, err
		}
		v.District = s.WalkStop(v.id, voice, zone, now)
		if v.chat == nil {
			return v, nil
		}
		if venue = s.publicStop(venue); venue != "" {
			v.District = venue
		} else {
			published, v.Speaking = false, false
		}
		if !published {
			v.chat = nil
		}
		return v, nil
	})
	if err != nil {
		return nil, nil, err
	}

	// Handles stay stable as walkers stop and talk, but change between viewers
	// and days. Neither kind of handle can be used to fetch a conversation.
	handle := func(kind string, id uuid.UUID) string {
		h := hmac.New(sha256.New, []byte(s.Config.Auth.HashKey))
		h.Write([]byte("island-" + kind + "/" + now.UTC().Format(time.DateOnly)))
		h.Write(me[:])
		h.Write(id[:])
		return base64.RawURLEncoding.EncodeToString(h.Sum(nil)[:16])
	}
	connected, others, shown := []neighbour{}, []walker{}, 0
	for len(list) > 0 {
		// Seats are consecutive. Never split a pair or trio at the cap.
		party := list[:min(list[0].size, len(list))]
		list = list[len(party):]
		if len(party) < party[0].size || shown+len(party) > maxVisitors {
			continue
		}
		shown += len(party)
		for _, v := range party {
			if v.chat != nil {
				v.Conversation = handle("conversation", *v.chat)
			}
			if v.connection != nil {
				connected = append(connected, neighbour{*v.connection, v.visitor})
			} else {
				others = append(others, walker{handle("walker", v.id), v.visitor, v.cohort})
			}
		}
	}
	return connected, others, nil
}
