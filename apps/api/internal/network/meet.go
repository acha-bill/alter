package network

import (
	"context"
	"hash/fnv"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/riverqueue/river"

	"alter/internal/catalog"
	"alter/internal/llm"
	"alter/internal/platform/config"
	"alter/internal/platform/db"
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

// The map gives idle agents their own itineraries even while their member
// is away. An invitation to talk is a separate decision. A quiet agent can
// still visit a public place without becoming visible to anyone else.
const idle = `p.onboarding_step='done' AND p.deleted_at IS NULL AND p.suspended_at IS NULL AND a.paused_at IS NULL
 AND NOT EXISTS (SELECT 1 FROM island_seats s WHERE s.profile_id=p.id AND s.active)
 AND NOT EXISTS (SELECT 1 FROM investigations v WHERE (v.seeker_id=p.id OR v.candidate_id=p.id) AND v.state IN ('open','waiting_approval'))
 AND NOT EXISTS (SELECT 1 FROM discoveries d WHERE d.profile_id=p.id AND d.status='new' AND d.created_at>$1::timestamptz-interval '15 minutes')
 AND NOT EXISTS (SELECT 1 FROM intentions i WHERE i.profile_id=p.id AND i.status='active' AND (i.expires_at IS NULL OR i.expires_at>$1)
 AND GREATEST(i.last_explored_at,i.activated_at)>$1::timestamptz-interval '15 minutes')`

// Count even a cancelled chat if it actually started. Cooldowns regulate
// conversations only, never the agent's own movements.
const walkersSQL = `SELECT p.id,a.id,a.personality_id,p.timezone,COALESCE(c.social_mode,'balanced'),
 COALESCE(c.serendipity_categories,'{}'),COALESCE(c.excluded_categories,'{}'),COALESCE(c.excluded_topics,'{}'),p.synthetic AND p.test_cohort IS NULL,
 p.discoverable AND p.location IS NOT NULL AND a.autonomy<>'selective'
 AND COALESCE(c.spontaneous_enabled,true) AND COALESCE(c.serendipity_enabled,true)
 AND NOT EXISTS (SELECT 1 FROM island_seats x JOIN island_encounters e ON e.id=x.encounter_id
 WHERE x.profile_id=p.id AND e.live AND e.interrupted AND e.state='cancelled'
 AND e.started_at>$1::timestamptz-interval '5 minutes')
 AND (SELECT count(*)<6 AND COALESCE(max(e.started_at)<=$1::timestamptz-interval '10 minutes',true)
 FROM island_seats s JOIN island_encounters e ON e.id=s.encounter_id WHERE s.profile_id=p.id AND e.live AND e.started_at>$1::timestamptz-interval '24 hours'
 AND EXISTS(SELECT 1 FROM island_turns t WHERE t.encounter_id=e.id AND t.published_at IS NOT NULL)) AS may_meet
 FROM profiles p JOIN agents a ON a.profile_id=p.id LEFT JOIN discovery_controls c ON c.profile_id=p.id
 WHERE ` + idle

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
	var walkers []uuid.UUID
	var places, days []string
	for _, w := range list {
		stop := s.Island.WalkStop(w.Agent, w.Personality, w.Zone, now)
		d, ok := s.cat.District(stop)
		if !ok || d.OwnerOnly || stop == "worship" || stop == catalog.HomeDistrict {
			continue
		}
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
	if len(walkers) > 0 {
		_, err = s.DB.Exec(ctx, `INSERT INTO island_walks AS w(agent_id,walk_day,stops)
    SELECT a.id,o.day::date,ARRAY[o.stop] FROM unnest($2::uuid[],$3::text[],$4::text[]) o(id,stop,day)
    JOIN agents a ON a.id=o.id JOIN profiles p ON p.id=a.profile_id
    WHERE `+idle+`
    ORDER BY a.id FOR SHARE OF a
    ON CONFLICT(agent_id) DO UPDATE SET walk_day=EXCLUDED.walk_day,
     stops=CASE WHEN w.walk_day<>EXCLUDED.walk_day THEN EXCLUDED.stops
       ELSE EXCLUDED.stops || (array_remove(w.stops,EXCLUDED.stops[1]))[1:3] END
    WHERE w.walk_day<>EXCLUDED.walk_day OR w.stops[1]<>EXCLUDED.stops[1]`, now, walkers, places, days)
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
	return nil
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
		var skip bool
		err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM profiles p JOIN profiles q ON p.id<q.id
  LEFT JOIN discovery_controls pc ON pc.profile_id=p.id
  LEFT JOIN discovery_controls qc ON qc.profile_id=q.id
  WHERE p.id=ANY($1) AND q.id=ANY($1) AND (is_blocked(p.id,q.id)
  OR (p.synthetic AND q.synthetic AND (p.test_cohort IS NULL OR p.test_cohort IS DISTINCT FROM q.test_cohort))
  OR ST_DWithin(p.location,q.location,1000.0*LEAST(COALESCE(pc.max_distance_km,25),COALESCE(qc.max_distance_km,25))) IS NOT TRUE
  OR EXISTS (SELECT 1 FROM connections WHERE a_id=p.id AND b_id=q.id AND ended_at IS NOT NULL)
  OR EXISTS (SELECT 1 FROM investigations v WHERE (v.seeker_id,v.candidate_id) IN ((p.id,q.id),(q.id,p.id))
     AND (v.closed_reason='contact_ended' OR (v.state='closed' AND v.closed_reason IS DISTINCT FROM 'stopped')))
  OR EXISTS(SELECT 1 FROM island_seats x JOIN island_seats y USING(encounter_id) JOIN island_encounters e ON e.id=x.encounter_id
     WHERE x.profile_id=p.id AND y.profile_id=q.id AND e.live AND e.started_at>$2::timestamptz-interval '6 hours' AND e.state<>'cancelled')))`, ids, now).Scan(&skip)
		if err != nil || skip {
			return err
		}
		category := ""
		for _, key := range append(slices.Clone(d.Categories), "friendship") {
			c, ok := s.cat.Category(key)
			if !ok || c.Sensitive || slices.ContainsFunc(free, func(w walker) bool {
				return slices.Contains(w.Excluded, key) || len(w.Allowed) > 0 && !slices.Contains(w.Allowed, key)
			}) {
				continue
			}
			category = key
			break
		}
		if category == "" {
			return nil
		}
		topic, facts, err := s.commonTopic(ctx, tx, free, category)
		if err != nil {
			return err
		}
		var id uuid.UUID
		err = tx.QueryRow(ctx, `INSERT INTO island_encounters(live,district,category,state,topic,started_at,updated_at,next_at,expires_at)
 VALUES(true,$1,$2,'preparing',NULLIF($3,''),$4,$4,$4,$4::timestamptz+interval '90 seconds') RETURNING id`, d.ID, category, topic, now).Scan(&id)
		if err != nil {
			return err
		}
		for i, p := range ids {
			if _, err = tx.Exec(ctx, `INSERT INTO island_seats(encounter_id,profile_id,seat,memory_id) VALUES($1,$2,$3,$4)`, id, p, i, facts[p]); err != nil {
				return err
			}
		}
		if err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM permitted_island_encounters WHERE id=$1)`, id).Scan(&joined); err != nil {
			return err
		}
		if !joined {
			_, err = tx.Exec(ctx, `DELETE FROM island_encounters WHERE id=$1`, id)
			return err
		}
		_, err = s.Jobs.InsertTx(ctx, tx, IslandTurnArgs{ID: id}, once(0))
		return err
	})
	return joined, err
}

