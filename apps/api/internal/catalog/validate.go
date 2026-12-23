package catalog

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
)

var (
	idRE    = regexp.MustCompile(`^[a-z0-9]+([_-][a-z0-9]+)*$`)
	colorRE = regexp.MustCompile(`^#[0-9A-F]{6}$`)

	memoryCategories = []string{"identity", "background", "interests", "personality", "objectives", "availability",
		"relationships", "experiences", "preferences", "boundaries", "feedback"}
	availabilitySlots = []string{"weekday_morning", "weekday_afternoon", "weekday_evening", "sat_morning", "sat_afternoon",
		"sat_evening", "sun_morning", "sun_afternoon", "sun_evening"}
)

type checker struct{ errs []error }

func (k *checker) fail(format string, a ...any) {
	k.errs = append(k.errs, fmt.Errorf("catalog: "+format, a...))
}

func (k *checker) must(ok bool, format string, a ...any) {
	if !ok {
		k.fail(format, a...)
	}
}

// text rejects blank copy.
func (k *checker) text(where string, values ...string) {
	for _, v := range values {
		k.must(strings.TrimSpace(v) != "", "%s: blank text", where)
	}
}

// ids checks form and uniqueness and returns the set.
func (k *checker) ids(kind string, ids []string) map[string]bool {
	set := map[string]bool{}
	for _, id := range ids {
		k.must(idRE.MatchString(id), "%s: invalid id %q", kind, id)
		k.must(!set[id], "%s: duplicate id %q", kind, id)
		set[id] = true
	}
	return set
}

func idsOf[T any](items []T, key func(T) string) []string {
	out := make([]string, 0, len(items))
	for _, it := range items {
		out = append(out, key(it))
	}
	return out
}

func (c *Catalog) validate() error {
	k := &checker{}
	for name, v := range map[string]int{"questions": c.questions.Version, "archetypes": c.archetypes.Version,
		"personalities": c.personalities.Version, "avatars": c.avatars.Version, "categories": c.categories.Version,
		"districts": c.districts.Version} {
		k.must(v > 0, "%s: version must be positive", name)
	}
	tags := c.validateQuestions(k)
	c.validateArchetypes(k)
	c.validatePersonalities(k, tags)
	c.validateAvatars(k)
	c.validateCategories(k)
	return errors.Join(k.errs...)
}

func (k *checker) pole(where string, p Pole) {
	k.must(slices.Contains(Dimensions, p.Dimension), "%s: unknown dimension %q", where, p.Dimension)
	k.must(p.Pole == 1 || p.Pole == -1, "%s: pole must be 1 or -1", where)
}

func (c *Catalog) validateQuestions(k *checker) map[string]bool {
	f := c.questions
	in := f.Intro
	k.text("intro", in.Title, in.Purpose, in.Duration, in.Skipping, in.Next, in.Privacy, in.StartLabel, in.SkipLabel)
	k.must(in.Minutes > 0, "intro: minutes must be positive")
	k.must(slices.Equal(idsOf(f.Dimensions, func(d Dimension) string { return d.ID }), Dimensions),
		"questions: dimensions must be exactly %v", Dimensions)
	for _, d := range f.Dimensions {
		k.text("dimension "+d.ID, d.Label, d.Low, d.High, d.LowStatement, d.HighStatement, d.MiddleStatement)
	}
	k.ids("question", idsOf(f.Questions, func(q Question) string { return q.ID }))
	low, high, count, tags := map[string]bool{}, map[string]bool{}, map[string]int{}, map[string]bool{}
	open := 0
	for _, q := range f.Questions {
		k.text(q.ID, q.Text)
		k.must(len(q.Choices) >= 3 && len(q.Choices) <= 4, "question %s: needs 3 or 4 choices", q.ID)
		k.ids("choice of "+q.ID, idsOf(q.Choices, func(ch Choice) string { return ch.ID }))
		switch q.Kind {
		case KindScored:
			count[q.Dimension]++
			k.must(slices.Contains(Dimensions, q.Dimension), "question %s: unknown dimension %q", q.ID, q.Dimension)
		case KindOpen:
			open++
			k.must(q.Dimension == "", "question %s: open questions have no dimension", q.ID)
		default:
			k.fail("question %s: unknown kind %q", q.ID, q.Kind)
		}
		for _, ch := range q.Choices {
			where := q.ID + "/" + ch.ID
			k.text(where, ch.Label, ch.Reflection)
			if q.Kind == KindOpen {
				k.must(ch.Tag != "" && !tags[ch.Tag], "choice %s: needs a unique tag", where)
				k.must(len(ch.Weights) == 0, "choice %s: open choices are not scored", where)
				tags[ch.Tag] = true
				continue
			}
			k.must(ch.Tag == "", "choice %s: scored choices have no tag", where)
			k.must(ch.Weights[q.Dimension] != 0, "choice %s: must score %s", where, q.Dimension)
			for d, w := range ch.Weights {
				k.must(slices.Contains(Dimensions, d), "choice %s: unknown dimension %q", where, d)
				k.must(w != 0 && w >= -2 && w <= 2, "choice %s: weight out of range", where)
				k.must(d == q.Dimension || w == 1 || w == -1, "choice %s: secondary weights are 1 or -1", where)
			}
			if ch.Weights[q.Dimension] < 0 {
				low[q.Dimension] = true
			} else {
				high[q.Dimension] = true
			}
		}
	}
	for _, d := range Dimensions {
		k.must(count[d] >= 2 && low[d] && high[d], "questions: dimension %s is not covered in both directions", d)
	}
	r := f.Run
	k.must(open == 2, "questions: need exactly 2 open questions, have %d", open)
	k.must(r.MinQuestions >= len(Dimensions)+open && r.MinQuestions <= r.MaxQuestions && r.MaxQuestions <= len(f.Questions),
		"questions: impossible run limits")
	k.must(r.TargetConfidence > 0 && r.TargetConfidence < 1, "questions: target_confidence must be between 0 and 1")
	k.must(r.MinKnownDimensions >= 2 && r.MinKnownDimensions <= len(Dimensions), "questions: invalid min_known_dimensions")
	return tags
}

