package llm

import (
	"context"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"
)

// Rules is the deterministic engine. The same input always gives the same
// output: it keeps no state, reads no clock and uses no randomness.
type Rules struct{ c *Catalog }

// NewRules returns the engine that needs no key.
func NewRules(c *Catalog) *Rules { return &Rules{c: c} }

// Name implements Engine.
func (r *Rules) Name() string { return "rules" }

var categoryChoiceRE = regexp.MustCompile(`(?i)^(it'?s |this is |that'?s )?(?:mainly |mostly |about |for )*(.+?)\.?$`)

// ParseIntention implements Engine.
func (r *Rules) ParseIntention(ctx context.Context, in ParseInput) (ParseResult, error) {
	if err := ctx.Err(); err != nil {
		return ParseResult{}, err
	}
	text := cleanText(in.Text, MaxParseText)
	if text == "" {
		return ParseResult{}, ErrInput
	}
	if s := screen(text); s != nil {
		return screenedParse(s, in.Prior), nil
	}
	text, _ = dropInjection(scrubContact(text))
	now := in.Now
	if !now.IsZero() {
		now = now.In(in.Member.location())
	}
	return r.parse(text, in.Prior, now), nil
}

// parse reads text and returns a draft that always obeys the contract.
func (r *Rules) parse(text string, prior *Draft, now time.Time) ParseResult {
	out := r.read(text, prior, now)
	if out.Understood && out.Draft.Category != "" && out.Draft.Objective == "" {
		out.Draft.Objective = r.objectiveFor(out.Draft)
	}
	out.Draft = r.c.cleanDraft(out.Draft, now)
	return out
}

func (r *Rules) read(text string, prior *Draft, now time.Time) ParseResult {
	d := Draft{}
	if prior != nil {
		d = cloneDraft(*prior)
	}
	if text == "" {
		return ParseResult{Draft: d, Question: r.unclear(d)}
	}
	pending := (*Question)(nil)
	if prior != nil {
		pending = r.next(d)
		if res, ok := r.tapped(text, d, pending); ok {
			return res
		}
	}
	// An unchanged map example already has a curated category. Still extract
	// the details and ask any pending questions. A single edit takes the normal
	// interpretation path and may lead to a completely different destination.
	if category := r.c.placeExamples[text]; category != "" {
		out := r.readPlain(text, nil, now, category)
		out.settled = true
		return out
	}
	if out, ok := r.searchPlace(text, prior, func(s string) ParseResult { return r.readPlain(s, prior, now, "") }); ok {
		return out
	}
	return r.readPlain(text, prior, now, "")
}

// readPlain reads a sentence without looking for places in the World.
func (r *Rules) readPlain(text string, prior *Draft, now time.Time, exampleCategory string) ParseResult {
	d := Draft{}
	var pending *Question
	if prior != nil {
		d = cloneDraft(*prior)
		pending = r.next(d)
	}
	p := newParse(r.c, text, prior, now)
	p.read()
	id, candidates := p.category()
	if exampleCategory != "" {
		id = exampleCategory
	}

	// A complete new request replaces the draft instead of being mixed into it.
	fresh := prior == nil || prior.Category == "" && prior.Objective == ""
	if !fresh && id != "" && id != prior.Category && prior.Category != "" && startsSearch(p) && !p.correcting() && len(p.ts) >= 4 {
		fresh, prior, pending = true, nil, nil
		d = Draft{}
	}

	before := cloneDraft(d)
	switch {
	case fresh:
		d.Category = id
	case prior.Category == "":
		d.Category = id
	case id != "" && id != prior.Category && p.correcting() && p.signals > 0:
		d.Category = id
	}
	question := r.apply(p, &d, fresh, pending)
	r.setObjective(p, &d, before, fresh)
	if fresh || !draftsEqual(before, d) {
		if d.Description == "" {
			d.Description = cut(sentence(text), maxDescription)
		} else if !strings.Contains(d.Description, strings.TrimRight(text, ".!? ")) {
			d.Description = cut(d.Description+"\n"+sentence(text), maxDescription)
		}
	}

	changed := !draftsEqual(before, d)
	if d.Category == "" {
		res := ParseResult{Draft: d, Understood: false}
		if fresh && !p.meaningful() {
			res.Draft = Draft{}
			if prior != nil {
				res.Draft = cloneDraft(*prior)
			}
		}
		res.Question = r.categoryQuestion(candidates, len(candidates) > 0)
		return res
	}
	if !fresh && !changed {
		if question != nil {
			return ParseResult{Draft: before, Understood: true, Question: question}
		}
		q := pending
		if q == nil {
			q = r.unclear(d)
		}
		return ParseResult{Draft: before, Understood: false, Question: q}
	}
	if question == nil {
		question = r.next(d)
		if p.selfLevel != "" && question != nil && question.Field == "level" {
			question = selfLevelQuestion(p.selfLevel)
		}
	}
	return ParseResult{Draft: d, Understood: true, Question: question}
}

