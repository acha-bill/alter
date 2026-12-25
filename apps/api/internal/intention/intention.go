// Package intention holds what members ask their agents to look for, from the
// first draft to the end, and the controls on what agents may bring them.
package intention

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/riverqueue/river"

	"alter/internal/catalog"
	"alter/internal/discovery"
	"alter/internal/entitlement"
	"alter/internal/llm"
	"alter/internal/match"
	"alter/internal/platform"
	"alter/internal/platform/auth"
	"alter/internal/platform/db"
	"alter/internal/platform/httpx"
	"alter/internal/platform/jobs"
	"alter/internal/profile"
	"alter/internal/world"
)

// What this package needs from others.
type (
	Network interface {
		Explore(ctx context.Context, tx pgx.Tx, intention uuid.UUID) error
		StopIntention(ctx context.Context, tx pgx.Tx, intention uuid.UUID) error
	}
	Discoveries interface {
		ForIntention(ctx context.Context, me, intention uuid.UUID) ([]discovery.Summary, error)
	}
	Plans interface {
		Consume(ctx context.Context, tx pgx.Tx, profile uuid.UUID, kind, ref string) error
		Allowance(ctx context.Context, q db.Querier, profile uuid.UUID, kind string) (entitlement.Allowance, error)
	}
	Tracker interface {
		Track(ctx context.Context, tx pgx.Tx, profile uuid.UUID, name string, props map[string]any) error
	}
)

type Service struct {
	platform.Deps
	cat    *catalog.Catalog
	engine llm.Engine
	rules  *llm.Rules // screens text without a model
	net    Network
	found  Discoveries
	plans  Plans
	stats  Tracker
}

func New(d platform.Deps, cat *catalog.Catalog, engine llm.Engine, rules *llm.Rules, net Network, found Discoveries, plans Plans, stats Tracker) *Service {
	return &Service{d, cat, engine, rules, net, found, plans, stats}
}

func (s *Service) Routes(r httpx.Router) {
	adult := func(fn httpx.Func) http.Handler { return httpx.Handle(profile.Named(fn)) }
	r.Handle("GET /v1/intentions", httpx.Handle(s.list))
	r.Handle("POST /v1/intentions", adult(s.create))
	r.Handle("POST /v1/intentions/parse", httpx.Limit(httpx.Rate{Count: 30, Per: time.Minute}, adult(s.parse)))
	r.Handle("POST /v1/intentions/questions", httpx.Limit(httpx.Rate{Count: 10, Per: time.Minute}, adult(s.suggestQuestions)))
	r.Handle("POST /v1/world/conversations/{id}/match-answer", adult(s.matchAnswer))
	r.Handle("GET /v1/intentions/{id}", httpx.Handle(s.get))
	r.Handle("PATCH /v1/intentions/{id}", adult(s.update))
	r.Handle("POST /v1/intentions/{id}/{action}", adult(s.act))
	r.Handle("GET /v1/intentions/{id}/history", httpx.Handle(s.history))
	r.Handle("GET /v1/discovery-controls", httpx.Handle(s.controls))
	r.Handle("PUT /v1/discovery-controls", adult(s.saveControls))
}

// ExpireArgs ends intentions whose time is up.
type ExpireArgs struct{}

func (ExpireArgs) Kind() string { return "intention.expire" }

func (s *Service) Workers(w *river.Workers) {
	river.AddWorker(w, river.WorkFunc(func(ctx context.Context, _ *river.Job[ExpireArgs]) error { return s.expire(ctx) }))
}

func (s *Service) Schedules() []*river.PeriodicJob {
	return []*river.PeriodicJob{jobs.Every(time.Minute, ExpireArgs{})}
}

// Progress is what a search has really done so far.
type Progress struct {
	Considered    int    `json:"considered"`
	Investigating int    `json:"investigating"`
	Discoveries   int    `json:"discoveries"`
	Note          string `json:"note"`
}

// Intention is the contract's Intention.
type Intention struct {
	ID             uuid.UUID        `json:"id"`
	PersonalityID  string           `json:"personality_id"`
	MatchQuestions []match.Question `json:"match_questions"`
	Category       string           `json:"category"`
	Objective      string           `json:"objective"`
	District       string           `json:"district"` // where the agent goes for it, shown to its owner only
	Description    string           `json:"description"`
	Mode           string           `json:"mode"`
	GroupSize      *int             `json:"group_size"`
	Topics         []string         `json:"topics"`
	Level          *string          `json:"level"`
	RemoteOK       bool             `json:"remote_ok"`
	MaxDistanceKM  int              `json:"max_distance_km"`
	Availability   []string         `json:"availability"`
	Requirements   []match.Term     `json:"requirements"`
	Preferences    []match.Term     `json:"preferences"`
	Exclusions     []match.Term     `json:"exclusions"`
	Recurrence     string           `json:"recurrence"`
	Autonomy       *string          `json:"autonomy"`
	ExpiresAt      *time.Time       `json:"expires_at"`
	Status         string           `json:"status"`
	StatusReason   *string          `json:"status_reason"`
	LastExploredAt *time.Time       `json:"last_explored_at"`
	Progress       Progress         `json:"progress"`
	CreatedAt      time.Time        `json:"created_at"`
	Shared         bool             `json:"shared"` // a link to it is on
	Invite         *Invite          `json:"invite"` // whose link it answered
}

