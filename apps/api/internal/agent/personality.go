package agent

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"alter/internal/catalog"
	"alter/internal/memory"
	"alter/internal/personality"
	"alter/internal/platform/auth"
	"alter/internal/platform/db"
	"alter/internal/platform/httpx"
)

var (
	errAnswers  = httpx.Invalid("Those answers do not fit the current questions. Start the personality check again.")
	errNoResult = httpx.NotFound("You have not finished the personality check yet.")
)

const summaryKey = "personality.summary"

func decodeAnswers(r *http.Request) ([]personality.Answer, error) {
	in, err := httpx.Decode[struct {
		Answers []personality.Answer `json:"answers"`
	}](r)
	return in.Answers, err
}

// next stores nothing: the browser holds the answers until the member saves.
func (s *Service) next(_ context.Context, r *http.Request) (any, error) {
	answers, err := decodeAnswers(r)
	if err != nil {
		return nil, err
	}
	n, err := s.check.NextQuestion(answers)
	if errors.Is(err, personality.ErrInvalidAnswers) {
		return nil, errAnswers
	}
	if err != nil {
		return nil, err
	}
	return n, nil
}

func (s *Service) result(ctx context.Context, _ *http.Request) (any, error) {
	return s.view(ctx, s.DB, auth.Profile(ctx).ID)
}

func (s *Service) view(ctx context.Context, q db.Querier, me uuid.UUID) (any, error) {
	var raw []byte
	var version int
	var edited *string
	err := q.QueryRow(ctx, `SELECT answers, bank_version, edited_summary FROM personality_results WHERE profile_id = $1`, me).
		Scan(&raw, &version, &edited)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && version != s.catalog.BankVersion()) {
		return nil, errNoResult // old answers must not be read with new questions
	}
	if err != nil {
		return nil, err
	}
	var answers []personality.Answer
	if err := json.Unmarshal(raw, &answers); err != nil {
		return nil, err
	}
	v, err := s.check.View(answers, edited)
	if err != nil {
		return nil, err
	}
	return v, nil
}

func (s *Service) saveResult(ctx context.Context, r *http.Request) (any, error) {
	answers, err := decodeAnswers(r)
	if err != nil {
		return nil, err
	}
	if answers == nil {
		answers = []personality.Answer{}
	}
	res, err := s.check.Score(answers)
	if errors.Is(err, personality.ErrInvalidAnswers) {
		return nil, errAnswers
	}
	if err != nil {
		return nil, err
	}
	return s.withResult(ctx, func(tx pgx.Tx, me uuid.UUID) error {
		// New answers replace the member's edit of the old description.
		if _, err := tx.Exec(ctx, `
			INSERT INTO personality_results (profile_id, bank_version, answers, dimensions, archetype_id, summary, updated_at)
			VALUES ($1, $2, $3, $4, $5, $6, $7)
			ON CONFLICT (profile_id) DO UPDATE SET bank_version = EXCLUDED.bank_version, answers = EXCLUDED.answers,
				dimensions = EXCLUDED.dimensions, archetype_id = EXCLUDED.archetype_id, summary = EXCLUDED.summary,
				edited_summary = NULL, updated_at = EXCLUDED.updated_at`,
			me, res.BankVersion, answers, res.Dimensions, res.Archetype.ID, res.Summary, s.Clock()); err != nil {
			return err
		}
		return s.rememberResult(ctx, tx, me, res)
	})
}

// withResult serialises changes to the member's result and returns the new view.
func (s *Service) withResult(ctx context.Context, fn func(tx pgx.Tx, me uuid.UUID) error) (any, error) {
	me := auth.Profile(ctx).ID
	var out any
	err := db.Tx(ctx, s.DB, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `SELECT 1 FROM profiles WHERE id = $1 FOR NO KEY UPDATE`, me); err != nil {
			return err
		}
		if err := fn(tx, me); err != nil {
			return err
		}
		var err error
		out, err = s.view(ctx, tx, me)
		return err
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// rememberResult keeps the leanings as Matching memories and the description as a
// Private one. They are inferred, so they never replace what the member corrected.
func (s *Service) rememberResult(ctx context.Context, tx pgx.Tx, me uuid.UUID, res personality.Result) error {
	for _, id := range catalog.Dimensions {
		info, _ := s.catalog.DimensionInfo(id)
		statement := res.Dimensions[id].Statement
		// Any other statement says that there were too few answers.
		known := statement == info.LowStatement || statement == info.HighStatement || statement == info.MiddleStatement
		if err := s.keep(ctx, tx, me, "personality."+id, statement, memory.Matching, known); err != nil {
			return err
		}
	}
	// The description follows the result, so an earlier edit goes with it.
	if err := s.memories.Forget(ctx, tx, me, summaryKey); err != nil {
		return err
	}
	return s.keep(ctx, tx, me, summaryKey, res.Summary, memory.Private, res.Known)
}

func (s *Service) keep(ctx context.Context, tx pgx.Tx, me uuid.UUID, key, body, visibility string, known bool) error {
	if !known {
		var corrected bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM memories WHERE profile_id = $1 AND key = $2 AND certainty = 'confirmed')`,
			me, key).Scan(&corrected); err != nil || corrected {
			return err
		}
		return s.memories.Forget(ctx, tx, me, key)
	}
	_, err := s.memories.Remember(ctx, tx, me, memory.NewFact{Category: "personality", Key: key, Body: body,
		Visibility: visibility, Certainty: memory.Inferred, Source: memory.FromOnboarding})
	return err
}

// editSummary replaces the description with the member's words, or restores the
// original when summary is null.
func (s *Service) editSummary(ctx context.Context, r *http.Request) (any, error) {
	in, err := httpx.Decode[struct {
		Summary *string `json:"summary"`
	}](r)
	if err != nil {
		return nil, err
	}
	if in.Summary != nil {
		*in.Summary = strings.TrimSpace(*in.Summary)
		if n := utf8.RuneCountInString(*in.Summary); n == 0 || n > 600 {
			return nil, httpx.Invalid("Write a description of up to 600 characters.")
		}
	}
	return s.withResult(ctx, func(tx pgx.Tx, me uuid.UUID) error {
		var original string
		err := tx.QueryRow(ctx, `UPDATE personality_results SET edited_summary = $2, updated_at = $3 WHERE profile_id = $1
			RETURNING summary`, me, in.Summary, s.Clock()).Scan(&original)
		if errors.Is(err, pgx.ErrNoRows) {
			return errNoResult
		}
		if err != nil {
			return err
		}
		if err := s.memories.Forget(ctx, tx, me, summaryKey); err != nil {
			return err
		}
		fact := memory.NewFact{Category: "personality", Key: summaryKey, Body: original,
			Visibility: memory.Private, Certainty: memory.Inferred, Source: memory.FromOnboarding}
		if in.Summary != nil {
			fact.Certainty = memory.Confirmed
			// A memory holds 500 characters and the description 600.
			if words := []rune(*in.Summary); len(words) > 500 {
				fact.Body = string(words[:499]) + "…"
			} else {
				fact.Body = *in.Summary
			}
		} else if original == s.catalog.UnknownArchetype().Interpretation {
			return nil
		}
		_, err = s.memories.Remember(ctx, tx, me, fact)
		return err
	})
}
