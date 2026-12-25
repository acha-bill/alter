// Package discovery shows members the introductions their agents prepared and
// carries out what they decide. A chat opens only when both people say yes, and
// neither is ever told that the other said no.
package discovery

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/riverqueue/river"

	"alter/internal/catalog"
	"alter/internal/entitlement"
	"alter/internal/match"
	"alter/internal/memory"
	"alter/internal/notify"
	"alter/internal/platform"
	"alter/internal/platform/auth"
	"alter/internal/platform/db"
	"alter/internal/platform/httpx"
	"alter/internal/profile"
)

// What this package needs from others.
type (
	Network interface {
		LockPair(ctx context.Context, tx pgx.Tx, investigation uuid.UUID) (open bool, err error)
		Close(ctx context.Context, tx pgx.Tx, investigation uuid.UUID) error
		Ask(ctx context.Context, tx pgx.Tx, me, investigation, id uuid.UUID, question string) error
	}
	People interface {
		Person(ctx context.Context, q db.Querier, viewer, other uuid.UUID) (profile.Person, error)
	}
	Chats interface {
		OpenDirect(ctx context.Context, tx pgx.Tx, connection, a, b uuid.UUID, context string) (uuid.UUID, error)
	}
	Plans interface {
		Consume(ctx context.Context, tx pgx.Tx, profile uuid.UUID, kind, ref string) error
		Allowance(ctx context.Context, q db.Querier, profile uuid.UUID, kind string) (entitlement.Allowance, error)
	}
	Memories interface {
		Remember(ctx context.Context, tx pgx.Tx, profile uuid.UUID, f memory.NewFact) (uuid.UUID, error)
	}
	Notifier interface {
		Send(ctx context.Context, tx pgx.Tx, profile uuid.UUID, n notify.Notice) error
	}
	Tracker interface {
		Track(ctx context.Context, tx pgx.Tx, profile uuid.UUID, name string, props map[string]any) error
	}
)

type Service struct {
	platform.Deps
	cat    *catalog.Catalog
	net    Network
	people People
	chats  Chats
	plans  Plans
	mem    Memories
	notes  Notifier
	stats  Tracker
}

func New(d platform.Deps, cat *catalog.Catalog, net Network, people People, chats Chats, plans Plans, mem Memories, notes Notifier, stats Tracker) *Service {
	return &Service{d, cat, net, people, chats, plans, mem, notes, stats}
}

func (s *Service) Routes(r httpx.Router) {
	r.Handle("GET /v1/discoveries", httpx.Handle(s.list))
	r.Handle("GET /v1/discoveries/{id}", httpx.Handle(s.get))
	r.Handle("POST /v1/discoveries/{id}/{action}", httpx.Handle(profile.Named(s.act)))
	r.Handle("POST /v1/discoveries/{id}/questions", httpx.Handle(profile.Named(s.question)))
	r.Handle("POST /v1/discoveries/{id}/feedback", httpx.Handle(profile.Named(s.feedback)))
}

func (s *Service) Workers(w *river.Workers) {
	river.AddWorker(w, river.WorkFunc(func(ctx context.Context, j *river.Job[SettleArgs]) error { return s.settle(ctx, j.Args) }))
}

// Summary is the contract's DiscoverySummary. Reasons and checks are on it so a
// list can say why each person is worth a look without marking them as seen.
type Summary struct {
	ID          uuid.UUID      `json:"id"`
	Kind        string         `json:"kind"`
	Direction   string         `json:"direction"`
	Category    string         `json:"category"`
	Status      string         `json:"status"`
	Headline    string         `json:"headline"`
	Person      profile.Person `json:"person"`
	Reasons     []match.Reason `json:"reasons"`
	Checks      []match.Check  `json:"checks"`
	IntentionID *uuid.UUID     `json:"intention_id"`
	CreatedAt   time.Time      `json:"created_at"`
	// ViaLink is true for the member who shared a goal and met this person that way.
	ViaLink bool `json:"via_link"`
}

