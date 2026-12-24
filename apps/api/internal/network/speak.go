package network

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"alter/internal/llm"
	"alter/internal/notify"
	"alter/internal/platform/db"
	"alter/internal/platform/realtime"
)

// Dispatch independently so a slow reply never stalls another conversation.
// Jobs carry only the chat ID and the next ordinal. A periodic scan also
// recovers work after a worker crashes between claiming and committing.
func (s *Service) AdvanceEncounters(ctx context.Context) error {
	rows, err := s.DB.Query(ctx, `SELECT id,(SELECT count(*) FROM island_turns t WHERE t.encounter_id=e.id)
 FROM island_encounters e WHERE live AND state IN ('talking','preparing') AND next_at<=$1
 AND (lease_until IS NULL OR lease_until <= $1) ORDER BY next_at LIMIT 200`, s.Clock())
	if err != nil {
		return err
	}
	due, err := pgx.CollectRows(rows, pgx.RowToStructByPos[IslandTurnArgs])
	if err != nil {
		return err
	}
	for _, job := range due {
		if _, err = s.Jobs.Insert(ctx, job, once(0)); err != nil {
			return err
		}
	}
	return nil
}

type chatState struct {
	ID                            uuid.UUID
	State, Place, Category, Topic string
	Started, Next, Expires        time.Time
	Ending                        bool
	Lease                         *uuid.UUID
	Until                         *time.Time
	Attempts, Ordinal             int
	Participants                  []uuid.UUID
	Allowed                       bool
}

func (s *Service) lockChat(ctx context.Context, tx pgx.Tx, id uuid.UUID) (c chatState, err error) {
	c.ID = id
	// Pause locks the profile before cancelling an encounter. Take the
	// same locks in the same order to avoid deadlocking a late reply.
	rows, err := tx.Query(ctx, `SELECT p.id FROM island_seats x JOIN profiles p ON x.profile_id=p.id
 WHERE x.encounter_id=$1 ORDER BY x.seat FOR KEY SHARE OF p`, id)
	if err != nil {
		return c, err
	}
	c.Participants, err = pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
	if err != nil {
		return c, err
	}
	err = tx.QueryRow(ctx, `SELECT state,district,category,COALESCE(topic,''),started_at,next_at,expires_at,ending,lease,lease_until,attempts
 FROM island_encounters WHERE id=$1 AND live AND state IN ('preparing','talking') FOR UPDATE`, id).
		Scan(&c.State, &c.Place, &c.Category, &c.Topic, &c.Started, &c.Next, &c.Expires, &c.Ending, &c.Lease, &c.Until, &c.Attempts)
	if missing(err) {
		return c, nil
	}
	if err != nil {
		return c, err
	}
	err = tx.QueryRow(ctx, `SELECT count(*),EXISTS(SELECT 1 FROM permitted_island_encounters WHERE id=$1)
 AND NOT EXISTS(SELECT 1 FROM island_seats x JOIN memories m ON (m.id=x.memory_id OR m.id=ANY(x.interest_ids)) WHERE x.encounter_id=$1 AND m.review_after<=$2)
 FROM island_turns WHERE encounter_id=$1`, id, s.Clock()).Scan(&c.Ordinal, &c.Allowed)
	return c, err
}

type turnContext struct {
	Input      llm.TurnInput
	Goals      []uuid.UUID
	Prior      uuid.UUID
	Sources    map[uuid.UUID][]uuid.UUID
	Unresolved bool
}

