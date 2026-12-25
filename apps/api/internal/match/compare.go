package match

import (
	"fmt"
	"slices"
	"strings"
)

// Threshold is the score a pair needs. It depends only on how adventurous the
// member lets their agent be.
func Threshold(autonomy string) float64 {
	switch autonomy {
	case "selective":
		return 0.7
	case "exploratory":
		return 0.45
	}
	return 0.55
}

// tally is a weighted mean of what one person wanted and got.
type tally struct{ got, of float64 }

func (t *tally) add(weight float64, state string) {
	t.of += weight
	switch state {
	case Met:
		t.got += weight
	case Unknown:
		t.got += weight / 2
	}
}

func (t *tally) score() float64 {
	if t.of == 0 {
		return 0.5
	}
	return t.got / t.of
}

// needsTopic lists categories where "someone" means nothing without a subject.
var needsTopic = map[string]bool{"sports": true, "fitness": true, "learning": true, "creative_collaboration": true, "travel": true,
	"mentorship": true, "professional_networking": true, "shared_activities": true}

// overlaps reports whether one side chose a province or country that includes the
// other's place. It follows areas_overlap in the database.
func overlaps(a, b Side) bool {
	includes := func(x, y Side) bool {
		return x.Wide && x.Place != "" && (y.Place == x.Place || strings.HasSuffix(y.Place, ", "+x.Place))
	}
	return includes(a, b) || includes(b, a)
}

// Compare scores a and b for one category. metres is nil unless both chose a city.
// a is the one whose agent is searching.
func (m *Matcher) Compare(category string, a, b Side, metres *float64) Result {
	r := m.CompareForEncounter(category, a, b, metres)
	if r.OK && (r.A.PendingRequired || r.B.PendingRequired) {
		r.OK, r.Why = false, "unanswered"
	}
	return r
}

