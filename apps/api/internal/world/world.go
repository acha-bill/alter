package world

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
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
}

func New(d platform.Deps, cat *catalog.Catalog, people People) *Service {
	return &Service{d, cat, people}
}

func (s *Service) Routes(r httpx.Router) {
	r.Handle("GET /v1/world", httpx.Handle(s.world))
	r.Handle("GET /v1/world/events", httpx.Handle(s.events))
	r.Handle("GET /v1/world/conversations", httpx.Handle(s.conversations))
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

func entries(ctx context.Context, q db.Querier, where string, args ...any) ([]Entry, error) {
	rows, err := q.Query(ctx, `SELECT seq, id, kind, district, text, refs, created_at FROM world_events WHERE profile_id = $1 AND `+where, args...)
	if err != nil {
		return nil, err
	}
	out, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (e Entry, err error) {
		var raw []byte
		if err = row.Scan(&e.Seq, &e.ID, &e.Kind, &e.District, &e.Text, &raw, &e.CreatedAt); err != nil {
			return e, err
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
func ForIntention(ctx context.Context, q db.Querier, me, intention uuid.UUID) ([]Entry, error) {
	return entries(ctx, q, `seq IN (SELECT seq FROM world_events WHERE profile_id = $1 AND refs->>'intention' = $2 ORDER BY seq DESC LIMIT 200) ORDER BY seq`,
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
	items, err := entries(ctx, s.DB, `seq > $2 ORDER BY seq LIMIT $3`, me, after, limit)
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
	// tooFew is the smallest crowd that is counted out loud.
	tooFew = 10
	// lately is how long after a search an agent is shown out exploring, and how
	// long after bringing something back it is shown returning.
	lately = 15 * time.Minute
)

func (s *Service) world(ctx context.Context, _ *http.Request) (any, error) {
	me := auth.Profile(ctx).ID
	var out struct {
		Agent      agent       `json:"agent"`
		Activity   activity    `json:"activity"`
		Neighbours []neighbour `json:"neighbours"`
		Totals     struct {
			ExploringNow *int `json:"exploring_now"`
			OnlineNow    *int `json:"online_now"`
			TestOnline   *int `json:"test_online,omitempty"`
		} `json:"totals"`
		LastSeq int64   `json:"last_seq"`
		Model   *string `json:"model"`
	}
	if s.Config.OpenAI.APIKey != "" {
		out.Model = &s.Config.OpenAI.Model
	}
	a := &out.Agent
	err := s.DB.QueryRow(ctx, `SELECT id, name, avatar_id, personality_id, accent, accessory, home_theme, autonomy::text, paused_at IS NOT NULL
		FROM agents WHERE profile_id = $1`, me).Scan(&a.ID, &a.Name, &a.AvatarID, &a.PersonalityID, &a.Accent, &a.Accessory, &a.HomeTheme, &a.Autonomy, &a.Paused)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, httpx.NotFound("Create your agent first.")
	}
	if err != nil {
		return nil, err
	}
	if out.Activity, err = s.activity(ctx, me, a.Name, a.Paused); err != nil {
		return nil, err
	}
	if out.Neighbours, err = s.neighbours(ctx, me); err != nil {
		return nil, err
	}
	var n int
	// Dating is left out of the count, and small counts are not shown at all.
	if err := s.DB.QueryRow(ctx, `SELECT count(DISTINCT i.profile_id) FROM intentions i JOIN profiles p ON p.id = i.profile_id JOIN agents a ON a.profile_id = p.id
		WHERE i.status = 'active' AND i.last_explored_at > $1 AND i.category <> 'dating' AND a.paused_at IS NULL
		  AND NOT p.synthetic AND p.deleted_at IS NULL AND p.suspended_at IS NULL`, s.Clock().Add(-24*time.Hour)).Scan(&n); err != nil {
		return nil, err
	}
	if n >= tooFew {
		out.Totals.ExploringNow = &n
	}
	// A profile can be connected on several devices. Count eligible agents
	// across all servers, regardless of which neighbours the map can show.
	var online, testOnline int
	if err := s.DB.QueryRow(ctx, `SELECT count(DISTINCT r.profile_id) FILTER (WHERE NOT p.synthetic),
			count(DISTINCT r.profile_id) FILTER (WHERE p.synthetic)
		FROM realtime_presence r JOIN profiles p ON p.id = r.profile_id JOIN agents a ON a.profile_id = p.id
		WHERE r.expires_at > $1 AND p.onboarding_step = 'done' AND p.discoverable
		  AND p.suspended_at IS NULL AND p.deleted_at IS NULL AND a.paused_at IS NULL
		  AND NOT is_blocked($2, p.id)`, s.Clock(), me).Scan(&online, &testOnline); err != nil {
		return nil, err
	}
	if online >= tooFew || s.Config.Env == config.Development {
		out.Totals.OnlineNow = &online
	}
	if s.Config.Env == config.Development {
		out.Totals.TestOnline = &testOnline
	}
	err = s.DB.QueryRow(ctx, `SELECT COALESCE(max(seq), 0) FROM world_events WHERE profile_id = $1`, me).Scan(&out.LastSeq)
	return out, err
}

// activity is where the agent is, worked out from what is really under way.
func (s *Service) activity(ctx context.Context, me uuid.UUID, name string, paused bool) (activity, error) {
	home := "home"
	at := activity{State: "home", District: &home, Text: name + " is at home.", Checks: []match.Check{}}
	if paused {
		at.State, at.Text = "paused", name+" is resting. Nothing is being looked for until you resume."
		return at, nil
	}
	// The member's own screen may show the real place, dating included.
	place := func(category string) *string {
		if c, ok := s.cat.Category(category); ok {
			return &c.DistrictID
		}
		return &home
	}
	var other uuid.UUID
	var state, category string
	var raw []byte
	err := s.DB.QueryRow(ctx, `SELECT candidate_id, state, category, seeker_intention_id, checks FROM investigations
		WHERE seeker_id = $1 AND state IN ('open', 'waiting_approval') AND NOT is_blocked(seeker_id, candidate_id)
		ORDER BY (state = 'open') DESC, updated_at DESC, id LIMIT 1`, me).Scan(&other, &state, &category, &at.IntentionID, &raw)
	if err == nil {
		at.State, at.District, at.Text = "investigating", place(category), name+" is talking to another agent."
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
	since := s.Clock().Add(-lately)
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
	var objective string
	err = s.DB.QueryRow(ctx, `SELECT id, category, objective FROM intentions WHERE profile_id = $1 AND status = 'active'
		AND GREATEST(last_explored_at, activated_at) > $2 ORDER BY GREATEST(last_explored_at, activated_at) DESC, id LIMIT 1`, me, since).
		Scan(&id, &category, &objective)
	if err == nil {
		at.State, at.District, at.IntentionID, at.Text = "exploring", place(category), &id, name+" is looking around for “"+objective+"”."
		return at, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return at, err
	}
	return at, nil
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
