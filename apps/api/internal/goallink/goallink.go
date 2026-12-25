// Package goallink lets a member share one active goal with a link, and lets the
// person who opens it send their own agent to talk to the owner's.
//
// The page behind a link says only what the owner approved for it. Nobody who opens it
// is shown the owner's questions, conditions, other goals or photo, and the owner is
// never told who opened it. They meet only if the two agents find that they fit.
package goallink

import (
	"context"
	"crypto/rand"
	"errors"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"alter/internal/analytics"
	"alter/internal/catalog"
	"alter/internal/entitlement"
	"alter/internal/intention"
	"alter/internal/llm"
	"alter/internal/match"
	"alter/internal/platform"
	"alter/internal/platform/auth"
	"alter/internal/platform/db"
	"alter/internal/platform/httpx"
	"alter/internal/platform/realtime"
	"alter/internal/profile"
)

// What this package needs from others.
type (
	Goals interface {
		One(ctx context.Context, q db.Querier, me, id uuid.UUID) (intention.Intention, error)
		Change(ctx context.Context, tx pgx.Tx, me, id uuid.UUID, action string) (intention.Intention, error)
	}
	Network interface {
		Invite(ctx context.Context, tx pgx.Tx, invite uuid.UUID) error
	}
	Plans interface {
		Allowance(ctx context.Context, q db.Querier, profile uuid.UUID, kind string) (entitlement.Allowance, error)
	}
	Tracker interface {
		Track(ctx context.Context, tx pgx.Tx, profile uuid.UUID, name string, props map[string]any) error
	}
)

type Service struct {
	platform.Deps
	cat     *catalog.Catalog
	matcher *match.Matcher
	rules   *llm.Rules // screens text without a model
	goals   Goals
	net     Network
	plans   Plans
	stats   Tracker
}

func New(d platform.Deps, cat *catalog.Catalog, rules *llm.Rules, goals Goals, net Network, plans Plans, stats Tracker) *Service {
	return &Service{d, cat, match.New(cat), rules, goals, net, plans, stats}
}

func (s *Service) Routes(r httpx.Router) {
	named := func(fn httpx.Func) http.Handler { return httpx.Handle(profile.Named(fn)) }
	r.Handle("GET /v1/intentions/{id}/link", httpx.Handle(s.sharing))
	r.Handle("PUT /v1/intentions/{id}/link", httpx.Limit(httpx.Rate{Count: 20, Per: time.Minute}, named(s.share)))
	r.Handle("DELETE /v1/intentions/{id}/link", named(s.turnOff))
	r.Public("GET /v1/links/{code}", httpx.Handle(s.page))
	r.Handle("GET /v1/links/{code}/you", httpx.Handle(s.you))
	r.Handle("GET /v1/me/invite", httpx.Handle(s.saved))
	r.Handle("PUT /v1/me/invite", httpx.Limit(httpx.Rate{Count: 30, Per: time.Minute}, httpx.Handle(s.save)))
	r.Handle("PATCH /v1/me/invite", httpx.Handle(s.prepare))
	r.Handle("DELETE /v1/me/invite", httpx.Handle(s.drop))
	r.Handle("POST /v1/me/invite/send", named(s.send))
}

const maxText = 120

var (
	unknown = httpx.NotFound("This link doesn’t work. It may have been turned off.")
	noGoal  = httpx.NotFound("We could not find that goal.")
)

// Link is what its owner sees.
type Link struct {
	Code       string    `json:"code"`
	Text       string    `json:"text"`
	Paused     bool      `json:"paused"`     // people who open it are told the goal is paused
	Came       int       `json:"came"`       // people who sent their agent. Never who.
	Introduced int       `json:"introduced"` // of those, how many led to an introduction
	CreatedAt  time.Time `json:"created_at"`
}

// Sharing is everything the owner's share screen needs.
type Sharing struct {
	Link *Link `json:"link"`
	// Suggested is the goal as other people would read it, for the owner to edit.
	Suggested string `json:"suggested"`
	// Subjects are what a visitor's goal starts from, next to the approved text.
	Subjects []string `json:"subjects"`
	RemoteOK bool     `json:"remote_ok"`
	Dating   bool     `json:"dating"`
}

// The page is open while the owner's agent could really talk to somebody.
const pageState = `CASE WHEN i.status NOT IN ('active', 'paused', 'needs_input') OR i.expires_at <= $2 THEN 'ended'
	WHEN i.status <> 'active' OR a.paused_at IS NOT NULL OR NOT p.discoverable THEN 'paused' ELSE 'open' END`