// CompareForEncounter also accepts a pair who only have questions left to ask each
// other. A caller must use Compare again before an introduction.
func (m *Matcher) CompareForEncounter(category string, a, b Side, metres *float64) Result {
	r := Result{}
	reject := func(why string) Result { r.OK, r.Why = false, why; return r }
	if category == "dating" && (a.Want == nil || b.Want == nil || a.Want.Category != "dating" || b.Want.Category != "dating") {
		return reject("dating_intent")
	}
	if a.Want == nil && b.Want == nil {
		return m.compareInterests(category, a, b)
	}
	var ta, tb tally
	both := func(weight float64, state string) { ta.add(weight, state); tb.add(weight, state) }
	share := func(key, label, state string) {
		r.Shared = append(r.Shared, Check{Key: key, Label: label, State: state})
	}

	// Roles come first: they decide whether sameness is a match or a clash.
	ra, hasA := m.roleOf(a, category)
	rb, hasB := m.roleOf(b, category)
	complement := false
	if hasA && hasB {
		switch {
		case ra.needs == rb.is && rb.needs == ra.is:
			complement = ra.is != rb.is
			if rb.isLabel != "" {
				r.A.Reasons = append(r.A.Reasons, Reason{rb.isLabel, "confirmed"})
				r.B.Reasons = append(r.B.Reasons, Reason{ra.isLabel, "confirmed"})
			}
			both(0.25, Met)
		case ra.requireOpp || rb.requireOpp:
			return reject("role")
		case ra.needs != rb.is && !m.fillsRole(ra, b, category), rb.needs != ra.is && !m.fillsRole(rb, a, category):
			return reject("role")
		default:
			both(0.25, Unknown)
		}
	} else if hasA && !m.fillsRole(ra, b, category) || hasB && !m.fillsRole(rb, a, category) {
		return reject("role")
	}

	if why := m.compareTopics(category, a, b, &r, both); why != "" {
		return reject(why)
	}
	if usesSkills(category) {
		if why := compareSkills(a, b, &r.A, &ta); why != "" {
			return reject(why)
		}
		if why := compareSkills(b, a, &r.B, &tb); why != "" {
			return reject(why)
		}
	}
	if why := m.compareLevels(category, complement, a, b, &r.A, &ta); why != "" {
		return reject(why)
	}
	if why := m.compareLevels(category, complement, b, a, &r.B, &tb); why != "" {
		return reject(why)
	}
	if why := m.conditions(a, b, &r.A, &ta, "seeker"); why != "" {
		return reject(why)
	}
	if why := m.conditions(b, a, &r.B, &tb, "candidate"); why != "" {
		return reject(why)
	}
	if why := compareQuestions(a.Want, b, &r.A, &ta); why != "" {
		return reject(why)
	}
	if why := compareQuestions(b.Want, a, &r.B, &tb); why != "" {
		return reject(why)
	}

	// Time
	if a.Want != nil && b.Want != nil {
		x, y := a.Want.Availability, b.Want.Availability
		switch {
		case len(x) > 0 && len(y) > 0:
			common := intersect(x, y)
			if len(common) == 0 {
				return reject("time")
			}
			share("time", "Both free on "+SlotLabels(common), Met)
			both(0.12, Met)
		case len(x)+len(y) > 0:
			share("time", "Your times can fit together", Met)
			both(0.12, Met)
		default:
			share("time", "When you are both free", Unknown)
			both(0.12, Unknown)
		}
	} else {
		share("time", "When you are both free", Unknown)
		both(0.12, Unknown)
	}

	// Place
	remote := (a.Want == nil || a.Want.RemoteOK) && (b.Want == nil || b.Want.RemoteOK)
	limit := func(s Side) (float64, bool) {
		if s.Want == nil {
			return 0, false
		}
		return float64(s.Want.MaxDistanceKM) * 1000, true
	}
	travelling := category == "travel"
	switch {
	case travelling:
		// People travelling to the same place need not live near each other.
	case metres != nil:
		near := true
		for _, s := range []Side{a, b} {
			if km, ok := limit(s); ok && *metres > km {
				near = false
			}
		}
		switch {
		case near:
			share("distance", "Within the distance you both chose", Met)
			both(0.12, Met)
		case remote:
			share("distance", "Too far to meet often, and both happy to talk online", Met)
			both(0.12, Unknown)
		default:
			return reject("distance")
		}
	case overlaps(a, b):
		share("distance", "In an area that includes you both", Met)
		// Somebody who chose a city still does not know how far away the other one is.
		for _, x := range []struct {
			side Side
			t    *tally
		}{{a, &ta}, {b, &tb}} {
			if x.side.Wide {
				x.t.add(0.12, Met)
			} else {
				x.t.add(0.12, Unknown)
			}
		}
	case remote:
		share("distance", "Both happy to talk online", Met)
		both(0.12, Met)
	default:
		return reject("distance")
	}

	// Language
	if la, lb := m.speaks(a), m.speaks(b); len(la) > 0 && len(lb) > 0 {
		common := intersect(la, lb)
		if len(common) == 0 && category != "learning" {
			return reject("language")
		}
		if len(common) > 0 {
			share("language", "You both speak "+m.topicList(common), Met)
		}
	}

	r.A.Score = learned(a, ta.score(), r.Shared, r.A, metres)
	r.B.Score = learned(b, tb.score(), r.Shared, r.B, metres)
	r.Score = 0.6*min(r.A.Score, r.B.Score) + 0.4*(r.A.Score+r.B.Score)/2
	bar := func(s Side) float64 {
		if s.Want == nil {
			return Threshold("balanced")
		}
		return Threshold(s.Want.Autonomy)
	}
	if r.A.Score < bar(a) {
		return reject("one_sided")
	}
	if r.B.Score < bar(b) {
		return reject("one_sided")
	}
	r.OK = true
	return r
}

