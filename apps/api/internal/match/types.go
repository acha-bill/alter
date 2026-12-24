// Package match finds people who may suit each other and explains why.
//
// It has two steps. Candidates filters the network in SQL by permission, blocks,
// category, topics, time, distance, level and language. Compare then scores one
// pair in both directions. Someone who suits only one side is never a match. No
// input to either step says which plan a member is on.
package match

import (
	"slices"

	"github.com/google/uuid"
)

// Term is a requirement, preference or exclusion of an intention.
type Term struct {
	Label string  `json:"label"`
	Topic *string `json:"topic"`
}

// Want is the part of an active intention that matters for matching.
type Want struct {
	ID             uuid.UUID
	ProfileID      uuid.UUID
	PersonalityID  string
	MatchQuestions []Question `json:"-"`
	Priority       int
	Category       string
	Objective      string // the member's own words: only for their own screen
	Description    string // the same
	Mode           string
	Topics         []string
	Level          string // the level they want in the other person
	RemoteOK       bool
	MaxDistanceKM  int
	Availability   []string // empty means flexible
	Requirements   []Term
	Preferences    []Term
	Exclusions     []Term
	Recurrence     string
	Autonomy       string // resolved: the intention's own, else the agent's
}

// Fact is one memory cleared by policy for a use.
type Fact struct {
	ID        uuid.UUID
	Category  string
	Key       string
	Body      string
	Certainty string // confirmed or inferred
}

// Facts is what one member's agent may use about them towards one other person.
type Facts struct {
	Shareable []Fact // may be told to the other agent
	Matching  []Fact // may change a score, and must never be stated or hinted at
	Ask       []Fact // needs the human's permission first
}

// Side is one of two people being compared.
type Side struct {
	ID        uuid.UUID
	Name      string
	Headline  string // on their public card, so it may be stated
	Area      string // coarse
	Languages []string
	Want      *Want // nil when they have no active intention for this
	Facts     Facts
	Feedback  []string // their own feedback reasons for this category
}

// States of a check.
const (
	Met     = "met"
	Unmet   = "unmet"
	Unknown = "unknown"
)

// Check is one line of the comparison. For says whose screen it may appear on:
// a person's own conditions are never shown to the other one.
type Check struct {
	Key   string `json:"key"`
	Label string `json:"label"`
	State string `json:"state"`
	For   string `json:"for,omitempty"` // "", "seeker" or "candidate"
}

// Reason is something established about the other person.
type Reason struct {
	Label     string `json:"label"`
	Certainty string `json:"certainty"`
}

// Open is a condition nobody has confirmed. It looks the same whether nothing is
// known or the answer is known and may not be told.
type Open struct {
	Key      string
	Label    string
	Required bool
}

// View is one person's reading of the comparison.
type View struct {
	// Private to the matching and encounter workers. Only questions that the
	// speaker has explicitly approved for conversation appear here.
	Questions       []string `json:"-"`
	PendingRequired bool     `json:"-"`
	PendingQuestion string   `json:"-"`
	Score           float64
	Checks          []Check // their own conditions
	Reasons         []Reason
	Mismatches      []string
	Open            []Open
}

// Result compares two sides.
type Result struct {
	OK     bool
	Score  float64
	Why    string // internal reason for a rejection. Never shown or logged with ids.
	Shared []Check
	A, B   View
}

var slotLabels = map[string]string{
	"weekday_morning": "weekday mornings", "weekday_afternoon": "weekday afternoons", "weekday_evening": "weekday evenings",
	"sat_morning": "Saturday mornings", "sat_afternoon": "Saturday afternoons", "sat_evening": "Saturday evenings",
	"sun_morning": "Sunday mornings", "sun_afternoon": "Sunday afternoons", "sun_evening": "Sunday evenings",
}

// ValidSlot reports whether s is an availability slot of the contract.
func ValidSlot(s string) bool { return slotLabels[s] != "" }

// SlotLabels words slots in plain English.
func SlotLabels(slots []string) string {
	var out []string
	for _, s := range slots {
		if l := slotLabels[s]; l != "" {
			out = append(out, l)
		}
	}
	return Join(out)
}

// Join lists items as "a, b and c".
func Join(xs []string) string {
	switch len(xs) {
	case 0:
		return ""
	case 1:
		return xs[0]
	}
	s := xs[0]
	for _, x := range xs[1 : len(xs)-1] {
		s += ", " + x
	}
	return s + " and " + xs[len(xs)-1]
}

func intersect(a, b []string) []string {
	var out []string
	for _, x := range a {
		if slices.Contains(b, x) && !slices.Contains(out, x) {
			out = append(out, x)
		}
	}
	return out
}
