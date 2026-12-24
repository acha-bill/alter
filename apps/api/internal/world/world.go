package world

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"alter/internal/catalog"
	"alter/internal/match"
	"alter/internal/platform"
	"alter/internal/platform/auth"
	"alter/internal/platform/config"
	"alter/internal/platform/db"
	"alter/internal/platform/httpx"
	"alter/internal/profile"
)

// People is the profile package.
type People interface {
	Person(ctx context.Context, q db.Querier, viewer, other uuid.UUID) (profile.Person, error)
}

// Service serves /v1/world.
type Service struct {
	platform.Deps
	cat    *catalog.Catalog
	people People
	walks  island
}

func New(d platform.Deps, cat *catalog.Catalog, people People) *Service {
	return &Service{d, cat, people, newIsland(cat)}
}

func (s *Service) Routes(r httpx.Router) {
	r.Handle("GET /v1/world", httpx.Handle(s.world))
	r.Handle("GET /v1/world/events", httpx.Handle(s.events))
	r.Handle("GET /v1/world/conversations", httpx.Handle(s.conversations))
	r.Handle("GET /v1/world/conversations/{id}/transcript", httpx.Handle(s.transcript))
}

// Entry is the contract's WorldEvent.
type Entry struct {
	Seq       int64             `json:"seq"`
	ID        uuid.UUID         `json:"id"`
	Kind      string            `json:"kind"`
	District  *string           `json:"district"`
	Text      string            `json:"text"`
	Refs      map[string]string `json:"refs"`
	CreatedAt time.Time         `json:"created_at"`
}

func entries(ctx context.Context, q db.Querier, cat *catalog.Catalog, where string, args ...any) ([]Entry, error) {
	rows, err := q.Query(ctx, `SELECT seq, id, kind, district, text, refs, created_at FROM world_events WHERE profile_id = $1 AND `+where, args...)
	if err != nil {
		return nil, err
	}
	out, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (e Entry, err error) {
		var raw []byte
		if err = row.Scan(&e.Seq, &e.ID, &e.Kind, &e.District, &e.Text, &raw, &e.CreatedAt); err != nil {
			return e, err
		}
		if e.District != nil {
			*e.District = cat.DistrictID(*e.District)
		}
		var refs Refs
		if err = json.Unmarshal(raw, &refs); err != nil {
			return e, err
		}
		e.Refs = map[string]string{} // ids only: notes and counts stay behind
		for name, id := range map[string]*uuid.UUID{"intention": refs.Intention, "investigation": refs.Investigation, "discovery": refs.Discovery, "group": refs.Group} {
			if id != nil {
				e.Refs[name] = id.String()
			}
		}
		return e, nil
	})
	if out == nil {
		out = []Entry{}
	}
	return out, err
}

// ForIntention lists the latest events of one of the member's intentions, oldest first.
func ForIntention(ctx context.Context, q db.Querier, cat *catalog.Catalog, me, intention uuid.UUID) ([]Entry, error) {
	return entries(ctx, q, cat, `seq IN (SELECT seq FROM world_events WHERE profile_id = $1 AND refs->>'intention' = $2 ORDER BY seq DESC LIMIT 200) ORDER BY seq`,
		me, intention.String())
}

func (s *Service) events(ctx context.Context, r *http.Request) (any, error) {
	limit, _, err := httpx.Page(r, new(int))
	if err != nil {
		return nil, err
	}
	me := auth.Profile(ctx).ID
	var after int64
	if raw := r.URL.Query().Get("after"); raw != "" {
		if after, err = strconv.ParseInt(raw, 10, 64); err != nil || after < 0 {
			return nil, httpx.Invalid("after must be a number from an earlier event.")
		}
	}
	items, err := entries(ctx, s.DB, s.cat, `seq > $2 ORDER BY seq LIMIT $3`, me, after, limit)
	if err != nil {
		return nil, err
	}
	last := after
	if len(items) > 0 {
		last = items[len(items)-1].Seq
	}
	return map[string]any{"items": items, "last_seq": last}, nil
}