// learned lowers a score using what the member said about earlier suggestions.
// They can read and delete that feedback in their memories.
func learned(s Side, score float64, shared []Check, view View, metres *float64) float64 {
	state := func(key string) string {
		for _, c := range shared {
			if c.Key == key {
				return c.State
			}
		}
		return Unknown
	}
	for _, f := range s.Feedback {
		switch f {
		case "too_far":
			if metres != nil && s.Want != nil && *metres > float64(s.Want.MaxDistanceKM)*500 {
				score -= 0.15
			}
		case "wrong_time":
			if state("time") != Met {
				score -= 0.1
			}
		case "wrong_topic":
			if state("topic") != Met {
				score -= 0.15
			}
		case "wrong_level":
			for _, o := range view.Open {
				if o.Key == "level" {
					score -= 0.15
				}
			}
		case "not_my_kind_of_person":
			score -= 0.03
		}
	}
	return score
}

func (m *Matcher) topicList(ids []string) string {
	var out []string
	for _, id := range ids {
		out = append(out, m.topicLabel(id))
	}
	return Join(out)
}

// fillsRole reports whether somebody could take the other half without having
// asked to, going by what their agent may say about them.
func (m *Matcher) fillsRole(needed role, s Side, category string) bool {
	switch needed.needs {
	case "learner", "mentee", "traveller", "exchanger":
		// Nobody is approached as a learner or a mentee who never said so.
		return s.Want != nil && !needed.requireOpp
	case "mentor", "teacher":
		for _, f := range s.Facts.Shareable {
			if (f.Category == "experiences" || f.Category == "background" || needed.needs == "teacher" && f.Category == "interests") && !negative.MatchString(f.Body) &&
				!levelWords["beginner"].MatchString(f.Body) {
				return true
			}
		}
	case "local":
		return s.Area != ""
	}
	return false
}

// compareTopics checks the subject and returns why it fails, or "".
func (m *Matcher) compareTopics(category string, a, b Side, r *Result, both func(float64, string)) string {
	const weight = 0.35
	met := func(label string) string {
		r.Shared = append(r.Shared, Check{Key: "topic", Label: label, State: Met})
		both(weight, Met)
		return ""
	}
	if a.Want != nil && b.Want != nil {
		if category == "learning" {
			// A language exchange: each speaks what the other wants to practise.
			sa, sb := intersect(a.Want.Topics, m.speaks(b)), intersect(b.Want.Topics, m.speaks(a))
			sa, sb = without(sa, b.Want.Topics), without(sb, a.Want.Topics)
			if len(sa) > 0 && len(sb) > 0 {
				r.A.Reasons = append(r.A.Reasons, Reason{"Speaks " + m.topicList(sa) + " and wants to practise " + m.topicList(sb), "confirmed"})
				r.B.Reasons = append(r.B.Reasons, Reason{"Speaks " + m.topicList(sb) + " and wants to practise " + m.topicList(sa), "confirmed"})
				return met("You can each teach what the other wants to learn")
			}
		}
		common := intersect(a.Want.Topics, b.Want.Topics)
		if len(common) > 0 {
			return met("You both chose " + m.topicList(common))
		}
		if len(a.Want.Topics) > 0 && len(b.Want.Topics) > 0 {
			// Different words for a shared subject, as far as it may be told.
			if x, y := m.likedOpenly(a, b.Want.Topics), m.likedOpenly(b, a.Want.Topics); len(x) > 0 && len(y) > 0 {
				return met("You share an interest in " + m.topicList(append(x, without(y, x)...)))
			}
			if category == "travel" && (m.livesAt(b, a.Want.Topics) || m.livesAt(a, b.Want.Topics)) {
				return met("One of you knows the place the other is visiting")
			}
			return "topic"
		}
		if category == "travel" && (m.livesAt(b, a.Want.Topics) || m.livesAt(a, b.Want.Topics)) {
			return met("One of you knows the place the other is visiting")
		}
		if needsTopic[category] {
			r.Shared = append(r.Shared, Check{Key: "topic", Label: "Whether you have the same subject in mind", State: Unknown})
		}
		both(weight, Unknown)
		return ""
	}
	// One of them did not ask for this. Their agent has to be able to say why it
	// brought it up, so a private or matching-only interest is not enough.
	seeker, other, view := a, b, &r.A
	if a.Want == nil {
		seeker, other, view = b, a, &r.B
	}
	liked := m.likedOpenly(other, seeker.Want.Topics)
	if len(liked) == 0 {
		return "topic"
	}
	facts := m.likes(other.Facts.Shareable)
	for _, t := range liked {
		view.Reasons = appendReason(view.Reasons, facts[t])
	}
	return met("You share an interest in " + m.topicList(liked))
}

