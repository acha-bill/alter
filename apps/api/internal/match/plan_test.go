package match_test

import (
	"context"
	"slices"
	"testing"
	"time"

	"alter/internal/match"
	"alter/internal/network/networktest"
)

// The candidate queries stay fast with 10,000 members around one city.
func TestCandidatesAmongTenThousand(t *testing.T) {
	if testing.Short() {
		t.Skip("generates 10,000 profiles")
	}
	e := networktest.New(t)
	ctx := context.Background()
	me := e.Person(t, "Ana")
	e.Exec(t, `SELECT setseed(0.42)`)
	e.Exec(t, `INSERT INTO profiles (auth_subject, email, first_name, birth_date, area_label, location, languages, onboarding_step, email_verified_at)
		SELECT 'gen-' || n, 'gen' || n || '@example.test', 'G' || n, '1990-01-01', 'Toronto',
		       ST_Project('SRID=4326;POINT(-79.38 43.65)'::geography, random() * 80000, random() * 6.28), '{en}', 'done', now()
		FROM generate_series(1, 10000) n`)
	e.Exec(t, `INSERT INTO agents (profile_id, name, avatar_id, personality_id) SELECT id, 'Gen', 'moss', 'dry_wit' FROM profiles WHERE auth_subject LIKE 'gen-%'`)
	topics := `(ARRAY['tennis','golf','hiking','running','cooking','chess','guitar','cinema','pottery','yoga'])[1 + floor(random() * 10)::int]`
	e.Exec(t, `INSERT INTO intentions (profile_id, category, objective, topics, status, activated_at)
		SELECT id, (ARRAY['sports','friendship','fitness','entertainment','shared_activities'])[1 + floor(random() * 5)::int], 'Find someone', ARRAY[`+topics+`], 'active', now()
		FROM profiles WHERE auth_subject LIKE 'gen-%'`)
	e.Exec(t, `INSERT INTO memories (profile_id, category, key, body, visibility, source)
		SELECT p.id, 'interests', 'interest.' || x, 'Enjoys ' || x, 'shareable', 'manual' FROM profiles p, LATERAL (SELECT DISTINCT unnest(ARRAY[`+topics+`,`+topics+`,`+topics+`]) x WHERE p.id IS NOT NULL) y
		WHERE auth_subject LIKE 'gen-%'`)
	e.Exec(t, `ANALYZE`)
	w := match.Want{ProfileID: me.ID, Category: "sports", Topics: []string{"tennis"}, MaxDistanceKM: 25, Autonomy: "balanced"}
	for name, run := range map[string]func() (int, error){
		"counterparts": func() (int, error) {
			x, err := match.Counterparts(ctx, e.Deps.DB, w, e.Clock.Now(), nil, 40)
			return len(x), err
		},
		"open to it": func() (int, error) {
			x, err := match.OpenTo(ctx, e.Deps.DB, w, e.Clock.Now(), nil, 20)
			return len(x), err
		},
		"looking around": func() (int, error) {
			x, err := match.Wanderable(ctx, e.Deps.DB, me.ID, []string{"tennis", "hiking"}, nil, []string{"dating"}, 25, e.Clock.Now(), 40)
			return len(x), err
		},
	} {
		var took []time.Duration
		n := 0
		for range 7 {
			start := time.Now()
			var err error
			if n, err = run(); err != nil {
				t.Fatal(name, err)
			}
			took = append(took, time.Since(start))
		}
		slices.Sort(took)
		t.Logf("%s: %d candidates, fastest %v, median %v, slowest %v", name, n, took[0], took[3], took[6])
		if n == 0 {
			t.Errorf("%s found nobody", name)
		}
		// The fastest run: the others also measure whatever else the machine does.
		if took[0] > 100*time.Millisecond {
			t.Errorf("%s: fastest %v is over 100 ms", name, took[0])
		}
	}
}