// Invite says how it went with the person whose shared goal this one answered.
type Invite struct {
	FirstName string     `json:"first_name"`
	State     string     `json:"state"` // saved, talking, introduced or none
	Discovery *uuid.UUID `json:"discovery_id"`
}

var notFound = httpx.NotFound("We could not find that goal.")

const columns = `SELECT i.id, i.category, i.objective, i.description, i.mode, i.group_size, i.topics, i.level, i.remote_ok, i.max_distance_km,
	i.availability, i.requirements, i.preferences, i.exclusions, i.recurrence, i.autonomy::text, i.expires_at, i.status::text,
	i.status_reason, i.last_explored_at, i.created_at, i.personality_id, i.match_questions,
	COALESCE((e.refs->>'considered')::int, 0), COALESCE(e.refs->>'note', ''),
	(SELECT count(*) FROM investigations v WHERE v.seeker_intention_id = i.id AND v.state IN ('open', 'waiting_approval')),
	(SELECT count(*) FROM discoveries d WHERE d.intention_id = i.id),
	EXISTS (SELECT 1 FROM goal_links k WHERE k.intention_id = i.id AND k.off_at IS NULL),
	(SELECT jsonb_build_object('first_name', p.first_name, 'state', CASE g.state WHEN 'sent' THEN 'talking' ELSE g.state END,
			'discovery_id', (SELECT d.id FROM discoveries d WHERE d.profile_id = i.profile_id AND d.other_id = p.id ORDER BY d.created_at DESC LIMIT 1))
		FROM goal_invites g JOIN goal_links k ON k.id = g.link_id JOIN profiles p ON p.id = k.profile_id
			JOIN intentions o ON o.id = k.intention_id
		WHERE g.intention_id = i.id AND (g.state <> 'saved' OR k.off_at IS NULL AND o.category = i.category AND o.status IN ('active', 'paused', 'needs_input'))
			AND p.deleted_at IS NULL AND p.suspended_at IS NULL AND NOT is_blocked(i.profile_id, p.id)
		ORDER BY g.sent_at DESC NULLS FIRST LIMIT 1)
	FROM intentions i LEFT JOIN LATERAL (SELECT refs FROM world_events w WHERE w.profile_id = i.profile_id AND w.kind = 'search_finished'
		AND w.refs->>'intention' = i.id::text ORDER BY w.seq DESC LIMIT 1) e ON true `

func scan(row pgx.CollectableRow) (Intention, error) {
	var i Intention
	var req, pre, exc []byte
	err := row.Scan(&i.ID, &i.Category, &i.Objective, &i.Description, &i.Mode, &i.GroupSize, &i.Topics, &i.Level, &i.RemoteOK, &i.MaxDistanceKM,
		&i.Availability, &req, &pre, &exc, &i.Recurrence, &i.Autonomy, &i.ExpiresAt, &i.Status, &i.StatusReason,
		&i.LastExploredAt, &i.CreatedAt, &i.PersonalityID, &i.MatchQuestions, &i.Progress.Considered, &i.Progress.Note, &i.Progress.Investigating, &i.Progress.Discoveries,
		&i.Shared, &i.Invite)
	if err != nil {
		return i, err
	}
	// Legacy search events can contain a now-retired monthly introduction
	// limit. Keep the historical event, but never present it as current progress.
	if i.Progress.Note == "" || i.Status != "active" || strings.Contains(i.Progress.Note, " introductions your plan includes this month.") {
		i.Progress.Note = plainStatus(i)
	}
	return i, errors.Join(json.Unmarshal(req, &i.Requirements), json.Unmarshal(pre, &i.Preferences), json.Unmarshal(exc, &i.Exclusions))
}

func plainStatus(i Intention) string {
	switch i.Status {
	case "draft":
		return "This is a draft. Nothing is searched until you start it."
	case "paused":
		if i.StatusReason != nil {
			return *i.StatusReason
		}
		return "Paused. Your agent is not looking for this."
	case "needs_input":
		return "Your agent needs an answer from you before it can go on."
	case "completed":
		return "Done. Your agent has stopped looking."
	case "cancelled":
		return "Cancelled. Your agent has stopped looking."
	case "expired":
		return "Its end date has passed, so your agent has stopped looking."
	}
	if i.Progress.Investigating > 0 {
		return "Checking the details with other agents."
	}
	return "Your agent keeps this in mind while exploring the island."
}

