package match

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"alter/internal/platform/db"
)

// Closed reasons that matter for asking the same pair again.
const (
	// Stopped means the search ended before anyone was shown anything.
	Stopped = "stopped"
	// NotGoingAhead is the only thing either side learns about any other ending.
	NotGoingAhead = "not_going_ahead"
)

// Candidate is a person the search may compare.
type Candidate struct {
	ID     uuid.UUID
	WantID *uuid.UUID // nil when they did not ask for this category
	Metres *float64   // nil unless both chose a city
}

// overlap is true when one of them chose a province or country that includes the
// other's place. There is no distance to measure then.
const overlap = `areas_overlap(p.area_label, p.wide_area, s.area_label, s.wide_area)`

// eligible is every rule that needs no judgement, for a candidate p, their agent
// ag and controls dc, and the searching member s with controls sc. Parameters:
// @me, @category, @topics, @now, @only.
//
// Nobody has more than five unanswered introductions waiting, or match questions from
// more than five people, however popular. People they invited with a link are the
// exception: see Invited.
//
// Plan is absent on purpose. So is any memory text: the one use of memories below
// is a yes or no on the topic key of facts the owner lets agents use, and nothing
// is told to anyone until memory.Cleared has been asked.
//
// It goes with approachable, which has to look things up person by person.
const eligible = `
	p.id <> @me
	AND (@only::uuid IS NULL OR p.id = @only)
	AND p.discoverable AND p.suspended_at IS NULL AND p.deleted_at IS NULL AND ag.paused_at IS NULL
	AND p.onboarding_step IN ('intention', 'done')
	AND (p.email NOT LIKE 'e2e-%@alter.test' OR s.email LIKE 'e2e-%@alter.test')
	AND (NOT (p.synthetic AND s.synthetic) OR p.test_cohort = s.test_cohort)
	AND NOT @category = ANY (COALESCE(dc.excluded_categories, '{}'))
	AND NOT @category = ANY (COALESCE(sc.excluded_categories, '{}'))
	AND NOT COALESCE(dc.excluded_topics, '{}') && @topics::text[]
	AND (@category <> 'dating' OR (p.email_verified_at IS NOT NULL AND s.email_verified_at IS NOT NULL))
	AND p.id NOT IN (
		SELECT CASE WHEN v.seeker_id = @me THEN v.candidate_id ELSE v.seeker_id END FROM investigations v
		WHERE (v.seeker_id = @me OR v.candidate_id = @me)
		  AND (v.state IN ('open', 'waiting_approval', 'ready')
		       OR v.closed_reason = 'contact_ended'
		       OR (v.category = @category AND v.state = 'closed' AND v.closed_reason IS DISTINCT FROM 'stopped')
		       OR (v.category = @category AND v.state = 'rejected' AND v.updated_at > @now::timestamptz - interval '30 days')))
	AND p.id NOT IN (
		SELECT CASE WHEN c.a_id = @me THEN c.b_id ELSE c.a_id END FROM connections c WHERE c.a_id = @me OR c.b_id = @me)`

// approachable are the rules that cost a lookup for each person p. Apply them last, to the
// few people everything else leaves. Among 10,000 members they took most of a search.
const approachable = `
	NOT is_blocked(@me, p.id)` + waitingCaps

const waitingCaps = `
	AND (SELECT count(*) FROM discoveries d WHERE d.profile_id = p.id AND d.direction = 'incoming' AND d.status IN ('new', 'seen')) < 5
	AND (SELECT count(DISTINCT r.investigation_id) FROM disclosure_requests r WHERE r.owner_id = p.id AND r.kind = 'match' AND r.state = 'pending') < 5`

const people = `
	FROM profiles s LEFT JOIN discovery_controls sc ON sc.profile_id = s.id, `

// knownTopic is true when an agent may use a fact about one of the topics.
const knownTopic = `EXISTS (SELECT 1 FROM memories m WHERE m.profile_id = p.id AND m.visibility IN ('shareable', 'ask', 'matching')
	AND split_part(m.key, '.', 2) = ANY (@topics::text[]))`

const languages = `(@category = 'learning' OR p.languages = '{}' OR s.languages = '{}' OR p.languages && s.languages)`

