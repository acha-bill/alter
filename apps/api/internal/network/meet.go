package network

import (
	"context"
	"hash/fnv"
	"slices"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/riverqueue/river"

	"alter/internal/catalog"
	"alter/internal/llm"
	"alter/internal/platform/config"
	"alter/internal/platform/db"
	"alter/internal/world"
)

type MeetArgs struct{}
type SpeakArgs struct{}
type IslandTurnArgs struct {
	ID      uuid.UUID `json:"id"`
	Ordinal int       `json:"ordinal"`
}

func (MeetArgs) Kind() string       { return "island.meet" }
func (SpeakArgs) Kind() string      { return "island.speak" }
func (IslandTurnArgs) Kind() string { return "island.plan" }
func (s *Service) islandWorkers(w *river.Workers) {
	river.AddWorker(w, river.WorkFunc(func(ctx context.Context, _ *river.Job[MeetArgs]) error { return s.Meet(ctx) }))
	river.AddWorker(w, river.WorkFunc(func(ctx context.Context, _ *river.Job[SpeakArgs]) error { return s.AdvanceEncounters(ctx) }))
	river.AddWorker(w, river.WorkFunc(func(ctx context.Context, j *river.Job[IslandTurnArgs]) error {
		return s.TakeTurn(ctx, j.Args.ID, j.Args.Ordinal)
	}))
}

type walker struct {
	ID, Agent                uuid.UUID
	Personality, Zone, Mode  string
	Allowed, Excluded, Avoid []string
	PassiveSeed, MayMeet     bool
}

// An interrupted attempt backs off briefly to avoid retrying a failed
// model call every tick. Successful conversations never spend a quota.
const walkersSQL = `SELECT p.id,a.id,a.personality_id,p.timezone,COALESCE(c.social_mode,'balanced'),
 COALESCE(c.serendipity_categories,'{}'),COALESCE(c.excluded_categories,'{}'),COALESCE(c.excluded_topics,'{}'),p.synthetic AND p.test_cohort IS NULL,
 p.discoverable AND (p.location IS NOT NULL OR p.wide_area IS TRUE) AND a.autonomy<>'selective'
 AND COALESCE(c.spontaneous_enabled,true) AND COALESCE(c.serendipity_enabled,true)
 AND (EXISTS (SELECT 1 FROM intentions i WHERE i.profile_id=p.id AND i.status='active' AND (i.expires_at IS NULL OR i.expires_at>$1))
   OR EXISTS (SELECT 1 FROM memories m WHERE m.profile_id=p.id AND m.category='interests' AND m.visibility='shareable'
      AND m.certainty='confirmed' AND m.key LIKE 'interest._%' AND (m.review_after IS NULL OR m.review_after>$1)))
 AND NOT EXISTS (SELECT 1 FROM island_seats x JOIN island_encounters e ON e.id=x.encounter_id
 WHERE x.profile_id=p.id AND e.live AND e.interrupted AND e.state='cancelled'
 AND e.started_at>$1::timestamptz-interval '5 minutes') AS may_meet
 FROM profiles p JOIN agents a ON a.profile_id=p.id LEFT JOIN discovery_controls c ON c.profile_id=p.id
 WHERE ` + world.IdleWalkerSQL

// A stable roll per minute prevents retries from making quiet agents outgoing.
func (w walker) starts(now time.Time) bool {
	h := fnv.New32a()
	h.Write(w.ID[:])
	h.Write([]byte(now.UTC().Format("200601021504")))
	chance := 50
	switch w.Mode {
	case "outgoing":
		chance = 100
	case "reserved":
		chance = 10
	}
	return h.Sum32()%100 < uint32(chance)
}

