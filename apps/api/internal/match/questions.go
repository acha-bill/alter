package match

import (
	"slices"
	"strconv"
	"strings"

	"alter/internal/llm"
)

// Question belongs to one intent. The member's answer and acceptable answers
// stay in the private matcher even when they allow asking the question.
type Question struct {
	Question   string   `json:"question"`
	Answer     string   `json:"answer"`
	Acceptable []string `json:"acceptable"`
	Required   bool     `json:"required"`
	Ask        bool     `json:"ask"`
	AcceptAny  bool     `json:"accept_any,omitempty"`
	AnswerOnly bool     `json:"answer_only,omitempty"` // Private response collected in Agent updates.
}

// AnswerKnown excludes statements of uncertainty and explicit refusals.
func (q Question) AnswerKnown() bool {
	return answerKey(q.Key(), q.Answer) != ""
}

func declined(answer string) bool {
	switch canonical(answer) {
	case "prefer not to say", "prefer not to answer", "rather not say", "i'd rather not say", "i’d rather not say", "decline to answer":
		return true
	}
	return false
}

func canonical(text string) string {
	s := strings.ToLower(strings.Join(strings.Fields(text), " "))
	return strings.TrimSpace(strings.TrimRight(s, "?.!"))
}

// Key equates a small set of unambiguous paraphrases. Arbitrary questions
// match by their complete wording, never just a topic or a few shared words.
func (q Question) Key() string {
	s := canonical(q.Question)
	switch s {
	case "how much time can you commit each week", "how many hours can you commit each week",
		"how much time can you commit per week", "how many hours can you commit per week",
		"how much time can you put into a new venture each week":
		return "weekly-hours"
	case "what kind of relationship are you looking for", "what type of relationship are you looking for",
		"what are you looking for in dating", "what relationship are you looking for":
		return "relationship-goal"
	}
	return "custom:" + s
}

func answerKey(key, text string) string {
	s := canonical(text)
	if declined(s) {
		return ""
	}
	switch s {
	case "", "unknown", "not sure", "i don't know", "i don’t know":
		return ""
	}
	switch key {
	case "relationship-goal":
		switch s {
		case "long term", "long-term relationship", "a long-term relationship", "serious relationship", "a serious relationship":
			return "long-term"
		case "something casual", "casual dating":
			return "casual"
		}
	case "weekly-hours":
		s = strings.NewReplacer("–", "-", "—", "-", " to ", "-", " - ", "-").Replace(s)
		for _, suffix := range []string{" per week", " a week", " weekly", "/week", " hours", " hour", " hrs"} {
			s = strings.TrimSpace(strings.TrimSuffix(s, suffix))
		}
		switch s {
		case "less than 5", "<5", "< 5":
			return "under 5"
		case "more than 10", ">10", "> 10":
			return "over 10"
		}
	}
	return s
}

// Accept ranges only when the member selected a range and the other side
// gave an explicit number. A broad range never proves a specific commitment.
func accepts(key, answer, option string) bool {
	want := answerKey(key, option)
	if want == answer {
		return true
	}
	if key == "weekly-hours" {
		n, err := strconv.ParseFloat(answer, 64)
		if err == nil && n >= 0 && n <= 168 {
			return want == "under 5" && n < 5 || want == "5-10" && n >= 5 && n <= 10 || want == "over 10" && n > 10
		}
	}
	return false
}

// Only the owner's approved, unresolved question text can leave this check.
// Deliberately do not add questions or answers to the stored evidence, shared
// checks, discovery reasons, ordinary disclosure requests, or human-facing score.
func compareQuestions(mine, theirs *Want, view *View, t *tally) bool {
	if mine == nil {
		return true
	}
	for _, q := range mine.MatchQuestions {
		// These answers can satisfy the other person's criteria, but impose
		// no preference and never warrant a follow-up in this direction.
		if q.AcceptAny || q.AnswerOnly {
			continue
		}
		key := q.Key()
		answer := ""
		canAnswer := theirs != nil && len(theirs.MatchQuestions) < 8
		refused := false
		if theirs != nil {
			for _, other := range theirs.MatchQuestions {
				if other.Key() == key {
					answer = answerKey(key, other.Answer)
					canAnswer = true
					refused = declined(other.Answer)
					break
				}
			}
		}
		if answer == "" {
			if q.Required {
				view.PendingRequired = true
			}
			if !refused && q.Ask && llm.AllowedTurnQuestion(q.Question, mine.Category == "dating") {
				view.Questions = append(view.Questions, q.Question)
				if q.Required && canAnswer && view.PendingQuestion == "" {
					view.PendingQuestion = q.Question
				}
			}
			continue
		}
		if len(q.Acceptable) == 0 {
			continue
		}
		if slices.ContainsFunc(q.Acceptable, func(o string) bool { return accepts(key, answer, o) }) {
			t.add(0.15, Met)
		} else if q.Required {
			return false
		} else {
			t.add(0.08, Unmet)
		}
	}
	return true
}
