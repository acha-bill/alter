package network

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/riverqueue/river"

	"alter/internal/catalog"
	"alter/internal/llm"
	"alter/internal/match"
	"alter/internal/memory"
	"alter/internal/notify"
	"alter/internal/platform"
	"alter/internal/platform/db"
	"alter/internal/platform/httpx"
	"alter/internal/platform/jobs"
)

// What this package needs from others.
type (
	// Memories is the only way it reads anything about a member.
	Memories interface {
		Cleared(ctx context.Context, q db.Querier, owner, recipient, investigation uuid.UUID, category string) (memory.Facts, error)
		Ask(ctx context.Context, tx pgx.Tx, a memory.Question) (uuid.UUID, error)
		Answers(ctx context.Context, q db.Querier, owner, asker uuid.UUID, category string) (map[string]string, error)
	}
	Plans interface {
		Consume(ctx context.Context, tx pgx.Tx, profile uuid.UUID, kind, ref string) error
	}
	Notifier interface {
		Send(ctx context.Context, tx pgx.Tx, profile uuid.UUID, n notify.Notice) error
	}
	Tracker interface {
		Track(ctx context.Context, tx pgx.Tx, profile uuid.UUID, name string, props map[string]any) error
	}
)

// Service searches, investigates and presents. It decides everything in Go: the
// language engine only words what policy has already cleared.
type Service struct {
	platform.Deps
	Island interface {
		WalkStop(uuid.UUID, string, string, time.Time) string
	}
	cat     *catalog.Catalog
	matcher *match.Matcher
	engine  llm.Engine
	rules   *llm.Rules // deterministic and local: the only reader of ask-first facts
	mem     Memories
	plans   Plans
	notes   Notifier
	stats   Tracker
}

func New(d platform.Deps, cat *catalog.Catalog, engine llm.Engine, rules *llm.Rules, mem Memories, plans Plans, notes Notifier, stats Tracker) *Service {
	return &Service{Deps: d, cat: cat, matcher: match.New(cat), engine: engine, rules: rules, mem: mem, plans: plans, notes: notes, stats: stats}
}

func (s *Service) Routes(r httpx.Router) {
	r.Handle("POST /v1/world/conversations/{id}/decision", httpx.Handle(s.decideQuestion))
}

// Job arguments hold ids only.
type (
	// ExploreArgs searches for one intention. Only limits it to one person.
	ExploreArgs struct {
		IntentionID uuid.UUID  `json:"intention_id"`
		Only        *uuid.UUID `json:"only,omitempty"`
		Background  bool       `json:"background,omitempty"`
	}
	// WanderArgs looks for something unexpected for one member.
	WanderArgs struct {
		ProfileID uuid.UUID `json:"profile_id"`
	}
	// AdvanceArgs moves one investigation as far as it can go now.
	AdvanceArgs struct {
		InvestigationID uuid.UUID `json:"investigation_id"`
	}
	// NewcomerArgs tells active intentions about a new or changed member.
	NewcomerArgs struct {
		ProfileID uuid.UUID `json:"profile_id"`
	}
	// SweepArgs drains eligibility changes and resumes pending investigations.
	SweepArgs struct{}
)

func (ExploreArgs) Kind() string  { return "network.explore" }
func (WanderArgs) Kind() string   { return "network.wander" }
func (AdvanceArgs) Kind() string  { return "network.advance" }
func (NewcomerArgs) Kind() string { return "network.newcomer" }
func (SweepArgs) Kind() string    { return "network.sweep" }

func (s *Service) Workers(w *river.Workers) {
	s.islandWorkers(w)
	river.AddWorker(w, river.WorkFunc(func(ctx context.Context, j *river.Job[ExploreArgs]) error {
		return s.explore(ctx, j.Args, j.ID)
	}))
	river.AddWorker(w, river.WorkFunc(func(ctx context.Context, j *river.Job[WanderArgs]) error { return s.wander(ctx, j.Args) }))
	river.AddWorker(w, river.WorkFunc(func(ctx context.Context, j *river.Job[AdvanceArgs]) error {
		return s.Advance(ctx, j.Args.InvestigationID)
	}))
	river.AddWorker(w, river.WorkFunc(func(ctx context.Context, j *river.Job[NewcomerArgs]) error { return s.newcomer(ctx, j.Args.ProfileID) }))
	river.AddWorker(w, river.WorkFunc(func(ctx context.Context, j *river.Job[InviteArgs]) error { return s.invite(ctx, j.Args) }))
	river.AddWorker(w, river.WorkFunc(func(ctx context.Context, _ *river.Job[SweepArgs]) error { return s.sweep(ctx) }))
}

