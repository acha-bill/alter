package match_test

import (
	"context"
	"testing"

	"alter/internal/match"
	"alter/internal/network"
	"alter/internal/network/networktest"
)

const (
	toronto = "Toronto, Ontario, Canada"
	ottawa  = "Ottawa, Ontario, Canada"
	ontario = "Ontario, Canada"
	canada  = "Canada"
)

// A province or country covers every place inside it. Two cities still use distance.
func TestAreasDecideWhoIsNear(t *testing.T) {
	for _, c := range []struct {
		name, a, b string
		online     bool
		want       bool
	}{
		{name: "a province and a city in it", a: ontario, b: toronto, want: true},
		{name: "the same province", a: ontario, b: ontario, want: true},
		{name: "a country and a city in it", a: canada, b: toronto, want: true},
		{name: "a country and a province in it", a: canada, b: ontario, want: true},
		{name: "a province and a city outside it", a: ontario, b: "Montréal, Quebec, Canada"},
		{name: "two provinces", a: ontario, b: "Quebec, Canada"},
		{name: "two countries", a: canada, b: "United States"},
		{name: "a province and a city with its name", a: ontario, b: "Ontario, California, United States"},
		{name: "a country and a state with its name", a: "Georgia", b: "Atlanta, Georgia, United States"},
		{name: "two far cities in one province", a: toronto, b: ottawa},
		{name: "two provinces, both online", a: ontario, b: "Quebec, Canada", online: true, want: true},
		{name: "a province and no place", a: ontario, b: ""},
	} {
		for _, turn := range []string{"first", "second"} {
			t.Run(c.name+"/"+turn+" searches", func(t *testing.T) {
				t.Parallel()
				e := networktest.New(t)
				a, b := e.Person(t, "Ana"), e.Person(t, "Ben")
				e.Live(t, a, c.a)
				e.Live(t, b, c.b)
				if turn == "second" {
					a, b = b, a
				}
				w := match.Want{Category: "sports", Topics: []string{"tennis"}, RemoteOK: c.online}
				e.Want(t, b, w)
				e.Explore(t, e.Want(t, a, w))
				if got := e.Count(t, `SELECT count(*) FROM discoveries`) == 2; got != c.want {
					t.Errorf("introduced = %v, want %v", got, c.want)
				}
			})
		}
	}
}

// An old city name without a province could be one of several cities, so it is not an area.
func TestBareCityNameIsNotAnArea(t *testing.T) {
	e := networktest.New(t)
	a, b := e.Person(t, "Ana"), e.Person(t, "Ben")
	e.Exec(t, `UPDATE profiles SET area_label = 'London', location = NULL`)
	w := match.Want{Category: "sports", Topics: []string{"tennis"}}
	e.Want(t, b, w)
	e.Explore(t, e.Want(t, a, w))
	if n := e.Count(t, `SELECT count(*) FROM discoveries`); n != 0 {
		t.Errorf("%d cards", n)
	}
}

// Somebody who only shares the interest is found through an area too.
func TestAreaReachesPeopleWhoDidNotAsk(t *testing.T) {
	e := networktest.New(t)
	ctx := context.Background()
	a, inside, outside := e.Person(t, "Ana"), e.Person(t, "Ben"), e.Person(t, "Cy")
	e.Live(t, a, ontario)
	e.Live(t, inside, ottawa)
	e.Live(t, outside, "Montréal, Quebec, Canada")
	for _, m := range []string{"interest.tennis", "interest.hiking"} {
		e.Fact(t, inside, "shareable", m, "Enjoys it")
		e.Fact(t, outside, "shareable", m, "Enjoys it")
	}
	open, err := match.OpenTo(ctx, e.Deps.DB, match.Want{ProfileID: a.ID, Category: "sports", Topics: []string{"tennis"}, MaxDistanceKM: 25}, e.Clock.Now(), nil, 10)
	if err != nil || len(open) != 1 || open[0].ID != inside.ID || open[0].Metres != nil {
		t.Errorf("open to it: %+v %v", open, err)
	}
	seen, err := match.Wanderable(ctx, e.Deps.DB, a.ID, []string{"tennis", "hiking"}, nil, nil, 25, e.Clock.Now(), 10)
	if err != nil || len(seen) != 1 || seen[0].ID != inside.ID {
		t.Errorf("looking around: %+v %v", seen, err)
	}
	e.Want(t, outside, match.Want{Category: "sports", Topics: []string{"tennis"}})
	why, err := match.Obstacles(ctx, e.Deps.DB, match.Want{ProfileID: a.ID, Category: "sports", Topics: []string{"tennis"}, MaxDistanceKM: 25}, e.Clock.Now())
	if err != nil || why.NoPlace || why.Area != ontario || why.Same != 1 || why.Far != 1 {
		t.Errorf("obstacles: %+v %v", why, err)
	}
}

// Someone who moves into a chosen area is introduced without a new search.
func TestNewcomerInsideAnArea(t *testing.T) {
	e := networktest.New(t)
	a, b := e.Person(t, "Ana"), e.Person(t, "Ben")
	e.Live(t, a, ontario)
	e.Live(t, b, "Montréal, Quebec, Canada")
	w := match.Want{Category: "sports", Topics: []string{"tennis"}}
	e.Want(t, a, w)
	e.Want(t, b, w)
	arrive := func(want int) {
		t.Helper()
		if _, err := e.Deps.Jobs.Insert(context.Background(), network.NewcomerArgs{ProfileID: b.ID}, nil); err != nil {
			t.Fatal(err)
		}
		e.WorkJobs(t)
		if n := e.Count(t, `SELECT count(*) FROM discoveries`); n != want {
			t.Errorf("%d cards, want %d", n, want)
		}
	}
	arrive(0)
	e.Live(t, b, ottawa)
	arrive(2)
}
