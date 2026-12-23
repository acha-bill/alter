package profile

import (
	"context"
	"net/http"
	"slices"

	"github.com/jackc/pgx/v5"

	"alter/internal/platform/httpx"
)

func (s *Service) confirmEligibility(ctx context.Context, r *http.Request) (any, error) {
	in, err := httpx.Decode[struct {
		FirstName string `json:"first_name"`
	}](r)
	if err != nil {
		return nil, err
	}
	name, err := cleanName(in.FirstName)
	if err != nil {
		return nil, err
	}
	return s.change(ctx, func(tx pgx.Tx, me Me) error {
		if !me.EmailVerified {
			return errEmailFirst
		}
		if me.OnboardingStep != "eligibility" {
			return nil
		}
		_, err := tx.Exec(ctx, `UPDATE profiles SET first_name = $2, onboarding_step = 'personality', updated_at = $3
   WHERE id = $1`, me.ID, name, s.Clock())
		return err
	})
}

var steps = []string{"eligibility", "personality", "agent", "about", "privacy", "intention", "done"}

// requirements says what must exist before a step counts as complete, and what to
// tell the member until then. A step that is not listed needs only their tap.
var requirements = map[string]struct{ sql, message string }{
	"personality": {`SELECT EXISTS (SELECT 1 FROM personality_results WHERE profile_id = $1)`,
		"Finish the personality check first. You can skip any question."},
	"agent": {`SELECT EXISTS (SELECT 1 FROM agents WHERE profile_id = $1)`,
		"Choose your agent's look and personality and give it a name first."},
	"about": {`SELECT EXISTS (SELECT 1 FROM profiles WHERE id = $1 AND (area_label <> '' OR location IS NOT NULL))
		OR EXISTS (SELECT 1 FROM memories WHERE profile_id = $1 AND key NOT LIKE 'personality.%')`,
		"Tell your agent one thing about you first, such as an interest, when you are free or your area."},
	"intention": {`SELECT EXISTS (SELECT 1 FROM intentions WHERE profile_id = $1 AND status NOT IN ('draft', 'cancelled'))`,
		"Choose what your agent should look for first and confirm it."},
}

func (s *Service) completeStep(ctx context.Context, r *http.Request) (any, error) {
	in, err := httpx.Decode[struct {
		Step string `json:"step"`
	}](r)
	if err != nil {
		return nil, err
	}
	wanted := slices.Index(steps, in.Step)
	if wanted < 0 {
		return nil, httpx.Invalid("That is not a setup step.")
	}
	return s.change(ctx, func(tx pgx.Tx, me Me) error {
		current := slices.Index(steps, me.OnboardingStep)
		if wanted < current || me.OnboardingStep == "done" {
			return nil // finished earlier, for example on another device
		}
		if wanted > current {
			return httpx.Conflict("step_not_ready", "Finish the earlier setup steps first.")
		}
		if me.OnboardingStep == "eligibility" {
			return errNameFirst
		}
		if need, ok := requirements[me.OnboardingStep]; ok {
			var met bool
			if err := tx.QueryRow(ctx, need.sql, me.ID).Scan(&met); err != nil {
				return err
			}
			if !met {
				return httpx.Conflict("step_not_ready", need.message)
			}
		}
		_, err := tx.Exec(ctx, `UPDATE profiles SET onboarding_step = $2, updated_at = $3 WHERE id = $1`,
			me.ID, steps[current+1], s.Clock())
		return err
	})
}
