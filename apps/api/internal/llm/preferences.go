package llm

import (
	"regexp"
	"slices"
	"strings"
)

var (
	preferenceQuestion = regexp.MustCompile(`(?i)^(?:(?:do i (?:still )?(?:like|love|enjoy|dislike|hate|prefer)|how do i feel about|what (?:do i think|did i (?:say|tell you)) about|what do you (?:know|remember) about (?:me (?:and|liking) |my (?:feelings about |preferences? (?:for|about) )?)?)(.+?))[?.!]*$`)
	tastesQuestion     = regexp.MustCompile(`(?i)^what (?:do i (?:like|enjoy|prefer)|are my (?:interests|preferences|likes and dislikes))[?.!]*$`)
	dislikesQuestion   = regexp.MustCompile(`(?i)^what (?:do i (?:dislike|hate)|(?:don'?t i|do i not) (?:like|enjoy)|are my dislikes)[?.!]*$`)
	dislikeBody        = regexp.MustCompile(`(?i)^(?:doesn['’]t like|dislikes|isn['’]t into) `)
	compoundPreference = regexp.MustCompile(`(?i)\b(?:and|but) (?:i|my)\b`)
	dislikePrompt      = regexp.MustCompile(`(?i)(?:^|[.!]\s+)what(?: (?:foods?|drinks?|activities|sports?) (?:do you dislike|don'?t you like)|(?:'s| is) (?:a (?:food|drink|sport)|an activity|something) you (?:dislike|don'?t like))\?$`)
	shortSubject       = regexp.MustCompile(`(?i)^[\p{L} '\-]{2,60}$`)
	nonAnswer          = regexp.MustCompile(`(?i)\b(?:yes|no|nope|okay|none|neither|nothing|anything|everything|unsure|sure|know|thanks|why|skip|depends|rather|maybe|i|pass|stop|pause|forget|remember)\b`)
	agentTasteQuestion = regexp.MustCompile(`(?i)(?:^|[.!]\s+)(?:do you (?:like|enjoy)|are you (?:into|a fan of)) ([\p{L} '\-]{2,80})\?$`)
	ambiguousSubject   = regexp.MustCompile(`(?i)\b(?:and|or|but|if|to|that|it|this|those|these|them|me|my|your|you|more|rather|when|with|without|instead|not)\b`)
	affinityBody       = regexp.MustCompile(`(?i)^(enjoys|likes|loves|interested in|prefers|doesn't like|dislikes|isn't into) (.+)$`)
	preface            = regexp.MustCompile(`(?i)^(?:(?:actually|honestly|well|nope|no|yeah|yes|yep|these days|now|correction)[,:.! ]+)+`)
)

// NotebookQuestion identifies private lookups answered directly from the
// member's current records. A summary does not require a keyword overlap.
func NotebookQuestion(text string) bool {
	text = cleanText(text, MaxText)
	return knowRE.MatchString(text) || preferenceQuestion.MatchString(text) || tastesQuestion.MatchString(text) || dislikesQuestion.MatchString(text)
}

func (r *Rules) recallPreference(in ConverseInput, text string, v opener) (ConverseResult, bool) {
	if knowRE.MatchString(text) {
		return ConverseResult{}, false
	}
	m := preferenceQuestion.FindStringSubmatch(text)
	negative := dislikesQuestion.MatchString(text)
	if m == nil && !negative && !tastesQuestion.MatchString(text) {
		return ConverseResult{}, false
	}
	var subject string
	if m != nil {
		subject = phraseKey(words(m[1]))
	}
	var hits []Memory
	for _, fact := range in.Memories {
		if m == nil {
			if (fact.Category != "interests" && fact.Category != "preferences") || (negative && !dislikeBody.MatchString(fact.Body)) {
				continue
			}
		} else if subject == "" || !strings.Contains(" "+phraseKey(words(fact.Body))+" ", " "+subject+" ") {
			continue
		}
		hits = append(hits, fact)
	}
	if len(hits) == 0 {
		return ConverseResult{Reply: "I don't have a note about that yet."}, true
	}
	if len(hits) == 1 && hits[0].Certainty == "confirmed" {
		if parts := affinityBody.FindStringSubmatch(hits[0].Body); parts != nil {
			verb := map[string]string{"enjoys": "enjoy", "likes": "like", "loves": "love", "prefers": "prefer", "interested in": "are interested in", "doesn't like": "don't like", "dislikes": "dislike", "isn't into": "aren't into"}[strings.ToLower(parts[1])]
			return ConverseResult{Reply: "You told me you " + verb + " " + strings.TrimRight(parts[2], ".") + "."}, true
		}
	}
	in.Memories = hits
	return r.recall(in, v), true
}