func (s *Service) contextForTurn(ctx context.Context, tx pgx.Tx, c chatState) (turnContext, error) {
	var t turnContext
	in := &t.Input
	d, ok := s.cat.District(c.Place)
	if !ok || d.OwnerOnly || c.Ordinal >= 8 || len(c.Participants) < 2 {
		return t, llm.ErrInput
	}
	in.Place, in.Scene, in.Participants = d.Name, d.Scene, len(c.Participants)
	in.Speaker = c.Ordinal % 2
	if in.Participants == 3 {
		in.Speaker = []int{0, 1, 2, 0, 1, 2, 0, 2}[c.Ordinal]
	}
	me := c.Participants[in.Speaker]
	in.ProfileID = me.String()
	in.IntroductionPriority = s.Config.IntroductionPriority
	in.Retry = c.Attempts > 0
	if err := tx.QueryRow(ctx, `SELECT a.personality_id,COALESCE(w.stops[2:4],'{}') FROM agents a
 LEFT JOIN island_walks w ON w.agent_id=a.id AND w.stops[1]=$2
 WHERE a.profile_id=$1`, me, c.Place).Scan(&in.Personality, &in.RecentStops); err != nil {
		return t, err
	}
	// Earlier walks can include several stops that now share one venue.
	stops := in.RecentStops[:0]
	for _, old := range in.RecentStops {
		if stop := s.cat.DistrictID(old); stop != d.ID && !slices.Contains(stops, stop) {
			stops = append(stops, stop)
		}
	}
	in.RecentStops = stops
	if topic, ok := s.cat.Topic(c.Topic); ok {
		in.Topic = topic.Label
	}
	// Remap the earlier speaker IDs to today's seats. Never pass a private
	// exchange into a group, or recall a group exchange to a subset of it.
	read := func(id uuid.UUID) ([]llm.TurnLine, error) {
		rows, err := tx.Query(ctx, `SELECT array_position($2::uuid[],speaker_id)-1,body FROM island_turns
  WHERE encounter_id=$1 AND published_at IS NOT NULL ORDER BY ordinal`, id, c.Participants)
		if err != nil {
			return nil, err
		}
		return pgx.CollectRows(rows, pgx.RowToStructByPos[llm.TurnLine])
	}
	var err error
	if in.History, err = read(c.ID); err != nil {
		return t, err
	}
	available, err := s.approvedInterests(ctx, tx, me, c.Participants, c.Category, c.Started)
	if err != nil {
		return t, err
	}
	var priorPlace string
	err = tx.QueryRow(ctx, `SELECT e.id,e.district FROM visible_island_encounters e JOIN island_seats mine ON mine.encounter_id=e.id
 WHERE mine.profile_id=$1 AND e.state='closed' AND NOT e.interrupted
 AND NOT EXISTS(SELECT 1 FROM island_seats x JOIN island_seats y USING(profile_id)
  WHERE x.encounter_id=e.id AND y.encounter_id=$4 AND
  (x.goal_id IS DISTINCT FROM y.goal_id OR x.goal_revision IS DISTINCT FROM y.goal_revision))
 AND (e.category=$5 OR (e.category<>'dating' AND $5<>'dating' AND mine.goal_revision IS NULL))
 AND (e.topic IS NULL OR (e.topic=$3 AND NOT EXISTS(
  SELECT 1 FROM island_seats x JOIN island_seats y USING(profile_id)
  WHERE x.encounter_id=e.id AND y.encounter_id=$4 AND x.memory_id IS DISTINCT FROM y.memory_id)))
 AND (SELECT count(*)=cardinality($2::uuid[]) AND bool_and(x.profile_id=ANY($2)) FROM island_seats x WHERE x.encounter_id=e.id)
 ORDER BY e.started_at DESC LIMIT 1`, me, c.Participants, c.Topic, c.ID, c.Category).Scan(&t.Prior, &priorPlace)
	if err != nil && !missing(err) {
		return t, err
	}
	if t.Prior != uuid.Nil {
		t.Sources, err = s.recallSources(ctx, tx, c, t.Prior, me, available)
		if err != nil {
			return t, err
		}
		if t.Sources == nil {
			t.Prior = uuid.Nil
		}
	}
	if t.Sources == nil {
		t.Sources = make(map[uuid.UUID][]uuid.UUID)
	}
	if t.Prior != uuid.Nil {
		if in.Previous, err = read(t.Prior); err != nil {
			return t, err
		}
		in.PreviousPlace = s.cat.DistrictID(priorPlace)
	}
	var goalTopics []string
	selected, err := s.boundPurpose(ctx, tx, c)
	if err != nil {
		return t, err
	}
	t.Unresolved = selected.unresolved
	if goal, ok := selected.goals[me]; ok {
		t.Goals = []uuid.UUID{goal.id}
		in.Goals = []string{goal.label}
		in.Personality = goal.personality
		in.Questions = goal.questions
		if len(selected.goals) == 2 {
			in.MutualCategory = c.Category
			// A catalog topic selected on both requests is a permitted subject,
			// even when neither person has separately saved an interest.
			peer := c.Participants[1-in.Speaker]
			for _, key := range goal.topics {
				if slices.Contains(selected.goals[peer].topics, key) {
					topic, _ := s.cat.Topic(key)
					in.Topic = topic.Label
					break
				}
			}
		}
		for _, key := range goal.topics {
			if available[key] != uuid.Nil && key != c.Topic {
				goalTopics = append(goalTopics, key)
			}
		}
	}
	s.selectInterests(&t, me, available, goalTopics)
	return t, nil
}