// Line is a member’s explicit follow-up question or the response to it.
type Line struct {
	From      string    `json:"from"`
	Kind      string    `json:"kind"`
	Body      string    `json:"body"`
	Certainty string    `json:"certainty"`
	CreatedAt time.Time `json:"created_at"`
}

// Discovery is the contract's Discovery.
type Discovery struct {
	Summary
	Message       string     `json:"message"`
	OpenQuestions []string   `json:"open_questions"`
	Mismatches    []string   `json:"mismatches"`
	Exchange      []Line     `json:"exchange"`
	FollowUps     []Line     `json:"follow_ups,omitempty"`
	MyDecision    string     `json:"my_decision"`
	Conversation  *uuid.UUID `json:"conversation_id"`
	NextStep      string     `json:"next_step"`
}

var notFound = httpx.NotFound("We could not find that introduction.")

// row is a discovery as stored, seen by its owner.
type row struct {
	Discovery
	owner, other, investigation uuid.UUID
	seeker                      bool
	category                    string
	state                       string // of the investigation
}

// The kind is the viewer's own: someone who asked for nothing met this by chance,
// even when the other person was searching.
const columns = `SELECT d.id, CASE WHEN d.intention_id IS NULL AND NOT (v.kind = 'intentional' AND v.seeker_id = d.profile_id)
		THEN 'serendipitous' ELSE 'intentional' END,
	d.direction, v.category, d.status, d.headline, d.intention_id, d.created_at, d.message, d.reasons, d.open_questions, d.mismatches,
	v.checks, CASE WHEN n.a_id = d.profile_id THEN n.a_decision ELSE n.b_decision END,
	(SELECT c.id FROM conversations c JOIN connections k ON k.id = c.connection_id WHERE k.id = n.connection_id),
	d.profile_id, d.other_id, v.id, v.seeker_id = d.profile_id, v.state,
	EXISTS (SELECT 1 FROM goal_invites g JOIN goal_links l ON l.id = g.link_id WHERE g.investigation_id = v.id AND l.profile_id = d.profile_id)
	FROM discoveries d JOIN investigations v ON v.id = d.investigation_id JOIN introductions n ON n.investigation_id = v.id `

func scan(r pgx.CollectableRow) (row, error) {
	var x row
	var reasons, open, gaps, checks []byte
	err := r.Scan(&x.ID, &x.Kind, &x.Direction, &x.Category, &x.Status, &x.Headline, &x.IntentionID, &x.CreatedAt, &x.Message, &reasons, &open, &gaps,
		&checks, &x.MyDecision, &x.Conversation, &x.owner, &x.other, &x.investigation, &x.seeker, &x.state, &x.ViaLink)
	if err != nil {
		return x, err
	}
	x.category = x.Category
	x.Reasons, x.OpenQuestions, x.Mismatches, x.Checks = []match.Reason{}, []string{}, []string{}, []match.Check{}
	err = errors.Join(json.Unmarshal(reasons, &x.Reasons), json.Unmarshal(open, &x.OpenQuestions),
		json.Unmarshal(gaps, &x.Mismatches), json.Unmarshal(checks, &x.Checks))
	x.Checks = visible(x.Checks, x.seeker)
	return x, err
}

// visible keeps the shared checks and the viewer's own conditions. That the
// other one had conditions at all stays with them.
func visible(checks []match.Check, seeker bool) []match.Check {
	mine := "candidate"
	if seeker {
		mine = "seeker"
	}
	checks = slices.DeleteFunc(checks, func(c match.Check) bool { return c.For != "" && c.For != mine })
	for i := range checks {
		checks[i].For = ""
	}
	return checks
}

func (s *Service) load(ctx context.Context, q db.Querier, me, id uuid.UUID, lock bool) (row, error) {
	sql := columns + `WHERE d.id = $1 AND d.profile_id = $2`
	if lock {
		sql += ` FOR UPDATE OF d, n`
	}
	rows, err := q.Query(ctx, sql, id, me)
	if err != nil {
		return row{}, err
	}
	x, err := pgx.CollectExactlyOneRow(rows, scan)
	if errors.Is(err, pgx.ErrNoRows) {
		return x, notFound
	}
	return x, err
}