// Meet buckets by actual stops, then considers a bounded set of neighbours.
// No model calls and no global pairwise comparisons on a crowded island.
func (s *Service) Meet(ctx context.Context) error {
	if s.Island == nil {
		return nil
	}
	_, canSpeak := s.engine.(llm.TurnWriter)
	now := s.Clock()
	// Stale browser-test accounts are not participants in the development island.
	query := walkersSQL
	if s.Config.Env == config.Development {
		query += ` AND p.email NOT LIKE 'e2e-%@alter.test'`
	}
	rows, err := s.DB.Query(ctx, query+` ORDER BY random()`, now)
	if err != nil {
		return err
	}
	list, err := pgx.CollectRows(rows, pgx.RowToStructByPos[walker])
	if err != nil {
		return err
	}
	stops := make(map[string][]walker)
	visitors := make(map[string][]walker)
	var walkers []uuid.UUID
	var places, days []string
	for _, w := range list {
		stop := s.cat.DistrictID(s.Island.WalkStop(w.Agent, w.Personality, w.Zone, now))
		d, ok := s.cat.District(stop)
		if !ok || d.OwnerOnly || stop == "worship" || stop == catalog.HomeDistrict {
			continue
		}
		visitors[stop] = append(visitors[stop], w)
		if canSpeak && w.MayMeet {
			stops[stop] = append(stops[stop], w)
		}
		local := now
		if zone, err := time.LoadLocation(w.Zone); err == nil {
			local = now.In(zone)
		}
		walkers = append(walkers, w.Agent)
		places = append(places, stop)
		days = append(days, local.Format("2006-01-02"))
	}
	// Record observations, never interpolate a route the agent might have taken.
	// Keep the current stop and the three preceding distinct public stops.
	var arrived []uuid.UUID
	if len(walkers) > 0 {
		rows, err := s.DB.Query(ctx, `INSERT INTO island_walks AS w(agent_id,walk_day,stops,arrived_at)
    SELECT a.id,o.day::date,ARRAY[o.stop],$1 FROM unnest($2::uuid[],$3::text[],$4::text[]) o(id,stop,day)
    JOIN agents a ON a.id=o.id JOIN profiles p ON p.id=a.profile_id
    WHERE `+world.IdleWalkerSQL+`
    ORDER BY a.id FOR SHARE OF a
    ON CONFLICT(agent_id) DO UPDATE SET walk_day=EXCLUDED.walk_day,
     arrived_at=CASE WHEN w.stops[1]<>EXCLUDED.stops[1] THEN EXCLUDED.arrived_at ELSE w.arrived_at END,
     stops=CASE WHEN w.walk_day<>EXCLUDED.walk_day THEN EXCLUDED.stops
       ELSE EXCLUDED.stops || (array_remove(w.stops,EXCLUDED.stops[1]))[1:3] END
    WHERE w.walk_day<>EXCLUDED.walk_day OR w.stops[1]<>EXCLUDED.stops[1] RETURNING agent_id`, now, walkers, places, days)
		if err != nil {
			return err
		}
		arrived, err = pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
		if err != nil {
			return err
		}
	}
	taken := map[uuid.UUID]bool{}
	for stop, ws := range stops {
		d, ok := s.cat.District(stop)
		if !ok || len(ws) < 2 {
			continue
		}
		for i, w := range ws {
			if taken[w.ID] || w.PassiveSeed || !w.starts(now) {
				continue
			}
			for offset := 1; offset <= min(6, len(ws)-1); offset++ {
				j := (i + offset) % len(ws)
				other := ws[j]
				if taken[other.ID] {
					continue
				}
				party := []walker{w, other}
				if w.Mode != "reserved" && other.Mode != "reserved" {
					for k := 1; k <= min(6, len(ws)-1); k++ {
						third := ws[(j+k)%len(ws)]
						if third.ID != w.ID && !taken[third.ID] && third.Mode == "outgoing" && !third.PassiveSeed {
							party = append(party, third)
							break
						}
					}
				}
				joined, err := s.reserve(ctx, d, party, now)
				if err != nil {
					return err
				}
				if !joined && len(party) == 3 {
					party = party[:2]
					joined, err = s.reserve(ctx, d, party, now)
					if err != nil {
						return err
					}
				}
				if joined {
					for _, x := range party {
						taken[x.ID] = true
					}
					break
				}
			}
		}
	}
	return s.crossPaths(ctx, visitors, arrived, taken)
}