type agent struct {
	ID            uuid.UUID `json:"id"`
	Name          string    `json:"name"`
	AvatarID      string    `json:"avatar_id"`
	PersonalityID string    `json:"personality_id"`
	Accent        string    `json:"accent"`
	Accessory     string    `json:"accessory"`
	HomeTheme     string    `json:"home_theme"`
	Autonomy      string    `json:"autonomy"`
	Paused        bool      `json:"paused"`
}

// look is how another agent appears here. A simulated member is always labelled.
type look struct {
	profile.Look
	TestMember bool `json:"test_member,omitempty"`
}

type activity struct {
	Speaker     *int          `json:"speaker,omitempty"`
	EncounterID *uuid.UUID    `json:"encounter_id,omitempty"`
	Companions  []look        `json:"companions,omitempty"`
	Meetings    int           `json:"meetings,omitempty"`
	Phase       string        `json:"phase,omitempty"`
	State       string        `json:"state"`
	District    *string       `json:"district"`
	Text        string        `json:"text"`
	IntentionID *uuid.UUID    `json:"intention_id"`
	Partner     *look         `json:"partner"`
	Checks      []match.Check `json:"checks"`
}

type neighbour struct {
	ConnectionID uuid.UUID `json:"connection_id"`
	Look         look      `json:"look"`
}

const (
	// AgentHeartbeatTTL allows three missed 20-second worker ticks before
	// the agent drops out of the World count.
	AgentHeartbeatTTL = 75 * time.Second
	// tooFew is the smallest crowd that is counted out loud.
	tooFew = 10
	// lately is how long after a search an agent is shown out exploring, and how
	// long after bringing something back it is shown returning.
	lately = 15 * time.Minute
)

// current serves both the map and the member's private status questions.
// The profile always comes from the authenticated request.
func (s *Service) current(ctx context.Context) (agent, activity, error) {
	me := auth.Profile(ctx)
	var a agent
	err := s.DB.QueryRow(ctx, `SELECT id, name, avatar_id, personality_id, accent, accessory, home_theme, autonomy::text, paused_at IS NOT NULL
		FROM agents WHERE profile_id = $1`, me.ID).Scan(&a.ID, &a.Name, &a.AvatarID, &a.PersonalityID, &a.Accent, &a.Accessory, &a.HomeTheme, &a.Autonomy, &a.Paused)
	if err != nil {
		return a, activity{}, err
	}
	at, err := s.activity(ctx, me.ID, a, me.Timezone)
	return a, at, err
}

// Whereabouts replies only with public landmark names and activity phrases.
// Neither the other agent's name nor a private objective belongs in this answer.
func (s *Service) Whereabouts(ctx context.Context) (string, error) {
	_, at, err := s.current(ctx)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", httpx.Conflict("agent_required", "Create your agent first.")
	}
	if err != nil {
		return "", err
	}
	switch at.State {
	case "paused":
		return "I'm resting at home until you send me out again.", nil
	case "returning":
		return "I'm back home with a discovery for you.", nil
	}
	d, ok := s.cat.District(*at.District)
	if !ok || d.ID == catalog.HomeDistrict {
		return "I'm at home.", nil
	}
	where := landmark(d)
	what := strings.TrimPrefix(d.Activity, "is ")
	switch {
	case len(at.Companions) == 2:
		what = "chatting with two other agents"
	case at.EncounterID != nil:
		what = "talking to another agent"
	case at.State == "investigating":
		what = "checking a possible introduction"
	case at.State == "waiting":
		what = "waiting for an answer from another agent"
	case at.IntentionID != nil:
		what = "working on your search"
	}
	return "I'm " + where + ", " + what + ".", nil
}

func landmark(d catalog.District) string {
	where := "at the " + d.Name
	switch d.ID {
	case "plaza", "park":
		where = "in " + d.Name
	case "residential", "garden":
		where = "in the " + d.Name
	case "trail", "pier", "boardwalk", "beach":
		where = "on the " + d.Name
	}
	return where
}