func startsSearch(p *parse) bool {
	return p.has("find", "looking for", "look for", "want to meet", "like to meet", "meet", "connect me", "need a", "need someone", "searching for", "find me")
}

func (p *parse) correcting() bool {
	return p.has("actually", "instead", "rather", "sorry", "i meant", "change", "make it", "make that", "not", "no longer", "scratch that", "correction", "update", "switch")
}

func (p *parse) adding() bool {
	return p.has("also", "as well", "too", "add", "plus", "both", "and also", "in addition")
}

// meaningful is false for greetings, keyboard noise and single stray words.
func (p *parse) meaningful() bool {
	if len(p.topics) > 0 || len(p.termTopic) > 0 || p.fallback != "" || p.avail.stated || p.distance > 0 || p.signals > 0 || startsSearch(p) || p.perhapsRo {
		return true
	}
	return false
}

// tapped handles answers that match an offered choice word for word.
func (r *Rules) tapped(text string, d Draft, pending *Question) (ParseResult, bool) {
	key := phraseKey(words(text))
	if key == "" {
		return ParseResult{}, false
	}
	if d.Category == "" && key == phraseKey(words(somethingElse)) {
		return ParseResult{Draft: d, Question: r.categoryQuestion(nil, false)}, true
	}
	if m := categoryChoiceRE.FindStringSubmatch(text); m != nil && (d.Category == "" || m[1] != "") {
		for _, x := range r.c.Categories {
			if phraseKey(words(m[2])) == phraseKey(words(x.Label)) {
				d.Category = x.ID
				if d.Objective == "" {
					d.Objective = r.objectiveFor(d)
				}
				return ParseResult{Draft: d, Understood: true, Question: r.next(d)}, true
			}
		}
	}
	if d.Category == "" {
		return ParseResult{}, false
	}
	// The question being answered comes first; other clarifiers of the same
	// category are accepted so a client can offer them directly.
	if pending != nil && unknownAnswer(text) {
		switch pending.Field {
		case "level":
			d.Level = "any"
		case "availability":
			d.Availability = []string{}
		case "topics":
			d.Topics = []string{}
		case "max_distance_km":
			return ParseResult{}, false
		default:
			for _, ch := range pending.Choices {
				if strings.Contains(strings.ToLower(ch.Value), "haven't decided") || strings.Contains(strings.ToLower(ch.Value), "prefer not") {
					return r.tapped(ch.Value, d, nil)
				}
			}
			// Nothing records "I don't know" here, so stop asking.
			return ParseResult{Draft: d, Understood: true}, true
		}
		return ParseResult{Draft: d, Understood: true, Question: r.next(d)}, true
	}
	cat := r.c.catByID[d.Category]
	if cat == nil {
		return ParseResult{}, false
	}
	for _, cid := range cat.ClarifierIDs {
		cl := r.c.clarByID[cid]
		if cl == nil {
			continue
		}
		for _, a := range cl.Answers {
			if a.empty || phraseKey(words(a.Label)) != key {
				continue
			}
			mergeSet(&d, a.Set)
			return ParseResult{Draft: d, Understood: true, Question: r.next(d)}, true
		}
	}
	return ParseResult{}, false
}

var unknownRE = regexp.MustCompile(`(?i)^(?:um+,? |well,? |honestly,? )?(?:i (?:really )?(?:don'?t|do not) (?:know|mind|care)(?: yet| really)?|i'?m not sure(?: yet)?|not sure(?: yet)?|no idea|dunno|idk|no preference|any(?:thing)?(?: is fine)?|whatever|either(?: is fine)?|doesn'?t matter|it doesn'?t matter|skip(?: this| that)?|you (?:choose|decide)|up to you|unsure|surprise me|haven'?t decided(?: yet)?|i haven'?t decided)[.! ]*$`)

