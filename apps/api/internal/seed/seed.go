// Package seed fills a development database with synthetic members and, when
// asked, lets them answer. See README.md. Nothing here runs outside development.
package seed

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/riverqueue/river"

	"alter/internal/platform"
	"alter/internal/platform/config"
	"alter/internal/platform/db"
	"alter/internal/platform/httpx"
	"alter/internal/platform/jobs"
)

// space makes every id here the same on every machine and every run.
var space = uuid.MustParse("5e1fd0c4-2f0b-4b36-9d5a-7a1c0a17e500")

func stable(parts ...string) uuid.UUID { return uuid.NewSHA1(space, []byte(strings.Join(parts, "/"))) }

func (p person) subject() string { return stable("subject", p.name).String() }

func (p person) email() string {
	if p.login != "" {
		return p.login
	}
	return "test-" + p.subject()[:8] + "@alter.test"
}

type Service struct {
	platform.Deps
	modules []platform.Module
	pilot   *pilot
	http    *http.Client
	signIns bool // the sign-ins exist; only the worker's single job touches it
}

// New takes the other modules, because test members act through their routes.
func New(d platform.Deps, modules []platform.Module) *Service {
	return &Service{Deps: d, modules: modules, http: &http.Client{Timeout: 10 * time.Second}}
}

func (s *Service) Routes(httpx.Router) {}

func (s *Service) on() bool {
	return s.Config.Env == config.Development && (s.Config.SeedMembers || s.Config.SeedAutopilot)
}

type autopilotArgs struct{}

func (autopilotArgs) Kind() string { return "seed.autopilot" }

type signInArgs struct{}

func (signInArgs) Kind() string { return "seed.sign_ins" }

func (s *Service) Workers(w *river.Workers) {
	river.AddWorker(w, river.WorkFunc(func(ctx context.Context, _ *river.Job[autopilotArgs]) error { return s.Answer(ctx) }))
	river.AddWorker(w, river.WorkFunc(func(ctx context.Context, _ *river.Job[signInArgs]) error { return s.createSignIns(ctx) }))
}

func (s *Service) Schedules() (all []*river.PeriodicJob) {
	if s.on() && s.Config.SeedAutopilot {
		all = append(all, jobs.Every(5*time.Second, autopilotArgs{}))
	}
	if s.on() && s.Config.SeedMembers && localAuth(s.Config.Auth.AdminURL) {
		all = append(all, jobs.Every(time.Minute, signInArgs{}))
	}
	return all
}

// Seed creates the test members that are missing and changes none that exist.
func (s *Service) Seed(ctx context.Context) error {
	if s.Config.Env != config.Development {
		return errors.New("test members can only be created when APP_ENV=development")
	}
	added := 0
	for _, p := range people {
		err := db.Tx(ctx, s.DB, func(tx pgx.Tx) error {
			ok, err := s.create(ctx, tx, p)
			if ok {
				added++
			}
			return err
		})
		if err != nil {
			return fmt.Errorf("test member %s: %w", p.name, err)
		}
	}
	s.Log.Info("test members ready", "added", added, "total", len(people))
	return nil
}

func (s *Service) create(ctx context.Context, tx pgx.Tx, p person) (bool, error) {
	at, ok := areas[p.area]
	if !ok {
		return false, fmt.Errorf("unknown area %q", p.area)
	}
	langs := p.langs
	if langs == nil {
		langs = []string{"en"}
	}
	now, id := s.Clock(), stable("profile", p.name)
	tag, err := tx.Exec(ctx, `
		INSERT INTO profiles (id, auth_subject, email, first_name, birth_date, headline, area_label, location, timezone, languages,
			onboarding_step, email_verified_at, dating_opt_in_at, synthetic, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, ST_SetSRID(ST_MakePoint($8, $9), 4326)::geography, $10, $11, 'done', $12,
			CASE WHEN $13 THEN $12::timestamptz END, true, $12, $12)
		ON CONFLICT DO NOTHING`, id, p.subject(), p.email(), p.name, nil,
		p.headline, at.label, at.lon, at.lat, at.zone, langs, now, p.want.category == "dating")
	if err != nil || tag.RowsAffected() == 0 {
		return false, err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO agents (profile_id, name, avatar_id, personality_id) VALUES ($1, $2, $3, $4)`,
		id, p.agent, p.avatar, p.personality); err != nil {
		return false, err
	}
	// A member somebody plays by hand must not be suggested while nobody plays it.
	if _, err := tx.Exec(ctx, `INSERT INTO discovery_controls (profile_id, serendipity_enabled, max_distance_km) VALUES ($1, $2, 60)`, id, p.login == ""); err != nil {
		return false, err
	}
	if at.label != "" {
		if _, err := tx.Exec(ctx, `INSERT INTO memories (profile_id, category, key, body, visibility, source, created_at, updated_at)
			VALUES ($1, 'identity', 'identity.area', $2, 'shareable', 'manual', $3, $3)`, id, "Lives around "+at.label, now); err != nil {
			return false, err
		}
	}
	for visibility, facts := range map[string][]string{"shareable": p.share, "ask": p.ask, "matching": p.matching} {
		for _, f := range facts {
			key, body, _ := strings.Cut(f, ": ")
			kind, _, _ := strings.Cut(key, ".")
			if _, err := tx.Exec(ctx, `INSERT INTO memories (profile_id, category, key, body, visibility, source, created_at, updated_at)
				VALUES ($1, $2, $3, $4, $5, 'manual', $6, $6)`, id, memoryCategory[kind], key, body, visibility, now); err != nil {
				return false, err
			}
		}
	}
	w := p.want
	if w.category == "" {
		return true, nil
	}
	prefer := []map[string]any{}
	for _, l := range w.prefer {
		prefer = append(prefer, map[string]any{"label": l, "topic": nil})
	}
	mode, size, when := "one_to_one", (*int)(nil), w.when
	if w.group > 0 {
		mode, size = "group", &w.group
	}
	if when == nil {
		when = []string{}
	}
	level := w.level
	if level == "" {
		level = "any"
	}
	// No next_explore_at: test members do not search on a schedule. Their agents
	// only consider somebody new, like anybody else's.
	_, err = tx.Exec(ctx, `
		INSERT INTO intentions (profile_id, category, objective, mode, group_size, topics, level, remote_ok, max_distance_km, availability,
			preferences, status, activated_at, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, 60, $9, $10, 'active', $11, $11, $11)`,
		id, w.category, w.objective, mode, size, w.topics, level, w.remote, when, prefer, now)
	return err == nil, err
}

var memoryCategory = map[string]string{"interest": "interests", "background": "background", "experience": "experiences",
	"objective": "objectives", "boundary": "boundaries", "preference": "preferences"}
