package match

import (
	"regexp"
	"slices"
	"strings"
	"unicode"

	"alter/internal/catalog"
)

// Matcher compares people using the catalog's vocabulary.
type Matcher struct {
	cat *catalog.Catalog
	// styles maps the label of a tap answer to its clarifier. Two people who
	// picked the same answer agree. Two who picked different ones do not.
	styles map[string]string
}

// Questions about how to do something together, where the same answer fits. The
// others, such as which side of mentoring someone is on, need opposite answers.
var symmetric = []string{"friend_style", "dating_goal", "play_style", "network_goal", "community_kind", "child_age", "parent_goal",
	"creative_terms", "outing_kind", "volunteer_kind", "fitness_goal", "general_kind"}

// New prepares a matcher.
func New(c *catalog.Catalog) *Matcher {
	m := &Matcher{cat: c, styles: map[string]string{}}
	for _, cat := range c.Categories() {
		for _, q := range c.Clarifiers(cat.ID) {
			if !slices.Contains(symmetric, q.ID) {
				continue
			}
			for _, a := range q.Answers {
				for _, p := range a.Set.Preferences {
					m.styles[strings.ToLower(p.Label)] = q.ID
				}
			}
		}
	}
	return m
}

var negative = regexp.MustCompile(`(?i)\b(?:not|never|no longer|doesn'?t|does not|don'?t|do not|isn'?t|is not|aren'?t|can'?t|cannot|won'?t|dislikes?|hates?|avoids?|without|quit|gave up|allergic)\b`)

var stop = func() map[string]bool {
	out := map[string]bool{}
	for _, w := range strings.Fields(`a an the and or of in on at to for from with by is are be been has have had do does did my their his her our your
		who that this it as i they he she we you them someone somebody person people other wants want looking likes like enjoys enjoy prefers prefer
		open very really also some any must should can into interested about more than least good experience experienced lives works work`) {
		out[w] = true
	}
	return out
}()