func unknownAnswer(s string) bool { return unknownRE.MatchString(strings.TrimSpace(s)) }

// apply copies what the sentence said into the draft and returns a question if
// something it said is ambiguous.
func (r *Rules) apply(p *parse, d *Draft, fresh bool, pending *Question) *Question {
	var ask *Question
	cat := r.c.catByID[d.Category]
	usesLevel := cat != nil && slices.Contains(cat.ClarifierIDs, "level")

	// Topics
	topics := slices.Clone(p.topics)
	if len(topics) == 0 && fresh {
		topics = append(topics, p.termTopic...)
	}
	if len(topics) == 0 && p.fallback != "" {
		topics = []string{p.fallback}
	}
	if len(topics) == 0 && !fresh && pending != nil && pending.Field == "topics" {
		if t := p.bareAnswer(); t != "" {
			topics = []string{t}
		}
	}
	topics = r.relevantTopics(topics, d.Category, p)
	for _, t := range p.negTopics {
		d.Topics = slices.DeleteFunc(d.Topics, func(x string) bool { return x == t })
	}
	if len(topics) > 0 {
		if !p.adding() {
			d.Preferences = slices.DeleteFunc(d.Preferences, func(t Term) bool { return strings.HasPrefix(t.Label, interestLead) })
		}
		added := slices.DeleteFunc(slices.Clone(topics), func(x string) bool { return slices.Contains(d.Topics, x) })
		switch {
		case fresh || len(d.Topics) == 0:
			d.Topics = topics
		case len(added) == 0:
			if p.has("only", "just") {
				d.Topics = topics
			}
		case p.adding():
			d.Topics = append(d.Topics, added...)
		case p.correcting():
			d.Topics = topics
		default:
			old, neu := joinAnd(r.labels(d.Topics)), joinAnd(r.labels(added))
			ask = &Question{Field: "topics", Text: fmt.Sprintf("Should I look for %s instead of %s, or for both?", neu, old), Choices: []Choice{
				{neu + " only", neu + " instead of " + old}, {"Both", "Both " + old + " and " + neu}}}
		}
	}
	if len(d.Topics) > maxTopics {
		d.Topics = d.Topics[:maxTopics]
	}

	// Times
	a := p.avail
	switch {
	case len(a.slots) > 0:
		got := subtract(a.slots, a.minus)
		if !fresh && len(d.Availability) > 0 && p.adding() {
			got = orderSlots(append(got, d.Availability...))
		}
		d.Availability = got
	case len(a.minus) > 0:
		base := d.Availability
		if len(base) == 0 {
			base = allSlots
		}
		if left := subtract(base, a.minus); len(left) > 0 {
			d.Availability = left
		} else {
			ask = r.clarifierQuestion("when", "availability")
		}
	case a.flexible:
		d.Availability = []string{}
	}
	if len(a.days) > 0 {
		label := "Prefers " + joinAnd(dedupe(a.days))
		d.Preferences = slices.DeleteFunc(d.Preferences, func(t Term) bool {
			return strings.HasPrefix(t.Label, "Prefers ") && strings.Contains(t.Label, "day")
		})
		d.Preferences = append(d.Preferences, Term{Label: label})
	}
	if a.date != nil {
		d.ExpiresAt = utc(a.date)
	}
	if p.expires != nil {
		d.ExpiresAt = utc(p.expires)
	}

	if p.distance > 0 {
		d.MaxDistanceKM = &p.distance
	} else if p.distAsk {
		ask = &Question{Field: "max_distance_km", Text: "How far is that in kilometres?", Choices: []Choice{{"Within 5 km", "Within 5 km"}, {"Within 15 km", "Within 15 km"}, {"Within 25 km", "Within 25 km"}, {"Within 50 km", "Within 50 km"}}}
	}
	if p.remote != nil {
		d.RemoteOK = p.remote
	}
	if p.mode != "" && (fresh || p.mode == "group" || p.has("one person", "just one", "one on one", "one to one", "not a group")) {
		d.Mode = p.mode
		if p.mode == "one_to_one" {
			d.GroupSize = nil
		}
	}
	if p.groupSize > 0 {
		d.GroupSize = &p.groupSize
	}
	if p.groupAsk {
		ask = &Question{Field: "group_size", Text: fmt.Sprintf("I can bring together up to %d people, counting you. How many would you like?", maxGroup), Choices: []Choice{{"4 people", "A group of 4"}, {"8 people", "A group of 8"}, {"12 people", "A group of 12"}}}
	}
	if p.level != "" {
		if usesLevel || cat == nil {
			d.Level = p.level
		} else if p.level == "advanced" && !termsMention(append(p.reqs, p.prefs...), "experience") {
			p.prefs = append(p.prefs, Term{Label: "Experienced"})
		}
	}
	if p.recur != "" {
		d.Recurrence = p.recur
	}
	if p.priority > 0 {
		d.Priority = &p.priority
	}
	if p.autonomy != "" {
		d.Autonomy = p.autonomy
	}
	d.Exclusions = mergeTerms(d.Exclusions, p.excl)
	d.Requirements = mergeTerms(d.Requirements, p.reqs)
	d.Preferences = mergeTerms(d.Preferences, p.prefs)
	for _, x := range d.Exclusions {
		if x.Topic != nil {
			d.Topics = slices.DeleteFunc(d.Topics, func(t string) bool { return t == *x.Topic })
		}
	}

	switch d.Category {
	case "mentorship":
		switch {
		case p.has("mentor someone", "be a mentor", "become a mentor", "offer guidance", "offer mentoring", "to mentor", "mentee", "help someone starting", "share my experience", "pass on"):
			d.Preferences = mergeTerms(d.Preferences, []Term{{Label: "Looking for a mentor"}})
		case p.has("a mentor", "has successfully", "who has built", "whos built", "learn from", "advice from", "guidance from", "coach me", "mentor me", "mentor who", "need guidance", "want guidance", "who has already", "who has done", "mentor for"):
			d.Preferences = mergeTerms(d.Preferences, []Term{{Label: "Willing to mentor"}})
		}
	case "travel":
		if when := p.travelWhen(); when != "" && !strings.Contains(d.Description, "Travelling ") {
			d.Description = strings.TrimSpace(d.Description + "\n" + when)
		}
	}
	return ask
}