func (s *Service) Schedules() []*river.PeriodicJob {
	return []*river.PeriodicJob{jobs.Every(15*time.Second, SweepArgs{}), jobs.Every(20*time.Second, MeetArgs{}), jobs.Every(5*time.Second, SpeakArgs{})}
}

// Explore queues a search in the transaction that made the intention searchable.
func (s *Service) Explore(ctx context.Context, tx pgx.Tx, intention uuid.UUID) error {
	_, err := s.Jobs.InsertTx(ctx, tx, ExploreArgs{IntentionID: intention}, nil)
	return err
}

// Queue moves an investigation on once the transaction commits. memory calls it
// when a member has decided what may be shared.
func (s *Service) Queue(ctx context.Context, tx pgx.Tx, investigation uuid.UUID) error {
	_, err := s.Jobs.InsertTx(ctx, tx, AdvanceArgs{investigation}, nil)
	return err
}

func pairKey(a, b uuid.UUID, category string) string {
	x, y := a.String(), b.String()
	if y < x {
		x, y = y, x
	}
	return x + ":" + y + ":" + category
}

func (s *Service) categoryLabel(category string) string {
	if c, ok := s.cat.Category(category); ok {
		return c.Label
	}
	return "Something else"
}

// facts converts what the owner's agent may use towards one recipient.
func (s *Service) facts(ctx context.Context, q db.Querier, owner, recipient, investigation uuid.UUID, category string) (match.Facts, error) {
	f, err := s.mem.Cleared(ctx, q, owner, recipient, investigation, category)
	if err != nil {
		return match.Facts{}, err
	}
	conv := func(in []memory.Fact) []match.Fact {
		out := make([]match.Fact, len(in))
		for i, x := range in {
			out[i] = match.Fact{ID: x.ID, Category: x.Category, Key: x.Key, Body: x.Body, Certainty: x.Certainty}
		}
		return out
	}
	return match.Facts{Shareable: conv(f.Shareable), Matching: conv(f.Matching), Ask: conv(f.AskFirst)}, nil
}

// side loads one person for a comparison with another.
func (s *Service) side(ctx context.Context, q db.Querier, owner, other, investigation uuid.UUID, category string, want *match.Want) (match.Side, error) {
	x := match.Side{ID: owner, Want: want}
	if err := q.QueryRow(ctx, `SELECT first_name, headline, languages, area_label, COALESCE(wide_area, false) FROM profiles WHERE id = $1`, owner).
		Scan(&x.Name, &x.Headline, &x.Languages, &x.Place, &x.Wide); err != nil {
		return x, err
	}
	rows, err := q.Query(ctx, `SELECT split_part(key, '.', 3) FROM memories
		WHERE profile_id = $1 AND category = 'feedback' AND visibility <> 'restricted' AND key LIKE 'feedback.' || $2 || '.%'`, owner, category)
	if err != nil {
		return x, err
	}
	if x.Feedback, err = pgx.CollectRows(rows, pgx.RowTo[string]); err != nil {
		return x, err
	}
	answers, err := s.mem.Answers(ctx, q, owner, other, category)
	if err != nil {
		return x, err
	}
	for question, answer := range answers {
		x.Replies = append(x.Replies, match.Question{Question: question, Answer: answer})
	}
	x.Facts, err = s.facts(ctx, q, owner, other, investigation, category)
	// Use only the place cleared for this recipient and purpose. The profile
	// place can still enforce the member's distance or area without naming it.
	for _, fact := range x.Facts.Shareable {
		if fact.Key == "identity.area" {
			x.Area = strings.TrimPrefix(fact.Body, "Lives around ")
			break
		}
	}
	return x, err
}

func metresBetween(ctx context.Context, q db.Querier, a, b uuid.UUID) (*float64, error) {
	var m *float64
	err := q.QueryRow(ctx, `SELECT ST_Distance(x.location, y.location) FROM profiles x, profiles y WHERE x.id = $1 AND y.id = $2`, a, b).Scan(&m)
	return m, err
}

func missing(err error) bool { return errors.Is(err, pgx.ErrNoRows) }

func sortByScore[T any](xs []T, score func(T) float64, id func(T) uuid.UUID) {
	slices.SortFunc(xs, func(a, b T) int {
		if x, y := score(a), score(b); x != y {
			if x > y {
				return -1
			}
			return 1
		}
		return strings.Compare(id(a).String(), id(b).String())
	})
}