func (c *Catalog) validateArchetypes(k *checker) {
	f := c.archetypes
	k.text("archetypes", f.Disclaimer)
	all := append(slices.Clone(f.Archetypes), f.Unknown, f.Mixed)
	k.ids("archetype", idsOf(all, func(a Archetype) string { return a.ID }))
	pairs := map[string]bool{}
	for _, a := range all {
		k.text("archetype "+a.ID, a.Name, a.Interpretation, a.CompanionHelps)
	}
	for _, a := range f.Archetypes {
		k.text("archetype "+a.ID, append(slices.Clone(a.Strengths), a.WatchFor)...)
		k.must(len(a.Strengths) >= 2, "archetype %s: needs strengths", a.ID)
		if len(a.DefinedBy) != 2 || a.DefinedBy[0].Dimension == a.DefinedBy[1].Dimension {
			k.fail("archetype %s: needs two different dimensions", a.ID)
			continue
		}
		var key []string
		for _, p := range a.DefinedBy {
			k.pole("archetype "+a.ID, p)
			key = append(key, fmt.Sprint(p.Dimension, p.Pole))
		}
		slices.Sort(key)
		k.must(!pairs[strings.Join(key, "|")], "archetype %s: same definition as another", a.ID)
		pairs[strings.Join(key, "|")] = true
	}
	for _, a := range []Archetype{f.Unknown, f.Mixed} {
		k.must(len(a.DefinedBy) == 0, "archetype %s: must not claim a leaning", a.ID)
	}
}

func placeholdersIn(s string) []string {
	var out []string
	for _, m := range placeholderRE.FindAllStringSubmatch(s, -1) {
		out = append(out, m[1])
	}
	slices.Sort(out)
	return out
}