// Only canonical, confirmed interests explicitly cleared toward every other
// participant can be mentioned. No overlap is fine: talk about the place.
func (s *Service) commonTopic(ctx context.Context, tx pgx.Tx, party []walker, category string) (string, map[uuid.UUID]*uuid.UUID, error) {
	type proof map[uuid.UUID]*uuid.UUID
	options := map[string]proof{}
	counts := map[string]int{}
	for _, a := range party {
		for _, b := range party {
			if a.ID == b.ID {
				continue
			}
			facts, err := s.mem.Cleared(ctx, tx, a.ID, b.ID, uuid.Nil, category)
			if err != nil {
				return "", nil, err
			}
			for _, f := range facts.Shareable {
				key, ok := strings.CutPrefix(f.Key, "interest.")
				t, known := s.cat.Topic(key)
				if !ok || !known || f.Category != "interests" || f.Certainty != "confirmed" || t.Sensitive || t.Group == "communities" || t.Group == "parenting" || slices.Contains(a.Avoid, key) {
					continue
				}
				if options[key] == nil {
					options[key] = proof{}
				}
				options[key][a.ID] = &f.ID
				counts[key]++
			}
		}
	}
	// A stable topic keeps a reunion grounded even at a different landmark.
	var keys []string
	for key := range options {
		keys = append(keys, key)
	}
	slices.Sort(keys)
	for _, key := range keys {
		refs := options[key]
		if len(refs) == len(party) && counts[key] == len(party)*(len(party)-1) {
			return key, refs, nil
		}
	}
	return "", nil, nil
}
