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

// IdleWalkerSQL is shared by the worker and the public island. The query
// supplies profiles p, agents a and the current time as $1. Nobody should
// see a search, a meeting, or a return home as an independent stroll.
const IdleWalkerSQL = `p.onboarding_step='done' AND p.deleted_at IS NULL AND p.suspended_at IS NULL AND a.paused_at IS NULL
 AND NOT EXISTS (SELECT 1 FROM island_seats s WHERE s.profile_id=p.id AND s.active)
 AND NOT EXISTS (SELECT 1 FROM investigations v WHERE (v.seeker_id=p.id OR v.candidate_id=p.id) AND v.state IN ('open','waiting_approval'))
 AND NOT EXISTS (SELECT 1 FROM discoveries d WHERE d.profile_id=p.id AND d.status='new' AND d.created_at>$1::timestamptz-interval '15 minutes')
 AND NOT EXISTS (SELECT 1 FROM intentions i WHERE i.profile_id=p.id AND i.status='active' AND (i.expires_at IS NULL OR i.expires_at>$1)
 AND GREATEST(i.last_explored_at,i.activated_at)>$1::timestamptz-interval '15 minutes')`

type walker struct {
	ID       string `json:"id"`
	Look     look   `json:"look"`
	District string `json:"district"`
	Cohort   bool   `json:"cohort,omitempty"`
}

const maxWalkers = 80

// Public appearances are limited to discoverable agents who participate
// in spontaneous meetings. Hide existing and ended connections, and keep
// current conversations and non-public landmarks entirely off this feed.
func (s *Service) walkers(ctx context.Context, me uuid.UUID, now time.Time) ([]walker, error) {
	rows, err := s.DB.Query(ctx, `SELECT a.id,a.name,a.avatar_id,a.accent,a.accessory,p.synthetic,
      p.test_cohort IS NOT NULL,a.personality_id,p.timezone
    FROM agent_runtime r JOIN agents a ON a.id=r.agent_id JOIN profiles p ON p.id=a.profile_id
    LEFT JOIN discovery_controls dc ON dc.profile_id=p.id
    WHERE `+IdleWalkerSQL+`
      AND p.id<>$2 AND p.discoverable AND r.last_tick>$3 AND (NOT p.synthetic OR $4)
      AND a.autonomy<>'selective' AND COALESCE(dc.spontaneous_enabled,true) AND COALESCE(dc.serendipity_enabled,true)
      AND NOT is_blocked($2,p.id)
      AND NOT EXISTS (SELECT 1 FROM connections c WHERE c.a_id=LEAST($2,p.id) AND c.b_id=GREATEST($2,p.id))
      AND NOT EXISTS (SELECT 1 FROM investigations v WHERE v.closed_reason='contact_ended'
          AND (v.seeker_id,v.candidate_id) IN (($2,p.id),(p.id,$2)))
    ORDER BY (p.test_cohort IS NOT NULL) DESC,(a.id<$2),a.id LIMIT $5`,
		now, me, now.Add(-AgentHeartbeatTTL), s.Config.Env == config.Development, maxWalkers*2)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]walker, 0, maxWalkers)
	for rows.Next() {
		var w walker
		var id uuid.UUID
		var voice, zone string
		if err := rows.Scan(&id, &w.Look.Name, &w.Look.AvatarID, &w.Look.Accent, &w.Look.Accessory, &w.Look.TestMember, &w.Cohort, &voice, &zone); err != nil {
			return nil, err
		}
		w.District = s.WalkStop(id, voice, zone, now)
		d, ok := s.cat.District(w.District)
		if !ok || d.OwnerOnly || d.ID == catalog.HomeDistrict || d.ID == "worship" {
			continue
		}
		// Stable across refreshes, unlinkable between viewers. This handle is
		// only for the renderer and cannot be used as a member or agent ID.
		h := hmac.New(sha256.New, []byte(s.Config.Auth.HashKey))
		h.Write([]byte("island-walker/" + now.UTC().Format(time.DateOnly)))
		h.Write(me[:])
		h.Write(id[:])
		w.ID = base64.RawURLEncoding.EncodeToString(h.Sum(nil)[:16])
		out = append(out, w)
		if len(out) == maxWalkers {
			break
		}
	}
	return out, rows.Err()
}