func (s *Service) sharing(ctx context.Context, r *http.Request) (any, error) {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		return nil, err
	}
	return s.view(ctx, s.DB, auth.Profile(ctx).ID, id)
}

func (s *Service) view(ctx context.Context, q db.Querier, me, id uuid.UUID) (Sharing, error) {
	i, err := s.goals.One(ctx, q, me, id)
	if err != nil {
		return Sharing{}, err
	}
	out := Sharing{Suggested: phrase(i.Objective), Subjects: []string{}, RemoteOK: i.RemoteOK, Dating: i.Category == "dating"}
	for _, t := range s.told(i.Topics) {
		x, _ := s.cat.Topic(t)
		out.Subjects = append(out.Subjects, x.Label)
	}
	var l Link
	var state string
	err = q.QueryRow(ctx, `SELECT l.code, l.text, l.created_at, `+pageState+`,
			(SELECT count(*) FROM goal_invites g JOIN goal_links x ON x.id = g.link_id WHERE x.intention_id = i.id AND g.state <> 'saved'),
			(SELECT count(*) FROM goal_invites g JOIN goal_links x ON x.id = g.link_id WHERE x.intention_id = i.id AND g.state = 'introduced')
		FROM goal_links l JOIN intentions i ON i.id = l.intention_id JOIN profiles p ON p.id = l.profile_id LEFT JOIN agents a ON a.profile_id = p.id
		WHERE l.intention_id = $1 AND l.profile_id = $3 AND l.off_at IS NULL`, id, s.Clock(), me).
		Scan(&l.Code, &l.Text, &l.CreatedAt, &state, &l.Came, &l.Introduced)
	if errors.Is(err, pgx.ErrNoRows) || err == nil && state == "ended" {
		return out, nil
	}
	l.Paused, out.Link = state == "paused", &l
	return out, err
}

// told are the subjects that may be repeated to somebody who opens the link. Faith,
// sexuality and disability are only ever said in the owner's own approved words.
func (s *Service) told(topics []string) []string {
	out := []string{}
	for _, t := range topics {
		if x, ok := s.cat.Topic(t); ok && !x.Sensitive {
			out = append(out, t)
		}
	}
	return out
}