func (c *Catalog) validatePersonalities(k *checker, tags map[string]bool) {
	f := c.personalities
	known := k.ids("placeholder", idsOf(f.Placeholders, func(p Placeholder) string { return p.ID }))
	for _, p := range f.Placeholders {
		k.text("placeholder "+p.ID, p.Form, p.Description, p.Example)
	}
	specs := map[PhraseID][]string{}
	used := map[string]bool{}
	k.must(slices.Equal(idsOf(f.PhraseSpecs, func(s PhraseSpec) string { return string(s.ID) }),
		idsOf(PhraseIDs, func(id PhraseID) string { return string(id) })), "phrase_specs: must be exactly %v", PhraseIDs)
	for _, s := range f.PhraseSpecs {
		k.text("phrase spec "+string(s.ID), append(slices.Clone(s.MustSay), s.When)...)
		for _, p := range s.Placeholders {
			k.must(known[p], "phrase spec %s: unknown placeholder %q", s.ID, p)
			used[p] = true
		}
		want := slices.Clone(s.Placeholders)
		slices.Sort(want)
		specs[s.ID] = want
	}
	for p := range known {
		k.must(used[p], "placeholder %q is never used", p)
	}
	ids := k.ids("personality", idsOf(f.Personalities, func(p Personality) string { return p.ID }))
	for _, p := range f.Personalities {
		where := "personality " + p.ID
		k.text(where, append(slices.Clone(p.Traits), p.Name, p.Promise, p.Voice, p.VoiceAvoid)...)
		k.must(len(p.Traits) > 0 && len(p.Complements) > 0 && len(p.HelpsWith) > 0, "%s: incomplete", where)
		for _, x := range p.Complements {
			k.pole(where, x.Pole)
			k.text(where, x.Offer)
		}
		for _, h := range p.HelpsWith {
			k.must(tags[h.Tag], "%s: unknown tag %q", where, h.Tag)
			k.text(where, h.Offer)
		}
		k.must(len(p.Phrases) == len(specs), "%s: has %d phrases, needs %d", where, len(p.Phrases), len(specs))
		for id, want := range specs {
			line := p.Phrases[id]
			k.text(where+" "+string(id), line)
			k.must(slices.Equal(placeholdersIn(line), want), "%s: phrase %s must use each of %v once, has %v",
				where, id, want, placeholdersIn(line))
			k.must(!strings.ContainsAny(placeholderRE.ReplaceAllString(line, ""), "{}"), "%s: phrase %s has a stray brace", where, id)
		}
	}
	k.must(len(f.DefaultRecommendations) == 3, "personalities: need 3 default recommendations")
	k.ids("default recommendation", f.DefaultRecommendations)
	for _, id := range f.DefaultRecommendations {
		k.must(ids[id], "personalities: unknown default recommendation %q", id)
	}
	k.text("personalities", f.DefaultReason)
}

func (c *Catalog) validateAvatars(k *checker) {
	k.ids("avatar", idsOf(c.avatars.Avatars, func(a Avatar) string { return a.ID }))
	for _, a := range c.avatars.Avatars {
		where := "avatar " + a.ID
		k.text(where, append(slices.Clone(a.Materials), a.Name, a.Kind, a.Description, a.Silhouette, a.ReadAt48px, a.Movement)...)
		pal := k.ids(where+" palette", idsOf(a.Palettes, func(p Palette) string { return p.ID }))
		acc := k.ids(where+" accessory", idsOf(a.Accessories, func(x Accessory) string { return x.ID }))
		k.must(len(pal) == 5 && len(acc) == 4, "%s: needs 5 palettes and 4 accessories", where)
		k.must(pal[a.DefaultPalette], "%s: unknown default palette", where)
		k.must(acc[a.DefaultAccessory], "%s: unknown default accessory", where)
		for _, p := range a.Palettes {
			k.text(where, p.Name)
			for _, hex := range []string{p.Primary, p.Secondary, p.Accent} {
				k.must(colorRE.MatchString(hex), "%s: invalid colour %q", where, hex)
			}
		}
		for _, part := range []string{"body", "secondary", "detail"} {
			k.must(colorRE.MatchString(a.Colors[part]), "%s: invalid %s colour", where, part)
		}
		for _, x := range a.Accessories {
			k.text(where, x.Name, x.Description)
		}
	}
}