// views say which cards belong on which tab. Everything a member has not dealt
// with stays in New or Incoming.
var views = map[string]string{
	"new":      `d.direction = 'outgoing' AND d.status IN ('new', 'seen', 'investigating', 'accepted')`,
	"incoming": `d.direction = 'incoming' AND d.status IN ('new', 'seen', 'investigating', 'accepted')`,
	"saved":    `d.status = 'saved'`,
	"history":  `d.status IN ('passed', 'connected', 'closed')`,
}

type cursor struct {
	At time.Time
	ID uuid.UUID
}

// Page is a page of cards with the numbers on the tabs.
type Page struct {
	Items      []Summary             `json:"items"`
	NextCursor *string               `json:"next_cursor"`
	Counts     map[string]int        `json:"counts"`
	Allowance  entitlement.Allowance `json:"allowance"`
}

func (s *Service) list(ctx context.Context, r *http.Request) (any, error) {
	me := auth.Profile(ctx).ID
	view := r.URL.Query().Get("view")
	if view == "" {
		view = "new"
	}
	where, ok := views[view]
	if !ok {
		return nil, httpx.Invalid("Choose new, incoming, saved or history.")
	}
	var after cursor
	limit, more, err := httpx.Page(r, &after)
	if err != nil {
		return nil, err
	}
	rows, err := s.DB.Query(ctx, columns+`WHERE d.profile_id = $1 AND `+where+`
		AND (NOT $2 OR (d.created_at, d.id) < ($3, $4)) ORDER BY d.created_at DESC, d.id DESC LIMIT $5`, me, more, after.At, after.ID, limit+1)
	if err != nil {
		return nil, err
	}
	found, err := pgx.CollectRows(rows, scan)
	if err != nil {
		return nil, err
	}
	page := httpx.Paginate(found, limit, func(x row) any { return cursor{x.CreatedAt, x.ID} })
	out := Page{Items: []Summary{}, NextCursor: page.NextCursor, Counts: map[string]int{}}
	if out.Items, err = s.summaries(ctx, me, page.Items); err != nil {
		return nil, err
	}
	for name, where := range views {
		var n int
		if err := s.DB.QueryRow(ctx, `SELECT count(*) FROM discoveries d JOIN profiles p ON p.id = d.other_id
			WHERE d.profile_id = $1 AND `+where+` AND p.deleted_at IS NULL AND p.suspended_at IS NULL AND NOT is_blocked($1, p.id)`, me).Scan(&n); err != nil {
			return nil, err
		}
		out.Counts[name] = n
	}
	out.Allowance, err = s.plans.Allowance(ctx, s.DB, me, entitlement.ProactiveDiscovery)
	return out, err
}

func (s *Service) summaries(ctx context.Context, me uuid.UUID, list []row) ([]Summary, error) {
	out := []Summary{}
	for _, x := range list {
		p, err := s.people.Person(ctx, s.DB, me, x.other)
		if errors.Is(err, profile.ErrNoPerson) {
			continue // blocked, suspended or gone
		}
		if err != nil {
			return nil, err
		}
		x.Person = p
		out = append(out, x.Summary)
	}
	return out, nil
}

// ForIntention lists what one of the member's own intentions led to.
func (s *Service) ForIntention(ctx context.Context, me, intention uuid.UUID) ([]Summary, error) {
	rows, err := s.DB.Query(ctx, columns+`WHERE d.profile_id = $1 AND d.intention_id = $2 ORDER BY d.created_at DESC, d.id LIMIT 100`, me, intention)
	if err != nil {
		return nil, err
	}
	list, err := pgx.CollectRows(rows, scan)
	if err != nil {
		return nil, err
	}
	return s.summaries(ctx, me, list)
}