func (s *Service) world(ctx context.Context, _ *http.Request) (any, error) {
	me := auth.Profile(ctx).ID
	var out struct {
		Agent      agent       `json:"agent"`
		Activity   activity    `json:"activity"`
		Neighbours []neighbour `json:"neighbours"`
		Walkers    []walker    `json:"walkers"`
		Totals     struct {
			ExploringNow *int `json:"exploring_now"`
			OnlineNow    *int `json:"online_now"`
			TestOnline   *int `json:"test_online,omitempty"`
			CohortOnline *int `json:"cohort_online,omitempty"`
		} `json:"totals"`
		LastSeq int64   `json:"last_seq"`
		Model   *string `json:"model"`
	}
	if s.Config.OpenAI.APIKey != "" {
		out.Model = &s.Config.OpenAI.Model
	}
	var err error
	out.Agent, out.Activity, err = s.current(ctx)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, httpx.NotFound("Create your agent first.")
	}
	if err != nil {
		return nil, err
	}
	if out.Neighbours, err = s.neighbours(ctx, me); err != nil {
		return nil, err
	}
	var n int
	// Dating is left out of the count, and small counts are not shown at all.
	if err := s.DB.QueryRow(ctx, `SELECT count(DISTINCT i.profile_id) FROM intentions i JOIN profiles p ON p.id = i.profile_id JOIN agents a ON a.profile_id = p.id
		WHERE i.status = 'active' AND i.last_explored_at > $1 AND i.category <> 'dating' AND a.paused_at IS NULL
		  AND p.deleted_at IS NULL AND p.suspended_at IS NULL AND p.discoverable AND NOT is_blocked($2,p.id)
		  AND (CASE WHEN $3::bool THEN p.email NOT LIKE 'e2e-%@alter.test' ELSE NOT p.synthetic END)`,
		s.Clock().Add(-24*time.Hour), me, s.Config.Env == config.Development).Scan(&n); err != nil {
		return nil, err
	}
	if n >= tooFew {
		out.Totals.ExploringNow = &n
	}
	// Each agent has one worker heartbeat, regardless of connected devices.
	// Check eligibility again so a pause or block takes effect immediately.
	now := s.Clock()
	var online, testOnline, cohortOnline int
	if err := s.DB.QueryRow(ctx, `SELECT count(*) FILTER (WHERE NOT p.synthetic), count(*) FILTER (WHERE p.synthetic), count(*) FILTER (WHERE p.test_cohort IS NOT NULL)
		FROM agent_runtime r JOIN agents a ON a.id = r.agent_id JOIN profiles p ON p.id = a.profile_id
		WHERE r.last_tick > $1 AND p.onboarding_step = 'done' AND p.discoverable
		  AND p.suspended_at IS NULL AND p.deleted_at IS NULL AND a.paused_at IS NULL
		  AND NOT is_blocked($2, p.id)`, now.Add(-AgentHeartbeatTTL), me).Scan(&online, &testOnline, &cohortOnline); err != nil {
		return nil, err
	}
	if s.Config.Env == config.Development {
		online += testOnline
		out.Totals.TestOnline = &testOnline
		out.Totals.CohortOnline = &cohortOnline
	}
	if online >= tooFew || s.Config.Env == config.Development {
		out.Totals.OnlineNow = &online
		if out.Walkers, err = s.walkers(ctx, me, now); err != nil {
			return nil, err
		}
	} else {
		out.Walkers = []walker{}
	}
	err = s.DB.QueryRow(ctx, `SELECT COALESCE(max(seq), 0) FROM world_events WHERE profile_id = $1`, me).Scan(&out.LastSeq)
	return out, err
}

