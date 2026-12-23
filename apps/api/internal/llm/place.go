package llm

import (
	"regexp"
	"slices"
	"strings"
)

// District is a named place in the World. Members point their agent at one, as in
// "look in the Arena for me".
type District struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
}

type placePattern struct {
	district *District
	re       *regexp.Regexp // group 1 is the place with the words that lead to it
	bare     *regexp.Regexp // the place alone, as in "The Arena, please"
}

const homePlace = "home" // where the agent rests. Nothing is searched for there.

var (
	placeAskRE = regexp.MustCompile(`(?i)^(?:(?:please|hey|hi|ok|okay|so|and|then|now|just|can you|could you|will you|would you|i(?:'?d| would) like you to|i want you to|let'?s|why don'?t you|how about you|maybe|go and|go)[, ]+)*(?:look|looking|search|find|go|going|check|explore|try|visit|head|scout|hunt|have a (?:look|walk|wander)|take a (?:look|walk|wander)|see|start|walk|wander|send|meet|bring|introduce|ask|keep (?:looking|searching))\b`)
	placeWhoRE = regexp.MustCompile(`(?i)^(?:is there |are there |do you (?:see|know) |what about |how about )?(?:who|who's|whos|anyone|anybody|any|someone|somebody|people|what|what's|whats)\b`)
	placeSeek  = regexp.MustCompile(`(?i)\bi(?:'?d| would)? (?:like|love|want|need) (?:to (?:meet|find|see|explore|visit|try|go|look)|people|someone|somebody)\b`)
	placeCome  = regexp.MustCompile(`(?i)^your agent comes here to look for (.+?)\.?$`)
)

// placeNoise is what is left of a request that names a place and nothing else.
var placeNoise = wordSet(`look looking search searching find go going check explore try visit head scout hunt walk wander see start send bring introduce ask keep
have take over out around please hey hi ok okay just let lets maybe there know new nice good interesting right today now tonight bit quick happens happening like want need love`)

func (c *Catalog) indexPlaces() {
	c.places = nil
	for i := range c.Districts {
		d := &c.Districts[i]
		if d.ID == homePlace {
			continue
		}
		name := regexp.QuoteMeta(strings.ToLower(foldPlace(strings.TrimPrefix(d.Name, "The "))))
		name = strings.ReplaceAll(name, "harbour", "harbou?r")
		c.places = append(c.places, placePattern{d,
			regexp.MustCompile(`(?i)\b((?:(?:in|into|inside|at|on|around|to|from|over|by|through|of|for|check|try|visit|explore|search|is|happens in)\s+)+(?:the\s+)?` + name + `)\b`),
			regexp.MustCompile(`(?i)^(?:please,?\s+)?(?:the\s+)?` + name + `(?:,?\s+please)?[.!?]*$`)})
	}
}

func foldPlace(s string) string { return strings.NewReplacer("é", "e", "É", "E").Replace(s) }

// place finds a World place in a request and returns the text without it. A
// statement such as "I work at the harbour" is not a request.
func (c *Catalog) place(text string) (*District, string) {
	s := foldPlace(text)
	for _, p := range c.places {
		if p.bare.MatchString(s) {
			return p.district, ""
		}
	}
	if !placeAskRE.MatchString(s) && !placeWhoRE.MatchString(s) && !placeSeek.MatchString(s) {
		return nil, text
	}
	for _, p := range c.places {
		if m := p.re.FindStringSubmatchIndex(s); m != nil {
			rest := strings.Join(strings.Fields(s[:m[2]]+" "+s[m[3]:]), " ")
			return p.district, strings.Trim(rest, " ,.!?")
		}
	}
	return nil, text
}

func (c *Catalog) categoriesIn(district string) []string {
	var out []string
	for _, x := range c.Categories {
		if x.DistrictID == district {
			out = append(out, x.ID)
		}
	}
	return out
}

