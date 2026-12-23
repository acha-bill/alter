package world_test

import (
	"fmt"
	"testing"

	"alter/internal/match"
	"alter/internal/network/networktest"
	"alter/internal/platform/testkit"
)

type state struct {
	Activity struct {
		State, Text string
		District    *string
		Partner     *struct{ Name string }
	}
	Neighbours []struct{ Look struct{ Name string } }
	Totals     struct {
		ExploringNow *int `json:"exploring_now"`
	}
	LastSeq int64 `json:"last_seq"`
}

func TestWorldFollowsRealActivity(t *testing.T) {
	e := networktest.New(t)
	ana, ben, cy := e.Person(t, "Ana"), e.Person(t, "Ben"), e.Person(t, "Cy")
	at := func(m testkit.Member) state { return testkit.Call[state](t, e.Env, m, "GET", "/v1/world", nil, 200) }
	if s := at(ana); s.Activity.State != "home" || s.LastSeq != 0 || len(s.Neighbours) != 0 {
		t.Errorf("%+v", s)
	}
	w := match.Want{Category: "sports", Topics: []string{"tennis"}, Requirements: []match.Term{{Label: "Owns a racket"}}}
	id := e.Want(t, ana, w)
	if s := at(ana); s.Activity.State != "exploring" || *s.Activity.District != "arena" {
		t.Errorf("%+v", s.Activity)
	}
	w.Requirements = nil
	e.Want(t, ben, w)
	e.Explore(t, id)
	if s := at(ana); s.Activity.State != "waiting" || s.Activity.Partner == nil || s.Activity.Partner.Name != "Benbot" {
		t.Errorf("%+v", s.Activity)
	}
	if s := at(cy); s.Activity.State != "home" || s.LastSeq != 0 || len(s.Neighbours) != 0 {
		t.Errorf("a bystander sees %+v", s)
	}
	e.Exec(t, `INSERT INTO connections (a_id, b_id, category) VALUES (LEAST($1::uuid, $2::uuid), GREATEST($1::uuid, $2::uuid), 'sports')`, ana.ID, cy.ID)
	if s := at(ana); len(s.Neighbours) != 1 || s.Neighbours[0].Look.Name != "Cybot" {
		t.Errorf("%+v", s.Neighbours)
	}
	e.Exec(t, `UPDATE agents SET paused_at = now() WHERE profile_id = $1`, ana.ID)
	if s := at(ana); s.Activity.State != "paused" || s.Activity.Partner != nil {
		t.Errorf("%+v", s.Activity)
	}

	type page struct {
		Items []struct {
			Seq  int64
			Refs map[string]string
		}
		LastSeq int64 `json:"last_seq"`
	}
	all := testkit.Call[page](t, e.Env, ana, "GET", "/v1/world/events", nil, 200)
	rest := testkit.Call[page](t, e.Env, ana, "GET", fmt.Sprintf("/v1/world/events?after=%d", all.Items[0].Seq), nil, 200)
	if len(rest.Items) != len(all.Items)-1 || rest.LastSeq != all.LastSeq {
		t.Errorf("%d then %d events", len(all.Items), len(rest.Items))
	}
}

func TestSmallCrowdsAreNotCounted(t *testing.T) {
	e := networktest.New(t)
	for i := range 12 {
		m := e.Person(t, fmt.Sprintf("M%d", i))
		c := "sports"
		if i >= 9 {
			c = "dating"
		}
		e.Want(t, m, match.Want{Category: c, Topics: []string{"tennis"}})
	}
	e.Exec(t, `UPDATE intentions SET last_explored_at = now()`)
	m := e.Person(t, "Ana")
	total := func() *int { return testkit.Call[state](t, e.Env, m, "GET", "/v1/world", nil, 200).Totals.ExploringNow }
	if n := total(); n != nil {
		t.Errorf("nine people and some dating were reported as %d", *n)
	}
	e.Exec(t, `UPDATE intentions SET category = 'sports'`)
	if n := total(); n == nil || *n != 12 {
		t.Errorf("%v", n)
	}
}

// Simulated members are labelled wherever their agent appears; real ones carry no label.
func TestSimulatedMembersAreLabelled(t *testing.T) {
	type raw struct {
		Activity   struct{ Partner map[string]any }
		Neighbours []struct{ Look map[string]any }
	}
	for _, simulated := range []bool{true, false} {
		e := networktest.New(t)
		ana, ben, cy := e.Person(t, "Ana"), e.Person(t, "Ben"), e.Person(t, "Cy")
		e.Exec(t, `UPDATE profiles SET synthetic = $1 WHERE id <> $2`, simulated, ana.ID)
		e.Want(t, ben, match.Want{Category: "sports", Topics: []string{"tennis"}})
		e.Explore(t, e.Want(t, ana, match.Want{Category: "sports", Topics: []string{"tennis"}, Requirements: []match.Term{{Label: "Owns a racket"}}}))
		e.Exec(t, `INSERT INTO connections (a_id, b_id, category) VALUES (LEAST($1::uuid, $2::uuid), GREATEST($1::uuid, $2::uuid), 'sports')`, ana.ID, cy.ID)
		s := testkit.Call[raw](t, e.Env, ana, "GET", "/v1/world", nil, 200)
		if s.Activity.Partner == nil || len(s.Neighbours) != 1 {
			t.Fatalf("%+v", s)
		}
		for where, look := range map[string]map[string]any{"partner": s.Activity.Partner, "neighbour": s.Neighbours[0].Look} {
			label, present := look["test_member"]
			if look["name"] == nil || present != simulated || simulated && label != true {
				t.Errorf("simulated %v, %s: %v", simulated, where, look)
			}
		}
	}
}