func (c *Catalog) validateCategories(k *checker) {
	districts := k.ids("district", idsOf(c.districts.Districts, func(d District) string { return d.ID }))
	ownerOnly := map[string]bool{}
	for _, d := range c.districts.Districts {
		k.text("district "+d.ID, d.Name, d.Purpose, d.Description, d.Scene, d.Neighbourhood, d.Example, d.Activity)
		k.text("district "+d.ID, d.Aliases...)
		k.text("district "+d.ID, d.Keywords...)
		k.must((len(d.Categories) == 0) == (d.ID == HomeDistrict), "district %s: only home must have no searches", d.ID)
		for _, id := range d.Categories {
			cat, ok := c.Category(id)
			k.must(ok && !cat.Sensitive, "district %s: invalid category %q or visibility", d.ID, id)
		}
		ownerOnly[d.ID] = d.OwnerOnly
	}
	for old, current := range c.districts.Redirects {
		k.must(idRE.MatchString(old) && !districts[old], "invalid former district %q", old)
		k.must(districts[current] && !ownerOnly[current] && current != HomeDistrict, "invalid district redirect %q to %q", old, current)
	}
	k.must(districts[HomeDistrict] && !ownerOnly[HomeDistrict], "districts: home must exist and be visible")

	f := c.categories
	checks := k.ids("check", idsOf(f.Checks, func(x Check) string { return x.ID }))
	groups := k.ids("topic group", idsOf(f.TopicGroups, func(g TopicGroup) string { return g.ID }))
	topics := k.ids("topic", idsOf(f.Topics, func(t Topic) string { return t.ID }))
	terms := map[string]string{}
	for _, t := range f.Topics {
		k.must(groups[t.Group], "topic %s: unknown group %q", t.ID, t.Group)
		seen := map[string]bool{}
		for _, s := range append([]string{t.Label}, t.Synonyms...) {
			w := strings.Join(words(s), " ")
			k.must(w != "", "topic %s: blank term", t.ID)
			if seen[w] {
				continue // spelling variants may normalise to the same words
			}
			seen[w] = true
			k.must(terms[w] == "", "topic %s: term %q already belongs to %s", t.ID, s, terms[w])
			terms[w] = t.ID
		}
	}
	clarifiers := k.ids("clarifier", idsOf(f.Clarifiers, func(x Clarifier) string { return x.ID }))
	for _, q := range f.Clarifiers {
		k.text("clarifier "+q.ID, q.Text)
		k.must(len(q.Answers) >= 2, "clarifier %s: needs answers", q.ID)
		k.ids("answer of "+q.ID, idsOf(q.Answers, func(a ClarifierAnswer) string { return a.ID }))
		for _, a := range q.Answers {
			k.text("clarifier "+q.ID, a.Label)
			k.patch("clarifier "+q.ID+"/"+a.ID, a.Set, topics)
		}
	}
	cats := k.ids("category", idsOf(f.Categories, func(x Category) string { return x.ID }))
	k.must(cats[GeneralCategory], "categories: the general fallback is missing")
	for _, x := range f.Categories {
		where := "category " + x.ID
		k.text(where, append(slices.Clone(x.Examples), x.Label, x.Description)...)
		k.must(len(x.Examples) == 3, "%s: needs 3 examples", where)
		k.must(districts[x.DistrictID], "%s: unknown district %q", where, x.DistrictID)
		if d, ok := c.District(x.DistrictID); ok && !x.Sensitive {
			k.must(slices.Contains(d.Categories, x.ID), "%s: district %s does not support this category", where, d.ID)
		}
		k.must(districts[x.PublicDistrictID], "%s: unknown public district %q", where, x.PublicDistrictID)
		k.must(!ownerOnly[x.PublicDistrictID], "%s: public district is owner-only", where)
		if x.Sensitive {
			k.must(x.PublicDistrictID == HomeDistrict && ownerOnly[x.DistrictID], "%s: a sensitive category must not reveal its location", where)
			k.must(len(x.RequiredChecks) > 0 && x.Notice != "" && len(x.Signals) > 0, "%s: needs checks, a notice and explicit signals", where)
		} else {
			k.must(x.PublicDistrictID == x.DistrictID, "%s: public district differs from its district", where)
		}
		for _, id := range x.RequiredChecks {
			k.must(checks[id], "%s: unknown check %q", where, id)
		}
		k.must(len(x.ClarifierIDs) >= 2, "%s: needs clarifying questions", where)
		for _, id := range x.ClarifierIDs {
			k.must(clarifiers[id], "%s: unknown clarifier %q", where, id)
		}
		k.must(len(x.TopicGroups) > 0, "%s: needs topic groups", where)
		for _, id := range x.TopicGroups {
			k.must(groups[id], "%s: unknown topic group %q", where, id)
		}
		k.must(len(x.MemoryCategories) > 0, "%s: needs memory categories", where)
		for _, id := range x.MemoryCategories {
			k.must(slices.Contains(memoryCategories, id), "%s: unknown memory category %q", where, id)
		}
	}
}

// patch keeps tap answers inside what the intentions table accepts.
func (k *checker) patch(where string, p Patch, topics map[string]bool) {
	in := func(v *string, field string, allowed ...string) {
		k.must(v == nil || slices.Contains(allowed, *v), "%s: invalid %s", where, field)
	}
	in(p.Level, "level", "beginner", "intermediate", "advanced", "any")
	in(p.Mode, "mode", "one_to_one", "group")
	in(p.Recurrence, "recurrence", "one_time", "recurring")
	k.must(p.MaxDistanceKM == nil || (*p.MaxDistanceKM >= 1 && *p.MaxDistanceKM <= 20000), "%s: invalid distance", where)
	k.must(p.GroupSize == nil || (*p.GroupSize >= 3 && *p.GroupSize <= 12), "%s: invalid group size", where)
	for _, s := range p.Availability {
		k.must(slices.Contains(availabilitySlots, s), "%s: unknown time %q", where, s)
	}
	for _, x := range p.Preferences {
		k.text(where, x.Label)
		k.must(x.Topic == "" || topics[x.Topic], "%s: unknown topic %q", where, x.Topic)
	}
}