// All lists a member's intentions, active ones first.
func (s *Service) All(ctx context.Context, q db.Querier, me uuid.UUID) ([]Intention, error) {
	rows, err := q.Query(ctx, columns+`WHERE i.profile_id = $1 ORDER BY array_position(ARRAY['active', 'needs_input', 'paused', 'draft'], i.status::text) NULLS LAST,
		i.created_at DESC, i.id LIMIT 200`, me)
	if err != nil {
		return nil, err
	}
	out, err := pgx.CollectRows(rows, scan)
	if out == nil {
		out = []Intention{}
	}
	for i := range out {
		out[i].District = s.cat.Destination(out[i].Category, out[i].Objective)
	}
	return out, err
}

// One returns one of the member's own intentions.
func (s *Service) One(ctx context.Context, q db.Querier, me, id uuid.UUID) (Intention, error) {
	rows, err := q.Query(ctx, columns+`WHERE i.profile_id = $1 AND i.id = $2`, me, id)
	if err != nil {
		return Intention{}, err
	}
	i, err := pgx.CollectExactlyOneRow(rows, scan)
	if errors.Is(err, pgx.ErrNoRows) {
		return i, notFound
	}
	i.District = s.cat.Destination(i.Category, i.Objective)
	return i, err
}

func (s *Service) list(ctx context.Context, _ *http.Request) (any, error) {
	me := auth.Profile(ctx).ID
	items, err := s.All(ctx, s.DB, me)
	if err != nil {
		return nil, err
	}
	capacity, err := s.plans.Allowance(ctx, s.DB, me, entitlement.Intention)
	return map[string]any{"items": items, "capacity": capacity}, err
}

func (s *Service) get(ctx context.Context, r *http.Request) (any, error) {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		return nil, err
	}
	return s.One(ctx, s.DB, auth.Profile(ctx).ID, id)
}

func (s *Service) history(ctx context.Context, r *http.Request) (any, error) {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		return nil, err
	}
	me := auth.Profile(ctx).ID
	if _, err := s.One(ctx, s.DB, me, id); err != nil {
		return nil, err
	}
	events, err := world.ForIntention(ctx, s.DB, s.cat, me, id)
	if err != nil {
		return nil, err
	}
	found, err := s.found.ForIntention(ctx, me, id)
	return map[string]any{"events": events, "discoveries": found}, err
}

// The language engine can refine the objective without seeing the member's
// private answer key or changing a personality they chose.
type parsedDraft struct {
	llm.Draft
	PersonalityID  string       `json:"personality_id,omitempty"`
	MatchQuestions questionList `json:"match_questions,omitempty"`
}

func (s *Service) parse(ctx context.Context, r *http.Request) (any, error) {
	in, err := httpx.Decode[struct {
		Text  string `json:"text"`
		Draft *struct {
			parsedDraft
			LegacyPriority *int `json:"priority"` // Ignore drafts from older clients.
		} `json:"draft"`
	}](r)
	if err != nil {
		return nil, err
	}
	if n := len([]rune(in.Text)); n == 0 || n > llm.MaxParseText {
		return nil, httpx.Invalid("Say what you are looking for in up to 1,000 characters.")
	}
	me := auth.Profile(ctx)
	member, err := Context(ctx, s.DB, me.ID)
	if err != nil {
		return nil, err
	}
	var prior *llm.Draft
	if in.Draft != nil {
		prior = &in.Draft.Draft
	}
	out, err := s.engine.ParseIntention(ctx, llm.ParseInput{ProfileID: me.ID.String(), Text: in.Text, Prior: prior, Member: member, Now: s.Clock()})
	if errors.Is(err, llm.ErrInput) {
		return nil, httpx.Invalid("Say what you are looking for in a few words.")
	}
	if err != nil {
		return nil, err
	}
	if out.Refusal != "" && out.Question == nil {
		return nil, refused
	}
	d := parsedDraft{Draft: out.Draft}
	if d.Category != "" {
		d.PersonalityID = catalog.IntentPersonality(d.Category)
		if in.Draft != nil && in.Draft.Category == d.Category {
			if in.Draft.PersonalityID != "" {
				if _, ok := s.cat.Personality(in.Draft.PersonalityID); !ok {
					return nil, httpx.Invalid("Choose a personality from the list.")
				}
				d.PersonalityID = in.Draft.PersonalityID
			}
			d.MatchQuestions = in.Draft.MatchQuestions
			if err := checkSelections(d.MatchQuestions, nil); err != nil {
				return nil, err
			}
			if err := checkQuestions(d.MatchQuestions); err != nil {
				return nil, err
			}
		}
	}
	return struct {
		llm.ParseResult
		Draft parsedDraft `json:"draft"`
	}{out, d}, nil
}

// Context is the coarse background the language engine may know about its own member.
func Context(ctx context.Context, q db.Querier, me uuid.UUID) (llm.Member, error) {
	var m llm.Member
	err := q.QueryRow(ctx, `SELECT first_name, area_label, timezone, languages FROM profiles WHERE id = $1`, me).
		Scan(&m.FirstName, &m.AreaLabel, &m.Timezone, &m.Languages)
	return m, err
}
