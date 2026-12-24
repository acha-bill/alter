package match_test

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"alter/internal/catalog"
	"alter/internal/match"
	"alter/internal/network/networktest"
	"alter/internal/platform/testkit"
)

type person struct {
	facts [][3]string // visibility, key, body
	want  *match.Want
	langs string
	km    float64
}

func pref(labels ...string) (ts []match.Term) {
	for _, l := range labels {
		ts = append(ts, match.Term{Label: l})
	}
	return ts
}

func share(key, body string) [3]string { return [3]string{"shareable", key, body} }

// met reports whether a search for a's intention introduces a to b.
func met(t *testing.T, e *networktest.Env, a, b person) bool {
	t.Helper()
	var ms [2]testkit.Member
	for i, p := range []person{a, b} {
		m := e.Person(t, fmt.Sprintf("P%d", i))
		if p.langs != "" {
			e.Exec(t, `UPDATE profiles SET languages = $2 WHERE id = $1`, m.ID, strings.Split(p.langs, ","))
		}
		if p.km > 0 {
			e.Move(t, m, p.km)
		}
		for _, f := range p.facts {
			e.Fact(t, m, f[0], f[1], f[2])
		}
		ms[i] = m
	}
	if b.want != nil {
		e.Want(t, ms[1], *b.want)
	}
	e.Explore(t, e.Want(t, ms[0], *a.want))
	return e.Count(t, `SELECT count(*) FROM discoveries`) == 2
}

func TestComplementaryAndSharedMatches(t *testing.T) {
	same := func(category, topic string) (person, person) {
		w := match.Want{Category: category, Topics: []string{topic}}
		x := w
		return person{want: &w}, person{want: &x}
	}
	type test struct {
		name string
		a, b person
		want bool
	}
	tests := []test{
		{"mentor and mentee", person{want: &match.Want{Category: "mentorship", Objective: "Find a product management mentor", Topics: []string{"product_management"}}},
			person{want: &match.Want{Category: "mentorship", Objective: "Mentor someone in product management", Topics: []string{"product_management"}},
				facts: [][3]string{share("background.product_management", "Ten years in product management")}}, true},
		{"two mentees", person{want: &match.Want{Category: "mentorship", Objective: "Find a product management mentor", Topics: []string{"product_management"}}},
			person{want: &match.Want{Category: "mentorship", Objective: "Find a mentor for product management", Topics: []string{"product_management"}}}, false},
		{"co-founders with different skills", person{want: &match.Want{Category: "entrepreneurship", Objective: "Find a technical co-founder", Topics: []string{"saas"}},
			facts: [][3]string{share("background.sales", "Eight years in sales and marketing")}},
			person{want: &match.Want{Category: "entrepreneurship", Objective: "Find a co-founder with marketing experience", Topics: []string{"saas"}},
				facts: [][3]string{share("background.software_engineering", "Software engineer")}}, true},
		{"two people missing the same skill", person{want: &match.Want{Category: "entrepreneurship", Objective: "Find a technical co-founder", Topics: []string{"saas"}},
			facts: [][3]string{share("background.sales", "Works in sales")}},
			person{want: &match.Want{Category: "entrepreneurship", Objective: "Find a technical co-founder", Topics: []string{"saas"}},
				facts: [][3]string{share("background.marketing", "Works in marketing")}}, false},
		{"language exchange", person{langs: "en", want: &match.Want{Category: "learning", Objective: "Practise French", Topics: []string{"french"}, Preferences: pref("Wants a skills exchange")}},
			person{langs: "fr", want: &match.Want{Category: "learning", Objective: "Practise English", Topics: []string{"english"}, Preferences: pref("Wants a skills exchange")}}, true},
		{"photographer and model", person{want: &match.Want{Category: "creative_collaboration", Objective: "Find a model for a portrait series", Topics: []string{"photography"}},
			facts: [][3]string{share("background.photography", "Portrait photographer")}},
			person{want: &match.Want{Category: "creative_collaboration", Objective: "Find a photographer to build a portfolio", Topics: []string{"photography"}},
				facts: [][3]string{share("background.modelling", "Part-time model")}}, true},
		{"traveller and local", person{want: &match.Want{Category: "travel", Objective: "Meet a local in Japan", Topics: []string{"japan"}, Preferences: pref("Lives at the destination")}},
			person{km: 5000, want: &match.Want{Category: "travel", Objective: "Show visitors around Japan", Topics: []string{"japan"}}}, true},
		{"a traveller who asks for a local in plain words", person{want: &match.Want{Category: "travel", Objective: "Visit Japan and meet a local", Topics: []string{"japan"}}},
			person{km: 5000, want: &match.Want{Category: "travel", Objective: "Show visitors around Japan", Topics: []string{"japan"}}}, true},
		{"different subjects", person{want: &match.Want{Category: "sports", Topics: []string{"tennis"}}}, person{want: &match.Want{Category: "sports", Topics: []string{"golf"}}}, false},
		{"someone who did not ask", person{want: &match.Want{Category: "sports", Topics: []string{"tennis"}}}, person{facts: [][3]string{share("interest.tennis", "Plays tennis")}}, true},
		{"a hidden interest is no reason to write", person{want: &match.Want{Category: "sports", Topics: []string{"tennis"}}}, person{facts: [][3]string{{"matching", "interest.tennis", "Plays tennis"}}}, false},
	}
	for _, x := range [][2]string{{"friendship", "hiking"}, {"entertainment", "cinema"}, {"community", "cameroonian"}, {"parenthood", "toddlers"},
		{"fitness", "running"}, {"volunteering", "food_banks"}, {"professional_networking", "data_science"}, {"shared_activities", "pottery"},
		{"general", "gardening"}, {"sports", "tennis"}} {
		a, b := same(x[0], x[1])
		tests = append(tests, test{"same " + x[0], a, b, true})
	}
	for _, c := range tests {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			if got := met(t, networktest.New(t), c.a, c.b); got != c.want {
				t.Errorf("introduced = %v, want %v", got, c.want)
			}
		})
	}
}