// TakeTurn yields the database connection during inference. A lease prevents
// duplicate model calls. The second transaction rejects late or superseded
// replies, including changes to a goal, a previous chat or sharing rights.
func (s *Service) TakeTurn(ctx context.Context, id uuid.UUID, ordinal int) error {
	var before turnContext
	token := uuid.New()
	var claimed bool
	writer, connected := s.engine.(llm.TurnWriter)
	err := db.Tx(ctx, s.DB, func(tx pgx.Tx) error {
		claimed = false
		c, err := s.lockChat(ctx, tx, id)
		now := s.Clock()
		if err != nil || c.State == "" || c.Ordinal != ordinal || c.Next.After(now) || c.Until != nil && c.Until.After(now) {
			return err
		}
		if !c.Allowed || c.Ending || !now.Before(c.Expires) || !connected || ordinal >= 8 {
			return s.finish(ctx, tx, c, !c.Ending)
		}
		before, err = s.contextForTurn(ctx, tx, c)
		if errors.Is(err, llm.ErrInput) {
			return s.finish(ctx, tx, c, true)
		}
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `UPDATE island_encounters SET lease=$2,lease_until=$3 WHERE id=$1`, id, token, now.Add(40*time.Second))
		claimed = err == nil
		return err
	})
	if err != nil || !claimed {
		return err
	}
	result, callErr := writer.WriteTurn(ctx, before.Input)
	if ctx.Err() != nil {
		return ctx.Err()
	}
	return db.Tx(ctx, s.DB, func(tx pgx.Tx) error {
		c, err := s.lockChat(ctx, tx, id)
		now := s.Clock()
		if err != nil || c.Lease == nil || *c.Lease != token || c.Ordinal != ordinal {
			return err
		}
		if !c.Allowed || !now.Before(c.Expires) || !now.Before(*c.Until) {
			return s.finish(ctx, tx, c, true)
		}
		current, err := s.contextForTurn(ctx, tx, c)
		if err != nil && !errors.Is(err, llm.ErrInput) {
			return err
		}
		if err != nil || !reflect.DeepEqual(before, current) {
			return s.finish(ctx, tx, c, true)
		}
		if callErr != nil {
			if errors.Is(callErr, llm.ErrTurnRejected) && c.Attempts == 0 {
				_, err = tx.Exec(ctx, `UPDATE island_encounters SET attempts=1,lease=NULL,lease_until=NULL,next_at=$2 WHERE id=$1`, id, now.Add(2*time.Second))
				return err
			}
			return s.finish(ctx, tx, c, true)
		}
		// Never store raw profile data. Record provenance before publication so
		// future turns and reunions inherit revocation even after a paraphrase.
		for owner, ids := range before.Sources {
			if _, err = tx.Exec(ctx, `UPDATE island_seats SET interest_ids=ARRAY(
				SELECT DISTINCT id FROM unnest(interest_ids || $3::uuid[]) AS ref(id) ORDER BY id)
				WHERE encounter_id=$1 AND profile_id=$2 AND NOT interest_ids @> $3::uuid[]`, id, owner, ids); err != nil {
				return err
			}
		}
		speaker := c.Participants[before.Input.Speaker]
		if !before.Unresolved && (result.Action == "ask_owner" || result.Action == "suggest") {
			if len(c.Participants) != 2 || ordinal < 3 || result.Goal < 0 || result.Goal > len(before.Goals) || result.Goal == 0 && before.Input.Topic == "" {
				return s.finish(ctx, tx, c, true)
			}
			var goal *uuid.UUID
			if result.Goal > 0 {
				goal = &before.Goals[result.Goal-1]
			} else if len(before.Goals) == 1 {
				// Shared interests never bypass an intention's requirements.
				goal = &before.Goals[0]
			}
			_, err = tx.Exec(ctx, `UPDATE island_seats SET proposed=true,goal_id=$3,goal_required=$3::uuid IS NOT NULL,owner_question=NULLIF($4,'')
   WHERE encounter_id=$1 AND profile_id=$2`, id, speaker, goal, result.Question)
			if err != nil {
				return err
			}
		}
		_, err = tx.Exec(ctx, `INSERT INTO island_turns(encounter_id,ordinal,speaker_id,body,published_at) VALUES($1,$2,$3,$4,$5)`, id, ordinal, speaker, result.Body, now)
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `UPDATE island_encounters SET state='talking',ending=$2,updated_at=$3,next_at=$4,expires_at=$5,
   lease=NULL,lease_until=NULL,attempts=0 WHERE id=$1`, id, result.Action != "continue" || ordinal == 7, now, now.Add(2*time.Second), now.Add(90*time.Second))
		if err != nil {
			return err
		}
		return s.signal(ctx, tx, c)
	})
}

