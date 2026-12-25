package network

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/rivertype"

	"alter/internal/match"
	"alter/internal/platform/db"
	"alter/internal/world"
)

const (
	// Bound simultaneous work, never the number of introductions delivered.
	atOnce = 3
	// compared is how many of the closest candidates one search reads facts about.
	compared = 40
)

type found struct {
	match.Candidate
	res match.Result
}

// explore runs one search. It is safe to run twice: a pair is unique for a
// category, and events are keyed by the job.
func (s *Service) explore(ctx context.Context, in ExploreArgs, run int64) error {
	return db.Tx(ctx, s.DB, func(tx pgx.Tx) error {
		now := s.Clock()
		var last *time.Time
		err := tx.QueryRow(ctx, `SELECT last_explored_at FROM intentions WHERE id = $1 FOR NO KEY UPDATE`, in.IntentionID).Scan(&last)
		if missing(err) {
			return nil
		}
		if err != nil {
			return err
		}
		w, active, err := match.LoadWant(ctx, tx, in.IntentionID, now)
		if err != nil || !active {
			return err
		}
		ok, err := s.maySearch(ctx, tx, w.ProfileID, w.Category)
		if err != nil || !ok {
			return err
		}
		var busy int
		// Someone who has not answered within a day no longer keeps others waiting.
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM investigations
			WHERE seeker_intention_id=$1 AND (state='open' OR state='waiting_approval' AND created_at>$2)`, w.ID, now.Add(-answerTime)).Scan(&busy); err != nil {
			return err
		}
		room := atOnce - busy
		if room <= 0 {
			return nil
		}

		list, considered, err := s.search(ctx, tx, w, in.Only)
		if err != nil {
			return err
		}
		// Only the first look or an explicit edit gets a no-result update.
		// Quiet checks must never pull walkers off the map.
		quiet := in.Only != nil || in.Background && last != nil
		district, refs := s.cat.Destination(w.Category, w.Objective), world.Refs{Intention: &w.ID}
		start := func() error {
			return world.Record(ctx, tx, w.ProfileID, world.Event{Kind: world.SearchStarted, District: district, Refs: refs,
				Text: "Looking for “" + w.Objective + "”.", Dedupe: fmt.Sprintf("explore/%s/%d/start", w.ID, run)})
		}
		started := 0
		for _, f := range list {
			if started == room {
				break
			}
			id, err := s.open(ctx, tx, "intentional", w.Category, w.ProfileID, f.ID, &w.ID, f.WantID, f.res)
			if err != nil {
				return err
			}
			if id == uuid.Nil {
				continue
			}
			if started == 0 {
				if err := start(); err != nil {
					return err
				}
			}
			started++
			if err := world.Record(ctx, tx, w.ProfileID, world.Event{Kind: world.CandidateFound, District: district,
				Refs: world.Refs{Intention: &w.ID, Investigation: &id}, Text: "Found someone worth asking about.",
				Dedupe: "investigation/" + id.String() + "/found"}); err != nil {
				return err
			}
		}
		note := ""
		if started == 0 {
			if quiet {
				return nil
			}
			if err := start(); err != nil {
				return err
			}
			if note, err = s.whyNobody(ctx, tx, w, considered); err != nil {
				return err
			}
			refs.Note, refs.Considered = note, &considered
			if err := world.Record(ctx, tx, w.ProfileID, world.Event{Kind: world.SearchFinished, District: district, Refs: refs,
				Text: note, Dedupe: fmt.Sprintf("explore/%s/%d/finish", w.ID, run)}); err != nil {
				return err
			}
		} else {
			refs.Considered = &considered
			if err := world.Record(ctx, tx, w.ProfileID, world.Event{Kind: world.SearchFinished, District: district, Refs: refs,
				Text: "Checking the details with " + people(started) + ".", Dedupe: fmt.Sprintf("explore/%s/%d/finish", w.ID, run)}); err != nil {
				return err
			}
		}
		if quiet {
			return nil
		}
		_, err = tx.Exec(ctx, `UPDATE intentions SET last_explored_at = $2 WHERE id = $1`, w.ID, now)
		return err
	})
}

func people(n int) string {
	if n == 1 {
		return "one agent"
	}
	return fmt.Sprintf("%d agents", n)
}

// maySearch rechecks the member behind a job.
func (s *Service) maySearch(ctx context.Context, q db.Querier, profile uuid.UUID, category string) (bool, error) {
	var ok bool
	err := q.QueryRow(ctx, `SELECT p.suspended_at IS NULL AND p.deleted_at IS NULL AND a.paused_at IS NULL
			AND ($2 <> 'dating' OR p.email_verified_at IS NOT NULL)
		FROM profiles p JOIN agents a ON a.profile_id = p.id WHERE p.id = $1 FOR KEY SHARE OF p FOR SHARE OF a`, profile, category).Scan(&ok)
	if missing(err) {
		return false, nil
	}
	return ok, err
}

// search returns everyone who fits both ways, best first, and how many people
// were compared. Some may still have questions to answer before an introduction.
func (s *Service) search(ctx context.Context, tx pgx.Tx, w match.Want, only *uuid.UUID) ([]found, int, error) {
	now := s.Clock()
	var out []found
	considered := 0
	compare := func(cs []match.Candidate) error {
		for _, c := range cs {
			considered++
			res, err := s.compare(ctx, tx, w.Category, w.ProfileID, c.ID, uuid.Nil, &w, c.WantID, c.Metres)
			if err != nil {
				return err
			}
			if res.OK {
				out = append(out, found{c, res})
			}
		}
		return nil
	}
	cs, err := match.Counterparts(ctx, tx, w, now, only, compared)
	if err == nil {
		err = compare(cs)
	}
	if err != nil {
		return nil, 0, err
	}
	sortByScore(out, func(f found) float64 { return f.res.Score }, func(f found) uuid.UUID { return f.ID })
	if len(out) >= atOnce {
		return out, considered, nil
	}
	// People who asked for the same thing come first. Others follow.
	asked := out
	out = nil
	if cs, err = match.OpenTo(ctx, tx, w, now, only, compared/2); err == nil {
		err = compare(cs)
	}
	sortByScore(out, func(f found) float64 { return f.res.Score }, func(f found) uuid.UUID { return f.ID })
	return append(asked, out...), considered, err
}

func (s *Service) compare(ctx context.Context, q db.Querier, category string, seeker, candidate, investigation uuid.UUID, w *match.Want, other *uuid.UUID, metres *float64) (match.Result, error) {
	a, b, err := s.sides(ctx, q, category, seeker, candidate, investigation, w, other)
	if err != nil {
		return match.Result{}, err
	}
	return s.matcher.CompareForEncounter(category, a, b, metres), nil
}

func (s *Service) sides(ctx context.Context, q db.Querier, category string, seeker, candidate, investigation uuid.UUID, w *match.Want, other *uuid.UUID) (a, b match.Side, err error) {
	var theirs *match.Want
	if other != nil {
		x, _, err := match.LoadWant(ctx, q, *other, s.Clock())
		if err != nil {
			return a, b, err
		}
		theirs = &x
	}
	if a, err = s.side(ctx, q, seeker, candidate, investigation, category, w); err != nil {
		return a, b, err
	}
	b, err = s.side(ctx, q, candidate, seeker, investigation, category, theirs)
	return a, b, err
}

// open records a new investigation, or reopens one that stopped before either
// person saw anything. It returns uuid.Nil when the pair is already taken.
func (s *Service) open(ctx context.Context, tx pgx.Tx, kind, category string, seeker, candidate uuid.UUID, want, theirs *uuid.UUID, res match.Result) (uuid.UUID, error) {
	var id uuid.UUID
	now := s.Clock()
	if _, err := tx.Exec(ctx, `SELECT id FROM profiles WHERE id IN ($1,$2) ORDER BY id FOR KEY SHARE`, seeker, candidate); err != nil {
		return id, err
	}
	var busy bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM island_seats WHERE profile_id IN ($1,$2) AND active)
		OR EXISTS(SELECT 1 FROM agents WHERE profile_id IN ($1,$2) AND paused_at IS NOT NULL)
		OR EXISTS(SELECT 1 FROM island_seats x JOIN island_seats y USING(encounter_id)
			WHERE (x.profile_id,y.profile_id) IN (($1,$2),($2,$1))
			AND x.owner_question IS NOT NULL AND x.owner_answer IS DISTINCT FROM 'investigate'
			AND (x.goal_id IS NULL OR x.goal_id IN ($3::uuid,$4::uuid) OR $5='serendipitous'))`,
		seeker, candidate, want, theirs, kind).Scan(&busy); err != nil || busy {
		return id, err
	}
	err := tx.QueryRow(ctx, `
		INSERT INTO investigations AS v (kind, category, seeker_id, candidate_id, seeker_intention_id, candidate_intention_id, pair_key, score, checks, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $10)
		ON CONFLICT (pair_key) DO UPDATE SET kind = EXCLUDED.kind, seeker_id = EXCLUDED.seeker_id, candidate_id = EXCLUDED.candidate_id,
			seeker_intention_id = EXCLUDED.seeker_intention_id, candidate_intention_id = EXCLUDED.candidate_intention_id,
			state = 'open', closed_reason = NULL, score = EXCLUDED.score, checks = EXCLUDED.checks, updated_at = EXCLUDED.updated_at
			WHERE (v.state = 'closed' AND v.closed_reason = 'stopped' OR v.state = 'rejected' AND v.updated_at < $10::timestamptz - interval '30 days')
			  AND NOT EXISTS (SELECT 1 FROM discoveries d WHERE d.investigation_id = v.id)
		RETURNING id`, kind, category, seeker, candidate, want, theirs, pairKey(seeker, candidate, category), res.Score, storedChecks(res), now).Scan(&id)
	if missing(err) {
		return uuid.Nil, nil
	}
	if err != nil {
		return uuid.Nil, err
	}
	// A previously stopped investigation can be reused. The new search
	// must never inherit its old conversation or its disclosure permissions.
	if _, err = tx.Exec(ctx, `UPDATE island_encounters SET investigation_id=NULL WHERE investigation_id=$1`, id); err != nil {
		return uuid.Nil, err
	}
	_, err = s.Jobs.InsertTx(ctx, tx, AdvanceArgs{id}, nil)
	return id, err
}

// storedChecks marks each person's own conditions so that only they see them.
func storedChecks(r match.Result) []match.Check {
	out := slices.Clone(r.Shared)
	for _, c := range r.A.Checks {
		c.For = "seeker"
		out = append(out, c)
	}
	for _, c := range r.B.Checks {
		c.For = "candidate"
		out = append(out, c)
	}
	if out == nil {
		out = []match.Check{}
	}
	return out
}

// whyNobody says honestly what stood in the way, without counting anyone out.
func (s *Service) whyNobody(ctx context.Context, q db.Querier, w match.Want, considered int) (string, error) {
	y, err := match.Obstacles(ctx, q, w, s.Clock())
	if err != nil {
		return "", err
	}
	far := fmt.Sprintf("Most people looking for this are farther than %d km away. A larger distance would help.", w.MaxDistanceKM)
	if y.Area != "" {
		far = fmt.Sprintf("Most people looking for this are outside %s. Looking online too would help.", y.Area)
		if w.RemoteOK {
			far = fmt.Sprintf("Most people looking for this are outside %s and want to meet in person.", y.Area)
		}
	}
	switch {
	case y.NoPlace && !w.RemoteOK:
		return "You haven't chosen a place, so I can't look near you. Choose a city, province or country in Settings, or allow meeting online.", nil
	case y.Same == 0 && considered == 0:
		return "Nobody else is looking for this right now. I'll tell you when that changes.", nil
	case y.Far*2 > y.Same:
		return far, nil
	case y.Busy*2 > y.Same:
		return "Most people looking for this are free at other times. More times would help.", nil
	case y.Level*2 > y.Same:
		return "Most people looking for this want another level.", nil
	}
	return "I compared who is here, and nobody fits well enough both ways yet.", nil
}

// wander looks around for a member who did not ask for anything in particular.
func (s *Service) wander(ctx context.Context, in WanderArgs) error {
	return db.Tx(ctx, s.DB, func(tx pgx.Tx) error {
		now := s.Clock()
		var c struct {
			allowed, excluded, excludedTopics []string
			km                                int
			autonomy, frequency               string
			ok                                bool
		}
		err := tx.QueryRow(ctx, `SELECT COALESCE(c.serendipity_categories, '{}'), COALESCE(c.excluded_categories, '{}'), COALESCE(c.excluded_topics, '{}'),
				COALESCE(c.max_distance_km, 25), a.autonomy::text, COALESCE(c.frequency,'weekly'), p.suspended_at IS NULL AND p.deleted_at IS NULL AND p.discoverable
				AND p.onboarding_step = 'done' AND a.paused_at IS NULL AND a.autonomy <> 'selective' AND COALESCE(c.serendipity_enabled, true)
			FROM profiles p JOIN agents a ON a.profile_id = p.id LEFT JOIN discovery_controls c ON c.profile_id = p.id
			WHERE p.id = $1 FOR KEY SHARE OF p FOR UPDATE OF a`, in.ProfileID).
			Scan(&c.allowed, &c.excluded, &c.excludedTopics, &c.km, &c.autonomy, &c.frequency, &c.ok)
		if missing(err) || err == nil && !c.ok {
			return nil
		}
		if err != nil {
			return err
		}
		if waiting, err := s.suggested(ctx, tx, in.ProfileID, period(c.frequency, now)); err != nil || waiting {
			return err
		}
		topics, err := s.ownTopics(ctx, tx, in.ProfileID)
		if err != nil {
			return err
		}
		topics = slices.DeleteFunc(topics, func(t string) bool { return slices.Contains(c.excludedTopics, t) })
		if len(topics) == 0 {
			return nil
		}
		var sensitive []string
		for _, x := range s.cat.Categories() {
			if x.Sensitive {
				sensitive = append(sensitive, x.ID)
			}
		}
		people, err := match.Wanderable(ctx, tx, in.ProfileID, topics, c.allowed, sensitive, c.km, now, compared)
		if err != nil {
			return err
		}
		type unexpected struct {
			match.Wander
			res match.Result
		}
		var list []unexpected
		for _, p := range people {
			if p.WantID == nil {
				p.Category = s.sharedCategory(ctx, topics, c.allowed, c.excluded)
				if p.Category == "" || p.Category == "dating" {
					continue
				}
			}
			// Never bypass active requests by reclassifying a failed comparison as an unexpected match.
			var conflict bool
			if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM intentions WHERE (profile_id=$1 OR (profile_id=$2 AND $3)) AND category=$4 AND status='active' AND (expires_at IS NULL OR expires_at>$5))`, in.ProfileID, p.ID, p.WantID == nil, p.Category, now).Scan(&conflict); err != nil {
				return err
			}
			if conflict || p.Category == "dating" {
				continue
			}
			res, err := s.compare(ctx, tx, p.Category, in.ProfileID, p.ID, uuid.Nil, nil, p.WantID, p.Metres)
			if err != nil {
				return err
			}
			// Balanced agents only bring up people who asked for something related.
			if res.OK && (c.autonomy == "exploratory" || p.WantID != nil) {
				list = append(list, unexpected{p, res})
			}
		}
		sortByScore(list, func(u unexpected) float64 { return u.res.Score }, func(u unexpected) uuid.UUID { return u.ID })
		// Pick a setting for an actual introduction using only the
		// owner's eligible topics. An unseen candidate never selects it.
		district := "plaza"
		if category := s.sharedCategory(ctx, topics, c.allowed, c.excluded); category != "" {
			district = s.cat.Destination(category, strings.Join(topics, " "))
		}
		for _, u := range list {
			id, err := s.open(ctx, tx, "serendipitous", u.Category, in.ProfileID, u.ID, nil, u.WantID, u.res)
			if err != nil {
				return err
			}
			if id != uuid.Nil {
				return world.Record(ctx, tx, in.ProfileID, world.Event{Kind: world.SearchStarted, District: district,
					Text: "Found a possible introduction through a shared interest.", Dedupe: "wander/" + id.String()})
			}
		}
		return nil
	})
}

// ownTopics are subjects the member's agent may raise with others.
func (s *Service) ownTopics(ctx context.Context, q db.Querier, profile uuid.UUID) ([]string, error) {
	rows, err := q.Query(ctx, `SELECT DISTINCT split_part(key, '.', 2) FROM memories WHERE profile_id = $1 AND visibility = 'shareable'
		AND category IN ('interests', 'background', 'objectives', 'experiences') ORDER BY 1`, profile)
	if err != nil {
		return nil, err
	}
	all, err := pgx.CollectRows(rows, pgx.RowTo[string])
	return slices.DeleteFunc(all, func(t string) bool {
		x, ok := s.cat.Topic(t)
		return !ok || x.Sensitive // faith, sexuality and disability are never a surprise topic
	}), err
}

func (s *Service) sharedCategory(_ context.Context, topics, allowed, excluded []string) string {
	for _, c := range s.cat.Categories() {
		if c.Sensitive || slices.Contains(excluded, c.ID) || len(allowed) > 0 && !slices.Contains(allowed, c.ID) || len(c.TopicGroups) == 0 {
			continue
		}
		for _, t := range topics {
			if x, ok := s.cat.Topic(t); ok && x.Group == c.TopicGroups[0] {
				return c.ID
			}
		}
	}
	return ""
}

// Reconsider a changed member even when their account is years old.
func (s *Service) newcomer(ctx context.Context, profile uuid.UUID) error {
	return db.Tx(ctx, s.DB, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `
			SELECT i.id FROM intentions i JOIN profiles o ON o.id = i.profile_id JOIN agents a ON a.profile_id = o.id
			JOIN profiles p ON p.id = $1 JOIN agents newcomer ON newcomer.profile_id = p.id
			WHERE p.discoverable AND p.suspended_at IS NULL AND p.deleted_at IS NULL AND newcomer.paused_at IS NULL AND o.id <> p.id AND o.onboarding_step='done' AND o.email NOT LIKE 'e2e-%@alter.test' AND i.status = 'active' AND (i.expires_at IS NULL OR i.expires_at > $2)
			  AND a.paused_at IS NULL AND o.suspended_at IS NULL AND o.deleted_at IS NULL AND (NOT o.synthetic OR o.test_cohort IS NOT NULL) AND (NOT (o.synthetic AND p.synthetic) OR o.test_cohort=p.test_cohort)
			  AND (i.remote_ok OR i.category = 'travel' OR ST_DWithin(o.location, p.location, i.max_distance_km * 1000.0)
			       OR areas_overlap(o.area_label, o.wide_area, p.area_label, p.wide_area))
			  AND (EXISTS (SELECT 1 FROM intentions x WHERE x.profile_id = p.id AND x.status = 'active' AND x.category = i.category
			               AND (x.topics && i.topics OR x.topics = '{}' OR i.topics = '{}' OR x.category IN ('learning', 'travel')))
			       OR i.category <> 'dating' AND EXISTS (SELECT 1 FROM memories m WHERE m.profile_id = p.id AND m.visibility = 'shareable'
			               AND split_part(m.key, '.', 2) = ANY (i.topics)))
			ORDER BY i.id`, profile, s.Clock())
		if err != nil {
			return err
		}
		ids, err := pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
		if err != nil {
			return err
		}
		for _, id := range ids {
			if _, err := s.Jobs.InsertTx(ctx, tx, ExploreArgs{IntentionID: id, Only: &profile}, once(0)); err != nil {
				return err
			}
		}
		return nil
	})
}

// once keeps one waiting job per set of arguments.
func once(period time.Duration) *river.InsertOpts {
	states := []rivertype.JobState{rivertype.JobStateAvailable, rivertype.JobStatePending, rivertype.JobStateRunning,
		rivertype.JobStateRetryable, rivertype.JobStateScheduled}
	if period > 0 {
		states = append(states, rivertype.JobStateCompleted)
	}
	return &river.InsertOpts{UniqueOpts: river.UniqueOpts{ByArgs: true, ByPeriod: period, ByState: states}}
}

// A member's chosen frequency only limits unsolicited suggestions.
func period(frequency string, now time.Time) string {
	switch frequency {
	case "daily":
		return now.Format("2006-01-02")
	case "monthly":
		return now.Format("2006-01")
	}
	y, w := now.ISOWeek()
	return fmt.Sprintf("%d-W%02d", y, w)
}

func (s *Service) sweep(ctx context.Context) error {
	now := s.Clock()
	queue := func(sql string, period time.Duration, args func(uuid.UUID) river.JobArgs) error {
		rows, err := s.DB.Query(ctx, sql, now)
		if err != nil {
			return err
		}
		ids, err := pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
		for _, id := range ids {
			if _, e := s.Jobs.Insert(ctx, args(id), once(period)); e != nil {
				err = errors.Join(err, e)
			}
		}
		return err
	}
	return errors.Join(
		s.changes(ctx),
		// Work a pause held back, and questions a human has now decided.
		queue(`SELECT v.id FROM investigations v JOIN agents x ON x.profile_id = v.seeker_id JOIN agents y ON y.profile_id = v.candidate_id
			LEFT JOIN intentions i ON i.id = v.seeker_intention_id LEFT JOIN intentions j ON j.id = v.candidate_intention_id
			WHERE x.paused_at IS NULL AND y.paused_at IS NULL AND (
				v.state = 'open' AND v.updated_at < $1::timestamptz - interval '1 minute'
					AND COALESCE(i.status, 'active') <> 'paused' AND COALESCE(j.status, 'active') <> 'paused'
				OR v.state = 'waiting_approval' AND EXISTS (SELECT 1 FROM disclosure_requests r WHERE r.investigation_id = v.id AND r.kind = 'match'
					AND r.state = 'pending' AND r.created_at <= $1::timestamptz - interval '1 day' AND r.created_at > v.updated_at - interval '1 day')
				OR v.state IN ('waiting_approval', 'ready') AND (
					EXISTS (SELECT 1 FROM disclosure_requests r WHERE r.investigation_id = v.id AND r.state <> 'pending' AND r.decided_at >= v.updated_at)
					OR EXISTS (SELECT 1 FROM investigation_messages m WHERE m.investigation_id = v.id AND m.kind = 'question' AND m.created_at > v.updated_at)))
			ORDER BY v.updated_at LIMIT 200`, 0,
			func(id uuid.UUID) river.JobArgs { return AdvanceArgs{id} }),
		// Invitations whose agents could not talk yet, and those whose check was stopped.
		queue(`SELECT g.id FROM goal_invites g JOIN goal_links l ON l.id = g.link_id
			LEFT JOIN intentions i ON i.id = g.intention_id JOIN intentions j ON j.id = l.intention_id
			WHERE g.state = 'sent' AND g.investigation_id IS NULL AND g.updated_at < $1::timestamptz - interval '1 minute'
			  AND COALESCE(i.status, 'cancelled') NOT IN ('paused', 'needs_input') AND j.status NOT IN ('paused', 'needs_input')
			  AND NOT EXISTS (SELECT 1 FROM agents a WHERE a.profile_id IN (g.profile_id, l.profile_id) AND a.paused_at IS NOT NULL)
			  AND EXISTS (SELECT 1 FROM profiles p WHERE p.id = l.profile_id AND p.discoverable)
			ORDER BY g.updated_at LIMIT 200`, 0,
			func(id uuid.UUID) river.JobArgs { return InviteArgs{id} }),
		// Someone has kept a search waiting for a day. Look at other people as well.
		queue(`SELECT DISTINCT i.id FROM investigations v JOIN intentions i ON i.id = v.seeker_intention_id JOIN agents a ON a.profile_id = i.profile_id
			WHERE v.state = 'waiting_approval' AND v.created_at <= $1::timestamptz - interval '1 day' AND i.status = 'active' AND a.paused_at IS NULL LIMIT 200`, answerTime,
			func(id uuid.UUID) river.JobArgs { return ExploreArgs{IntentionID: id, Background: true} }),
	)
}
