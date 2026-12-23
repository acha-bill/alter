package world

import (
	"slices"
	"testing"
	"time"

	"alter/internal/catalog"
)

func TestItinerariesFollowTheIsland(t *testing.T) {
	cat, err := catalog.Load()
	if err != nil {
		t.Fatal(err)
	}
	walks := newIsland(cat)
	if len(walks) != len(cat.Districts())+1 || len(walks[""]) != len(cat.Districts())-2 {
		t.Fatal("map should cover all destinations, with home and the place of worship left to explicit visits")
	}
	start := time.Date(2026, 6, 20, 9, 0, 0, 0, time.UTC)
	visited := map[string]bool{}
	for _, voice := range cat.Personalities() {
		a := agent{Name: "Fern", PersonalityID: voice.ID}
		if len(favourites[voice.ID]) == 0 {
			t.Fatal("missing personality preferences")
		}
		var last []string
		// The zero UUID has no stagger. These 30 stops are one complete outing.
		for i := range 30 {
			at := start.Add(time.Duration(i) * time.Minute)
			stop := walks.visit(a, at, "UTC", "")
			refresh := walks.visit(a, at.Add(59*time.Second), "UTC", "")
			id := *stop.District
			if id != *refresh.District || stop.Text != refresh.Text || slices.Contains(last, id) {
				t.Fatal("a refresh changed the stop, or a walk immediately doubled back")
			}
			if i > 0 && !slices.ContainsFunc(walks[last[len(last)-1]], func(d *catalog.District) bool { return d.ID == id }) {
				t.Fatal("walk skipped a neighbourhood")
			}
			last = append(last, id)
			if len(last) > 4 {
				last = last[1:]
			}
			visited[id] = true
		}
	}
	if len(visited) < 35 || visited["home"] || visited["worship"] {
		t.Fatal("walks should cover varied public places without inferring a sensitive interest")
	}
}

func TestStrollSchedule(t *testing.T) {
	start := time.Date(2026, 6, 20, 9, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		autonomy, category string
		minutes            []int
	}{
		{"balanced", "community", []int{2, 7, 12}},
		{"exploratory", "community", []int{2, 5, 8, 11, 14}},
		{"selective", "community", nil},
		{"exploratory", "dating", nil},
	} {
		for i := range 15 {
			now := start.Add(time.Duration(i)*time.Minute + 42*time.Second)
			departure, walk := strollStart(tc.autonomy, start, now, tc.category)
			if walk != slices.Contains(tc.minutes, i) || walk && now.Sub(departure) != 42*time.Second {
				t.Fatalf("unexpected break at minute %d for %s, %s", i, tc.autonomy, tc.category)
			}
		}
	}
}
