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

	"alter/internal/entitlement"
	"alter/internal/match"
	"alter/internal/platform/db"
	"alter/internal/world"
)

const (
	// atOnce is how many people one intention may have in play: being checked, or
	// waiting for the member to look. Quality comes before volume.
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
		var due *time.Time
		err := tx.QueryRow(ctx, `SELECT next_explore_at FROM intentions WHERE id = $1 FOR NO KEY UPDATE`, in.IntentionID).Scan(&due)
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
		if in.Scheduled && (due == nil || due.After(now)) {
			return nil // another run did it
		}
		ok, err := s.maySearch(ctx, tx, w.ProfileID, w.Category)
		if err != nil || !ok {
			return err
		}
		every, err := s.plans.ExploreEvery(ctx, tx, w.ProfileID)
		if err != nil {
			return err
		}
		next := now.Add(every)
		if in.Scheduled {
			err := s.plans.Consume(ctx, tx, w.ProfileID, entitlement.Exploration, fmt.Sprintf("%s/%d", w.ID, due.Unix()))
			if entitlement.LimitReached(err) {
				_, err = tx.Exec(ctx, `UPDATE intentions SET next_explore_at = $2 WHERE id = $1`, w.ID, now.Add(24*time.Hour))
				return err
			}
			if err != nil {
				return err
			}
		}

		var busy int
		if err := tx.QueryRow(ctx, `SELECT
			(SELECT count(*) FROM investigations WHERE seeker_intention_id = $1 AND state IN ('open', 'waiting_approval')) +
			(SELECT count(*) FROM discoveries WHERE intention_id = $1 AND direction = 'outgoing' AND status IN ('new', 'seen', 'investigating'))`,
			w.ID).Scan(&busy); err != nil {
			return err
		}
		room := atOnce - busy
		if room <= 0 {
			if in.Only == nil {
				_, err = tx.Exec(ctx, `UPDATE intentions SET next_explore_at = $2 WHERE id = $1`, w.ID, next)
			}
			return err
		}

		left, err := s.plans.Allowance(ctx, tx, w.ProfileID, entitlement.ProactiveDiscovery)
		if err != nil {
			return err
		}
		if left.Limit != nil {
			var going int
			if err := tx.QueryRow(ctx, `SELECT count(*) FROM investigations WHERE seeker_id = $1 AND state IN ('open', 'waiting_approval')`,
				w.ProfileID).Scan(&going); err != nil {
				return err
			}
			room = min(room, *left.Limit-left.Used-going)
			if room <= 0 {
				if in.Only != nil || left.Used < *left.Limit {
					return nil // the ones in progress may still fall through
				}
				note, none := usedUp(left), 0
				if err := world.Record(ctx, tx, w.ProfileID, world.Event{Kind: world.SearchFinished, District: "home",
					Refs: world.Refs{Intention: &w.ID, Note: note, Considered: &none}, Text: note,
					Dedupe: fmt.Sprintf("explore/%s/%d/finish", w.ID, run)}); err != nil {
					return err
				}
				if left.ResetsAt != nil && left.ResetsAt.After(next) {
					next = *left.ResetsAt
				}
				_, err = tx.Exec(ctx, `UPDATE intentions SET next_explore_at = $2 WHERE id = $1`, w.ID, next)
				return err
			}
		}

		list, considered, err := s.search(ctx, tx, w, in.Only)
		if err != nil {
			return err
		}
		if in.Only != nil && len(list) == 0 {
			return nil // nothing happened that is worth telling
		}
		district, refs := s.cat.Destination(w.Category, w.Objective), world.Refs{Intention: &w.ID}
		if err := world.Record(ctx, tx, w.ProfileID, world.Event{Kind: world.SearchStarted, District: district, Refs: refs,
			Text: "Looking for “" + w.Objective + "”.", Dedupe: fmt.Sprintf("explore/%s/%d/start", w.ID, run)}); err != nil {
			return err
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
			started++
			if err := world.Record(ctx, tx, w.ProfileID, world.Event{Kind: world.CandidateFound, District: district,
				Refs: world.Refs{Intention: &w.ID, Investigation: &id}, Text: "Found someone worth asking about.",
				Dedupe: "investigation/" + id.String() + "/found"}); err != nil {
				return err
			}
		}
		note := ""
		if started == 0 {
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
				Text: "Finished looking. Now checking the details with " + people(started) + ".", Dedupe: fmt.Sprintf("explore/%s/%d/finish", w.ID, run)}); err != nil {
				return err
			}
		}
		if in.Only != nil {
			return nil // hearing about one newcomer does not replace the next search
		}
		_, err = tx.Exec(ctx, `UPDATE intentions SET last_explored_at = $2, next_explore_at = $3 WHERE id = $1`, w.ID, now, next)
		return err
	})
}