func (s *Service) get(ctx context.Context, r *http.Request) (any, error) {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		return nil, err
	}
	me := auth.Profile(ctx).ID
	err = db.Tx(ctx, s.DB, func(tx pgx.Tx) error { return s.opened(ctx, tx, me, id) })
	if err != nil {
		return nil, err
	}
	return s.view(ctx, me, id)
}

// view is the whole card for its owner.
func (s *Service) view(ctx context.Context, me, id uuid.UUID) (Discovery, error) {
	x, err := s.load(ctx, s.DB, me, id, false)
	if err != nil {
		return Discovery{}, err
	}
	if x.Person, err = s.people.Person(ctx, s.DB, me, x.other); err != nil {
		if errors.Is(err, profile.ErrNoPerson) {
			err = notFound
		}
		return Discovery{}, err
	}
	// The discovery explains the result without revealing agent dialogue.
	x.Exchange = []Line{}
	if x.FollowUps, err = s.followUps(ctx, x); err != nil {
		return Discovery{}, err
	}
	x.NextStep = nextStep(x)
	return x.Discovery, nil
}

// Follow-ups are identified by the same IDs used by Question and network.settleOne.
// Timestamps and message kinds alone cannot distinguish automated checks.
func (s *Service) followUps(ctx context.Context, x row) ([]Line, error) {
	rows, err := s.DB.Query(ctx, `SELECT id,body FROM investigation_messages
		WHERE investigation_id=$1 AND sender_id=$2 AND kind='question'`, x.investigation, x.owner)
	if err != nil {
		return nil, err
	}
	var ids []uuid.UUID
	var id uuid.UUID
	var body string
	_, err = pgx.ForEachRow(rows, []any{&id, &body}, func() error {
		if id == followUpID(x.ID, body) {
			ids = append(ids, id, uuid.NewSHA1(id, []byte("answer")))
		}
		return nil
	})
	if err != nil || len(ids) == 0 {
		return nil, err
	}
	rows, err = s.DB.Query(ctx, `SELECT CASE WHEN t.sender_id=$1 THEN 'mine' ELSE 'theirs' END,
        t.kind, t.body, t.certainty, t.created_at
		FROM investigation_messages t JOIN investigations h ON h.id=t.investigation_id
		WHERE h.id=$3 AND t.id=ANY($4)
		AND ((t.sender_id=$1 AND t.kind='question') OR (t.sender_id=$5 AND t.kind IN ('answer','declined')))
		AND `+memory.DisclosureStillAllowedSQL+`
		ORDER BY t.created_at,t.id`, x.owner, s.Clock(), x.investigation, ids, x.other)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[Line])
}

// nextStep says plainly where things stand and what would happen.
func nextStep(x row) string {
	name := x.Person.FirstName
	switch x.Status {
	case "connected":
		return "You both said yes. Your chat with " + name + " is open."
	case "closed":
		return "This introduction isn't going ahead. There is nothing you need to do."
	case "passed":
		if x.MyDecision == "declined" && x.state == "ready" {
			return "You passed. " + name + " won't be told. You can undo this for a few minutes."
		}
		return "You passed. " + name + " wasn't told."
	case "accepted":
		return "You said yes. If " + name + " says yes too, a chat opens and I'll tell you. You can still change your mind."
	case "investigating":
		return "I've passed on your question. I'll tell you when there is an answer. You can also decide now."
	case "saved":
		return "Saved for later. Nothing happens until you ask for an introduction or pass."
	}
	return "Ask for an introduction and a chat opens only if " + name + " also says yes. Pass and " + name + " won't be told."
}

func contextLine(cat *catalog.Catalog, x row) string {
	label := x.category
	if c, ok := cat.Category(x.category); ok {
		label = c.Label
	}
	for _, c := range x.Checks {
		if c.For == "" && c.State == match.Met && c.Key == "topic" {
			return "Your agents introduced you for " + strings.ToLower(label[:1]) + label[1:] + ". " + c.Label + "."
		}
	}
	return "Your agents introduced you for " + strings.ToLower(label[:1]) + label[1:] + "."
}