func (s *Service) reserve(ctx context.Context, d catalog.District, party []walker, now time.Time) (bool, error) {
	ids := make([]uuid.UUID, len(party))
	for i, w := range party {
		ids[i] = w.ID
	}
	var joined bool
	err := db.Tx(ctx, s.DB, func(tx pgx.Tx) error {
		joined = false
		// Serialize with other meetings and investigation starts in profile order.
		if _, err := tx.Exec(ctx, `SELECT id FROM profiles WHERE id=ANY($1) ORDER BY id FOR UPDATE`, ids); err != nil {
			return err
		}
		rows, err := tx.Query(ctx, walkersSQL+` AND p.id=ANY($2) ORDER BY a.id FOR SHARE OF a`, now, ids)
		if err != nil {
			return err
		}
		free, err := pgx.CollectRows(rows, pgx.RowToStructByPos[walker])
		if err != nil || len(free) != len(ids) || slices.ContainsFunc(free, func(w walker) bool { return !w.MayMeet }) {
			return err
		}
		// A pair that just said goodbye needs a fresh encounter. Another
		// visitor at this stop can strike up a conversation immediately.
		var skip bool
		err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM profiles p JOIN profiles q ON p.id<q.id
  JOIN agents ap ON ap.profile_id=p.id LEFT JOIN island_walks wp ON wp.agent_id=ap.id
  JOIN agents aq ON aq.profile_id=q.id LEFT JOIN island_walks wq ON wq.agent_id=aq.id
  LEFT JOIN discovery_controls pc ON pc.profile_id=p.id
  LEFT JOIN discovery_controls qc ON qc.profile_id=q.id
  WHERE p.id=ANY($1) AND q.id=ANY($1) AND (wp.stops[1] IS DISTINCT FROM $2 OR wq.stops[1] IS DISTINCT FROM $2
  OR is_blocked(p.id,q.id)
  OR (p.synthetic AND q.synthetic AND (p.test_cohort IS NULL OR p.test_cohort IS DISTINCT FROM q.test_cohort))
  OR (ST_DWithin(p.location,q.location,1000.0*LEAST(COALESCE(pc.max_distance_km,25),COALESCE(qc.max_distance_km,25)))
   OR areas_overlap(p.area_label,p.wide_area,q.area_label,q.wide_area)) IS NOT TRUE
  OR EXISTS (SELECT 1 FROM connections WHERE a_id=p.id AND b_id=q.id AND ended_at IS NOT NULL)
  OR EXISTS (SELECT 1 FROM investigations v WHERE (v.seeker_id,v.candidate_id) IN ((p.id,q.id),(q.id,p.id))
     AND (v.closed_reason='contact_ended' OR (v.state='closed' AND v.closed_reason IS DISTINCT FROM 'stopped')))
  OR EXISTS(SELECT 1 FROM island_seats x JOIN island_seats y USING(encounter_id) JOIN island_encounters e ON e.id=x.encounter_id
     WHERE x.profile_id=p.id AND y.profile_id=q.id AND e.live AND e.district=$2
     AND e.started_at>=GREATEST(wp.arrived_at,wq.arrived_at) AND e.state<>'cancelled')))`, ids, d.ID).Scan(&skip)
		if err != nil || skip {
			return err
		}
		ranked, active, err := s.rankPurposes(ctx, tx, ids, now)
		if err != nil {
			return err
		}
		if !active {
			for _, key := range append(slices.Clone(d.Categories), "friendship") {
				c, ok := s.cat.Category(key)
				if !ok || c.Sensitive || key == "dating" || slices.ContainsFunc(free, func(w walker) bool {
					return slices.Contains(w.Excluded, key) || len(w.Allowed) > 0 && !slices.Contains(w.Allowed, key)
				}) {
					continue
				}
				ranked = []purpose{{category: key}}
				break
			}
		}
		// A completed conversation must not crowd out
		// another compatible purpose that these two have yet to explore.
		for _, selected := range ranked {
			joined, err = s.reservePurpose(ctx, tx, d.ID, ids, now, selected)
			if err != nil || joined {
				return err
			}
		}
		return nil
	})
	return joined, err
}

func (s *Service) reservePurpose(ctx context.Context, tx pgx.Tx, district string, ids []uuid.UUID, now time.Time, selected purpose) (bool, error) {
	category, active := selected.category, len(selected.goals) > 0
	var goals []islandGoal
	var skip, joined bool
	for _, p := range ids {
		if g, ok := selected.goals[p]; ok {
			goals = append(goals, g)
		}
	}
	topic, facts, approved, err := s.commonTopic(ctx, tx, ids, category, now, goals)
	if err != nil || !active && topic == "" {
		return false, err
	}
	// A changed venue alone is never a reason to restart the same discussion.
	// Check the whole audience rather than recalling a pair into a trio.
	goalIDs := make([]*uuid.UUID, len(ids))
	revisions := make([]*int64, len(ids))
	for i, p := range ids {
		if g, ok := selected.goals[p]; ok {
			goalIDs[i], revisions[i] = &g.id, &g.revision
		}
	}
	err = tx.QueryRow(ctx, `SELECT EXISTS (
   SELECT 1 FROM island_seats mine JOIN island_encounters e ON e.id=mine.encounter_id
   WHERE mine.profile_id=$1 AND e.live AND e.state='closed' AND NOT e.interrupted
   AND (SELECT count(*) FROM island_seats s WHERE s.encounter_id=e.id)=cardinality($2::uuid[])
   AND NOT EXISTS(SELECT 1 FROM unnest($2::uuid[],$3::uuid[],$4::bigint[]) x(owner,goal,revision)
    WHERE NOT EXISTS(SELECT 1 FROM island_seats s WHERE s.encounter_id=e.id AND s.profile_id=x.owner
      AND s.goal_id IS NOT DISTINCT FROM x.goal AND s.goal_revision IS NOT DISTINCT FROM x.revision))
   AND ($5 OR e.topic IS NOT DISTINCT FROM NULLIF($6,''))
   AND NOT EXISTS(SELECT 1 FROM memories m WHERE m.id=ANY($7::uuid[]) AND m.updated_at>e.started_at))`,
		ids[0], ids, goalIDs, revisions, active, topic, approved).Scan(&skip)
	if err != nil || skip {
		return false, err
	}
	var id uuid.UUID
	err = tx.QueryRow(ctx, `INSERT INTO island_encounters(live,district,category,state,topic,started_at,updated_at,next_at,expires_at)
 VALUES(true,$1,$2,'preparing',NULLIF($3,''),$4,$4,$4,$4::timestamptz+interval '90 seconds') RETURNING id`, district, category, topic, now).Scan(&id)
	if err != nil {
		return false, err
	}
	for i, p := range ids {
		if _, err = tx.Exec(ctx, `INSERT INTO island_seats(encounter_id,profile_id,seat,memory_id,goal_id,goal_revision,goal_required) VALUES($1,$2,$3,$4,$5,$6,$5::uuid IS NOT NULL)`, id, p, i, facts[p], goalIDs[i], revisions[i]); err != nil {
			return false, err
		}
	}
	if err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM permitted_island_encounters WHERE id=$1)`, id).Scan(&joined); err != nil {
		return false, err
	}
	if !joined {
		_, err = tx.Exec(ctx, `DELETE FROM island_encounters WHERE id=$1`, id)
		return false, err
	}
	_, err = s.Jobs.InsertTx(ctx, tx, IslandTurnArgs{ID: id}, once(0))
	return joined, err
}