func appendReason(rs []Reason, f Fact) []Reason {
	label := strings.TrimRight(strings.TrimSpace(f.Body), ".")
	if label == "" || slices.ContainsFunc(rs, func(r Reason) bool { return strings.EqualFold(r.Label, label) }) {
		return rs
	}
	return append(rs, Reason{label, f.Certainty})
}

func without(xs, drop []string) []string {
	return slices.DeleteFunc(slices.Clone(xs), func(x string) bool { return slices.Contains(drop, x) })
}

func (m *Matcher) likedOpenly(s Side, topics []string) []string {
	likes := m.likes(s.Facts.Shareable)
	var out []string
	for _, t := range topics {
		if _, ok := likes[t]; ok {
			out = append(out, t)
		}
	}
	return out
}

func (m *Matcher) livesAt(s Side, topics []string) bool {
	if len(intersect(m.topicIDs(s.Area), topics)) > 0 {
		return true
	}
	for _, f := range s.Facts.Shareable {
		if f.Category == "identity" && !negative.MatchString(f.Body) && len(intersect(m.factTopics(f), topics)) > 0 {
			return true
		}
	}
	return false
}

// compareSkills checks what x lacks against what y brings.
func compareSkills(x, y Side, v *View, t *tally) string {
	if x.Want == nil {
		return ""
	}
	need := soughtSkills(x.Want)
	if len(need) == 0 {
		return ""
	}
	open, hidden := ownSkills(y)
	found, maybe := false, false
	var missing []string
	for _, k := range need {
		if f, ok := open[k]; ok {
			found = true
			v.Reasons = appendReason(v.Reasons, f)
			v.Checks = append(v.Checks, Check{Key: "skill." + k, Label: "Brings " + skillLabel(k), State: Met})
			continue
		}
		maybe = maybe || hidden[k]
		missing = append(missing, k)
	}
	if !found && !maybe && y.Want != nil {
		// Two people looking for the same missing half cannot help each other.
		if theirs := soughtSkills(y.Want); len(intersect(need, theirs)) > 0 {
			return "same_need"
		}
	}
	if !found {
		for _, k := range missing {
			v.Open = append(v.Open, Open{Key: "skill." + k, Label: "Brings " + skillLabel(k)})
			v.Checks = append(v.Checks, Check{Key: "skill." + k, Label: "Brings " + skillLabel(k), State: Unknown})
		}
	}
	if found || maybe {
		t.add(0.3, Met)
	} else {
		t.add(0.3, Unknown)
	}
	return ""
}

func (m *Matcher) compareLevels(category string, complement bool, x, y Side, v *View, t *tally) string {
	if x.Want == nil || x.Want.Level == "" || x.Want.Level == "any" || complement {
		return ""
	}
	want := x.Want.Level
	label := strings.ToUpper(want[:1]) + want[1:] + " level"
	own, fact := m.ownLevel(y.Facts.Shareable, x.Want.Topics)
	switch {
	case own == want:
		v.Reasons = appendReason(v.Reasons, *fact)
		v.Checks = append(v.Checks, Check{Key: "level", Label: label, State: Met})
		t.add(0.15, Met)
		return ""
	case own != "":
		if own == "advanced" && want == "beginner" || own == "beginner" && want == "advanced" {
			return "level"
		}
		v.Mismatches = append(v.Mismatches, "You asked for "+want+" level. Their agent says: "+strings.TrimRight(fact.Body, "."))
		v.Checks = append(v.Checks, Check{Key: "level", Label: label, State: Unmet})
		t.add(0.15, Unmet)
		return ""
	}
	hidden, _ := m.ownLevel(append(slices.Clone(y.Facts.Matching), y.Facts.Ask...), x.Want.Topics)
	if hidden == "advanced" && want == "beginner" || hidden == "beginner" && want == "advanced" {
		return "level"
	}
	state := Unknown
	if hidden == want {
		state = Met
	}
	if y.Want != nil && y.Want.Level == want {
		// Wanting the same level is a hint, not a fact about them.
		v.Reasons = append(v.Reasons, Reason{"Is also looking for someone at " + want + " level", "confirmed"})
		if hidden == "" {
			state = Met
		}
	} else if hidden == "" && y.Want != nil && y.Want.Level != "" && y.Want.Level != "any" && category != "learning" {
		return "level"
	}
	v.Open = append(v.Open, Open{Key: "level", Label: label})
	v.Checks = append(v.Checks, Check{Key: "level", Label: label, State: Unknown})
	t.add(0.15, state)
	return ""
}