// Every rule is tried with the searcher and with the other person as its subject.
func TestExclusionsHoldBothWays(t *testing.T) {
	type env = networktest.Env
	on := func(sql string) func(*testing.T, *env, testkit.Member, testkit.Member) {
		return func(t *testing.T, e *env, x, _ testkit.Member) { e.Exec(t, sql, x.ID) }
	}
	base := match.Want{Category: "sports", Topics: []string{"tennis"}, Availability: []string{"sat_morning"}, Level: "beginner"}
	controls := `INSERT INTO discovery_controls (profile_id, excluded_categories, excluded_topics) VALUES ($1, `
	fails := func(visibility string) func(*testing.T, *env, testkit.Member, testkit.Member) {
		return func(t *testing.T, e *env, x, y testkit.Member) {
			e.Exec(t, `UPDATE intentions SET requirements = '[{"label": "Does not smoke", "topic": null}]' WHERE profile_id = $1`, x.ID)
			e.Fact(t, y, visibility, "preference.smoking", "Smokes")
		}
	}
	for _, c := range []struct {
		name string
		do   func(t *testing.T, e *env, x, y testkit.Member)
		one  bool // only applies to the person found
	}{
		{name: "none", do: nil},
		{name: "suspended", do: on(`UPDATE profiles SET suspended_at = now() WHERE id = $1`)},
		{name: "deleted", do: on(`UPDATE profiles SET deleted_at = now() WHERE id = $1`)},
		{name: "paused", do: on(`UPDATE agents SET paused_at = now() WHERE profile_id = $1`)},
		{name: "not discoverable", one: true, do: on(`UPDATE profiles SET discoverable = false WHERE id = $1`)},
		{name: "blocked", do: func(t *testing.T, e *env, x, y testkit.Member) {
			e.Exec(t, `INSERT INTO blocks (blocker_id, blocked_id) VALUES ($1, $2)`, x.ID, y.ID)
		}},
		{name: "connected before", do: func(t *testing.T, e *env, x, y testkit.Member) {
			e.Exec(t, `INSERT INTO connections (a_id, b_id, category, ended_at) VALUES (LEAST($1::uuid, $2::uuid), GREATEST($1::uuid, $2::uuid), 'sports', now())`, x.ID, y.ID)
		}},
		{name: "met before", do: func(t *testing.T, e *env, x, y testkit.Member) {
			e.Exec(t, `INSERT INTO investigations (category, seeker_id, candidate_id, pair_key, state, closed_reason)
				VALUES ('sports', $1::uuid, $2::uuid, $3, 'closed', 'not_going_ahead')`, x.ID, y.ID, "earlier")
		}},
		{name: "category excluded", do: on(controls + `'{sports}', '{}')`)},
		{name: "topic excluded", do: on(controls + `'{}', '{tennis}')`)},
		{name: "no common language", do: on(`UPDATE profiles SET languages = '{pt}' WHERE id = $1`)},
		{name: "expired", do: on(`UPDATE intentions SET expires_at = now() - interval '1 hour' WHERE profile_id = $1`)},
		{name: "paused intention", do: on(`UPDATE intentions SET status = 'paused' WHERE profile_id = $1`)},
		{name: "no location", do: on(`UPDATE profiles SET location = NULL WHERE id = $1`)},
		{name: "beyond one distance limit", do: func(t *testing.T, e *env, x, y testkit.Member) {
			e.Move(t, y, 12)
			e.Exec(t, `UPDATE intentions SET max_distance_km = 10 WHERE profile_id = $1`, x.ID)
		}},
		{name: "other times", do: on(`UPDATE intentions SET availability = '{sun_evening}' WHERE profile_id = $1`)},
		{name: "another level", do: on(`UPDATE intentions SET level = 'advanced' WHERE profile_id = $1`)},
		{name: "requirement fails", do: fails("shareable")},
		{name: "requirement secretly fails", do: fails("matching")},
		{name: "exclusion met", do: func(t *testing.T, e *env, x, y testkit.Member) {
			e.Exec(t, `UPDATE intentions SET exclusions = '[{"label": "Golf", "topic": "golf"}]' WHERE profile_id = $1`, x.ID)
			e.Fact(t, y, "shareable", "interest.golf", "Plays golf")
		}},
	} {
		for _, who := range []string{"found", "searching"} {
			if c.one && who == "searching" {
				continue
			}
			t.Run(c.name+"/"+who, func(t *testing.T) {
				t.Parallel()
				e := networktest.New(t)
				a, b := e.Person(t, "Ana"), e.Person(t, "Ben")
				e.Want(t, b, base)
				id := e.Want(t, a, base)
				want := 0
				switch {
				case c.do == nil:
					want = 2 // proves the pair fits when nothing is in the way
				case who == "found":
					c.do(t, e, b, a)
				default:
					c.do(t, e, a, b)
				}
				e.Explore(t, id)
				if n := e.Count(t, `SELECT count(*) FROM discoveries`); n != want {
					t.Errorf("%d cards, want %d", n, want)
				}
			})
		}
	}
}

