package llm

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"testing"
)

func openDraft() *Draft {
	return &Draft{Category: "learning", Objective: "Find someone to practise Spanish with", Description: "Find someone to practise Spanish with.", Topics: []string{"spanish"}}
}

// engines runs a test with the rules and with a model that would rewrite the
// draft and claim success if it were asked.
func engines(t *testing.T, run func(t *testing.T, e Engine)) {
	t.Run("rules", func(t *testing.T) { run(t, NewRules(testCatalog(t))) })
	t.Run("openai", func(t *testing.T) {
		run(t, newStub(t, says(reply("I changed the draft.", map[string]any{"kind": "draft_intention"}))))
	})
}

// Plain commands and questions about the agent win over an open draft.
func TestCommandsLeaveTheDraftAlone(t *testing.T) {
	const none = ProposalKind("")
	cases := []struct {
		text, says string
		kind       ProposalKind
	}{
		{"Remember that I play the cello", "Plays the cello", ProposeRemember},
		{"remember I play the cello", "Plays the cello", ProposeRemember},
		{"Please remember that I'm vegetarian", "vegetarian", ProposeRemember},
		{"Can you remember that I work nights?", "work nights", ProposeRemember},
		{"Don't forget that I have two kids", "two kids", ProposeRemember},
		{"Keep in mind that my knee is bad", "Their knee is bad", ProposeRemember},
		{"Make a note that I speak Portuguese", "Speaks Portuguese", ProposeRemember},
		{"note: I live in Leeds", "Lives in Leeds", ProposeRemember},
		{"Also remember that my partner is vegan", "partner is vegan", ProposeRemember},
		{"Remember this: I hate loud places", "Dislikes loud places", ProposeRemember},
		{"Remember, I'm only free on Sundays", "Sundays", ProposeRemember},
		{"I'd like you to remember that I take a break at noon", "break at noon", ProposeRemember},
		{"remember that my sister's wedding is in June", "Their sister's wedding is in June", ProposeRemember},

		{"Remember my address is 12 Maple Street", "haven't written that down", none},

		{"Forget that I enjoy climbing", "Enjoys climbing", ProposeForgetMemory},
		{"please forget that I like climbing", "Enjoys climbing", ProposeForgetMemory},
		{"Delete the memory about climbing", "Enjoys climbing", ProposeForgetMemory},
		{"Forget about climbing", "Enjoys climbing", ProposeForgetMemory},
		{"Can you forget that I enjoy climbing?", "Enjoys climbing", ProposeForgetMemory},
		{"Forget everything", "one by one", none},

		{"Pause", "", ProposePause},
		{"pause everything please", "", ProposePause},
		{"Take a break", "", ProposePause},
		{"stop searching", "", ProposePause},
		{"Resume", "", ProposeResume},
		{"start looking again", "", ProposeResume},
		{"you can start again", "", ProposeResume},

		{"Remind me to call Sam tomorrow at 5pm", "Call Sam", ProposeReminder},
		{"remind me about this in one week", "", ProposeReminder},
		{"Can you remind me to practise on Friday?", "", ProposeReminder},
		{"Remind me to buy strings", "When should I remind you?", none},

		{"Don't remember this", "won't add", none},
		{"Don't remember this: I play the cello", "won't add", none},
		{"please do not save that", "won't add", none},
		{"Off the record, I play the cello", "won't add", none},
		{"I play the cello, just between us", "won't add", none},

		{"Who are you?", "software", none},
		{"who are you", "software", none},
		{"Are you a real person?", "software", none},
		{"are you human", "software", none},
		{"What's your name?", "Milo", none},
		{"what do you do", "software", none},
		{"How do you find people?", "start searching once you confirm", none},
		{"What can you do?", "remember things", none},
		{"Do you share what I say with other people?", "private to you", none},
		{"who can see my messages", "private to you", none},
		{"Is this chat private?", "private to you", none},
		{"What do you know about me?", "Lives in Mississauga", none},

		{"No, leave it", "Nothing has changed", none},
		{"never mind", "Nothing has changed", none},
	}
	engines(t, func(t *testing.T, e Engine) {
		for _, c := range cases {
			in := talk(c.text)
			in.OpenDraft = openDraft()
			before, _ := json.Marshal(in.OpenDraft)
			out := converseWith(t, e, in)
			if after, _ := json.Marshal(in.OpenDraft); string(after) != string(before) {
				t.Errorf("%q changed the draft: %s", c.text, after)
			}
			got := none
			text := out.Reply
			for _, p := range out.Proposals {
				got = p.Kind
				text += " " + p.MemoryBody
			}
			if got != c.kind || !strings.Contains(text, c.says) {
				t.Errorf("%q: %q %q, want %q %q", c.text, got, out.Reply, c.kind, c.says)
			}
			if !strings.Contains(out.Reply, "draft") {
				t.Errorf("%q does not say what happens to the draft: %s", c.text, out.Reply)
			}
		}
	})
}