func (p *parse) travelWhen() string {
	switch {
	case p.month != "":
		return "Travelling " + p.month + "."
	case p.expires != nil:
		return "Travelling before " + p.expires.Format("2 January 2006") + "."
	case p.avail.date != nil:
		return "Travelling around " + p.avail.date.Format("2 January 2006") + "."
	}
	for i, t := range p.ts {
		if t.w == "summer" || t.w == "winter" || t.w == "autumn" || t.w == "easter" || t.w == "christmas" || t.w == "spring" && i > 0 && (p.ts[i-1].w == "in" || p.ts[i-1].w == "next" || p.ts[i-1].w == "this") {
			return "Travelling around " + t.w + "."
		}
	}
	return ""
}

func (p *parse) bareAnswer() string {
	var got []string
	for _, t := range p.ts {
		if t.used || t.boundary() || stopWords[t.w] || genericWords[t.w] || unknownAnswer(t.w) || len(t.w) < 3 {
			continue
		}
		got = append(got, t.w)
	}
	if len(got) == 0 || len(got) > 4 {
		return ""
	}
	return strings.Join(got, "_")
}

// relevantTopics drops a topic that is only circumstance. A profession named in
// a tennis request, or the country someone lives in, is not what to match on.
func (r *Rules) relevantTopics(topics []string, category string, p *parse) []string {
	cat := r.c.catByID[category]
	if cat == nil || len(topics) < 2 {
		return dedupe(topics)
	}
	var in []string
	for _, id := range topics {
		t := r.c.topicByID[id]
		if t == nil || slices.Contains(cat.TopicGroups, t.Group) {
			in = append(in, id)
		}
	}
	if len(in) == 0 {
		return dedupe(topics)
	}
	return dedupe(in)
}

func (r *Rules) labels(ids []string) []string {
	out := make([]string, len(ids))
	for i, id := range ids {
		out[i] = r.midSentence(id)
	}
	return out
}

