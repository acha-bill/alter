package world

import (
	"context"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"alter/internal/match"
	"alter/internal/platform/db"
)

type encounter struct {
	Conversation
	greeting bool
	speaker  int // zero is the viewer, others follow Participants in seat order
}

// The map and history read the same snapshot of the seats, permissions and
// published turns. Only the speaker index leaves SQL, never the dialogue.
// A reunion only counts meetings that every current participant attended.
const visibleChatsSQL = `
	SELECT e.id, e.district, e.state, e.category, goal.id AS own_id, COALESCE(goal.objective, '') AS own_objective, d.id AS discovery_id, d.status AS discovery_status, e.started_at, last.published_at,
	       last.ordinal = 0 AS greeting, last.speaker_id, (e.state = 'talking' AND e.ending) AS ending,
	       CASE WHEN mine.match_followup IS NOT NULL AND e.state='closed'
            AND goal.status='active' AND (goal.expires_at IS NULL OR goal.expires_at>$2)
            AND EXISTS (SELECT 1 FROM island_seats other JOIN intentions peer
                 ON peer.id=other.goal_id AND peer.profile_id=other.profile_id
                 WHERE other.encounter_id=e.id AND other.profile_id<>$1 AND peer.status='active'
                 AND (peer.expires_at IS NULL OR peer.expires_at>$2)
                 AND mine.match_followup=ANY(allowed_intent_questions(peer.match_questions)))
            THEN mine.match_followup END AS match_followup,
       CASE WHEN e.state = 'closed' AND mine.owner_question IS NOT NULL AND
	           (mine.owner_answer IS NOT NULL OR NOT mine.goal_required OR (goal.status='active' AND (goal.expires_at IS NULL OR goal.expires_at > $2)))
	            THEN 'Should I explore an introduction?' END AS owner_question,
	       CASE WHEN e.state = 'closed' THEN mine.owner_answer END AS owner_answer,
	       (e.state = 'closed' AND e.interrupted) AS interrupted
	FROM island_seats mine
	JOIN visible_island_encounters e ON e.id = mine.encounter_id
	LEFT JOIN intentions goal ON goal.id = mine.goal_id AND goal.profile_id = mine.profile_id
	LEFT JOIN investigations v ON v.id = e.investigation_id AND v.state = 'ready' AND (e.category <> 'dating' OR v.category = 'dating')
	LEFT JOIN discoveries d ON d.investigation_id = v.id AND d.profile_id = $1
		AND d.status IN ('new','seen','saved','investigating','accepted','connected')
		AND d.other_id <> $1 AND EXISTS (SELECT 1 FROM island_seats peer
			WHERE peer.encounter_id=e.id AND peer.profile_id=d.other_id)
	CROSS JOIN LATERAL (
		SELECT published_at, ordinal, speaker_id FROM island_turns
		WHERE encounter_id = e.id AND published_at IS NOT NULL ORDER BY ordinal DESC LIMIT 1
	) last
	WHERE mine.profile_id = $1`

const encountersSQL = `
WITH recent AS MATERIALIZED (` + visibleChatsSQL + `
	AND (($3::uuid[] IS NULL AND mine.active AND e.state='talking' AND e.expires_at>$2)
		OR e.id=ANY($3))
), partners AS (
	SELECT DISTINCT s.profile_id
	FROM recent r JOIN island_seats s ON s.encounter_id=r.id
	WHERE s.profile_id<>$1
), previous AS MATERIALIZED (
	-- One permission check per earlier meeting, even if several updates
	-- on this page are with the same partner. The map has at most two peers.
	SELECT prev.id, prev.started_at, prev.district, prev.category,
		ARRAY(SELECT s.profile_id FROM island_seats s WHERE s.encounter_id=prev.id) AS members
	FROM island_seats mine JOIN visible_island_encounters prev ON prev.id=mine.encounter_id
	WHERE mine.profile_id=$1 AND prev.state='closed'
	  AND prev.started_at < (SELECT max(started_at) FROM recent)
	  AND EXISTS (SELECT 1 FROM island_seats other JOIN partners p USING(profile_id)
		WHERE other.encounter_id=prev.id)
)
SELECT e.id, e.district, e.published_at, peers.looks, e.own_id, e.own_objective,
       e.greeting, COALESCE(array_position(peers.ids, e.speaker_id), 0),
       e.ending, e.match_followup, e.owner_question, e.owner_answer, e.interrupted,
       CASE WHEN e.state = 'talking' THEN 'talking'
            WHEN e.discovery_status = 'connected' THEN 'connected'
            WHEN e.discovery_status = 'investigating' THEN 'waiting'
            WHEN e.discovery_id IS NOT NULL THEN 'ready' ELSE 'closed' END,
       e.discovery_id, past.meetings + 1, past.previous_district
FROM recent e
CROSS JOIN LATERAL (
	SELECT array_agg(s.profile_id ORDER BY s.seat) AS ids,
	       jsonb_agg(jsonb_build_object('name', a.name, 'avatar_id', a.avatar_id,
	          'accent', a.accent, 'accessory', a.accessory, 'test_member', p.synthetic) ORDER BY s.seat) AS looks
	FROM island_seats s JOIN agents a ON a.profile_id = s.profile_id JOIN profiles p ON p.id = s.profile_id
	WHERE s.encounter_id = e.id AND s.profile_id <> $1
	HAVING count(*) > 0
) peers
CROSS JOIN LATERAL (
	SELECT count(*) AS meetings, (array_agg(prev.district ORDER BY prev.started_at DESC, prev.id))[1] AS previous_district
	FROM previous prev
	WHERE prev.started_at < e.started_at AND prev.members @> peers.ids AND (prev.category = 'dating') = (e.category = 'dating')
) past
ORDER BY e.published_at DESC, e.id`

// A nil ID list selects only the active encounter for the map.
func (s *Service) encounters(ctx context.Context, q db.Querier, me uuid.UUID, now time.Time, ids []uuid.UUID) ([]encounter, error) {
	rows, err := q.Query(ctx, encountersSQL, me, now, ids)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (e encounter, err error) {
		err = row.Scan(&e.ID, &e.District, &e.UpdatedAt, &e.Participants, &e.IntentionID, &e.IntentionLabel, &e.greeting, &e.speaker, &e.Ending,
			&e.MatchFollowup, &e.OwnerQuestion, &e.OwnerAnswer, &e.Interrupted,
			&e.Status, &e.DiscoveryID, &e.Meetings, &e.PreviousDistrict)
		if err != nil {
			return e, err
		}
		e.District = s.cat.DistrictID(e.District)
		if e.PreviousDistrict != nil {
			*e.PreviousDistrict = s.cat.DistrictID(*e.PreviousDistrict)
		}
		e.Exchange = []ConversationTurn{}
		e.Spontaneous, e.Partner, e.Checks = true, e.Participants[0], []match.Check{}
		return e, nil
	})
}

func (e encounter) activity(name string) activity {
	phase := "talking"
	if e.Ending {
		phase = "goodbye"
	} else if e.greeting {
		phase = "greeting"
	}
	var names []string
	for _, p := range e.Participants {
		names = append(names, p.Name)
	}
	return activity{
		State: "investigating", District: &e.District, Text: name + " is chatting with " + strings.Join(names, " and ") + ".",
		EncounterID: &e.ID, Partner: &e.Partner, Companions: e.Participants, Checks: e.Checks, Phase: phase,
		Speaker: &e.speaker, Meetings: e.Meetings,
	}
}
