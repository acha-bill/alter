package match_test

import (
	"testing"

	"alter/internal/catalog"
	"alter/internal/match"
)

func TestReplyStartsFromTheSharedGoal(t *testing.T) {
	cat, err := catalog.Load()
	if err != nil {
		t.Fatal(err)
	}
	m := match.New(cat)
	for in, x := range map[string]struct{ category, want string }{
		"make new friends": {"friendship", "Make new friends"},
		"I want to find someone to work on an app with me.": {"general", "Find someone to work on an app with me"},
		"Find someone to walk my dog with":                  {"shared_activities", "Find someone to walk their dog with"},
		"Find a tennis partner, I'm a beginner":             {"sports", "Find a tennis partner, they’re a beginner"},
		"a tennis partner":                                  {"sports", "Find a tennis partner"},
		"Find a designer for my app":                        {"entrepreneurship", "Be a designer for their app"},
		"Meet designers":                                    {"entrepreneurship", "Offer design skills"},
	} {
		if got, _ := m.Reply(match.Want{Category: x.category, Objective: in}, in); got != x.want {
			t.Errorf("%q: %q, want %q", in, got, x.want)
		}
	}
}