// midSentence lowercases a topic label unless it is a name.
func (r *Rules) midSentence(id string) string {
	l := r.c.topicLabel(id)
	if t := r.c.topicByID[id]; t != nil && (t.Group == "languages" || t.Group == "travel" || t.Group == "communities") || strings.ToUpper(l) == l || l == "SaaS" || l == "Python" {
		return l
	}
	return strings.ToLower(l[:1]) + l[1:]
}

const somethingElse = "Something else"

// categoryQuestion offers the candidates it is torn between. With none, it
// offers broad ones, and "Something else" shows the rest.
func (r *Rules) categoryQuestion(candidates []string, narrowed bool) *Question {
	q := &Question{Field: "category", Text: "What is this mainly for?"}
	if narrowed {
		q.Text = "That could mean a few things. What is it mainly for?"
	}
	ids := candidates
	if !narrowed {
		for _, x := range r.c.Categories {
			ids = append(ids, x.ID)
		}
	}
	for _, id := range ids {
		if x := r.c.catByID[id]; x != nil {
			q.Choices = append(q.Choices, Choice{Label: x.Label, Value: "It's for " + strings.ToLower(x.Label[:1]) + x.Label[1:]})
		}
	}
	if narrowed {
		q.Choices = append(q.Choices, Choice{Label: "None of these", Value: somethingElse})
	}
	return q
}

// interestLead marks a subject the catalog has no topic for. It is kept as a
// preference in the member's words, because topics must come from the catalog.
const interestLead = "Interested in "

func ownInterest(d Draft) string {
	for _, t := range d.Preferences {
		if s, ok := strings.CutPrefix(t.Label, interestLead); ok {
			return s
		}
	}
	return ""
}

func (r *Rules) unclear(d Draft) *Question {
	if d.Category == "" {
		return r.categoryQuestion(nil, false)
	}
	return &Question{Field: "description", Text: "I didn't catch what to change. You can tell me a day, a distance, a level or something to leave out.", Choices: []Choice{
		{"Change the times", "My times are flexible"}, {"Look closer to me", "Within 5 km"}, {"Look farther away", "Within 100 km"}}}
}

var topicQuestions = map[string]string{
	"sports":                  "Which sport would you like to play?",
	"fitness":                 "What kind of exercise do you have in mind?",
	"learning":                "What would you like to learn or practise?",
	"mentorship":              "What should the mentoring be about?",
	"professional_networking": "Which field or line of work are you interested in?",
	"travel":                  "Where are you going?",
	"creative_collaboration":  "What would you like to make?",
	"shared_activities":       "What is the event or activity?",
}

// essentials are the only clarifiers worth interrupting for. Everything else
// has a sensible default that the member can see and edit in the draft.
var essentials = map[string]bool{"level": true, "when": true, "mentor_side": true, "travel_when": true, "child_age": true, "dating_goal": true, "venture_role": true}

// next returns the most useful unanswered question, or nil when the draft is
// ready to confirm. It depends only on the draft, so no state is needed.
func (r *Rules) next(d Draft) *Question {
	if d.Category == "" {
		return r.categoryQuestion(nil, false)
	}
	cat := r.c.catByID[d.Category]
	if cat == nil {
		return nil
	}
	if text := topicQuestions[d.Category]; text != "" && d.Topics == nil && ownInterest(d) == "" {
		q := &Question{Field: "topics", Text: text}
		for _, t := range r.c.Topics {
			if len(cat.TopicGroups) > 0 && t.Group == cat.TopicGroups[0] && len(q.Choices) < 6 {
				q.Choices = append(q.Choices, Choice{t.Label, t.Label})
			}
		}
		q.Choices = append(q.Choices, Choice{"No preference", "No preference"})
		return q
	}
	for _, id := range cat.ClarifierIDs {
		if !essentials[id] || r.answered(id, d) {
			continue
		}
		field := map[string]string{"level": "level", "when": "availability", "travel_when": "description"}[id]
		if field == "" {
			field = "preferences"
		}
		if q := r.clarifierQuestion(id, field); q != nil {
			return q
		}
	}
	return nil
}