// activity is where the agent is, worked out from what is really under way.
func (s *Service) activity(ctx context.Context, me uuid.UUID, a agent, zone string) (activity, error) {
	name := a.Name
	home := "home"
	at := activity{State: "home", District: &home, Text: name + " is at home.", Checks: []match.Check{}}
	if a.Paused {
		at.State, at.Text = "paused", name+" is resting. Nothing is being looked for until you resume."
		return at, nil
	}
	live, err := s.encounters(ctx, s.DB, me, s.Clock(), nil)
	if err != nil {
		return at, err
	}
	if len(live) != 0 {
		return live[0].activity(name), nil
	}
	now := s.Clock()
	var other uuid.UUID
	var state, category, objective string
	var raw []byte
	err = s.DB.QueryRow(ctx, `SELECT v.candidate_id, v.state, v.category, v.seeker_intention_id, v.checks, COALESCE(i.objective, '')
		FROM investigations v LEFT JOIN intentions i ON i.id = v.seeker_intention_id AND i.profile_id = $1
		WHERE v.seeker_id = $1 AND v.state IN ('open', 'waiting_approval') AND NOT is_blocked(v.seeker_id, v.candidate_id)
		AND (v.kind = 'serendipitous' OR (i.status = 'active' AND (i.expires_at IS NULL OR i.expires_at > $2)))
		ORDER BY (v.state = 'open') DESC, v.updated_at DESC, v.id LIMIT 1`, me, now).
		Scan(&other, &state, &category, &at.IntentionID, &raw, &objective)
	if err == nil {
		district := s.cat.Destination(category, objective)
		at.State, at.District, at.Text = "investigating", &district, name+" is checking a possible introduction."
		if state == "waiting_approval" {
			at.State, at.Text = "waiting", name+" is waiting for an answer."
		}
		var all []match.Check
		if err := json.Unmarshal(raw, &all); err != nil {
			return at, err
		}
		for _, c := range all {
			if c.For == "" || c.For == "seeker" {
				c.For = ""
				at.Checks = append(at.Checks, c)
			}
		}
		p, err := s.people.Person(ctx, s.DB, me, other)
		if err == nil {
			at.Partner = &look{p.Agent, p.TestMember}
		} else if !errors.Is(err, profile.ErrNoPerson) {
			return at, err
		}
		return at, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return at, err
	}
	since := now.Add(-lately)
	err = s.DB.QueryRow(ctx, `SELECT intention_id FROM discoveries WHERE profile_id = $1 AND status = 'new' AND created_at > $2
		ORDER BY created_at DESC, id LIMIT 1`, me, since).Scan(&at.IntentionID)
	if err == nil {
		at.State, at.Text = "returning", name+" is back with someone to tell you about."
		return at, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return at, err
	}
	var id uuid.UUID
	var started time.Time
	var autonomy string
	err = s.DB.QueryRow(ctx, `SELECT id, category, objective, GREATEST(last_explored_at, activated_at) AS started, COALESCE(autonomy::text, $4)
		FROM intentions WHERE profile_id = $1 AND status = 'active' AND (expires_at IS NULL OR expires_at > $3)
		AND GREATEST(last_explored_at, activated_at) > $2 ORDER BY started DESC, id LIMIT 1`, me, since, now, a.Autonomy).
		Scan(&id, &category, &objective, &started, &autonomy)
	if err == nil {
		district := s.cat.Destination(category, objective)
		if departure, ok := strollStart(autonomy, started, now, category); ok {
			return s.walks.visit(a, departure, zone, district), nil
		}
		at.State, at.District, at.IntentionID, at.Text = "exploring", &district, &id, name+" is looking around for “"+objective+"”."
		return at, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return at, err
	}
	return s.walks.visit(a, now, zone, ""), nil
}

func (s *Service) neighbours(ctx context.Context, me uuid.UUID) ([]neighbour, error) {
	// Apply Person's visibility checks before limiting the map. Only the
	// agent's public appearance is needed, never profile details or photos.
	rows, err := s.DB.Query(ctx, `SELECT c.id, COALESCE(a.name, 'Agent'), COALESCE(a.avatar_id, 'moss'),
			COALESCE(a.accent, 'default'), COALESCE(a.accessory, 'none'), p.synthetic
		FROM connections c JOIN profiles p ON p.id = CASE WHEN c.a_id = $1 THEN c.b_id ELSE c.a_id END
		LEFT JOIN agents a ON a.profile_id = p.id
		WHERE $1 IN (c.a_id, c.b_id) AND c.ended_at IS NULL
		  AND p.deleted_at IS NULL AND p.suspended_at IS NULL AND NOT is_blocked($1, p.id)
		ORDER BY c.created_at DESC, c.id LIMIT 60`, me)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (n neighbour, err error) {
		err = row.Scan(&n.ConnectionID, &n.Look.Name, &n.Look.AvatarID, &n.Look.Accent, &n.Look.Accessory, &n.Look.TestMember)
		return n, err
	})
}