// counterparts have an active intention in the same category.
const counterparts = `WITH likely AS MATERIALIZED (
	SELECT p.id, i.id AS want_id, ST_Distance(p.location, s.location) AS metres,
	       cardinality(ARRAY(SELECT unnest(i.topics) INTERSECT SELECT unnest(@topics::text[]))) AS shared` + people + `
	intentions i JOIN profiles p ON p.id = i.profile_id JOIN agents ag ON ag.profile_id = p.id
	LEFT JOIN discovery_controls dc ON dc.profile_id = p.id
	WHERE s.id = @me AND i.category = @category AND i.status = 'active' AND (i.expires_at IS NULL OR i.expires_at > @now)
	  AND (@category <> 'dating' OR EXISTS (SELECT 1 FROM intentions mine WHERE mine.id=@want AND mine.profile_id=s.id
	       AND mine.category='dating' AND mine.status='active' AND (mine.expires_at IS NULL OR mine.expires_at>@now)))
	  AND (i.topics && @topics::text[] OR i.topics = '{}' OR cardinality(@topics::text[]) = 0 OR @category IN ('learning', 'travel')
	       OR ` + knownTopic + `)
	  AND NOT COALESCE(sc.excluded_topics, '{}') && i.topics
	  AND NOT i.topics && @excluded::text[]
	  AND (i.availability = '{}' OR cardinality(@slots::text[]) = 0 OR i.availability && @slots::text[])
	  AND (@category IN ('mentorship', 'learning', 'travel', 'creative_collaboration', 'entrepreneurship', 'professional_networking')
	       OR @level IN ('', 'any') OR i.level IS NULL OR i.level IN ('any', @level))
	  AND (@category = 'travel' OR (@remote AND i.remote_ok)
	       OR ST_DWithin(p.location, s.location, LEAST(@km, i.max_distance_km) * 1000.0) OR ` + overlap + `)
	  AND ` + languages + ` AND ` + eligible + `
)
SELECT p.id, p.want_id, p.metres FROM likely p WHERE` + approachable + `
	ORDER BY p.shared DESC, p.metres NULLS LAST, p.want_id LIMIT @limit`

// openTo did not ask, allow unexpected introductions, and have the subject in
// common. A selective agent is never approached this way.
//
// Only the nearest few are wanted, so it goes from the nearest outwards, checks one person
// at a time and stops when it has enough.
const openTo = `WITH near AS MATERIALIZED (
	SELECT p.id, ST_Distance(p.location, s.location) AS metres FROM profiles s, profiles p
	WHERE s.id = @me AND (@only::uuid IS NULL OR p.id = @only) AND ST_DWithin(p.location, s.location, @km * 1000.0)
	UNION
	SELECT p.id, ST_Distance(p.location, s.location) FROM profiles s, profiles p
	WHERE s.id = @me AND (@only::uuid IS NULL OR p.id = @only) AND ((@remote AND p.location IS NULL) OR ` + overlap + `)
)
SELECT n.id, NULL::uuid, n.metres FROM (SELECT id, metres FROM near ORDER BY metres NULLS LAST, id) n, LATERAL (
	SELECT 1` + people + `
	profiles p JOIN agents ag ON ag.profile_id = p.id LEFT JOIN discovery_controls dc ON dc.profile_id = p.id
	WHERE p.id = n.id AND s.id = @me AND @category <> 'dating' AND cardinality(@topics::text[]) > 0
	  AND COALESCE(dc.serendipity_enabled, true) AND ag.autonomy <> 'selective'
	  AND (COALESCE(dc.serendipity_categories, '{}') = '{}' OR @category = ANY (dc.serendipity_categories))
	  AND NOT EXISTS (SELECT 1 FROM intentions i WHERE i.profile_id = p.id AND i.category = @category AND i.status = 'active')
	  AND ((@remote AND p.location IS NULL) OR ST_DWithin(p.location, s.location, LEAST(@km, COALESCE(dc.max_distance_km, 25)) * 1000.0)
	       OR ` + overlap + `)
	  AND ` + knownTopic + ` AND ` + languages + ` AND ` + eligible + ` AND` + approachable + `
	OFFSET 0
) fits
	ORDER BY n.metres NULLS LAST, n.id LIMIT @limit`