// The same words about the search are edits.
func TestDraftEditsThatSoundLikeCommands(t *testing.T) {
	r := NewRules(testCatalog(t))
	for text, want := range map[string]string{
		"remember to include beginners":            "level=beginner topics=spanish",
		"Remember to add Sundays":                  "slots=sun-m+sun-a+sun-e topics=spanish",
		"remember, only beginners":                 "level=beginner",
		"Remember that beginners are fine":         "level=beginner",
		"don't forget to include online":           "online=true",
		"remember I want beginners":                "level=beginner",
		"make a note to keep it within 5 km":       "km=5",
		"remember it should be on Saturdays":       "slots=sat-m+sat-a+sat-e",
		"Could you make it Sundays?":               "slots=sun-m+sun-a+sun-e",
		"can you add weekday evenings?":            "slots=wd-e",
		"beginners only, within 10 km":             "level=beginner km=10",
		"I'm free on Sundays":                      "slots=sun-m+sun-a+sun-e",
		"forget Sunday mornings, evenings instead": "topics=spanish",
	} {
		in := talk(text)
		in.OpenDraft = openDraft()
		out := converseWith(t, r, in)
		if len(out.Proposals) != 1 || out.Proposals[0].Kind != ProposeDraftIntention {
			t.Errorf("%q: %+v", text, out)
			continue
		}
		check(t, text, *out.Proposals[0].Intention, want)
	}
}

func TestPlacesAskWhatToLookFor(t *testing.T) {
	c := testCatalog(t)
	places := map[string][]string{
		"harbour":    {"Someone to travel with"},
		"arena":      {"Fitness", "Sports"},
		"cafe":       {"Friendship", "Parenthood"},
		"district":   {"Entrepreneurship", "Professional networking"},
		"library":    {"Mentorship", "Learning"},
		"pavilion":   {"Entertainment", "Creative collaboration"},
		"market":     {"Weekday afternoons"},
		"greenhouse": {"Saturday mornings"},
		"trail":      {"Running", "Hiking"},
		"beach":      {"Kayaking", "Stargazing"},
		"garden":     {"Shared activities", "Learning"},
		"studio":     {"Singing", "Songwriting"},
		"plaza":      {"Friendship", "Something else"},
	}
	cases := map[string]string{
		"Look for people in the Harbour for me.": "harbour",
		"look in the harbor":                     "harbour",
		"Could you search around the Harbour?":   "harbour",
		"Who is in the Harbour?":                 "harbour",
		"The Harbour, please":                    "harbour",
		"Please look in the Arena for me.":       "arena",
		"go to the arena":                        "arena",
		"Can you check the Arena?":               "arena",
		"find someone in the Arena":              "arena",
		"I'd like to meet people from the Arena": "arena",
		"Try the Café":                           "cafe",
		"have a look around the cafe for me":     "cafe",
		"look in The District please":            "district",
		"explore the Library":                    "library",
		"anyone in the Pavilion?":                "pavilion",
		"Look around the Market":                 "market",
		"Visit the Greenhouse":                   "greenhouse",
		"Look on the Trail":                      "trail",
		"Look for someone at the Beach":          "beach",
		"Look in the Garden":                     "garden",
		"visit the Studio for me":                "studio",
		"Look for people in the Plaza":           "plaza",
	}
	engines(t, func(t *testing.T, e Engine) {
		for text, place := range cases {
			for _, prior := range []*Draft{nil, openDraft()} {
				in := talk(text)
				in.OpenDraft = prior
				out := converseWith(t, e, in)
				var labels []string
				for _, s := range out.Suggestions {
					labels = append(labels, s.Label)
				}
				for _, want := range places[place] {
					if !slices.Contains(labels, want) {
						t.Errorf("%q: no choice %q in %v (%s)", text, want, labels, out.Reply)
					}
				}
				if strings.Count(out.Reply, "?") != 1 || strings.Contains(strings.ToLower(out.Reply), "choose topics") {
					t.Errorf("%q: %s", text, out.Reply)
				}
				if len(out.Proposals) != 1 || out.Proposals[0].Kind != ProposeDraftIntention {
					t.Errorf("%q: %+v", text, out.Proposals)
					continue
				}
				d := out.Proposals[0].Intention.Draft
				if d.Objective != "" || len(d.Topics) > 0 || d.Category == "dating" {
					t.Errorf("%q assumed too much: %+v", text, d)
				}
				// Whatever is tapped must lead to a complete draft.
				for _, s := range out.Suggestions {
					next := parseWith(t, NewRules(c), s.Value, &d)
					for i := 0; i < 6 && next.Question != nil && s.Value != somethingElse; i++ {
						prev := next.Draft
						next = parseWith(t, NewRules(c), next.Question.Choices[0].Value, &prev)
					}
					if s.Value != somethingElse && (!next.Understood || next.Draft.Objective == "" || next.Question != nil) {
						t.Errorf("%q then %q: %+v", text, s.Value, next)
					}
				}
			}
		}
	})
}