func (r *Rules) answered(id string, d Draft) bool {
	switch id {
	case "level":
		return d.Level != ""
	case "when":
		return d.Availability != nil || d.ExpiresAt != nil && d.Recurrence == "one_time" || d.RemoteOK != nil && *d.RemoteOK && d.MaxDistanceKM == nil
	case "travel_when":
		return strings.Contains(d.Description, "Travelling ") || strings.Contains(d.Description, "Travel dates")
	case "venture_role":
		if len(d.Requirements)+len(d.Preferences) > 0 || len(d.Topics) > 0 {
			return true
		}
	}
	cl := r.c.clarByID[id]
	if cl == nil {
		return true
	}
	for _, a := range cl.Answers {
		if a.empty {
			return true // the "skip" answer cannot be recorded, so never insist
		}
		for _, t := range a.Set.Preferences {
			if termsMention(d.Preferences, t.Label) {
				return true
			}
		}
		if a.Set.Description != "" && strings.Contains(d.Description, a.Set.Description) {
			return true
		}
	}
	return false
}

func (r *Rules) clarifierQuestion(id, field string) *Question {
	cl := r.c.clarByID[id]
	if cl == nil {
		return nil
	}
	q := &Question{Field: field, Text: cl.Text}
	for _, a := range cl.Answers {
		q.Choices = append(q.Choices, Choice{a.Label, a.Label})
	}
	return q
}

func selfLevelQuestion(level string) *Question {
	first := Choice{"Another beginner", "Another beginner"}
	if level != "beginner" {
		first = Choice{"Someone at my level", "Level: " + level}
	}
	return &Question{Field: "level", Text: "Would you prefer " + strings.ToLower(first.Label[:1]) + first.Label[1:] + ", or someone experienced who is happy to play casually?", Choices: []Choice{
		first, {"Someone experienced", "Someone experienced"}, {"Any level", "Any level"}}}
}

// Objectives

var leadIn = regexp.MustCompile(`(?i)^(?:(?:(?:high|low|top) priority:?|hi|hey|hello|ok|okay|so|well|please|yes|um|and|sorry)\b[,: ]*(?:there\b[, ]*)?)+`)
var askLead = regexp.MustCompile(`(?i)^(?:(?:can|could|would|will) you (?:please )?(?:help me (?:to )?)?|please |help me (?:to )?|i(?:'?d| would) (?:really )?(?:like|love) you to |i(?:'?d| would) (?:really )?(?:like|love) to |i(?:'?m| am) (?:hoping|trying|keen|looking) to |i (?:really )?(?:want|need|wish|hope) to |i wanna |let'?s )+`)
var nounLead = regexp.MustCompile(`(?i)^(?:i(?:'?m| am) (?:currently )?(?:looking|searching) for|looking for|searching for|in search of|i(?:'?d| would) (?:really )?(?:like|love)|i (?:really )?(?:need|want)|need|want(?:ed)?|seeking|find me|get me) `)
var innerLead = regexp.MustCompile(`(?i)\b(?:looking|searching) for ([^.!?]+)`)
var innerWant = regexp.MustCompile(`(?i)\b(?:want|like|love|hoping|wanting) to ([a-z]+)( [^.!?]+)`)
var extraCommas = regexp.MustCompile(`\s*,(?:\s*,)*`)
var nounStart = wordSet("someone somebody people other another a an friends one two three")
var objectiveVerbs = wordSet("find meet join connect talk learn start offer help look practise explore introduce attend go play make build create share exchange teach discuss visit watch organise organize give mentor speak collaborate co study train")

// setObjective keeps the member's own sentence, minus times and distances that
// have their own fields and would go stale when corrected.
func (r *Rules) setObjective(p *parse, d *Draft, before Draft, fresh bool) {
	if d.Category == "" {
		if fresh && d.Objective == "" && p.meaningful() {
			d.Objective = p.objectiveText()
		}
		return
	}
	if !fresh && before.Objective != "" {
		stale := false
		for _, t := range before.Topics {
			stale = stale || !slices.Contains(d.Topics, t)
		}
		for _, t := range d.Topics {
			if !slices.Contains(before.Topics, t) {
				stale = true
			}
		}
		if before.Level != d.Level && (before.Level != "" || levelInText(before.Objective)) {
			stale = true
		}
		if (before.Mode != d.Mode || !equalInt(before.GroupSize, d.GroupSize)) && containsFold(before.Objective, "group") {
			stale = true
		}
		if !stale {
			return
		}
		d.Objective = r.objectiveFor(*d)
		return
	}
	if d.Objective = p.objectiveText(); d.Objective == "" {
		d.Objective = r.objectiveFor(*d)
	}
}