// MemoryQuery resolves only clear references before selecting context.
func MemoryQuery(in ConverseInput) string {
	if answer := preferenceAnswer(in, cleanText(in.Message, MaxText)); answer != "" {
		return answer
	}
	return in.Message
}

// A short answer only has a clear referent immediately after a single
// unambiguous question. Never turn an answer about plans into a preference.
func preferenceAnswer(in ConverseInput, text string) string {
	if in.OpenDraft != nil || in.About != nil || len(in.Window) == 0 {
		return ""
	}
	prev := in.Window[len(in.Window)-1]
	if prev.Role != "agent" || strings.Count(prev.Body, "?") != 1 {
		return ""
	}
	question := cleanText(prev.Body, 600)
	if dislikePrompt.MatchString(question) {
		subject := strings.TrimRight(text, ".!")
		if shortSubject.MatchString(subject) && !nonAnswer.MatchString(subject) && !ambiguousSubject.MatchString(subject) && !statementRE.MatchString(subject) && !hedgeRE.MatchString(subject) {
			return "I don't like " + subject
		}
		return ""
	}
	q := agentTasteQuestion.FindStringSubmatch(question)
	if q == nil || ambiguousSubject.MatchString(q[1]) || hasContact(q[1]) || screen(q[1]) != nil {
		return ""
	}
	switch strings.ToLower(strings.TrimRight(text, ".!")) {
	case "yes", "yep", "yeah", "yes, i do", "i do":
		return "I like " + q[1]
	case "no", "nope", "not really", "no, i don't", "i don't", "i do not":
		return "I don't like " + q[1]
	}
	return ""
}

// Use the subject, never a broad topic or a shared word, to connect a
// change of mind to an earlier note. Leave unrelated facts alone.
func (r *Rules) taste(in ConverseInput, text string, v opener, noRemember bool) (ConverseResult, bool) {
	short := preferenceAnswer(in, text)
	if short != "" {
		text = short
	}
	text = preface.ReplaceAllString(text, "")
	if strings.Contains(text, "?") || compoundPreference.MatchString(text) || hedgeRE.MatchString(text) || seekRE.MatchString(text) || hasContact(text) || len(splitSentences(text)) != 1 {
		return ConverseResult{}, false
	}
	text = strings.TrimRight(text, ".!")
	if strings.HasSuffix(strings.ToLower(text), "any more") || strings.HasSuffix(strings.ToLower(text), "anymore") {
		return ConverseResult{}, false
	}
	text = strings.TrimSuffix(text, " now")
	p, ok := r.note(text, false)
	if !ok {
		return ConverseResult{}, false
	}
	current := affinityBody.FindStringSubmatch(p.MemoryBody)
	if current == nil {
		return ConverseResult{}, false
	}
	if noRemember {
		return ConverseResult{Reply: "I won't add that to my notebook."}, true
	}
	for _, fact := range in.Memories {
		if fact.Category != "interests" && fact.Category != "preferences" {
			continue
		}
		prev := affinityBody.FindStringSubmatch(strings.TrimRight(fact.Body, "."))
		if prev == nil || !slices.Equal(words(prev[2]), words(current[2])) {
			continue
		}
		if strings.EqualFold(fact.Body, p.MemoryBody) && fact.Certainty == "confirmed" {
			return ConverseResult{Reply: "I already have that in my notebook."}, true
		}
		p.Kind, p.MemoryID, p.MemoryKey = ProposeCorrectMemory, fact.ID, ""
		return ConverseResult{Reply: "I'll update that in my notebook. " + StaysPrivate, Proposals: []Proposal{p}}, true
	}
	if short == "" && p.MemoryCategory != "preferences" {
		return ConverseResult{}, false
	}
	if in.OpenDraft != nil && strings.HasPrefix(p.MemoryBody, "Prefers ") {
		return ConverseResult{}, false
	}
	return r.noted([]Proposal{p}, v), true
}
