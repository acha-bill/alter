package goallink

import "testing"

func TestPhrase(t *testing.T) {
	for in, want := range map[string]string{
		"Find a tennis partner":                             "a tennis partner",
		"I want to find someone to work on an app with me.": "someone to work on an app with",
		"Play squash with someone nearby":                   "someone nearby to play squash with",
		"Find a mentor for my first startup":                "a mentor for their first startup",
		"Be a mentor in design":                             "someone to mentor in design",
		"Mentor someone in product design":                  "someone to mentor in product design",
		"I'm looking for a co-founder in Toronto":           "a co-founder in Toronto",
		"A technical co-founder":                            "a technical co-founder",
		"Practise Spanish":                                  "someone to practise Spanish with",
		"I'd like to learn guitar":                          "someone to learn guitar with",
		"UX people to talk to":                              "UX people to talk to",
	} {
		if got := phrase(in); got != want {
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