func (s *Service) signal(ctx context.Context, tx pgx.Tx, c chatState) error {
	for _, p := range c.Participants {
		if err := s.Realtime.Publish(ctx, tx, p, realtime.WorldEvent, realtime.Payload{"id": c.ID}); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) finish(ctx context.Context, tx pgx.Tx, c chatState, interrupted bool) error {
	state := "closed"
	if !c.Allowed || c.Ordinal == 0 {
		state = "cancelled"
	}
	if _, err := tx.Exec(ctx, `UPDATE island_encounters SET state=$2,updated_at=$3,interrupted=$4,lease=NULL,lease_until=NULL WHERE id=$1`, c.ID, state, s.Clock(), interrupted); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `UPDATE island_seats SET active=false WHERE encounter_id=$1`, c.ID); err != nil {
		return err
	}
	if state == "closed" && !interrupted {
		selected, err := s.boundPurpose(ctx, tx, c)
		if err != nil && !errors.Is(err, llm.ErrInput) {
			return err
		}
		if errors.Is(err, llm.ErrInput) {
			return s.signal(ctx, tx, c)
		}
		if selected.unresolved {
			// The recipient can answer only in their own intention. No generated
			// statement or decision can satisfy a private requirement on their behalf.
			if len(selected.goals) == 2 {
				for i, author := range c.Participants {
					question := selected.goals[author].followup
					if question == "" {
						continue
					}
					recipient := c.Participants[1-i]
					if _, err = tx.Exec(ctx, `UPDATE island_seats SET match_followup=$3 WHERE encounter_id=$1 AND profile_id=$2`, c.ID, recipient, question); err != nil {
						return err
					}
					if err = s.notes.Send(ctx, tx, recipient, notify.Notice{Kind: notify.Clarification, Title: "Your agent has a question", Body: "Review a question and decide whether to answer it privately.", Link: "/discoveries?view=chats&chat=" + c.ID.String(), DedupeKey: "intent-question/" + c.ID.String() + "/" + recipient.String()}); err != nil {
						return err
					}
				}
			}
			return s.signal(ctx, tx, c)
		}
		var owner uuid.UUID
		var question bool
		err = tx.QueryRow(ctx, `SELECT profile_id,owner_question IS NOT NULL FROM island_seats WHERE encounter_id=$1 AND proposed`, c.ID).Scan(&owner, &question)
		if err != nil && !missing(err) {
			return err
		}
		if question {
			err = s.notes.Send(ctx, tx, owner, notify.Notice{Kind: notify.Clarification, Title: "Your agent has a question", Body: "Decide whether your agent should explore an introduction.", Link: "/discoveries?view=chats&chat=" + c.ID.String(), DedupeKey: "walk/" + c.ID.String()})
			if err != nil {
				return err
			}
		} else if owner != uuid.Nil {
			if err = s.followMeeting(ctx, tx, c.ID, owner); err != nil {
				return err
			}
		}
	}
	return s.signal(ctx, tx, c)
}