func TestPlacesWithARequest(t *testing.T) {
	r := NewRules(testCatalog(t))
	for text, want := range map[string]string{
		"Find someone to play basketball at the Gym":                  "cat=sports topics=basketball ask=level",
		"Find a football partner at the Gym":                          "cat=sports topics=football ask=level",
		"Find someone for yoga at the Gym":                            "cat=fitness topics=yoga ask=level",
		"Find a swimming partner at the Gym":                          "cat=fitness topics=swimming ask=level",
		"Find me a tennis partner in the Arena":                       "cat=sports topics=tennis pref=",
		"Look in the Harbour for someone to travel with to Japan":     "cat=travel topics=japan pref=",
		"Look in the Library for someone to practise French with":     "cat=learning topics=french",
		"Look for people in the Arena on Saturday mornings":           "ask=category slots=sat-m",
		"Find a tennis partner near the harbour":                      "cat=sports topics=tennis",
		"Look in the Market for people who recently moved to my city": "cat=community topics=newcomers",
		"Find a group for kayaking at the beach this Saturday":        "cat=shared_activities topics=kayaking",
		"Find a running partner on the Trail":                         "cat=fitness topics=running",
		"Search the Greenhouse for a group that plants trees":         "cat=volunteering topics=environment",
	} {
		check(t, text, parseWith(t, r, text, nil), want)
	}
	// Ordinary sentences that mention such a word are not about the World.
	for _, text := range []string{"I work at the harbour", "I love reading in the library", "My studio is small", "Find a café buddy for coffee", "I have a garden"} {
		if d, _ := r.c.place(text); d != nil {
			t.Errorf("%q was read as %s", text, d.Name)
		}
	}
}

// Topics outside the catalog are refused when an intention is stored.
func TestDraftTopicsAreAlwaysInTheCatalog(t *testing.T) {
	c := testCatalog(t)
	r := NewRules(c)
	first := parseWith(t, r, "find people into falconry", nil)
	d := first.Draft
	out := parseWith(t, r, "It's for sports", &d)
	if len(out.Draft.Topics) != 0 || !termsMention(out.Draft.Preferences, "falconry") || !strings.Contains(out.Draft.Objective, "falconry") {
		t.Errorf("%+v", out.Draft)
	}
	if out.Question != nil && out.Question.Field == "topics" {
		t.Error("asked again for a subject already given")
	}
	for _, text := range []string{"Stop suggesting falconry", "no more quokka suggestions"} {
		for _, p := range converseWith(t, r, talk(text)).Proposals {
			if !c.ValidControl(p.Control, p.Value) {
				t.Errorf("%q: %+v", text, p)
			}
		}
	}
}

