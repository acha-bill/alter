package profile

import (
	"context"
	"net/http"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"

	"alter/internal/platform/httpx"
)

const dateLayout = "2006-01-02"

// oldEnough reports whether someone born on birth is 18 by the calendar in loc.
// Someone born on 29 February comes of age on 1 March in other years.
func oldEnough(birth, now time.Time, loc *time.Location) bool {
	y, m, d := now.In(loc).Date()
	return !birth.AddDate(18, 0, 0).After(time.Date(y, m, d, 0, 0, 0, 0, time.UTC))
}

func (s *Service) isAdult(me Me) bool {
	if me.BirthDate == nil {
		return false
	}
	birth, err := time.Parse(dateLayout, *me.BirthDate)
	return err == nil && oldEnough(birth, s.Clock(), location(me.Timezone))
}

func location(name string) *time.Location {
	if loc, err := time.LoadLocation(name); err == nil {
		return loc
	}
	return time.UTC
}

func (s *Service) confirmEligibility(ctx context.Context, r *http.Request) (any, error) {
	in, err := httpx.Decode[struct {
		FirstName string `json:"first_name"`
		BirthDate string `json:"birth_date"`
	}](r)
	if err != nil {
		return nil, err
	}
	name, err := cleanName(in.FirstName)
	if err != nil {
		return nil, err
	}
	birth, err := time.Parse(dateLayout, in.BirthDate)
	if err != nil || birth.Year() < 1900 || birth.After(s.Clock().AddDate(0, 0, 1)) {
		return nil, httpx.Invalid("Enter your birth date as a real date, such as 1990-05-21.")
	}
	return s.change(ctx, func(tx pgx.Tx, me Me) error {
		if me.OnboardingStep != "eligibility" {
			if me.BirthDate != nil && *me.BirthDate == in.BirthDate {
				return nil // a repeated tap
			}
			return httpx.Conflict("birth_date_set", "Your birth date is already confirmed. Contact support if it is wrong.")
		}
		if !me.EmailVerified {
			return errEmailFirst
		}
		if !oldEnough(birth, s.Clock(), location(me.Timezone)) {
			return errUnderAge // rolls back, so nothing is stored
		}
		_, err := tx.Exec(ctx, `UPDATE profiles SET first_name = $2, birth_date = $3, onboarding_step = 'personality', updated_at = $4
			WHERE id = $1`, me.ID, name, birth, s.Clock())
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
			return errAgeFirst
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