func usedUp(a entitlement.Allowance) string {
	s := fmt.Sprintf("I've brought you the %d introductions your plan includes this month.", *a.Limit)
	if a.ResetsAt != nil {
		s += " I'll look again on " + a.ResetsAt.Format("2 January") + "."
	}
	return s + " Other people's agents can still reach you."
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
			AND ($2 <> 'dating' OR (p.dating_opt_in_at IS NOT NULL AND p.email_verified_at IS NOT NULL))
		FROM profiles p JOIN agents a ON a.profile_id = p.id WHERE p.id = $1 FOR KEY SHARE OF p FOR SHARE OF a`, profile, category).Scan(&ok)
	if missing(err) {
		return false, nil
	}
	return ok, err
}

// search returns everyone who fits both ways, best first, and how many people
// were compared.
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
	return s.matcher.Compare(category, a, b, metres), nil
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
		OR EXISTS(SELECT 1 FROM agents WHERE profile_id IN ($1,$2) AND paused_at IS NOT NULL)`, seeker, candidate).Scan(&busy); err != nil || busy {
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
	switch {
	case y.NoPlace && !w.RemoteOK:
		return "I don't know roughly where you are, so I can't check distance. Add your area in your profile, or allow meeting online.", nil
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
			autonomy                          string
			ok                                bool
		}
		err := tx.QueryRow(ctx, `SELECT COALESCE(c.serendipity_categories, '{}'), COALESCE(c.excluded_categories, '{}'), COALESCE(c.excluded_topics, '{}'),
				COALESCE(c.max_distance_km, 25), a.autonomy::text, p.suspended_at IS NULL AND p.deleted_at IS NULL AND p.discoverable
				AND a.paused_at IS NULL AND a.autonomy <> 'selective' AND COALESCE(c.serendipity_enabled, true)
			FROM profiles p JOIN agents a ON a.profile_id = p.id LEFT JOIN discovery_controls c ON c.profile_id = p.id
			WHERE p.id = $1 FOR KEY SHARE OF p FOR UPDATE OF a`, in.ProfileID).
			Scan(&c.allowed, &c.excluded, &c.excludedTopics, &c.km, &c.autonomy, &c.ok)
		if missing(err) || err == nil && !c.ok {
			return nil
		}
		if err != nil {
			return err
		}
		left, err := s.plans.Allowance(ctx, tx, in.ProfileID, entitlement.ProactiveDiscovery)
		if err != nil {
			return err
		}
		if left.Limit != nil && left.Used >= *left.Limit {
			return nil
		}
		if waiting, err := s.suggested(ctx, tx, in.ProfileID, in.Period); err != nil || waiting {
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
				if p.Category == "" {
					continue
				}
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
		// Pick a setting for this real, scheduled search using only the
		// owner's eligible topics. An unseen candidate never selects it.
		district := "plaza"
		if category := s.sharedCategory(ctx, topics, c.allowed, c.excluded); category != "" {
			district = s.cat.Destination(category, strings.Join(topics, " "))
		}
		if err := world.Record(ctx, tx, in.ProfileID, world.Event{Kind: world.SearchStarted, District: district,
			Text: "Looked around for something you might not expect.", Dedupe: "wander/" + in.Period}); err != nil {
			return err
		}
		for _, u := range list {
			id, err := s.open(ctx, tx, "serendipitous", u.Category, in.ProfileID, u.ID, nil, u.WantID, u.res)
			if err != nil {
				return err
			}
			if id != uuid.Nil {
				return nil // one surprise at a time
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

// newcomer lets a few running searches consider somebody who just joined.
func (s *Service) newcomer(ctx context.Context, profile uuid.UUID) error {
	return db.Tx(ctx, s.DB, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `
			SELECT i.id FROM intentions i JOIN profiles o ON o.id = i.profile_id JOIN agents a ON a.profile_id = o.id
			JOIN profiles p ON p.id = $1 JOIN agents newcomer ON newcomer.profile_id = p.id
			WHERE p.discoverable AND p.suspended_at IS NULL AND p.deleted_at IS NULL AND newcomer.paused_at IS NULL AND o.id <> p.id AND i.status = 'active' AND (i.expires_at IS NULL OR i.expires_at > $2)
			  AND a.paused_at IS NULL AND o.suspended_at IS NULL AND o.deleted_at IS NULL AND (NOT (o.synthetic AND p.synthetic) OR o.test_cohort=p.test_cohort)
			  AND (i.remote_ok OR i.category = 'travel' OR ST_DWithin(o.location, p.location, i.max_distance_km * 1000.0))
			  AND (EXISTS (SELECT 1 FROM intentions x WHERE x.profile_id = p.id AND x.status = 'active' AND x.category = i.category
			               AND (x.topics && i.topics OR x.topics = '{}' OR i.topics = '{}' OR x.category IN ('learning', 'travel')))
			       OR i.category <> 'dating' AND EXISTS (SELECT 1 FROM memories m WHERE m.profile_id = p.id AND m.visibility = 'shareable'
			               AND split_part(m.key, '.', 2) = ANY (i.topics)))
			ORDER BY ST_Distance(o.location, p.location) NULLS LAST, i.id LIMIT 5`, profile, s.Clock())
		if err != nil {
			return err
		}
		ids, err := pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
		if err != nil {
			return err
		}
		for _, id := range ids {
			if _, err := s.Jobs.InsertTx(ctx, tx, ExploreArgs{IntentionID: id, Only: &profile}, nil); err != nil {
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

// period names the stretch of time that holds one look around.
func period(frequency string, every time.Duration, now time.Time) string {
	if frequency == "daily" && every >= 7*24*time.Hour {
		frequency = "weekly" // background exploration is weekly on the free plan
	}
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
		queue(`SELECT i.id FROM intentions i JOIN agents a ON a.profile_id = i.profile_id
			JOIN profiles p ON p.id = i.profile_id
			WHERE i.status = 'active' AND i.next_explore_at <= $1 AND a.paused_at IS NULL
			  AND (i.expires_at IS NULL OR i.expires_at > $1) AND p.deleted_at IS NULL AND p.suspended_at IS NULL
			ORDER BY i.next_explore_at LIMIT 200`, 0,
			func(id uuid.UUID) river.JobArgs { return ExploreArgs{IntentionID: id, Scheduled: true} }),
		// Work a pause held back, and questions a human has now decided.
		queue(`SELECT v.id FROM investigations v JOIN agents x ON x.profile_id = v.seeker_id JOIN agents y ON y.profile_id = v.candidate_id
			LEFT JOIN intentions i ON i.id = v.seeker_intention_id LEFT JOIN intentions j ON j.id = v.candidate_intention_id
			WHERE x.paused_at IS NULL AND y.paused_at IS NULL AND (
				v.state = 'open' AND v.updated_at < $1::timestamptz - interval '1 minute'
					AND COALESCE(i.status, 'active') <> 'paused' AND COALESCE(j.status, 'active') <> 'paused'
				OR v.state IN ('waiting_approval', 'ready') AND (
					EXISTS (SELECT 1 FROM disclosure_requests r WHERE r.investigation_id = v.id AND r.state <> 'pending' AND r.decided_at >= v.updated_at)
					OR EXISTS (SELECT 1 FROM investigation_messages m WHERE m.investigation_id = v.id AND m.kind = 'question' AND m.created_at > v.updated_at)))
			ORDER BY v.updated_at LIMIT 200`, 0,
			func(id uuid.UUID) river.JobArgs { return AdvanceArgs{id} }),
		queue(`SELECT p.id FROM profiles p JOIN agents a ON a.profile_id = p.id WHERE p.onboarding_step = 'done' AND p.discoverable
			AND p.created_at > $1::timestamptz - interval '3 days' AND p.suspended_at IS NULL AND p.deleted_at IS NULL AND a.paused_at IS NULL
			AND (NOT p.synthetic OR p.test_cohort IS NOT NULL) ORDER BY random() LIMIT 200`, 24*time.Hour,
			func(id uuid.UUID) river.JobArgs { return NewcomerArgs{id} }),
		s.queueWanderers(ctx, now),
	)
}

func (s *Service) queueWanderers(ctx context.Context, now time.Time) error {
	// A member's last browser visit must never determine whether their
	// agent gets a turn. Check every eligible agent, skipping those that
	// already searched this period. Only daily schedules depend on plan.
	rows, err := s.DB.Query(ctx, `SELECT p.id, COALESCE(c.frequency, 'weekly'),
			ARRAY(SELECT substr(e.dedupe_key, 8) FROM world_events e WHERE e.profile_id = p.id AND e.dedupe_key LIKE 'wander/%' ORDER BY e.seq DESC LIMIT 1)
		FROM profiles p JOIN agents a ON a.profile_id = p.id LEFT JOIN discovery_controls c ON c.profile_id = p.id
		WHERE p.onboarding_step = 'done' AND p.discoverable AND p.suspended_at IS NULL AND p.deleted_at IS NULL AND (NOT p.synthetic OR p.test_cohort IS NOT NULL)
		  AND a.paused_at IS NULL AND a.autonomy <> 'selective' AND COALESCE(c.serendipity_enabled, true)
		  AND EXISTS (SELECT 1 FROM memories m WHERE m.profile_id = p.id AND m.visibility = 'shareable' AND m.category IN ('interests', 'background', 'objectives', 'experiences'))
		ORDER BY p.id`)
	if err != nil {
		return err
	}
	type due struct {
		ID        uuid.UUID
		Frequency string
		Last      []string
	}
	list, err := pgx.CollectRows(rows, pgx.RowToStructByPos[due])
	if err != nil {
		return err
	}
	for _, d := range list {
		p := period(d.Frequency, 0, now)
		if d.Frequency == "daily" {
			every, err := s.plans.ExploreEvery(ctx, s.DB, d.ID)
			if err != nil {
				return err
			}
			p = period(d.Frequency, every, now)
		}
		if slices.Contains(d.Last, p) {
			continue
		}
		if _, err := s.Jobs.Insert(ctx, WanderArgs{d.ID, p}, once(24*time.Hour)); err != nil {
			return err
		}
	}
	return nil
}
