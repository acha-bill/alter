package network

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"alter/internal/llm"
	"alter/internal/platform/config"
	"alter/internal/platform/db"
	"alter/internal/platform/realtime"
)

// PlanEncounter writes one bounded exchange outside the transaction. Only the
// current place, public voices, permitted topic and a mutual memory reach it.
func (s *Service) PlanEncounter(ctx context.Context, id uuid.UUID) error {
	var stop, topic, previous string
	var ids []uuid.UUID
	var local bool
	in := llm.EncounterInput{Seed: id.String()}
	err := s.DB.QueryRow(ctx, `SELECT e.district,COALESCE(e.topic,''),array_agg(s.profile_id ORDER BY s.seat),
 array_agg(a.personality_id ORDER BY s.seat),bool_or(p.synthetic) OR ($3 AND NOT bool_or(EXISTS(
 SELECT 1 FROM realtime_presence r WHERE r.profile_id=p.id AND r.expires_at>$2)))
 FROM permitted_island_encounters e JOIN island_seats s ON e.id=s.encounter_id JOIN profiles p ON p.id=s.profile_id JOIN agents a ON a.profile_id=p.id
 WHERE e.id=$1 AND e.state='preparing' AND e.expires_at>$2 GROUP BY e.district,e.topic`, id, s.Clock(), s.Config.Env == config.Development).Scan(&stop, &topic, &ids, &in.Personalities, &local)
	if missing(err) {
		return s.release(ctx, id, nil, nil, true)
	}
	if err != nil {
		return err
	}
	d, ok := s.cat.District(stop)
	if !ok || d.OwnerOnly {
		return s.release(ctx, id, nil, nil, true)
	}
	in.ProfileID, in.Place, in.Scene = ids[0].String(), d.Name, d.Scene
	if t, ok := s.cat.Topic(topic); ok {
		in.Topic = t.Label
	}
	// Recall only meetings shared by everyone now listening.
	err = s.DB.QueryRow(ctx, `SELECT count(*),COALESCE((array_agg(e.district ORDER BY e.started_at DESC))[1],'')
 FROM island_seats mine JOIN visible_island_encounters e ON e.id=mine.encounter_id WHERE mine.profile_id=($1::uuid[])[1] AND e.state='closed' AND
 (SELECT count(*) FROM island_seats x WHERE x.encounter_id=e.id AND x.profile_id=ANY($1::uuid[]))=cardinality($1::uuid[])`, ids).Scan(&in.Meetings, &previous)
	if err != nil {
		return err
	}
	if p, ok := s.cat.District(previous); ok {
		in.PreviousPlace = p.Name
	}
	if len(ids) == 3 {
		in.Speakers = []int{0, 1, 2, 0, 1, 2, 0, 2}
	} else {
		in.Speakers = []int{0, 1, 0, 1, 0, 1, 0, 1}[:4+2*int(id[0]%3)]
	}
	writer, ok := s.engine.(llm.EncounterWriter)
	if !ok || local {
		writer = s.rules
	}
	lines, err := writer.WriteEncounter(ctx, in)
	if err != nil || len(lines) != len(in.Speakers) {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		lines, err = s.rules.WriteEncounter(ctx, in)
		if err != nil {
			return s.release(ctx, id, nil, nil, true)
		}
	}
	speakers := make([]uuid.UUID, len(lines))
	for i, seat := range in.Speakers {
		speakers[i] = ids[seat]
	}
	return s.release(ctx, id, lines, speakers, true)
}

// A delayed worker never dumps the remaining script all at once. Every
// published line gets its own period on the map, including the farewell.
func (s *Service) AdvanceEncounters(ctx context.Context) error {
	rows, err := s.DB.Query(ctx, `SELECT id FROM island_encounters WHERE state IN ('preparing','talking') AND next_at<=$1 ORDER BY next_at LIMIT 200`, s.Clock())
	if err != nil {
		return err
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
	if err != nil {
		return err
	}
	for _, id := range ids {
		if err = s.release(ctx, id, nil, nil, false); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) release(ctx context.Context, id uuid.UUID, lines []string, speakers []uuid.UUID, plan bool) error {
	return db.Tx(ctx, s.DB, func(tx pgx.Tx) error {
		now := s.Clock()
		var state, category, topic string
		var next, expires time.Time
		err := tx.QueryRow(ctx, `SELECT state,category,COALESCE(topic,''),next_at,expires_at FROM island_encounters WHERE id=$1 FOR UPDATE`, id).Scan(&state, &category, &topic, &next, &expires)
		if missing(err) {
			return nil
		}
		if err != nil {
			return err
		}
		if (state != "preparing" && state != "talking") || (plan && state != "preparing") || (!plan && next.After(now)) {
			return nil
		}
		rows, err := tx.Query(ctx, `SELECT p.id FROM profiles p JOIN island_seats x ON x.profile_id=p.id WHERE x.encounter_id=$1 ORDER BY x.seat FOR KEY SHARE OF p`, id)
		if err != nil {
			return err
		}
		ids, err := pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
		if err != nil {
			return err
		}
		var allowed bool
		err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM permitted_island_encounters WHERE id=$1)
   AND NOT EXISTS(SELECT 1 FROM island_seats x JOIN memories m ON m.id=x.memory_id WHERE x.encounter_id=$1 AND m.review_after<=$2)`, id, now).Scan(&allowed)
		if err != nil {
			return err
		}
		if !allowed || !now.Before(expires) || (state == "preparing" && len(lines) == 0) {
			state = "cancelled"
			if _, err = tx.Exec(ctx, `DELETE FROM island_turns WHERE encounter_id=$1 AND published_at IS NULL`, id); err != nil {
				return err
			}
		} else {
			if state == "preparing" {
				for i, line := range lines {
					if _, err = tx.Exec(ctx, `INSERT INTO island_turns(encounter_id,ordinal,speaker_id,body) VALUES ($1,$2,$3,$4)`, id, i, speakers[i], line); err != nil {
						return err
					}
				}
				expires = now.Add(3 * time.Minute)
				state = "talking"
			}
			tag, err := tx.Exec(ctx, `UPDATE island_turns SET published_at=$2 WHERE encounter_id=$1 AND ordinal=(SELECT min(ordinal) FROM island_turns WHERE encounter_id=$1 AND published_at IS NULL)`, id, now)
			if err != nil {
				return err
			}
			if tag.RowsAffected() == 0 {
				state = "closed"
			}
		}
		if _, err = tx.Exec(ctx, `UPDATE island_encounters SET state=$2,updated_at=$3,next_at=$3::timestamptz+interval '4 seconds',expires_at=$4 WHERE id=$1`, id, state, now, expires); err != nil {
			return err
		}
		if state != "talking" {
			if _, err = tx.Exec(ctx, `UPDATE island_seats SET active=false WHERE encounter_id=$1`, id); err != nil {
				return err
			}
			if state == "closed" && len(ids) == 2 && topic != "" {
				if err = s.considerMeeting(ctx, tx, id, ids, category, topic); err != nil {
					return err
				}
			}
		}
		for _, p := range ids {
			if err = s.Realtime.Publish(ctx, tx, p, realtime.WorldEvent, realtime.Payload{"id": id}); err != nil {
				return err
			}
		}
		return nil
	})
}
