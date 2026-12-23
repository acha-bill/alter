package llm

import (
	"encoding/json"
	"regexp"
	"slices"
	"strings"
	"time"
)

func draftsEqual(a, b Draft) bool {
	x, _ := json.Marshal(a)
	y, _ := json.Marshal(b)
	return string(x) == string(y)
}

var slugRE = regexp.MustCompile(`^[\p{Ll}\p{Lo}\p{N}][\p{Ll}\p{Lo}\p{N}_]{0,59}$`)

func oneOf(s string, allowed ...string) string {
	if slices.Contains(allowed, s) {
		return s
	}
	return ""
}

// cleanDraft forces a draft into the contract. Anything out of range is
// dropped, not adjusted, so a wrong value never looks like the member's choice.
func (c *Catalog) cleanDraft(d Draft, now time.Time) Draft {
	if c.catByID[d.Category] == nil {
		d.Category = ""
	}
	d.Objective = cut(strings.ReplaceAll(scrubContact(d.Objective), "\n", " "), maxObjective)
	var lines []string
	for _, l := range strings.Split(d.Description, "\n") {
		if l = scrubContact(l); l != "" {
			lines = append(lines, l)
		}
	}
	d.Description = cut(strings.Join(lines, "\n"), maxDescription)
	d.Mode = oneOf(d.Mode, "one_to_one", "group")
	d.Level = oneOf(d.Level, "beginner", "intermediate", "advanced", "any")
	d.Recurrence = oneOf(d.Recurrence, "one_time", "recurring")
	d.Autonomy = oneOf(d.Autonomy, "selective", "balanced", "exploratory")
	if d.GroupSize != nil && (*d.GroupSize < minGroup || *d.GroupSize > maxGroup || d.Mode != "group") {
		d.GroupSize = nil
	}
	if d.MaxDistanceKM != nil && (*d.MaxDistanceKM < 1 || *d.MaxDistanceKM > maxDistance) {
		d.MaxDistanceKM = nil
	}
	if d.Priority != nil && (*d.Priority < 1 || *d.Priority > 3) {
		d.Priority = nil
	}
	if d.Availability != nil {
		if d.Availability = orderSlots(d.Availability); d.Availability == nil {
			d.Availability = []string{}
		}
	}
	if d.Topics != nil {
		topics := []string{}
		for _, t := range dedupe(d.Topics) {
			t = slug(t)
			switch {
			case !slugRE.MatchString(t):
			case c.topicByID[t] == nil:
				d.Preferences = mergeTerms(d.Preferences, []Term{{Label: interestLead + strings.ReplaceAll(t, "_", " ")}})
			case len(topics) < maxTopics:
				topics = append(topics, t)
			}
		}
		if d.Topics = dedupe(topics); len(topics) == 0 && ownInterest(d) == "" {
			d.Topics = []string{}
		}
	}
	d.Requirements = c.cleanTerms(d.Requirements)
	d.Preferences = c.cleanTerms(d.Preferences)
	d.Exclusions = c.cleanTerms(d.Exclusions)
	if d.ExpiresAt != nil && (!now.IsZero() && !d.ExpiresAt.After(now) || !now.IsZero() && d.ExpiresAt.After(now.AddDate(2, 0, 0))) {
		d.ExpiresAt = nil
	}
	return d
}

func (c *Catalog) cleanTerms(in []Term) []Term {
	var out []Term
	for _, t := range in {
		t.Label = cut(scrubContact(t.Label), maxLabel)
		if t.Label == "" {
			continue
		}
		if t.Topic != nil {
			s := slug(*t.Topic)
			if c.topicByID[s] != nil {
				t.Topic = &s
			} else {
				t.Topic = nil
			}
		}
		out = mergeTerms(out, []Term{t})
	}
	return out
}