func (s *Service) share(ctx context.Context, r *http.Request) (any, error) {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		return nil, err
	}
	in, err := httpx.Decode[struct {
		Text string `json:"text"`
		// ConfirmDating says the owner read that anyone with the link learns they are dating.
		ConfirmDating bool `json:"confirm_dating"`
	}](r)
	if err != nil {
		return nil, err
	}
	me := auth.Profile(ctx)
	var out Sharing
	err = db.Tx(ctx, s.DB, func(tx pgx.Tx) error {
		// The lock makes two taps on Create agree on one link.
		if _, err := tx.Exec(ctx, `SELECT 1 FROM intentions WHERE id = $1 AND profile_id = $2 FOR NO KEY UPDATE`, id, me.ID); err != nil {
			return err
		}
		i, err := s.goals.One(ctx, tx, me.ID, id)
		if err != nil {
			return err
		}
		text, err := s.approve(ctx, in.Text, i.Category)
		if err != nil {
			return err
		}
		if i.Status != "active" {
			return httpx.Conflict("not_active", "Start this goal first. A link only works while your agent is looking for it.")
		}
		if i.Category == "dating" && !in.ConfirmDating {
			return httpx.Conflict("confirm_dating", "Confirm that anyone with this link will know you are dating.")
		}
		var discoverable bool
		if err := tx.QueryRow(ctx, `SELECT discoverable FROM profiles WHERE id = $1`, me.ID).Scan(&discoverable); err != nil {
			return err
		}
		if !discoverable {
			return httpx.Conflict("hidden", "You are hidden from other agents. Turn on introductions in Settings before you share a goal.")
		}
		now := s.Clock()
		tag, err := tx.Exec(ctx, `UPDATE goal_links SET text = $2, updated_at = $3 WHERE intention_id = $1 AND off_at IS NULL`, id, text, now)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			if _, err := tx.Exec(ctx, `INSERT INTO goal_links (code, intention_id, profile_id, text, created_at, updated_at) VALUES ($1, $2, $3, $4, $5, $5)`,
				newCode(), id, me.ID, text, now); err != nil {
				return err
			}
			if err := s.stats.Track(ctx, tx, me.ID, analytics.GoalShared, nil); err != nil {
				return err
			}
		}
		if err := s.Realtime.Publish(ctx, tx, me.ID, realtime.IntentionUpdated, realtime.Payload{"id": id}); err != nil {
			return err
		}
		out, err = s.view(ctx, tx, me.ID, id)
		return err
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// approve checks text that anyone on the internet may read.
func (s *Service) approve(ctx context.Context, text, category string) (string, error) {
	text = strings.TrimRight(strings.Join(strings.Fields(text), " "), ".")
	if n := utf8.RuneCountInString(text); n == 0 || n > maxText {
		return "", httpx.Invalid("Say who you are looking for in 1 to 120 characters.")
	}
	if profile.TooPrecise(text) {
		return "", httpx.Invalid("Leave out addresses, links and contact details. Anyone with the link can read this.")
	}
	refused := httpx.Invalid("Your page can’t say this. Describe who you are looking for in other words.")
	if llm.QuestionProblem(text, category == "dating") != "" || llm.RomanceWithMinors(category == "dating", text) {
		return "", refused
	}
	if out, err := s.rules.ParseIntention(ctx, llm.ParseInput{Text: "Find " + text, Now: s.Clock()}); err != nil || out.Refusal != "" {
		return "", refused
	}
	return text, nil
}

func (s *Service) turnOff(ctx context.Context, r *http.Request) (any, error) {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		return nil, err
	}
	me := auth.Profile(ctx).ID
	var out Sharing
	err = db.Tx(ctx, s.DB, func(tx pgx.Tx) error {
		if _, err := s.goals.One(ctx, tx, me, id); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE goal_links SET off_at = $3, updated_at = $3 WHERE intention_id = $1 AND profile_id = $2 AND off_at IS NULL`,
			id, me, s.Clock()); err != nil {
			return err
		}
		if err := s.Realtime.Publish(ctx, tx, me, realtime.IntentionUpdated, realtime.Payload{"id": id}); err != nil {
			return err
		}
		out, err = s.view(ctx, tx, me, id)
		return err
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

const alphabet = "abcdefghjkmnpqrstuvwxyz23456789" // nothing that looks like something else

func newCode() string {
	b := make([]byte, 0, 16)
	buf := make([]byte, 32)
	for len(b) < 16 {
		_, _ = rand.Read(buf) // never fails
		for _, x := range buf {
			// Dropping the tail keeps every letter equally likely.
			if int(x) < 256/len(alphabet)*len(alphabet) && len(b) < 16 {
				b = append(b, alphabet[int(x)%len(alphabet)])
			}
		}
	}
	return string(b)
}

func validCode(code string) bool {
	return len(code) == 16 && strings.Trim(code, alphabet) == ""
}

// Page is what anyone with the link sees.
type Page struct {
	State      string       `json:"state"` // open, paused or ended
	FirstName  string       `json:"first_name"`
	Agent      profile.Look `json:"agent"`
	TestMember bool         `json:"test_member"`
	Category   string       `json:"category"`
	Text       string       `json:"text"` // empty unless the page is open
}

type link struct {
	Page
	ID, Owner, Goal uuid.UUID
	Off             bool
}

// find loads a link by its code. A member who is gone looks like a link that never was.
func (s *Service) find(ctx context.Context, q db.Querier, where string, arg any) (link, error) {
	var l link
	err := q.QueryRow(ctx, `SELECT l.id, l.profile_id, l.intention_id, l.off_at IS NOT NULL, `+pageState+`, p.first_name, p.synthetic, i.category, l.text,
			COALESCE(a.name, 'Agent'), COALESCE(a.avatar_id, 'moss'), COALESCE(a.accent, 'default'), COALESCE(a.accessory, 'none')
		FROM goal_links l JOIN intentions i ON i.id = l.intention_id JOIN profiles p ON p.id = l.profile_id LEFT JOIN agents a ON a.profile_id = p.id
		WHERE `+where+` AND p.deleted_at IS NULL AND p.suspended_at IS NULL`, arg, s.Clock()).
		Scan(&l.ID, &l.Owner, &l.Goal, &l.Off, &l.State, &l.FirstName, &l.TestMember, &l.Category, &l.Text,
			&l.Agent.Name, &l.Agent.AvatarID, &l.Agent.Accent, &l.Agent.Accessory)
	if errors.Is(err, pgx.ErrNoRows) {
		return l, unknown
	}
	if l.State != "open" {
		l.Text = ""
	}
	return l, err
}

func (s *Service) byCode(ctx context.Context, q db.Querier, code string) (link, error) {
	if !validCode(code) {
		return link{}, unknown
	}
	return s.find(ctx, q, `l.code = $1 AND l.off_at IS NULL`, code)
}

func (s *Service) page(ctx context.Context, r *http.Request) (any, error) {
	l, err := s.byCode(ctx, s.DB, r.PathValue("code"))
	if err != nil {
		return nil, err
	}
	return l.Page, nil
}
