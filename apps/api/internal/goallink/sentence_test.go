package goallink

import (
	"slices"
	"testing"
)

func TestSentence(t *testing.T) {
	names := []string{"Spanish", "Japan"}
	for in, want := range map[string]string{
		"make new friends":                                  "wants to make new friends",
		"I want to make new friends!":                       "wants to make new friends",
		"i want make new friends":                           "wants to make new friends",
		"Find a tennis partner":                             "is looking for a tennis partner",
		"find tennis partner":                               "is looking for a tennis partner",
		"I want to find someone to work on an app with me.": "is looking for someone to work on an app with",
		"Play squash with someone nearby":                   "wants to play squash with someone nearby",
		"Find a mentor for my first startup":                "is looking for a mentor for their first startup",
		"Be a mentor in design":                             "wants to be a mentor in design",
		"Mentor someone in product design":                  "wants to mentor someone in product design",
		"Mentor for my startup":                             "is looking for a mentor for their startup",
		"I'm looking for a co-founder in Toronto":           "is looking for a co-founder in Toronto",
		"A technical co-founder":                            "is looking for a technical co-founder",
		"Practise Spanish":                                  "wants to practise Spanish",
		"Spanish conversation partner":                      "is looking for a Spanish conversation partner",
		"I'd like to learn guitar":                          "wants to learn guitar",
		"I’d like a running buddy":                          "is looking for a running buddy",
		"Hi, please find me a chess group":                  "is looking for a chess group",
		"UX people to talk to":                              "is looking for UX people to talk to",
		"Study buddy for biology":                           "is looking for a study buddy for biology",
		"Study biology with someone":                        "wants to study biology with someone",
		"Running partner":                                   "is looking for a running partner",
		"Running with other people":                         "is interested in running with other people",
		"Meet other parents in the US":                      "wants to meet other parents in the US",
		"Find someone to teach me guitar":                   "is looking for someone to teach them guitar",
		"Get better at chess":                               "wants to get better at chess",
		"Find out how others started a business":            "wants to find out how others started a business",
		"Need help moving":                                  "is looking for help moving",
		"New friends, coffee and maybe hiking":              "is looking for new friends, coffee and maybe hiking",
		"Arrange a play date for my 5 year old":             "wants to arrange a play date for their 5 year old",
		"Share local tips about Cameroon":                   "wants to share local tips about Cameroon",
		"Exchange Spanish lessons for guitar lessons":       "wants to exchange Spanish lessons for guitar lessons",
		// Words an owner wrote for a link before it followed the goal.
		"someone nearby to play squash with": "is looking for someone nearby to play squash with",
		// What it can't word stays as it was written.
		"I’m a beginner looking for a tennis partner": "has a goal: “I’m a beginner looking for a tennis partner”",
		"My startup needs a CTO":                      "has a goal: “My startup needs a CTO”",
		"Trouver des amis":                            "has a goal: “Trouver des amis”",
		"Badminton on Sundays":                        "has a goal: “Badminton on Sundays”",
		"!":                                           "has a goal: “”",
	} {
		if got := sentence(in, func(w string) bool { return slices.Contains(names, w) }); got != want {
			t.Errorf("%q: %q, want %q", in, got, want)
		}
	}
}

func TestCodes(t *testing.T) {
	seen := map[string]bool{}
	for range 1000 {
		c := newCode()
		if !validCode(c) || seen[c] {
			t.Fatal("bad or repeated code", c)
		}
		seen[c] = true
	}
	for _, bad := range []string{"", "short", "AAAAAAAAAAAAAAAA", "aaaaaaaaaaaaaaa1", "aaaaaaaaaaaaaaaaa"} {
		if validCode(bad) {
			t.Error("accepted", bad)
		}
	}
}