// Only canonical, confirmed interests explicitly cleared toward every other
// participant can be mentioned. Without an overlap, a compatible goal is required.
func (s *Service) commonTopic(ctx context.Context, tx pgx.Tx, party []uuid.UUID, category string, started time.Time, goals []islandGoal) (string, map[uuid.UUID]*uuid.UUID, []uuid.UUID, error) {
	var approved []uuid.UUID
	options := map[string]map[uuid.UUID]*uuid.UUID{}
	for _, owner := range party {
		interests, err := s.approvedInterests(ctx, tx, owner, party, category, started)
		if err != nil {
			return "", nil, nil, err
		}
		for key, id := range interests {
			approved = append(approved, id)
			if options[key] == nil {
				options[key] = map[uuid.UUID]*uuid.UUID{}
			}
			options[key][owner] = &id
		}
	}
	// A goal may prioritize a subject both parties already cleared.
	for _, goal := range goals {
		for _, key := range goal.topics {
			if len(options[key]) == len(party) {
				return key, options[key], approved, nil
			}
		}
	}
	// A stable shared topic permits recall when the group meets again.
	var topic string
	for key, refs := range options {
		if len(refs) == len(party) && (topic == "" || key < topic) {
			topic = key
		}
	}
	return topic, options[topic], approved, nil
}