func levelInText(s string) bool {
	for _, w := range words(s) {
		if levelWords[w] != "" {
			return true
		}
	}
	return false
}

func (p *parse) objectiveText() string {
	// Pick the first sentence that says what to look for.
	best := ""
	for _, s := range splitSentences(p.text) {
		s = leadIn.ReplaceAllString(strings.Trim(s, " .!?,"), "")
		t := askLead.ReplaceAllString(s, "")
		if x := nounLead.ReplaceAllString(t, ""); x != t {
			w := words(x)
			if len(w) > 0 && !objectiveVerbs[w[0]] {
				t = "find " + x
			} else {
				t = x
			}
		}
		w := words(t)
		if len(w) >= 3 && objectiveVerbs[w[0]] {
			best = t
			break
		}
	}
	if best == "" {
		// "I'm a single dad looking for other single parents"
		if m := innerLead.FindStringSubmatch(p.text); m != nil && len(words(m[1])) >= 2 && !p.has("not looking", "stop looking") {
			best = "find " + strings.Trim(m[1], " .!?,")
		} else if m := innerWant.FindStringSubmatch(p.text); m != nil && objectiveVerbs[strings.ToLower(m[1])] && len(words(m[2])) >= 1 && !p.has(travelCue...) {
			best = m[1] + strings.TrimRight(m[2], " .!?,")
		} else if ss := splitSentences(p.text); len(ss) > 0 {
			s := leadIn.ReplaceAllString(strings.Trim(ss[0], " .!?,"), "")
			if w := words(s); len(w) >= 3 && nounStart[w[0]] {
				best = "find " + s
			} else if len(w) >= 4 && len(p.topics) == 0 || len(w) >= 4 && p.has(travelCue...) {
				best = s
			} else {
				return ""
			}
		}
	}
	// Work out which words of the chosen sentence are times or distances.
	q := newParse(p.c, best, nil, p.now)
	q.readDistance()
	q.readExpiry()
	q.readAvailability()
	drop := make([]bool, len(q.ts))
	for i := 0; i < len(q.ts); {
		if !q.ts[i].used {
			i++
			continue
		}
		j := i
		for j < len(q.ts) && (q.ts[j].used || j+1 < len(q.ts) && q.ts[j+1].used && (logisticWords[q.ts[j].w] || q.ts[j].w == ",")) {
			j++
		}
		// "weekend outings" and "Friday quiz" need the time word to make sense.
		if j == len(q.ts) || q.ts[j].boundary() || afterLogistics[q.ts[j].w] {
			for i > 0 && logisticWords[q.ts[i-1].w] {
				i--
			}
			if j < len(q.ts) && q.ts[j].w == "and" && q.ts[i].w == "who" {
				i, j = i+1, j+1 // keep "who ... has a car"
			}
			for k := i; k < j; k++ {
				drop[k] = true
			}
		}
		i = j
	}
	var b strings.Builder
	last := 0
	for i, t := range q.ts {
		if drop[i] {
			b.WriteString(best[last:t.start])
			last = t.end
		} else if t.w != t.raw {
			b.WriteString(best[last:t.start] + t.w) // repaired spelling
			last = t.end
		}
	}
	b.WriteString(best[last:])
	out := strings.Join(strings.Fields(extraCommas.ReplaceAllString(b.String(), ",")), " ")
	for last == len(best) && drop[len(drop)-1] {
		w := strings.Fields(out)
		if len(w) == 0 || !dangling[strings.ToLower(strings.Trim(w[len(w)-1], ",;-"))] {
			break
		}
		out = strings.Join(w[:len(w)-1], " ")
	}
	out = strings.Trim(out, " ,;-")
	if len(words(out)) < 3 {
		return ""
	}
	return capitalise(cut(out, maxObjective))
}

var logisticWords = wordSet("on in at every within during for available free from until who is and next each")
var afterLogistics = wordSet("who that and near in within for to with but preferably ideally must around close if no not on at")
var dangling = wordSet("on in at every within during for available free from until who is are and or with the a an of to near who's that but preferably ideally someone who")