func words(s string) []string {
	return strings.FieldsFunc(strings.ToLower(s), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
}

// stems keeps the words that carry meaning, cut to a rough stem.
func stems(s string) []string {
	var out []string
	for _, w := range words(s) {
		if stop[w] || len(w) < 2 {
			continue
		}
		for _, end := range []string{"ing", "ers", "er", "ed", "es", "s", "e"} {
			if len(w) > len(end)+3 && strings.HasSuffix(w, end) {
				w = strings.TrimSuffix(w, end)
				break
			}
		}
		if !slices.Contains(out, w) {
			out = append(out, w)
		}
	}
	return out
}

func (m *Matcher) topicIDs(text string) []string {
	var out []string
	for _, t := range m.cat.MatchTopics(text) {
		out = append(out, t.ID)
	}
	return out
}

// factTopics are the topics a memory is about. The key counts only when it names
// a topic of the catalog.
func (m *Matcher) factTopics(f Fact) []string {
	out := m.topicIDs(f.Body)
	if _, slug, ok := strings.Cut(f.Key, "."); ok {
		if _, known := m.cat.Topic(slug); known && !slices.Contains(out, slug) {
			out = append(out, slug)
		}
	}
	return out
}

func (m *Matcher) likes(facts []Fact) map[string]Fact {
	out := map[string]Fact{}
	for _, f := range facts {
		if f.Category == "feedback" || f.Category == "boundaries" || negative.MatchString(f.Body) {
			continue
		}
		for _, t := range m.factTopics(f) {
			if _, ok := out[t]; !ok {
				out[t] = f
			}
		}
	}
	return out
}

// verdict is what is known about one condition.
type verdict struct {
	state  string
	fact   *Fact // the shareable fact behind it
	hidden bool  // the state may change a score and must read as unknown
}

func (v verdict) shown() string {
	if v.hidden {
		return Unknown
	}
	return v.state
}

// weigh looks for evidence about a condition in what is known of y. Shareable
// facts win, so hidden ones never change what an agreed answer says.
func (m *Matcher) weigh(t Term, y Side) verdict {
	topics := m.topicIDs(t.Label)
	if t.Topic != nil && *t.Topic != "" {
		topics = []string{*t.Topic}
	}
	// "Does not smoke" asks for a no, so a matching no is a yes.
	wantsNo := negative.MatchString(t.Label)
	label := stems(t.Label)
	look := func(facts []Fact) (string, *Fact) {
		for i, f := range facts {
			if f.Category == "feedback" {
				continue
			}
			hit := len(topics) > 0 && len(intersect(topics, m.factTopics(f))) > 0
			if !hit && len(label) > 0 {
				hit = float64(len(intersect(label, stems(f.Body)))) >= 0.6*float64(len(label))
			}
			if !hit {
				continue
			}
			if negative.MatchString(f.Body) != wantsNo {
				return Unmet, &facts[i]
			}
			return Met, &facts[i]
		}
		return Unknown, nil
	}
	open := y.Facts.Shareable
	if y.Headline != "" {
		open = append(slices.Clone(open), Fact{Category: "background", Body: y.Headline, Certainty: "confirmed"})
	}
	if s, f := look(open); s != Unknown {
		return verdict{state: s, fact: f}
	}
	// An ask-first fact counts as hidden until its owner says yes.
	if s, _ := look(append(slices.Clone(y.Facts.Matching), y.Facts.Ask...)); s != Unknown {
		return verdict{state: s, hidden: true}
	}
	if y.Want != nil {
		if id := m.styles[strings.ToLower(t.Label)]; id != "" {
			same, other := false, false
			for _, p := range y.Want.Preferences {
				same = same || strings.EqualFold(p.Label, t.Label)
				other = other || m.styles[strings.ToLower(p.Label)] == id
			}
			if same {
				return verdict{state: Met, fact: &Fact{Body: "You both chose “" + t.Label + "”", Certainty: "confirmed"}}
			}
			if other {
				return verdict{state: Unmet, hidden: true}
			}
		}
	}
	return verdict{state: Unknown}
}

// Find returns the fact that says yes or no to a condition, or nil.
func (m *Matcher) Find(label string, facts []Fact) *Fact {
	return m.weigh(Term{Label: label}, Side{Facts: Facts{Shareable: facts}}).fact
}

// Some matches need two different people: a mentor and a mentee, a photographer
// and a model, a visitor and a local. A role says which one somebody is and which
// one they need.
type role struct {
	is, needs     string
	isLabel       string // what may be said about them to the other side
	requireOpp    bool   // the same role on both sides is not a match
	skills        []string
	wantsTeaching bool
}

var (
	offersMentor = regexp.MustCompile(`(?i)\blooking for a mentor\b|\b(?:be|become|as) a mentor\b|\bto mentor\b|\bmentor (?:someone|people|others|founders|students|juniors?)\b|\bmentees?\b|\boffer(?:ing)? (?:guidance|mentoring|advice)\b`)
	seeksMentor  = regexp.MustCompile(`(?i)\bwilling to mentor\b|\b(?:find|need|want|for|meet) (?:me )?(?:a|an) (?:\w+ ){0,3}mentor\b`)
	teaches      = regexp.MustCompile(`(?i)\b(?:teach|tutor|help (?:someone|people|others|beginners) (?:to )?(?:learn|practi[sc]e|with))\b`)
	hostsLocal   = regexp.MustCompile(`(?i)\b(?:show(?:ing)? (?:\w+ ){0,2}around|host(?:ing)?|welcom\w+|help) (?:visitors?|travell?ers?|tourists?|people visiting|newcomers)\b|\bshow (?:visitors?|travell?ers?|people|someone|tourists?)\b|\bvisitors? to my\b|\blocal guide\b|\bmeet (?:travell?ers|visitors|people visiting)\b`)
)

// wantsLocal is a traveller asking for somebody who lives there.
var wantsLocal = regexp.MustCompile(`(?i)\b(?:a|an|some|the|meet|with|by|from) (?:\w+ )?locals?\b|\b(?:someone|somebody|people|anyone) (?:who )?(?:lives?|living|based|from) (?:there|in)\b|\blocal (?:tips|advice|friends?|people|person)\b`)

func (w *Want) text() string {
	var b strings.Builder
	b.WriteString(w.Objective + ". " + w.Description)
	for _, t := range append(slices.Clone(w.Preferences), w.Requirements...) {
		b.WriteString(". " + t.Label)
	}
	return b.String()
}

func hasLabel(w *Want, label string) bool {
	return slices.ContainsFunc(append(slices.Clone(w.Preferences), w.Requirements...), func(t Term) bool { return strings.EqualFold(t.Label, label) })
}

// roleOf reads a role from an intention. ok is false when the category has none.
func (m *Matcher) roleOf(s Side, category string) (r role, ok bool) {
	w := s.Want
	if w == nil {
		return role{}, false
	}
	switch category {
	case "mentorship":
		r = role{is: "mentee", needs: "mentor", isLabel: "Looking for a mentor", requireOpp: true}
		if hasLabel(w, "Willing to mentor") {
			return r, true
		}
		if text := w.text(); hasLabel(w, "Looking for a mentor") || offersMentor.MatchString(w.Objective) || !seeksMentor.MatchString(text) && offersMentor.MatchString(text) {
			return role{is: "mentor", needs: "mentee", isLabel: "Willing to mentor", requireOpp: true}, true
		}
		return r, true
	case "learning":
		switch {
		case teaches.MatchString(w.Objective):
			return role{is: "teacher", needs: "learner", isLabel: "Happy to teach", requireOpp: true}, true
		case hasLabel(w, "Is experienced") || w.Level == "advanced":
			return role{is: "learner", needs: "teacher", isLabel: "Wants to learn from someone experienced", wantsTeaching: true}, true
		case hasLabel(w, "Wants a skills exchange"):
			return role{is: "exchanger", needs: "exchanger", isLabel: "Wants a skills exchange"}, true
		}
		return role{is: "learner", needs: "learner", isLabel: "Also learning"}, true
	case "travel":
		switch {
		case hostsLocal.MatchString(w.Objective):
			return role{is: "local", needs: "traveller", isLabel: "Knows the place and is happy to meet visitors", requireOpp: true}, true
		case hasLabel(w, "Lives at the destination"), !hasLabel(w, "Wants a travel companion") && wantsLocal.MatchString(w.Objective):
			return role{is: "traveller", needs: "local", isLabel: "Visiting", wantsTeaching: true}, true
		}
		return role{is: "traveller", needs: "traveller", isLabel: "Travelling there too"}, true
	}
	return role{}, false
}

// skill is something one person brings to joint work.
type skill struct {
	id, label string
	re        *regexp.Regexp
}

var skills = []skill{
	{"technical", "technical skills", regexp.MustCompile(`(?i)\b(?:technical|software|engineer\w*|developer|programmer|coder|coding|cto|full.?stack|back.?end|front.?end|web development|mobile apps?)\b`)},
	{"commercial", "sales or marketing experience", regexp.MustCompile(`(?i)\b(?:marketing|marketer|sales|growth|commercial|business development|go.to.market)\b`)},
	{"funding", "funding knowledge", regexp.MustCompile(`(?i)\b(?:fund-?rais\w*|raise funding|raised funding|investors?|venture capital|angel)\b`)},
	{"design", "design skills", regexp.MustCompile(`(?i)\b(?:designers?|ux|ui design|graphic design|product design)\b`)},
	{"operations", "operations experience", regexp.MustCompile(`(?i)\b(?:operations|supply chain|logistics)\b`)},
	{"photography", "photography", regexp.MustCompile(`(?i)\b(?:photographers?|photography|photos)\b`)},
	{"modelling", "modelling", regexp.MustCompile(`(?i)\b(?:models?|modell?ing)\b`)},
	{"film", "filmmaking", regexp.MustCompile(`(?i)\b(?:film-?makers?|filmmaking|videographers?|cinematographers?|film directors?|video editors?)\b`)},
	{"acting", "acting", regexp.MustCompile(`(?i)\b(?:actors?|actress\w*|acting|performers?)\b`)},
	{"writing", "writing", regexp.MustCompile(`(?i)\b(?:writers?|authors?|screenwriters?|scriptwriters?|lyricists?|poets?|screenwriting)\b`)},
	{"music", "music", regexp.MustCompile(`(?i)\b(?:musicians?|singers?|vocalists?|guitarists?|pianists?|drummers?|bassists?|composers?|music producers?|beatmakers?)\b`)},
	{"illustration", "illustration", regexp.MustCompile(`(?i)\b(?:illustrators?|illustration|painters?|animators?)\b`)},
}

func skillsIn(s string) []string {
	var out []string
	for _, k := range skills {
		if k.re.MatchString(s) {
			out = append(out, k.id)
		}
	}
	return out
}

func skillLabel(id string) string {
	for _, k := range skills {
		if k.id == id {
			return k.label
		}
	}
	return id
}

// usesSkills lists the categories where people look for what they lack.
func usesSkills(category string) bool {
	return category == "entrepreneurship" || category == "creative_collaboration"
}

var sought = regexp.MustCompile(`(?i)\b(?:find|looking for|look for|need|needs|seeking|searching for|meet|want|join)\b([^.;!?]*)`)
var aside = regexp.MustCompile(`(?i)\b(?:for (?:my|a|an|our)|to (?:help|work|build|shoot|make|start|join)|who|interested in|on a|because|i'?m|i am|as an?)\b.*$`)

// soughtSkills is what somebody needs in the other person: the noun after "find"
// and any condition that names a skill, never what they say about themselves.
func soughtSkills(w *Want) []string {
	var out []string
	add := func(s string) {
		for _, x := range skillsIn(s) {
			if !slices.Contains(out, x) {
				out = append(out, x)
			}
		}
	}
	for _, t := range append(slices.Clone(w.Requirements), w.Preferences...) {
		add(t.Label)
	}
	if m := sought.FindStringSubmatch(w.Objective); m != nil {
		s := m[1]
		if cut := aside.ReplaceAllString(s, ""); strings.TrimSpace(cut) != "" {
			s = cut
		}
		add(s)
		if i := strings.Index(strings.ToLower(m[1]), " with "); i >= 0 {
			add(m[1][i:]) // "a co-founder with marketing experience"
		}
	}
	return out
}

// ownSkills returns skills backed by facts that may be stated, and by the rest.
func ownSkills(s Side) (open map[string]Fact, hidden map[string]bool) {
	open, hidden = map[string]Fact{}, map[string]bool{}
	facts := s.Facts.Shareable
	if s.Headline != "" {
		facts = append(slices.Clone(facts), Fact{Body: s.Headline, Certainty: "confirmed"})
	}
	usable := func(f Fact) bool {
		return !negative.MatchString(f.Body) && f.Category != "feedback" && f.Category != "boundaries" && f.Category != "preferences"
	}
	for _, f := range facts {
		if usable(f) {
			for _, k := range skillsIn(f.Body) {
				if _, ok := open[k]; !ok {
					open[k] = f
				}
			}
		}
	}
	for _, f := range append(slices.Clone(s.Facts.Matching), s.Facts.Ask...) {
		if usable(f) {
			for _, k := range skillsIn(f.Body) {
				hidden[k] = true
			}
		}
	}
	if s.Want != nil {
		// What they told only their own agent may help a score and is never repeated.
		for _, line := range regexp.MustCompile(`[.\n!?]`).Split(s.Want.Description, -1) {
			if regexp.MustCompile(`(?i)\b(?:i'?m|i am|as a|my (?:background|job|work)|i (?:do|work|have|build|run|shoot|write|play))\b`).MatchString(line) {
				for _, k := range skillsIn(aside.ReplaceAllString(line, "") + " " + selfPart(line)) {
					hidden[k] = true
				}
			}
		}
		for _, k := range soughtSkills(s.Want) {
			if _, ok := open[k]; !ok && len(s.Want.Description) > 0 {
				delete(hidden, k) // the skill they ask for in the same breath
			}
		}
	}
	return open, hidden
}

var selfRE = regexp.MustCompile(`(?i)\b(?:i'?m|i am|as) an? ([^,.;]*?)(?:\b(?:looking|and need|who needs|seeking|searching|hoping|wanting)\b|$)`)

func selfPart(line string) string {
	if m := selfRE.FindStringSubmatch(line); m != nil {
		return m[1]
	}
	return ""
}

var levelWords = map[string]*regexp.Regexp{
	"beginner":     regexp.MustCompile(`(?i)\b(?:beginners?|novice|just starting|new to|never played|learning)\b`),
	"intermediate": regexp.MustCompile(`(?i)\bintermediate\b`),
	"advanced":     regexp.MustCompile(`(?i)\b(?:advanced|expert|competitive|semi-?pro|fluent|native)\b`),
}

// ownLevel finds a stated level for one of the topics.
func (m *Matcher) ownLevel(facts []Fact, topics []string) (string, *Fact) {
	for i, f := range facts {
		if len(topics) > 0 && len(intersect(topics, m.factTopics(f))) == 0 {
			continue
		}
		for _, l := range []string{"beginner", "intermediate", "advanced"} {
			if levelWords[l].MatchString(f.Body) && !negative.MatchString(f.Body) {
				return l, &facts[i]
			}
		}
	}
	return "", nil
}

// speaks lists the languages somebody has said they speak, as topic ids.
func (m *Matcher) speaks(s Side) []string {
	var out []string
	add := func(text string) {
		for _, t := range m.cat.MatchTopics(text) {
			if t.Group == "languages" && !slices.Contains(out, t.ID) {
				out = append(out, t.ID)
			}
		}
	}
	for _, l := range s.Languages {
		add(languageName(l))
	}
	for _, f := range s.Facts.Shareable {
		if regexp.MustCompile(`(?i)\b(?:speaks?|fluent|native|mother tongue)\b`).MatchString(f.Body) && !negative.MatchString(f.Body) {
			add(f.Body)
		}
	}
	return out
}

var languageCodes = map[string]string{"en": "English", "fr": "French", "es": "Spanish", "pt": "Portuguese", "de": "German", "it": "Italian",
	"nl": "Dutch", "ar": "Arabic", "zh": "Mandarin", "ja": "Japanese", "ko": "Korean", "hi": "Hindi", "ur": "Urdu", "pa": "Punjabi", "bn": "Bengali",
	"ta": "Tamil", "gu": "Gujarati", "fa": "Persian", "tr": "Turkish", "ru": "Russian", "uk": "Ukrainian", "pl": "Polish", "el": "Greek", "he": "Hebrew",
	"sw": "Swahili", "yo": "Yoruba", "ig": "Igbo", "ha": "Hausa", "am": "Amharic", "zu": "Zulu", "vi": "Vietnamese", "th": "Thai", "tl": "Tagalog"}

func languageName(s string) string {
	code, _, _ := strings.Cut(strings.ToLower(strings.TrimSpace(s)), "-")
	if n := languageCodes[code]; n != "" {
		return n
	}
	return strings.TrimSpace(s)
}

func (m *Matcher) topicLabel(id string) string {
	if t, ok := m.cat.Topic(id); ok {
		return t.Label
	}
	return strings.ReplaceAll(id, "_", " ")
}
