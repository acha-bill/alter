// Package agent serves the catalog, the personality check and the member's own
// agent: its look, voice, autonomy and whether it is paused.
package agent

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"alter/internal/catalog"
	"alter/internal/memory"
	"alter/internal/personality"
	"alter/internal/platform"
	"alter/internal/platform/auth"
	"alter/internal/platform/db"
	"alter/internal/platform/httpx"
	"alter/internal/platform/realtime"
	"alter/internal/profile"
)

// Memories is what this package needs from memory.Service.
type Memories interface {
	Remember(ctx context.Context, tx pgx.Tx, profile uuid.UUID, f memory.NewFact) (uuid.UUID, error)
	Forget(ctx context.Context, tx pgx.Tx, profile uuid.UUID, key string) error
}

// Service serves /v1/catalog, /v1/personality and /v1/agent.
type Service struct {
	platform.Deps
	catalog  *catalog.Catalog
	check    *personality.Engine
	memories Memories
	public   any // body of GET /v1/catalog

	// Plan returns "free" or "premium". Everyone is on "free" when it is nil.
	Plan func(ctx context.Context, q db.Querier, profile uuid.UUID) (string, error)
	// Record adds "paused" or "resumed" to the member's World. dedupe makes a
	// repeated call harmless. Optional.
	Record func(ctx context.Context, tx pgx.Tx, profile uuid.UUID, kind, text, dedupe string) error
}

func New(d platform.Deps, c *catalog.Catalog, memories Memories) *Service {
	return &Service{Deps: d, catalog: c, check: personality.New(c), memories: memories, public: publicCatalog(c)}
}

func (s *Service) Routes(r httpx.Router) {
	r.Public("GET /v1/catalog", httpx.Handle(func(context.Context, *http.Request) (any, error) { return s.public, nil }))
	r.Handle("POST /v1/personality/next", httpx.Handle(s.next))
	r.Handle("GET /v1/personality", httpx.Handle(s.result))
	r.Handle("PUT /v1/personality", httpx.Handle(profile.Adult(s.saveResult)))
	r.Handle("PATCH /v1/personality", httpx.Handle(profile.Adult(s.editSummary)))
	r.Handle("GET /v1/agent", httpx.Handle(s.show))
	r.Handle("PUT /v1/agent", httpx.Handle(profile.Adult(s.save)))
	r.Handle("POST /v1/agent/preview", httpx.Handle(s.preview))
	r.Handle("POST /v1/agent/pause", httpx.Handle(func(ctx context.Context, _ *http.Request) (any, error) { return s.setPaused(ctx, true) }))
	r.Handle("POST /v1/agent/resume", httpx.Handle(func(ctx context.Context, _ *http.Request) (any, error) { return s.setPaused(ctx, false) }))
}

// Agent is the contract's Agent.
type Agent struct {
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

var errNoAgent = httpx.NotFound("You have not created your agent yet.")

func load(ctx context.Context, q db.Querier, owner uuid.UUID) (Agent, error) {
	var a Agent
	err := q.QueryRow(ctx, `SELECT id, name, avatar_id, personality_id, accent, accessory, home_theme, autonomy::text,
		paused_at IS NOT NULL FROM agents WHERE profile_id = $1`, owner).
		Scan(&a.ID, &a.Name, &a.AvatarID, &a.PersonalityID, &a.Accent, &a.Accessory, &a.HomeTheme, &a.Autonomy, &a.Paused)
	if errors.Is(err, pgx.ErrNoRows) {
		err = errNoAgent
	}
	return a, err
}

func result(a Agent, err error) (any, error) {
	if err != nil {
		return nil, err
	}
	return a, nil
}

func (s *Service) show(ctx context.Context, _ *http.Request) (any, error) {
	return result(load(ctx, s.DB, auth.Profile(ctx).ID))
}

// change runs fn while holding the member's profile, so two saves take turns and
// a pause waits for a disclosure that is already being recorded.
func (s *Service) change(ctx context.Context, fn func(tx pgx.Tx, me uuid.UUID) error) (any, error) {
	me := auth.Profile(ctx).ID
	var out Agent
	err := db.Tx(ctx, s.DB, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `SELECT 1 FROM profiles WHERE id = $1 FOR UPDATE`, me); err != nil {
			return err
		}
		if err := fn(tx, me); err != nil {
			return err
		}
		if err := s.Realtime.Publish(ctx, tx, me, realtime.MeUpdated, nil); err != nil {
			return err
		}
		var err error
		out, err = load(ctx, tx, me)
		return err
	})
	return result(out, err)
}

var slug = regexp.MustCompile(`^[a-z0-9_-]{1,40}$`)