// objectiveFor writes a plain title from the fields alone.
func (r *Rules) objectiveFor(d Draft) string {
	topic := joinAnd(r.labels(d.Topics))
	if topic == "" {
		topic = ownInterest(d)
	}
	level := ""
	if d.Level != "" && d.Level != "any" {
		level = d.Level + " "
	}
	group := d.Mode == "group"
	pick := func(one, many string) string {
		if group {
			return many
		}
		return one
	}
	art := func(s string) string {
		if s != "" && strings.ContainsRune("aeiou", rune(strings.ToLower(s)[0])) {
			return "an " + s
		}
		return "a " + s
	}
	var out string
	switch d.Category {
	case "sports", "fitness":
		if topic == "" {
			topic = map[string]string{"sports": "sports", "fitness": "training"}[d.Category]
		}
		out = pick("Find "+art(level+topic+" partner"), "Find a "+level+topic+" group")
	case "learning":
		out = pick("Find someone to practise "+topic+" with", "Find a group to practise "+topic+" with")
	case "mentorship":
		out = "Find a mentor for " + topic
		if termsMention(d.Preferences, "Looking for a mentor") {
			out = "Mentor someone in " + topic
		}
	case "travel":
		out = pick("Find someone for a trip to ", "Find people for a trip to ") + topic
		if len(d.Topics) == 1 && !placeTopics[d.Topics[0]] {
			out = pick("Find a companion for ", "Find people for ") + topic
		}
	case "professional_networking":
		out = "Meet people who work in " + topic
	case "entrepreneurship":
		out = "Meet people building a business in " + topic
	case "creative_collaboration":
		out = "Find someone to collaborate with on " + topic
	case "shared_activities", "entertainment":
		out = pick("Find someone to enjoy "+topic+" with", "Find a group to enjoy "+topic+" with")
	case "friendship":
		out = "Make friends who enjoy " + topic
	case "community":
		out = "Meet people from the " + topic + " community"
	case "volunteering":
		out = "Volunteer with others on " + topic
	case "dating":
		out = "Meet someone for a relationship"
		topic = "-"
	case "parenthood":
		out = "Meet other parents"
		topic = "-"
	default:
		out = "Find people interested in " + topic
	}
	if topic == "" && d.Category == "entrepreneurship" {
		return "Find a co-founder"
	}
	if topic == "" {
		return r.c.categoryLabel(d.Category)
	}
	return cut(out, maxObjective)
}

// Draft helpers

func mergeSet(d *Draft, set Draft) {
	if set.Level != "" {
		d.Level = set.Level
	}
	if set.Availability != nil {
		d.Availability = slices.Clone(set.Availability)
	}
	if set.Mode != "" {
		d.Mode = set.Mode
		d.GroupSize = set.GroupSize
	}
	if set.MaxDistanceKM != nil {
		d.MaxDistanceKM = set.MaxDistanceKM
	}
	if set.RemoteOK != nil {
		d.RemoteOK = set.RemoteOK
	}
	if set.Recurrence != "" {
		d.Recurrence = set.Recurrence
	}
	d.Preferences = mergeTerms(d.Preferences, set.Preferences)
	d.Requirements = mergeTerms(d.Requirements, set.Requirements)
	if set.Description != "" && !strings.Contains(d.Description, set.Description) {
		d.Description = cut(strings.TrimSpace(d.Description+"\n"+set.Description), maxDescription)
	}
}

func mergeTerms(a, b []Term) []Term {
	out := slices.Clone(a)
	for _, t := range b {
		dup := false
		for _, x := range out {
			if strings.EqualFold(x.Label, t.Label) {
				dup = true
			}
		}
		if !dup && len(out) < maxTerms {
			out = append(out, t)
		}
	}
	return out
}

func termsMention(ts []Term, s string) bool {
	for _, t := range ts {
		if containsFold(t.Label, s) {
			return true
		}
	}
	return false
}

func equalInt(a, b *int) bool {
	return a == b || a != nil && b != nil && *a == *b
}

func dedupe(in []string) []string {
	var out []string
	for _, x := range in {
		if !slices.Contains(out, x) {
			out = append(out, x)
		}
	}
	return out
}

func utc(t *time.Time) *time.Time {
	u := t.UTC()
	return &u
}

func cloneDraft(d Draft) Draft {
	d.Topics = slices.Clone(d.Topics)
	d.Availability = slices.Clone(d.Availability)
	d.Requirements = slices.Clone(d.Requirements)
	d.Preferences = slices.Clone(d.Preferences)
	d.Exclusions = slices.Clone(d.Exclusions)
	return d
}