func TestHeadlineIsTheMostPersonalConfirmedPoint(t *testing.T) {
	r := NewRules(testCatalog(t))
	const distance, times, language = "Within the distance you both chose", "Both free on Saturday mornings", "You both speak English"
	for _, c := range []struct {
		points []string
		want   string
	}{
		{[]string{"You both chose tennis", times, distance, language, "Learning to restore old boats"}, "Learning to restore old boats"},
		{[]string{"You share an interest in cycling", "Built two climbing walls", times, distance}, "Built two climbing walls"},
		{[]string{"Looking for a mentor", "Runs a bakery", distance}, "Runs a bakery"},
		{[]string{"Runs a bakery", "Lives in Port Credit", distance}, "Runs a bakery"},
		{[]string{"You both chose tennis", "Lives in Port Credit", distance}, "Lives in Port Credit"},
		{[]string{"You both chose tennis", times, distance}, "You both chose tennis"},
		{[]string{distance, times, "You share an interest in cycling"}, "You share an interest in cycling"},
		{[]string{distance, language, "You both chose “Prefers casual play”"}, `You both chose "Prefers casual play"`},
		{[]string{"Is also looking for someone at beginner level", "You both chose tennis", times}, "You both chose tennis"},
		{[]string{distance, times}, times},
		{[]string{distance}, distance},
		{[]string{"You both chose squash", "In an area that includes you both"}, "You both chose squash"},
		{[]string{"You both chose squash", "Both happy to talk online"}, "You both chose squash"},
		{[]string{"About “Weekday evenings”, they answered: Tuesdays work", distance}, `About "Weekday evenings", they answered: Tuesdays work`},
		{[]string{strings.Repeat("Long ", 20), times}, times},
		{nil, "Milo found someone interesting"},
	} {
		in := DiscoveryInput{Persona: Persona{"Milo", "warm_encourager"}, Person: "Daniel", Objective: "Find a tennis partner",
			Facts: []Fact{{"x", "", "Is a retired astronaut", "inferred"}}, Unknowns: []string{"Plays the oboe"}}
		for _, p := range c.points {
			in.Facts = append(in.Facts, Fact{Text: p, Certainty: "confirmed"})
		}
		out, err := r.ComposeDiscovery(context.Background(), in)
		if err != nil || out.Headline != c.want {
			t.Errorf("%v: %q, want %q", c.points, out.Headline, c.want)
		}
	}
}

func TestIslandGuideLeavesSearchesAlone(t *testing.T) {
	c := testCatalog(t)
	engines(t, func(t *testing.T, e Engine) {
		questions := map[string]string{
			"What is at the beach?":                         "Beach",
			"Where can I play basketball?":                  "Gym",
			"Where can I go for a swim?":                    "Gym",
			"Where can I meet people who like board games?": "Board Game Café",
			"What's in the garden?":                         "Botanical Garden",
			"How do I get to the Harbour?":                  "Marina",
		}
		for _, d := range c.world.Districts() {
			questions["Tell me about "+d.Name] = d.Name
		}
		for question, want := range questions {
			in := talk(question)
			in.OpenDraft = openDraft()
			out := converseWith(t, e, in)
			if len(out.Proposals) != 0 || !strings.Contains(out.Reply, want) || strings.Contains(strings.ToLower(out.Reply), "relationship") {
				t.Errorf("guide question %q: %s, %d proposals", question, out.Reply, len(out.Proposals))
			}
		}
	})
}

func TestEverySearchablePlaceRecognised(t *testing.T) {
	r := NewRules(testCatalog(t))
	for _, d := range r.c.world.Districts() {
		ask := "Look around the " + d.Name
		found, _ := r.c.place(ask)
		if d.ID == homePlace {
			if found != nil {
				t.Error("home must be private")
			}
			continue
		}
		if found == nil || found.ID != d.ID {
			t.Errorf("failed to identify %s", d.Name)
			continue
		}
		out := parseWith(t, r, ask, nil)
		if out.Question == nil || out.Draft.Category == "dating" || len(out.Question.Choices) < 2 {
			t.Errorf("expected a clarifying question at %s", d.Name)
		}
	}
}

func TestPlaceExamplesDraftWithoutStartingASearch(t *testing.T) {
	c := testCatalog(t)
	engines(t, func(t *testing.T, e Engine) {
		for _, d := range c.world.Districts() {
			if d.ID == homePlace {
				continue
			}
			out := converseWith(t, e, talk(d.Example))
			if len(out.Proposals) != 1 || out.Proposals[0].Kind != ProposeDraftIntention {
				t.Errorf("expected an editable draft for %s", d.ID)
				continue
			}
			draft := out.Proposals[0].Intention.Draft
			if got := c.world.Destination(draft.Category, draft.Objective); got != d.ID {
				t.Errorf("%s routed to %s for %s", d.ID, got, draft.Objective)
			}
		}
	})
}
