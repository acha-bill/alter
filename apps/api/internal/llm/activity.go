package llm

import (
	"context"
	"slices"
	"strings"
	"time"
)

const maxActivities = 3

// SuggestActivities implements Engine.
func (r *Rules) SuggestActivities(ctx context.Context, in ActivityInput) ([]ActivitySuggestion, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return r.suggestActivities(in), nil
}

// startTimes are the next dates that suit both people, soonest first. Both
// engines pick from this list, so a suggestion never lands outside it.
func startTimes(in ActivityInput) []time.Time {
	if in.Now.IsZero() {
		return nil
	}
	now := in.Now.In(in.Member.location())
	hour := map[string]int{"morning": 10, "afternoon": 14, "evening": 18}
	var out []time.Time
	for d := 1; d <= 14 && len(out) < 4; d++ { // from tomorrow, so there is time to reply
		day := now.AddDate(0, 0, d)
		key := "weekday"
		switch day.Weekday() {
		case time.Saturday:
			key = "sat"
		case time.Sunday:
			key = "sun"
		}
		for _, part := range []string{"morning", "afternoon", "evening"} {
			if slices.Contains(in.Availability, key+"_"+part) && len(out) < 4 {
				out = append(out, time.Date(day.Year(), day.Month(), day.Day(), hour[part], 0, 0, 0, day.Location()).UTC())
			}
		}
	}
	return out
}

func (r *Rules) activityTitle(id string) string {
	label := r.midSentence(id)
	group := ""
	if t := r.c.topicByID[id]; t != nil {
		group = t.Group
	}
	switch group {
	case "sports":
		return "Play " + label + " together"
	case "fitness", "outdoors":
		return capitalise(label) + " together"
	case "languages":
		return "Practise " + label + " over a coffee"
	case "professions", "technology", "business":
		return "Compare notes on " + label + " over a coffee"
	case "learning_subjects":
		return "Meet to study " + label
	case "music", "entertainment":
		return "Go to something for " + label + " fans"
	case "creative_arts":
		return "Spend an hour on " + label + " together"
	case "games":
		return "Meet for " + label
	case "food":
		return "Try somewhere new for " + label
	case "parenting":
		return "Meet up as families"
	case "causes":
		return "Volunteer together for " + label
	}
	return "Meet and talk about " + label
}

func (r *Rules) suggestActivities(in ActivityInput) []ActivitySuggestion {
	times := startTimes(in)
	at := func(i int) *time.Time {
		if len(times) == 0 {
			return nil
		}
		t := times[i%len(times)]
		return &t
	}
	when := ""
	if len(in.Availability) > 0 {
		when = " You're both free on " + describeSlots(orderSlots(in.Availability)) + "."
	}
	var out []ActivitySuggestion
	add := func(title, why string) {
		if len(out) < maxActivities && !slices.ContainsFunc(out, func(a ActivitySuggestion) bool { return a.Title == title }) {
			out = append(out, ActivitySuggestion{Title: title, Why: why + when, StartsAt: at(len(out))})
		}
	}
	if in.ChatPermitted {
		var said strings.Builder
		for _, t := range in.Chat {
			body, _ := dropInjection(cleanText(t.Body, 500))
			said.WriteString(body + ". ")
		}
		for _, h := range r.c.topics.find(tokenize(said.String())) {
			id := h.ids[0]
			if t := r.c.topicByID[id]; t.Sensitive || t.Group == "communities" || t.Group == "travel" || t.Group == "professions" {
				continue
			}
			add(r.activityTitle(id), "You mentioned "+r.midSentence(id)+" in your chat.")
		}
	}
	for _, id := range in.Topics {
		if t := r.c.topicByID[id]; t != nil && t.Sensitive {
			continue
		}
		add(r.activityTitle(id), "You both have "+r.midSentence(id)+" in common.")
	}
	coffee := "It's an easy first meeting."
	add("Meet for a coffee", coffee)
	add("Go for a walk", "It costs nothing and gives you time to talk.")
	return out
}