// searchPlace answers a request that names a place in the World. What belongs
// there is known, so the agent asks which of it the member wants. It returns
// false when the sentence is an ordinary request that only mentions a place.
func (r *Rules) searchPlace(text string, prior *Draft, read func(string) ParseResult) (ParseResult, bool) {
	d, rest := r.c.place(text)
	if d == nil {
		return ParseResult{}, false
	}
	here := r.c.categoriesIn(d.ID)
	if len(here) == 0 {
		return ParseResult{}, false
	}
	found := Draft{}
	if slices.ContainsFunc(words(rest), func(w string) bool { return !placeNoise[w] && !stopWords[w] && !genericWords[w] }) {
		out := read(rest)
		if out.Draft.Category != "" {
			if slices.Contains(here, out.Draft.Category) {
				return out, true
			}
			// "Tennis by the harbour" is about a real harbour.
			plain := read(text)
			if slices.ContainsFunc(plain.Draft.Topics, func(t string) bool {
				return strings.Contains(foldPlace(t), strings.Fields(strings.ToLower(foldPlace(d.Name)))[1])
			}) {
				return out, true
			}
			return plain, true
		}
		found = out.Draft // keep days, distances and topics for the answer
	}
	return ParseResult{Draft: r.placeDraft(found, here), Question: r.placeQuestion(d, here), settled: true}, true
}

// placeDraft files the wish at once when only one kind of search belongs there.
// Dating is never assumed.
func (r *Rules) placeDraft(d Draft, here []string) Draft {
	d.Objective, d.Description, d.Category = "", "", ""
	if len(here) == 1 && here[0] != "general" && !r.c.catByID[here[0]].Sensitive {
		d.Category = here[0]
	}
	return d
}

func (r *Rules) placeQuestion(d *District, here []string) *Question {
	intro := d.Name + " is one of my places to look."
	if m := placeCome.FindStringSubmatch(d.Description); m != nil {
		where := "In "
		switch d.ID {
		case "trail":
			where = "On "
		case "beach", "market", "arena", "pavilion":
			where = "At "
		}
		intro = where + strings.Replace(d.Name, "The ", "the ", 1) + ", I look for " + strings.TrimSuffix(m[1], ".") + "."
	}
	choice := func(id string) Choice {
		l := r.c.categoryLabel(id)
		return Choice{l, "It's for " + strings.ToLower(l[:1]) + l[1:]}
	}
	if len(here) > 1 {
		q := &Question{Field: "category", Text: intro + " What should I look for?"}
		for _, id := range here {
			q.Choices = append(q.Choices, choice(id))
		}
		return q
	}
	id := here[0]
	switch {
	case id == "general":
		q := r.categoryQuestion(nil, false)
		q.Text = d.Name + " is for requests that don't belong to one particular place. What should I look for?"
		return q
	case r.c.catByID[id].Sensitive:
		return &Question{Field: "category", Text: d.Name + " is for " + strings.ToLower(r.c.categoryLabel(id)) + ", and only if you turn it on. What should I look for?",
			Choices: []Choice{choice(id), {"Something else", somethingElse}}}
	}
	q := r.next(Draft{Category: id})
	if id == "travel" {
		if x := r.clarifierQuestion("travel_need", "preferences"); x != nil {
			q = x
		}
	}
	if q == nil {
		return r.categoryQuestion(here, true)
	}
	// The Beach is for shared outings, including more than indoor entertainment.
	if d.ID == "beach" && q.Field == "topics" {
		q.Choices = nil
		for _, topic := range []string{"kayaking", "hiking", "stargazing", "pottery", "cooking", "photography"} {
			if x := r.c.topicByID[topic]; x != nil {
				q.Choices = append(q.Choices, Choice{x.Label, x.Label})
			}
		}
		q.Choices = append(q.Choices, Choice{"No preference", "No preference"})
	}
	q.Text = intro + " " + q.Text
	return q
}
