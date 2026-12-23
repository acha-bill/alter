package match_test

import (
	"context"
	"testing"

	"github.com/google/uuid"

	"alter/internal/match"
	"alter/internal/network/networktest"
	"alter/internal/platform/config"
)

func TestCohortDiscoveryBoundaries(t *testing.T) {
	e := networktest.New(t)
	e.Network.Config.Env = config.Development
	a, b := e.Person(t, "Ana"), e.Person(t, "Ben")
	w := match.Want{ProfileID: a.ID, Category: "sports", Topics: []string{"hiking"}, MaxDistanceKM: 25}
	e.Fact(t, b, "shareable", "interest.hiking", "Enjoys hiking")

	// The same boundary applies to an active request and a chance discovery.
	for _, active := range []bool{false, true} {
		search := match.OpenTo
		if active {
			e.Want(t, b, match.Want{Category: w.Category, Topics: w.Topics})
			search = match.Counterparts
		}
		check := func(label string, want int) {
			t.Helper()
			got, err := search(context.Background(), e.Deps.DB, w, e.Clock.Now(), &b.ID, 1)
			if err != nil {
				t.Fatal(err)
			}
			if len(got) != want {
				t.Fatalf("%s (active=%t): got %d candidates, want %d", label, active, len(got), want)
			}
		}

		e.Exec(t, `UPDATE profiles SET synthetic=true, test_cohort=NULL`)
		check("ordinary test members", 0)
		batch := uuid.New()
		e.Exec(t, `UPDATE profiles SET test_cohort=$2 WHERE id=$1`, a.ID, batch)
		check("cohort and ordinary test member", 0)
		e.Exec(t, `UPDATE profiles SET test_cohort=gen_random_uuid() WHERE id=$1`, b.ID)
		check("different cohorts", 0)
		e.Exec(t, `UPDATE profiles SET test_cohort=$2 WHERE id=$1`, b.ID, batch)
		check("same cohort", 1)
		e.Exec(t, `UPDATE profiles SET synthetic=false,test_cohort=NULL WHERE id=$1`, a.ID)
		check("member seeking a cohort agent", 1)
	}
}