// Counterparts lists people with an active intention that may suit w.
func Counterparts(ctx context.Context, q db.Querier, w Want, now time.Time, only *uuid.UUID, limit int) ([]Candidate, error) {
	return candidates(ctx, q, counterparts, w, now, only, limit)
}

// OpenTo lists people who did not ask but may like to hear about w.
func OpenTo(ctx context.Context, q db.Querier, w Want, now time.Time, only *uuid.UUID, limit int) ([]Candidate, error) {
	return candidates(ctx, q, openTo, w, now, only, limit)
}

func candidates(ctx context.Context, q db.Querier, sql string, w Want, now time.Time, only *uuid.UUID, limit int) ([]Candidate, error) {
	rows, err := q.Query(ctx, sql, args(w, now, only, limit))
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[Candidate])
}

func args(w Want, now time.Time, only *uuid.UUID, limit int) pgx.NamedArgs {
	excluded := []string{}
	for _, e := range w.Exclusions {
		if e.Topic != nil && *e.Topic != "" {
			excluded = append(excluded, *e.Topic)
		}
	}
	return pgx.NamedArgs{"me": w.ProfileID, "want": w.ID, "category": w.Category, "topics": list(w.Topics), "excluded": excluded, "slots": list(w.Availability),
		"level": w.Level, "remote": w.RemoteOK, "km": w.MaxDistanceKM, "now": now, "only": only, "limit": limit}
}

func list(xs []string) []string {
	if xs == nil {
		return []string{}
	}
	return xs
}

// Wanderable lists people for an agent looking around without an intention:
// those whose active intention touches one of the topics the member's agent may
// use, and those who share at least two such topics. Dating is never included.
// @allowed limits categories; empty means every category but the sensitive ones.
func Wanderable(ctx context.Context, q db.Querier, me uuid.UUID, topics, allowed, sensitive []string, km int, now time.Time, limit int) ([]Wander, error) {
	rows, err := q.Query(ctx, wanderable, pgx.NamedArgs{"me": me, "topics": list(topics), "allowed": list(allowed), "sensitive": list(sensitive),
		"km": km, "now": now, "only": nil, "limit": limit})
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[Wander])
}

// Wander is a person met without an intention. Category is empty when they have
// no intention either.
type Wander struct {
	Candidate
	Category string
}

var wanderable = `WITH near AS (
	SELECT p.id, ST_Distance(p.location, s.location) AS metres FROM profiles s, profiles p
	WHERE s.id = @me AND ST_DWithin(p.location, s.location, @km * 1000.0) AND (p.languages = '{}' OR s.languages = '{}' OR p.languages && s.languages)
	UNION ALL
	SELECT p.id, NULL FROM profiles s, profiles p
	WHERE s.id = @me AND ` + overlap + ` AND (p.languages = '{}' OR s.languages = '{}' OR p.languages && s.languages)
), found AS (
	SELECT n.id, i.id AS want_id, i.category, n.metres,
	       cardinality(ARRAY(SELECT unnest(i.topics) INTERSECT SELECT unnest(@topics::text[]))) AS shared
	FROM near n JOIN intentions i ON i.profile_id = n.id
	WHERE i.status = 'active' AND (i.expires_at IS NULL OR i.expires_at > @now) AND i.topics && @topics::text[]
	  AND i.category <> 'dating'
	  AND NOT EXISTS (SELECT 1 FROM intentions mine WHERE mine.profile_id=@me AND mine.category=i.category
	      AND mine.status='active' AND (mine.expires_at IS NULL OR mine.expires_at>@now))
	  AND NOT i.category = ANY (@sensitive::text[]) AND (cardinality(@allowed::text[]) = 0 OR i.category = ANY (@allowed::text[]))
	  AND (n.metres IS NULL OR n.metres <= i.max_distance_km * 1000.0)
	UNION ALL
	SELECT n.id, NULL, '', n.metres, k.shared FROM near n
	JOIN agents x ON x.profile_id = n.id LEFT JOIN discovery_controls c ON c.profile_id = n.id
	JOIN LATERAL (SELECT count(DISTINCT split_part(m.key, '.', 2))::int AS shared FROM memories m WHERE m.profile_id = n.id
		AND m.visibility = 'shareable' AND split_part(m.key, '.', 2) = ANY (@topics::text[])) k ON k.shared >= 2
	WHERE COALESCE(c.serendipity_enabled, true) AND x.autonomy <> 'selective'
	  AND (n.metres IS NULL OR n.metres <= COALESCE(c.max_distance_km, 25) * 1000.0)
)
SELECT f.id, f.want_id, f.metres, f.category FROM (SELECT * FROM found ORDER BY shared DESC, metres, id) f, LATERAL (
	SELECT 1` + people + `
	profiles p JOIN agents ag ON ag.profile_id = p.id LEFT JOIN discovery_controls dc ON dc.profile_id = p.id
	WHERE p.id = f.id AND s.id = @me AND ` + wanderEligible + ` AND` + approachable + `
	OFFSET 0
) fits
	ORDER BY f.shared DESC, f.metres, f.id LIMIT @limit`

