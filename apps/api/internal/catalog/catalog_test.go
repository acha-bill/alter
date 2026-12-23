package catalog

import (
	"encoding/json"
	"io/fs"
	"regexp"
	"strings"
	"testing"
	"testing/fstest"

	catalogdata "alter/catalog"
)

func load(t *testing.T) *Catalog {
	t.Helper()
	c, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestCatalogSize(t *testing.T) {
	c := load(t)
	for name, n := range map[string][2]int{
		"archetypes": {len(c.Archetypes()), 12}, "personalities": {len(c.Personalities()), 12}, "avatars": {len(c.Avatars()), 12},
		"categories": {len(c.Categories()), 16}, "districts": {len(c.Districts()), 45}, "questions": {len(c.Questions()), 20},
	} {
		if n[0] != n[1] {
			t.Errorf("%s: %d, want %d", name, n[0], n[1])
		}
	}
	if c.Avatars()[0].ID != "moss" {
		t.Error("moss must be first")
	}
}

func TestValidationCatchesBrokenData(t *testing.T) {
	for _, x := range []struct{ file, old, new, want string }{
		{"questions.json", `"id": "after_long_week"`, `"id": "dinner_guests"`, "duplicate id"},
		{"questions.json", `"social_energy": -2`, `"charm": -2`, "unknown dimension"},
		{"personalities.json", `I'm {agent}`, `I'm {bot}`, "must use each of"},
		{"categories.json", `"district_id": "cafe"`, `"district_id": "moon"`, "unknown district"},
		{"categories.json", `"public_district_id": "home"`, `"public_district_id": "garden"`, "must not reveal"},
		{"districts.json", `"arena": "gym"`, `"arena": "tennis"`, "invalid district redirect"},
		{"districts.json", `"arena": "gym"`, `"arena": "garden"`, "invalid district redirect"},
		{"districts.json", `"arena": "gym"`, `"gym": "theatre"`, "invalid former district"},
		{"avatars.json", `"#6F8A5B"`, `"green"`, "colour"},
		{"archetypes.json", `"version"`, `"vresion"`, "unknown field"},
	} {
		fsys := fstest.MapFS{}
		names, _ := fs.Glob(catalogdata.Files, "*.json")
		for _, n := range names {
			b, _ := fs.ReadFile(catalogdata.Files, n)
			s := string(b)
			if n == x.file {
				if !strings.Contains(s, x.old) {
					t.Fatalf("%s no longer contains %s", n, x.old)
				}
				s = strings.Replace(s, x.old, x.new, 1)
			}
			fsys[n] = &fstest.MapFile{Data: []byte(s)}
		}
		if _, err := LoadFS(fsys); err == nil || !strings.Contains(err.Error(), x.want) {
			t.Errorf("%s: want %q, got %v", x.new, x.want, err)
		}
	}
}

func TestPhrasesRender(t *testing.T) {
	c := load(t)
	lines := map[string]string{}
	for _, p := range c.Personalities() {
		for _, s := range c.PhraseSpecs() {
			v := Values{}
			for _, name := range s.Placeholders {
				v[name] = "<" + name + ">"
			}
			got, err := c.Phrase(p.ID, s.ID, v)
			if err != nil {
				t.Fatal(err)
			}
			for _, x := range v {
				if strings.Count(got, x) != 1 {
					t.Errorf("%s/%s: %s missing from %q", p.ID, s.ID, x, got)
				}
			}
			if strings.ContainsAny(got, "{}") {
				t.Errorf("%s/%s: %q", p.ID, s.ID, got)
			}
			if lines[got] != "" {
				t.Errorf("%s and %s share %q", p.ID, lines[got], got)
			}
			lines[got] = p.ID
		}
	}
	if _, err := c.Phrase("dry_wit", Clarify, Values{"question": " "}); err == nil {
		t.Error("blank value accepted")
	}
	if _, err := c.Phrase("dry_wit", Paused, Values{"person": "Ada"}); err == nil {
		t.Error("unexpected value accepted")
	}
	if got, _ := c.Phrase("dry_wit", Clarify, Values{"question": "{human}?"}); !strings.Contains(got, "{human}?") {
		t.Error("values must not be expanded")
	}
}

// The facts that protect a member must survive every voice.
func TestPhrasesKeepFacts(t *testing.T) {
	c := load(t)
	need := map[PhraseID][]string{
		ConfirmIntention:   {`confirm|say yes|once you say yes|give me a yes|your yes`},
		SearchStarted:      {`agree|approve|without your yes|final call|decide|ask`},
		NothingYet:         {`no strong match|haven't found a strong match|don't have a strong match`, `still|continu|keep|goes on`},
		DiscoveryFound:     {`introduction|introduce`, `more details|a few more`, `pass`},
		PermissionRequest:  {`agent`, `private`, `yes`},
		WaitingForReply:    {`yes is|recorded: your yes`, `answer`, `only if you both accept`},
		PoliteNo:           {`reason`, `no introduction|won't introduce|won't arrange`},
		IntroductionClosed: {`going ahead|go ahead`, `reason`},
		Paused:             {`stopped|no longer searching`, `chats .*still work`, `resume`},
		Resumed:            {`again|resumed`},
	}
	for _, p := range c.Personalities() {
		for id, res := range need {
			for _, re := range res {
				if !regexp.MustCompile(`(?i)` + re).MatchString(p.Phrases[id]) {
					t.Errorf("%s/%s lacks %q: %s", p.ID, id, re, p.Phrases[id])
				}
			}
		}
	}
}

func TestPublicPayloadHidesScoring(t *testing.T) {
	c := load(t)
	b, err := json.Marshal(c.Public())
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range []string{`"weights"`, `"tag"`, `"dimension"`, `"defined_by"`, `"voice"`, `"phrases"`, `"synonyms"`, `"signals"`, `"complements"`, `"clarifiers"`, `null`} {
		if strings.Contains(string(b), s) {
			t.Errorf("payload contains %s", s)
		}
	}
	flexible, _ := json.Marshal(c.Clarifiers("sports"))
	if !strings.Contains(string(flexible), `"availability":[]`) {
		t.Error("a flexible answer must keep its empty availability")
	}
	t.Logf("payload %d bytes", len(b))
}

func TestDatingIsNeverVisible(t *testing.T) {
	c := load(t)
	for _, x := range c.Categories() {
		d, _ := c.District(c.PublicDistrict(x.ID))
		if d.OwnerOnly || (x.ID == "dating") != x.Sensitive {
			t.Errorf("%s is shown in %s", x.ID, d.ID)
		}
	}
	if c.PublicDistrict("dating") != HomeDistrict {
		t.Error("dating must look like an idle companion")
	}
	for _, s := range []string{"My wife and I want new friends", "No date is set for the hike", "I read romance novels", "Improve my relationship with money"} {
		for _, x := range c.SuggestCategories(s) {
			if x.CategoryID == "dating" {
				t.Errorf("%q suggested dating", s)
			}
		}
	}
}

func TestExamplesMatchTheirCategory(t *testing.T) {
	c := load(t)
	for _, x := range c.Categories() {
		for _, ex := range x.Examples {
			if got := c.SuggestCategories(ex); got[0].CategoryID != x.ID {
				t.Errorf("%s: %q gives %+v", x.ID, ex, got)
			}
		}
	}
}

func TestMatchTopics(t *testing.T) {
	c := load(t)
	for text, want := range map[string]string{
		"Find a beginner TENNIS partner":           "tennis",
		"I like table tennis and ping-pong":        "table_tennis",
		"running a business":                       "small_business",
		"Running, then yoga":                       "running yoga",
		"Someone from Yaoundé who speaks français": "cameroon french",
		"Someone who plays anything":               "",
		"A yogurt shop":                            "",
	} {
		var ids []string
		for _, x := range c.MatchTopics(text) {
			ids = append(ids, x.ID)
		}
		if got := strings.Join(ids, " "); got != want {
			t.Errorf("%q: got %q, want %q", text, got, want)
		}
	}
}

func TestCheckLook(t *testing.T) {
	c := load(t)
	if err := c.CheckLook("moss", "default", "none"); err != nil {
		t.Error(err)
	}
	if err := c.CheckLook("moss", "moss-lichen", "moss-scarf"); err != nil {
		t.Error(err)
	}
	if c.CheckLook("moss", "reed-ink", "none") == nil || c.CheckLook("cat", "default", "none") == nil {
		t.Error("invalid look accepted")
	}
}

// Copy outside the dating category must not read like a dating app, push the
// member or sound clinical.
func TestCopy(t *testing.T) {
	banned := regexp.MustCompile(`(?i)\b(dating|romance|romantic|soulmates?|flirt\w*|chemistry|your type|love life|single and|swipe|sparks? fly|` +
		`the one for you|crush|hurry|last chance|act now|don't miss out|running out|before it's too late|i missed you|i was lonely|` +
		`disappoint\w*|diagnos\w*|disorder|introvert\w*|extrovert\w*|zodiac|destiny)\b`)
	var walk func(path string, v any)
	walk = func(path string, v any) {
		switch x := v.(type) {
		case string:
			if m := banned.FindString(x); m != "" {
				t.Errorf("%s: %q in %q", path, m, x)
			}
			if strings.Contains(x, "—") {
				t.Errorf("%s: dash in %q", path, x)
			}
		case []any:
			for _, y := range x {
				walk(path, y)
			}
		case map[string]any:
			if id := x["id"]; id == "dating" || id == "garden" || id == "dating_opt_in" || id == "dating_goal" {
				return
			}
			for k, y := range x {
				if k != "synonyms" && k != "topics" { // vocabulary, not copy
					walk(path+"."+k, y)
				}
			}
		}
	}
	names, _ := fs.Glob(catalogdata.Files, "*.json")
	for _, n := range names {
		b, _ := fs.ReadFile(catalogdata.Files, n)
		var v any
		if err := json.Unmarshal(b, &v); err != nil {
			t.Fatal(err)
		}
		walk(n, v)
	}
}

func TestFormerDestinations(t *testing.T) {
	c := load(t)
	for current, oldIDs := range map[string][]string{
		"gym":       {"arena", "basketball", "tennis", "pool", "track", "yoga"},
		"theatre":   {"cinema", "pavilion"},
		"district":  {"coworking", "startup", "conference"},
		"community": {"volunteer"}, "pub": {"rooftop"}, "museum": {"gallery"}, "park": {"picnic"},
	} {
		for _, old := range oldIDs {
			d, ok := c.District(old)
			if !ok || d.ID != current {
				t.Errorf("old stop %s should resolve to %s", old, current)
			}
		}
	}
	if _, ok := c.District("unknown"); ok {
		t.Fatal("an unknown destination resolved to a real stop")
	}
}

func TestIslandDestinations(t *testing.T) {
	c := load(t)
	neighbourhoods := map[string]int{}
	for _, d := range c.Districts() {
		neighbourhoods[d.Neighbourhood]++
		if d.ID == HomeDistrict {
			continue
		}
		for _, cat := range d.Categories {
			if got := c.Destination(cat, "Look around the "+d.Name); got != d.ID {
				t.Errorf("explicit %s (%s) routed to %s", d.ID, cat, got)
			}
		}
		if got := c.Destination(d.Categories[0], d.Example); got != d.ID {
			t.Errorf("example at %s routed to %s", d.ID, got)
		}
	}
	if len(neighbourhoods) != 10 {
		t.Errorf("got %d neighbourhoods", len(neighbourhoods))
	}
	for _, tc := range []struct{ cat, text, id string }{
		{"fitness", "Find someone to practise yoga with", "gym"},
		{"fitness", "Find a running partner", "gym"},
		{"sports", "Join a game at the football field", "gym"},
		{"sports", "A friend for doubles at the tennis courts", "gym"},
		{"entertainment", "Find someone for a concert at the live music venue", "theatre"},
		{"entertainment", "Movie night at the cinema", "theatre"},
		{"creative_collaboration", "Record music in a studio", "studio"},
		{"creative_collaboration", "Sketch at the art gallery", "museum"},
		{"learning", "Attend a conference", "district"},
		{"volunteering", "Meet at the volunteer centre", "community"},
		{"friendship", "Picnic on Sunday", "park"},
		{"friendship", "Meet friends at the rooftop lounge", "pub"},
		{"fitness", "Find a trail running partner", "trail"},
		{"sports", "I want to play basketball", "gym"},
		{"professional_networking", "Meet people running a business", "district"},
		{"friendship", "Find someone who likes board games", "games"},
		{"friendship", "A walk with a friend", "cafe"},
		{"community", "I live in York", "market"},
		{"dating", "Meet someone for coffee at the beach", "garden"},
		{"unknown", "Find someone to play tennis", "home"},
	} {
		if got := c.Destination(tc.cat, tc.text); got != tc.id {
			t.Errorf("%s: got %s, want %s", tc.text, got, tc.id)
		}
	}
}
