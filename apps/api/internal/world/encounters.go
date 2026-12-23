package world

import (
	"context"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"alter/internal/match"
)

type encounter struct {
	Conversation
	speaker int // zero is the viewer, others follow Participants in seat order
}

// The map and history read the same snapshot of the seats, permissions and
// published turns. No user ID, unreleased line or interest key leaves SQL.
// A reunion only counts meetings that every current participant attended.
const encountersSQL = `
WITH eligible AS (
	SELECT e.id, e.district, e.state, e.investigation_id, e.started_at, last.published_at,
	       last.speaker_id, (e.state = 'talking' AND e.ending) AS ending,
	       CASE WHEN e.state = 'closed' AND
	           (mine.owner_answer IS NOT NULL OR NOT mine.goal_required OR goal.id IS NOT NULL)
	            THEN mine.owner_question END AS owner_question,
	       CASE WHEN e.state = 'closed' THEN mine.owner_answer END AS owner_answer,
	       (e.state = 'closed' AND e.interrupted) AS interrupted
	FROM island_seats mine
	JOIN visible_island_encounters e ON e.id = mine.encounter_id
	LEFT JOIN intentions goal ON goal.id = mine.goal_id AND goal.profile_id = mine.profile_id
		AND goal.status = 'active' AND (goal.expires_at IS NULL OR goal.expires_at > $3)
	CROSS JOIN LATERAL (
		SELECT published_at, speaker_id FROM island_turns
		WHERE encounter_id = e.id AND published_at IS NOT NULL ORDER BY ordinal DESC LIMIT 1
	) last
	WHERE mine.profile_id = $1 AND (NOT $2 OR (mine.active AND e.state = 'talking' AND e.expires_at > $3))
), recent AS (
	SELECT * FROM eligible
	ORDER BY (state = 'talking') DESC, (owner_question IS NOT NULL AND owner_answer IS NULL) DESC,
	         published_at DESC, id LIMIT 30
)
SELECT e.id, e.district, e.published_at, peers.looks,
       COALESCE(array_position(peers.ids, e.speaker_id), 0),
       e.ending, e.owner_question, e.owner_answer, e.interrupted,
       CASE WHEN e.state = 'talking' THEN 'talking'
            WHEN d.status = 'connected' THEN 'connected'
            WHEN d.status = 'investigating' THEN 'waiting'
            WHEN d.id IS NOT NULL THEN 'ready' ELSE 'closed' END,
       d.id, past.meetings + 1, past.previous_district, turns.exchange
FROM recent e
CROSS JOIN LATERAL (
	SELECT array_agg(s.profile_id ORDER BY s.seat) AS ids,
	       jsonb_agg(jsonb_build_object('name', a.name, 'avatar_id', a.avatar_id,
	          'accent', a.accent, 'accessory', a.accessory, 'test_member', p.synthetic) ORDER BY s.seat) AS looks
	FROM island_seats s JOIN agents a ON a.profile_id = s.profile_id JOIN profiles p ON p.id = s.profile_id
	WHERE s.encounter_id = e.id AND s.profile_id <> $1
	HAVING count(*) > 0
) peers
LEFT JOIN investigations v ON v.id = e.investigation_id AND v.state = 'ready' AND v.category <> 'dating'
LEFT JOIN discoveries d ON d.investigation_id = v.id AND d.profile_id = $1
	AND d.other_id = ANY(peers.ids) AND d.status IN ('new','seen','saved','investigating','accepted','connected')
CROSS JOIN LATERAL (
	SELECT count(*) AS meetings, (array_agg(prev.district ORDER BY prev.started_at DESC, prev.id))[1] AS previous_district
	FROM island_seats mine JOIN island_seats other USING (encounter_id)
	JOIN visible_island_encounters prev ON prev.id = mine.encounter_id
	WHERE mine.profile_id = $1 AND other.profile_id = peers.ids[1] AND prev.started_at < e.started_at
	  AND prev.state = 'closed' AND (peers.ids[2] IS NULL OR EXISTS (
		  SELECT 1 FROM island_seats third WHERE third.encounter_id = prev.id AND third.profile_id = peers.ids[2]
	  ))
) past
CROSS JOIN LATERAL (
	SELECT jsonb_agg(jsonb_build_object(
		'from', CASE WHEN t.speaker_id = $1 THEN 'mine' ELSE 'theirs' END,
		'speaker', a.name, 'kind', CASE WHEN right(rtrim(t.body), 1) = '?' THEN 'question' ELSE 'statement' END,
		'body', t.body, 'certainty', 'unknown', 'created_at', t.published_at
	) ORDER BY t.ordinal) AS exchange
	FROM island_turns t JOIN agents a ON a.profile_id = t.speaker_id
	WHERE t.encounter_id = e.id AND t.published_at IS NOT NULL
) turns
ORDER BY e.published_at DESC, e.id`

func (s *Service) encounters(ctx context.Context, me uuid.UUID, live bool) ([]encounter, error) {
	rows, err := s.DB.Query(ctx, encountersSQL, me, live, s.Clock())
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (e encounter, err error) {
		err = row.Scan(&e.ID, &e.District, &e.UpdatedAt, &e.Participants, &e.speaker, &e.Ending,
			&e.OwnerQuestion, &e.OwnerAnswer, &e.Interrupted,
			&e.Status, &e.DiscoveryID, &e.Meetings, &e.PreviousDistrict, &e.Exchange)
		if err != nil {
			return e, err
		}
		e.District = s.cat.DistrictID(e.District)
		if e.PreviousDistrict != nil {
			*e.PreviousDistrict = s.cat.DistrictID(*e.PreviousDistrict)
		}
		e.Spontaneous, e.Partner, e.Checks = true, e.Participants[0], []match.Check{}
		return e, nil
	})
}

func (e encounter) activity(name string) activity {
	phase := "talking"
	if e.Ending {
		phase = "goodbye"
	} else if len(e.Exchange) == 1 {
		phase = "greeting"
	}
	var names []string
	for _, p := range e.Participants {
		names = append(names, p.Name)
	}
	return activity{
		State: "investigating", District: &e.District, Text: name + " is chatting with " + strings.Join(names, " and ") + ".",
		EncounterID: &e.ID, Partner: &e.Partner, Companions: e.Participants, Checks: e.Checks, Phase: phase,
		Speaker: &e.speaker, Line: e.Exchange[len(e.Exchange)-1].Body, Meetings: e.Meetings,
	}
}