// The eligibility rules with each row's own category instead of one for all.
var wanderEligible = strings.NewReplacer("@category", "f.category").Replace(eligible)

// Why counts what stood in the way, for an honest note when nobody fits.
type Why struct {
	Same, Far, Busy, Level int
	NoPlace                bool
	Area                   string // the member's own province or country, if they chose one
}

// Obstacles looks at everyone with an active intention in the category and on the
// subject, whatever their distance, times and level.
func Obstacles(ctx context.Context, q db.Querier, w Want, now time.Time) (Why, error) {
	var y Why
	err := q.QueryRow(ctx, `
		SELECT count(*), count(*) FILTER (WHERE far), count(*) FILTER (WHERE busy), count(*) FILTER (WHERE lvl),
		       (SELECT location IS NULL AND wide_area IS NOT TRUE FROM profiles WHERE id = @me),
		       (SELECT CASE WHEN wide_area THEN area_label ELSE '' END FROM profiles WHERE id = @me)
		FROM (SELECT NOT (@remote AND i.remote_ok) AND NOT COALESCE(ST_DWithin(p.location, s.location, @km * 1000.0) OR `+overlap+`, false) AS far,
		       NOT (i.availability = '{}' OR cardinality(@slots::text[]) = 0 OR i.availability && @slots::text[]) AS busy,
		       NOT (@level IN ('', 'any') OR i.level IS NULL OR i.level IN ('any', @level)) AS lvl`+people+`
		      intentions i JOIN profiles p ON p.id = i.profile_id JOIN agents ag ON ag.profile_id = p.id
		      LEFT JOIN discovery_controls dc ON dc.profile_id = p.id
		      WHERE s.id = @me AND i.category = @category AND i.status = 'active' AND NOT i.topics && @excluded::text[]
		        AND (i.topics && @topics::text[] OR cardinality(@topics::text[]) = 0) AND `+eligible+` AND`+approachable+` LIMIT @limit) x`,
		args(w, now, nil, 500)).Scan(&y.Same, &y.Far, &y.Busy, &y.Level, &y.NoPlace, &y.Area)
	return y, err
}

// LoadWant reads an intention for matching. active is false when it may not be
// pursued now.
func LoadWant(ctx context.Context, q db.Querier, id uuid.UUID, now time.Time) (w Want, active bool, err error) {
	var req, pref, excl []byte
	err = q.QueryRow(ctx, `
		SELECT i.id, i.profile_id, i.category, i.objective, i.description, i.mode, i.topics, COALESCE(i.level, ''), i.remote_ok,
		       i.max_distance_km, i.availability, i.requirements, i.preferences, i.exclusions, i.recurrence,
		       COALESCE(i.autonomy, a.autonomy, 'balanced')::text, i.personality_id, i.match_questions,
		       i.status = 'active' AND (i.expires_at IS NULL OR i.expires_at > $2)
		FROM intentions i LEFT JOIN agents a ON a.profile_id = i.profile_id WHERE i.id = $1`, id, now).
		Scan(&w.ID, &w.ProfileID, &w.Category, &w.Objective, &w.Description, &w.Mode, &w.Topics, &w.Level, &w.RemoteOK,
			&w.MaxDistanceKM, &w.Availability, &req, &pref, &excl, &w.Recurrence, &w.Autonomy, &w.PersonalityID, &w.MatchQuestions, &active)
	if err != nil {
		return w, false, err
	}
	return w, active, errors.Join(json.Unmarshal(req, &w.Requirements), json.Unmarshal(pref, &w.Preferences), json.Unmarshal(excl, &w.Exclusions))
}