func (s *Service) save(ctx context.Context, r *http.Request) (any, error) {
	in, err := httpx.Decode[struct {
		Name          string  `json:"name"`
		AvatarID      string  `json:"avatar_id"`
		PersonalityID string  `json:"personality_id"`
		Accent        *string `json:"accent"`
		Accessory     *string `json:"accessory"`
		HomeTheme     *string `json:"home_theme"`
		Autonomy      *string `json:"autonomy"`
	}](r)
	if err != nil {
		return nil, err
	}
	if in.Name, err = cleanName(in.Name); err != nil {
		return nil, err
	}
	if _, ok := s.catalog.Personality(in.PersonalityID); !ok {
		return nil, httpx.Invalid("Choose one of the listed personalities.")
	}
	if in.HomeTheme != nil && !slug.MatchString(*in.HomeTheme) {
		return nil, httpx.Invalid("Choose one of the listed home themes.")
	}
	if in.Autonomy != nil && !slices.Contains([]string{"selective", "balanced", "exploratory"}, *in.Autonomy) {
		return nil, httpx.Invalid("Choose selective, balanced or exploratory.")
	}
	return s.change(ctx, func(tx pgx.Tx, me uuid.UUID) error {
		old, err := load(ctx, tx, me)
		if err != nil && !errors.Is(err, errNoAgent) {
			return err
		}
		// Whatever the request leaves out stays as it was. Accents and accessories
		// belong to one avatar, so a new avatar starts plain.
		next := Agent{Accent: "default", Accessory: "none", HomeTheme: "default", Autonomy: "balanced"}
		if err == nil {
			next.HomeTheme, next.Autonomy = old.HomeTheme, old.Autonomy
			if old.AvatarID == in.AvatarID {
				next.Accent, next.Accessory = old.Accent, old.Accessory
			}
		}
		for _, f := range []struct{ to, from *string }{{&next.Accent, in.Accent}, {&next.Accessory, in.Accessory},
			{&next.HomeTheme, in.HomeTheme}, {&next.Autonomy, in.Autonomy}} {
			if f.from != nil {
				*f.to = *f.from
			}
		}
		if err := s.catalog.CheckLook(in.AvatarID, next.Accent, next.Accessory); err != nil {
			return httpx.Invalid("Choose a look, colour and accessory from the list for that agent.")
		}
		// An item chosen while on Premium may be kept after it ends.
		if premiumAccessories[next.Accessory] && next.Accessory != old.Accessory {
			if err := s.needPremium(ctx, tx, me); err != nil {
				return err
			}
		}
		_, err = tx.Exec(ctx, `
			INSERT INTO agents (profile_id, name, avatar_id, personality_id, accent, accessory, home_theme, autonomy, created_at, updated_at)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $9)
			ON CONFLICT (profile_id) DO UPDATE SET name = EXCLUDED.name, avatar_id = EXCLUDED.avatar_id,
				personality_id = EXCLUDED.personality_id, accent = EXCLUDED.accent, accessory = EXCLUDED.accessory,
				home_theme = EXCLUDED.home_theme, autonomy = EXCLUDED.autonomy, updated_at = EXCLUDED.updated_at`,
			me, in.Name, in.AvatarID, in.PersonalityID, next.Accent, next.Accessory, next.HomeTheme, next.Autonomy, s.Clock())
		return err
	})
}

func (s *Service) needPremium(ctx context.Context, q db.Querier, me uuid.UUID) error {
	if s.Plan != nil {
		plan, err := s.Plan(ctx, q, me)
		if err != nil {
			return err
		}
		if plan == "premium" {
			return nil
		}
	}
	return httpx.Error{Status: http.StatusPaymentRequired, Code: "premium_required",
		Message: "That accessory is part of Premium. Choose another one, or upgrade to use it."}
}

func cleanName(name string) (string, error) {
	name = strings.Join(strings.Fields(name), " ")
	n := utf8.RuneCountInString(name)
	if n < 1 || n > 24 || strings.ContainsFunc(name, unicode.IsControl) || profile.TooPrecise(name) {
		return "", httpx.Invalid("Give your agent a name of up to 24 characters.")
	}
	return name, nil
}

// preview shows a voice with the catalog's made-up people, labelled as an example.
func (s *Service) preview(ctx context.Context, r *http.Request) (any, error) {
	in, err := httpx.Decode[struct {
		PersonalityID string `json:"personality_id"`
		Name          string `json:"name"`
	}](r)
	if err != nil {
		return nil, err
	}
	voices := s.catalog.Public().Personalities
	i := slices.IndexFunc(voices, func(p catalog.PublicPersonality) bool { return p.ID == in.PersonalityID })
	if i < 0 {
		return nil, httpx.Invalid("Choose one of the listed personalities.")
	}
	text := "Example: " + voices[i].Sample
	if strings.TrimSpace(in.Name) != "" {
		name, err := cleanName(in.Name)
		if err != nil {
			return nil, err
		}
		human := auth.Profile(ctx).FirstName
		if human == "" {
			human = "there"
		}
		hello, err := s.catalog.Phrase(in.PersonalityID, catalog.Greeting, catalog.Values{"human": human, "agent": name})
		if err != nil {
			return nil, err
		}
		text = hello + "\n\n" + text
	}
	return map[string]string{"text": text}, nil
}

// setPaused stops or restarts exploration. Every job and disclosure checks
// agents.paused_at when it runs, so the change counts from this commit.
func (s *Service) setPaused(ctx context.Context, paused bool) (any, error) {
	return s.change(ctx, func(tx pgx.Tx, me uuid.UUID) error {
		a, err := load(ctx, tx, me)
		if err != nil || a.Paused == paused {
			return err
		}
		kind, phrase := "resumed", catalog.Resumed
		if paused {
			kind, phrase = "paused", catalog.Paused
		}
		now := s.Clock()
		if _, err := tx.Exec(ctx, `UPDATE agents SET paused_at = CASE WHEN $2 THEN $3::timestamptz END, updated_at = $3
			WHERE profile_id = $1`, me, paused, now); err != nil {
			return err
		}
		if s.Record == nil {
			return nil
		}
		text, err := s.catalog.Phrase(a.PersonalityID, phrase, nil)
		if err != nil {
			return err
		}
		return s.Record(ctx, tx, me, kind, text, fmt.Sprintf("%s/%d", kind, now.UnixMicro()))
	})
}