func TestDatingNeedsTwoActiveIntentions(t *testing.T) {
	for _, c := range []struct {
		name   string
		active [2]bool
		want   int
	}{{"neither", [2]bool{}, 0}, {"searcher only", [2]bool{true, false}, 0}, {"found only", [2]bool{false, true}, 0}, {"both", [2]bool{true, true}, 2}} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			e := networktest.New(t)
			w := match.Want{Category: "dating", Topics: []string{"cooking"}}
			var ids [2]testkit.Member
			for i := range ids {
				ids[i] = e.Person(t, fmt.Sprintf("P%d", i))
				e.Fact(t, ids[i], "shareable", "interest.cooking", "Loves cooking")
			}
			if c.active[1] {
				e.Want(t, ids[1], w)
			}
			id := e.Want(t, ids[0], w)
			if !c.active[0] {
				e.Exec(t, `UPDATE intentions SET status='paused' WHERE id=$1`, id)
			}
			e.Explore(t, id)
			if n := e.Count(t, `SELECT count(*) FROM discoveries`); n != c.want {
				t.Errorf("%d cards, want %d", n, c.want)
			}
		})
	}
}

// Whoever pays must not come first or be found more easily.
func TestPlanChangesNothing(t *testing.T) {
	e := networktest.New(t)
	ctx := context.Background()
	a := e.Person(t, "Ana")
	w := match.Want{Category: "sports", Topics: []string{"tennis"}}
	for i := range 6 {
		m := e.Person(t, fmt.Sprintf("M%d", i))
		e.Move(t, m, float64(i+1))
		e.Want(t, m, w)
	}
	id := e.Want(t, a, w)
	order := func() []match.Candidate {
		x, _, err := match.LoadWant(ctx, e.Deps.DB, id, e.Clock.Now())
		if err != nil {
			t.Fatal(err)
		}
		cs, err := match.Counterparts(ctx, e.Deps.DB, x, e.Clock.Now(), nil, 40)
		if err != nil || len(cs) != 6 {
			t.Fatalf("%d candidates, %v", len(cs), err)
		}
		return cs
	}
	before := order()
	e.Exec(t, `INSERT INTO subscriptions (profile_id, status) SELECT id, 'active' FROM profiles WHERE first_name IN ('M5', 'M3')`)
	for i, c := range order() {
		if c.ID != before[i].ID {
			t.Fatal("a subscription changed the order")
		}
	}
}

func TestHiddenEvidenceReadsAsUnknown(t *testing.T) {
	cat, err := catalog.Load()
	if err != nil {
		t.Fatal(err)
	}
	m, near := match.New(cat), 1000.0
	run := func(f match.Facts) match.Result {
		a := match.Want{Category: "sports", Topics: []string{"tennis"}, MaxDistanceKM: 25, Preferences: pref("Enjoys hiking")}
		b := match.Want{Category: "sports", Topics: []string{"tennis"}, MaxDistanceKM: 25}
		return m.Compare("sports", match.Side{Want: &a}, match.Side{Want: &b, Facts: f}, &near)
	}
	hiking := []match.Fact{{Category: "interests", Key: "interest.hiking", Body: "Enjoys hiking", Certainty: "confirmed"}}
	none := run(match.Facts{})
	for name, f := range map[string]match.Facts{"matching only": {Matching: hiking}, "ask first": {Ask: hiking}} {
		got := run(f)
		if fmt.Sprint(got.A.Checks, got.A.Open, got.A.Reasons, got.Shared) != fmt.Sprint(none.A.Checks, none.A.Open, none.A.Reasons, none.Shared) {
			t.Errorf("%s: the card differs from knowing nothing", name)
		}
		if got.A.Score <= none.A.Score {
			t.Errorf("%s: the score should improve", name)
		}
	}
}
