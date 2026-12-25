package world

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"time"

	"github.com/google/uuid"

	"alter/internal/catalog"
	"alter/internal/platform/config"
)

// underWaySQL is a check the agent is busy with. Once only a person's answer to a match
// question is missing, which can take a day, the agent is free to walk and meet others.
const underWaySQL = `(v.state='open' OR v.state='waiting_approval' AND NOT EXISTS (
 SELECT 1 FROM disclosure_requests r WHERE r.investigation_id=v.id AND r.kind='match' AND r.state='pending'))`

// Both public walks and spontaneous encounters exclude private activity.
// The query supplies profiles p, agents a and the current time as $1.
const publicActivitySQL = `p.onboarding_step='done' AND p.deleted_at IS NULL AND p.suspended_at IS NULL AND a.paused_at IS NULL
 AND NOT EXISTS (SELECT 1 FROM investigations v WHERE (v.seeker_id=p.id OR v.candidate_id=p.id) AND ` + underWaySQL + `)
 AND NOT EXISTS (SELECT 1 FROM discoveries d WHERE d.profile_id=p.id AND d.status='new' AND d.created_at>$1::timestamptz-interval '15 minutes')
 AND NOT EXISTS (SELECT 1 FROM intentions i WHERE i.profile_id=p.id AND i.status='active' AND (i.expires_at IS NULL OR i.expires_at>$1)
 AND GREATEST(i.last_explored_at,i.activated_at)>$1::timestamptz-interval '15 minutes')`

// IdleWalkerSQL keeps the worker from moving or seating a busy agent again.
const IdleWalkerSQL = publicActivitySQL + `
 AND NOT EXISTS (SELECT 1 FROM island_seats s WHERE s.profile_id=p.id AND s.active)`

type walker struct {
	ID           string `json:"id"`
	Look         look   `json:"look"`
	District     string `json:"district"`
	Cohort       bool   `json:"cohort,omitempty"`
	Conversation string `json:"conversation,omitempty"`
	Speaking     bool   `json:"speaking,omitempty"`
}

const maxWalkers = 80

// Read the seats, permissions and latest published speaker in one snapshot.
// A group is public only if every seat is visible to this viewer. A member's
// own conversation is already in activity once the first turn is published.
// Don't select any turn text, interest, goal, or participant profile data.
const publicWalkersSQL = `
WITH guests AS (
    SELECT a.id,p.id AS profile_id,a.name,a.avatar_id,a.accent,a.accessory,p.synthetic,
           p.test_cohort IS NOT NULL AS cohort,a.personality_id,p.timezone,s.encounter_id,s.seat
    FROM agent_runtime r JOIN agents a ON a.id=r.agent_id JOIN profiles p ON p.id=a.profile_id
    LEFT JOIN discovery_controls dc ON dc.profile_id=p.id
    LEFT JOIN island_seats s ON s.profile_id=p.id AND s.active
    WHERE ` + publicActivitySQL + `
      AND p.id<>$2 AND p.discoverable AND r.last_tick>$3 AND (NOT p.synthetic OR $4)
      AND a.autonomy<>'selective' AND COALESCE(dc.spontaneous_enabled,true) AND COALESCE(dc.serendipity_enabled,true)
      AND NOT is_blocked($2,p.id)
      AND NOT EXISTS (SELECT 1 FROM connections c WHERE c.a_id=LEAST($2,p.id) AND c.b_id=GREATEST($2,p.id))
      AND NOT EXISTS (SELECT 1 FROM investigations v WHERE v.closed_reason='contact_ended'
          AND (v.seeker_id,v.candidate_id) IN (($2,p.id),(p.id,$2)))
), parties AS (
    SELECT e.id,e.district,e.category,count(g.id) AS size,
           CASE WHEN e.state='talking' THEN (
             SELECT t.speaker_id FROM island_turns t
             WHERE t.encounter_id=e.id AND t.published_at<=$1 ORDER BY t.ordinal DESC LIMIT 1
           ) END AS speaker
    FROM island_encounters e JOIN permitted_island_encounters allowed ON allowed.id=e.id
    JOIN island_seats member ON member.encounter_id=e.id
    LEFT JOIN guests g ON g.profile_id=member.profile_id AND g.encounter_id=e.id
    WHERE e.live AND e.category <> 'dating' AND e.state IN ('preparing','talking') AND e.expires_at>$1
      AND NOT e.interrupted AND e.investigation_id IS NULL
    GROUP BY e.id
    HAVING bool_and(g.id IS NOT NULL OR (e.state='preparing' AND member.profile_id=$2))
)
SELECT g.id,g.name,g.avatar_id,g.accent,g.accessory,g.synthetic,g.cohort,g.personality_id,g.timezone,
       c.id,COALESCE(c.district,''),COALESCE(c.category,''),COALESCE(c.size,0),
       c.speaker IS NOT NULL,COALESCE(c.speaker=g.profile_id,false)
FROM guests g LEFT JOIN parties c ON c.id=g.encounter_id
WHERE g.encounter_id IS NULL OR c.id IS NOT NULL
ORDER BY g.encounter_id NULLS LAST,g.seat,g.cohort DESC,(g.id<$2),g.id LIMIT $5`

// publicStop is the place other members may see an agent at, or nothing if it is private.
func (s *Service) publicStop(id string) string {
	d, ok := s.cat.District(id)
	if !ok || d.OwnerOnly || d.ID == catalog.HomeDistrict || d.ID == "worship" {
		return ""
	}
	return d.ID
}

func (s *Service) walkers(ctx context.Context, me uuid.UUID, now time.Time) ([]walker, error) {
	rows, err := s.DB.Query(ctx, publicWalkersSQL, now, me, now.Add(-AgentHeartbeatTTL), s.Config.Env == config.Development, maxWalkers*2)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	// Handles stay stable as walkers stop and talk, but change between viewers
	// and days. Neither kind of handle can be used to fetch a conversation.
	handle := func(kind string, id uuid.UUID) string {
		h := hmac.New(sha256.New, []byte(s.Config.Auth.HashKey))
		h.Write([]byte("island-" + kind + "/" + now.UTC().Format(time.DateOnly)))
		h.Write(me[:])
		h.Write(id[:])
		return base64.RawURLEncoding.EncodeToString(h.Sum(nil)[:16])
	}
	out := make([]walker, 0, maxWalkers)
	var party []walker
	for rows.Next() {
		var w walker
		var id uuid.UUID
		var chat *uuid.UUID
		var voice, zone, category string
		var size int
		var published bool
		if err := rows.Scan(&id, &w.Look.Name, &w.Look.AvatarID, &w.Look.Accent, &w.Look.Accessory,
			&w.Look.TestMember, &w.Cohort, &voice, &zone, &chat, &w.District, &category, &size, &published, &w.Speaking); err != nil {
			return nil, err
		}
		if chat == nil {
			w.District = s.WalkStop(id, voice, zone, now)
		} else if c, ok := s.cat.Category(category); !ok || c.Sensitive {
			continue
		}
		if w.District = s.publicStop(w.District); w.District == "" {
			continue
		}
		w.ID = handle("walker", id)
		if chat != nil {
			if published {
				w.Conversation = handle("conversation", *chat)
			}
			// Seats are consecutive. Never split a pair or trio at the cap.
			party = append(party, w)
			if len(party) < size {
				continue
			}
			if len(out)+size <= maxWalkers {
				out = append(out, party...)
			}
			party = party[:0]
		} else {
			out = append(out, w)
		}
		if len(out) == maxWalkers {
			break
		}
	}
	return out, rows.Err()
}