// conditions checks x's requirements, exclusions and preferences against y.
func (m *Matcher) conditions(x, y Side, v *View, t *tally, who string) string {
	if x.Want == nil {
		return ""
	}
	for _, e := range x.Want.Exclusions {
		if y.Want != nil && e.Topic != nil && slices.Contains(y.Want.Topics, *e.Topic) {
			return "excluded"
		}
		// Hidden facts count here too. The other side never hears that anyone was
		// considered, so nothing can be inferred from it.
		if m.weigh(e, y).state == Met {
			return "excluded"
		}
	}
	handled := func(term Term) bool {
		return usesSkills(x.Want.Category) && len(skillsIn(term.Label)) > 0 || roleLabel(term.Label)
	}
	show := func(key string, term Term, d verdict, required bool) {
		state := d.shown()
		v.Checks = append(v.Checks, Check{Key: key, Label: term.Label, State: state, For: who})
		switch state {
		case Met:
			if d.fact != nil {
				v.Reasons = appendReason(v.Reasons, *d.fact)
			}
		case Unmet:
			v.Mismatches = append(v.Mismatches, fmt.Sprintf("You prefer “%s”. Their agent says: %s", term.Label, strings.TrimRight(d.fact.Body, ".")))
		default:
			v.Open = append(v.Open, Open{Key: key, Label: term.Label, Required: required})
		}
	}
	for i, term := range x.Want.Requirements {
		if roleLabel(term.Label) {
			continue
		}
		d := m.weigh(term, y)
		if d.state == Unmet {
			return "requirement"
		}
		show(fmt.Sprintf("requirement.%d", i), term, d, true)
		t.add(0.25, d.state)
	}
	for i, term := range x.Want.Preferences {
		if handled(term) {
			continue
		}
		d := m.weigh(term, y)
		show(fmt.Sprintf("preference.%d", i), term, d, false)
		t.add(0.08, d.state)
	}
	return ""
}

func roleLabel(s string) bool {
	switch strings.ToLower(s) {
	case "willing to mentor", "looking for a mentor", "is experienced", "is also learning", "wants a skills exchange", "lives at the destination",
		"wants a travel companion", "visiting at the same time":
		return true
	}
	return false
}

// compareInterests is for two people who asked for nothing and may still enjoy
// meeting. Both agents must be able to say why.
func (m *Matcher) compareInterests(category string, a, b Side) Result {
	r := Result{}
	la, lb := m.likes(a.Facts.Shareable), m.likes(b.Facts.Shareable)
	var common []string
	for t := range la {
		if _, ok := lb[t]; ok {
			common = append(common, t)
		}
	}
	slices.Sort(common)
	if len(common) < 2 {
		r.Why = "topic"
		return r
	}
	for _, t := range common {
		r.A.Reasons = appendReason(r.A.Reasons, lb[t])
		r.B.Reasons = appendReason(r.B.Reasons, la[t])
	}
	r.Shared = []Check{{Key: "topic", Label: "You share an interest in " + m.topicList(common), State: Met},
		{Key: "time", Label: "When you are both free", State: Unknown}}
	r.Score = min(0.55+0.1*float64(len(common)-1), 0.9)
	r.A.Score, r.B.Score, r.OK = r.Score, r.Score, true
	return r
}
