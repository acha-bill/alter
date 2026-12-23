package llm

import (
	"context"
	"regexp"
	"slices"
	"strings"
)

const maxQuestion = 300

// PhraseQuestion implements Engine.
func (r *Rules) PhraseQuestion(ctx context.Context, in QuestionInput) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if cleanText(in.Request, MaxText) == "" {
		return "", ErrInput
	}
	return r.phraseQuestion(in), nil
}

var (
	askPrefixRE   = regexp.MustCompile(`(?i)^(?:(?:please|can you|could you|would you|i(?:'?d| would) like you to|i want you to|hey|ok|and)\s+)*(?:(?:find out|check|ask)(?: (?:him|her|them|[a-z]+'s agent|with (?:him|her|them)))?|ask [a-z]+|i(?:'?d| would) like to know|i want to know|i wonder|do you know|tell me)\s+(?:about\s+)?`)
	embeddedRE    = regexp.MustCompile(`(?i)^(what|where|when|how|who|which|why|if|whether)\b`)
	embeddedAndRE = regexp.MustCompile(`(?i)\s*,?\s+and\s+(?:whether|if)\s+`)
)

// phraseQuestion keeps the member's own question and strips the instruction to
// their agent, contact details and anything aimed at the software.
func (r *Rules) phraseQuestion(in QuestionInput) string {
	s, _ := dropInjection(scrubContact(cleanText(in.Request, MaxText)))
	if ss := splitSentences(s); len(ss) > 0 {
		s = ss[0]
		for _, x := range ss {
			if strings.HasSuffix(x, "?") || askPrefixRE.MatchString(x) {
				s = x
				break
			}
		}
	}
	s = strings.Trim(s, " .!?")
	if s == "" {
		return "Is there anything more you can share?"
	}
	direct := strings.HasSuffix(strings.TrimSpace(in.Request), "?") && !askPrefixRE.MatchString(s)
	s = strings.TrimSpace(askPrefixRE.ReplaceAllString(s, ""))
	switch {
	case s == "":
		return "Is there anything more you can share?"
	case direct:
		return cut(capitalise(s), maxQuestion) + "?"
	case embeddedRE.MatchString(s):
		parts := embeddedAndRE.Split(s, 2)
		q := "Could you tell me " + lowerFirst(parts[0])
		if len(parts) == 2 {
			q += ", and whether " + parts[1]
		}
		return cut(q, maxQuestion) + "?"
	}
	return cut("Could you tell me more about this: "+lowerFirst(s), maxQuestion) + "?"
}

func lowerFirst(s string) string {
	w := strings.Fields(s)
	if len(w) == 0 || len(w[0]) > 1 && strings.ToUpper(w[0]) == w[0] || !embeddedRE.MatchString(s) && w[0] != "I" && capitalisedName(s) {
		return s
	}
	return strings.ToLower(s[:1]) + s[1:]
}

func capitalisedName(s string) bool {
	return len(s) > 1 && s[0] >= 'A' && s[0] <= 'Z' && len(words(s)) == 1
}

// ExtractAnswer implements Engine.
func (r *Rules) ExtractAnswer(ctx context.Context, in AnswerInput) (AnswerResult, error) {
	if err := ctx.Err(); err != nil {
		return AnswerResult{}, err
	}
	if cleanText(in.Question, MaxText) == "" {
		return AnswerResult{}, ErrInput
	}
	return r.extractAnswer(in), nil
}

var unknownResult = AnswerResult{Certainty: "unknown"}

// concept links the way people ask to the kind of fact that answers.
type concept struct {
	ask      *regexp.Regexp
	fact     *regexp.Regexp
	category string
	words    map[string]bool // question words the concept accounts for
}

var concepts = []concept{
	{regexp.MustCompile(`(?i)\b(?:when|what (?:days?|times?)|available|availability|free|schedule)\b`), regexp.MustCompile(`(?i)\b(?:mornings?|afternoons?|evenings?|weekends?|weekdays?|saturdays?|sundays?|mondays?|tuesdays?|wednesdays?|thursdays?|fridays?|flexible)\b`), "availability", wordSet("when day days time times available availability free schedule usually suit suits works")},
	{regexp.MustCompile(`(?i)\b(?:where (?:does|do|is|are)|what (?:city|town|area)|(?:which|what) part of)\b`), regexp.MustCompile(`(?i)\b(?:lives?|based|moved to|in the .* area)\b`), "identity", wordSet("where city town area part live lives based living located")},
	{regexp.MustCompile(`(?i)\b(?:what level|how (?:good|experienced|advanced)|skill level|(?:a )?beginner|experienced)\b`), regexp.MustCompile(`(?i)\b(?:beginners?|intermediate|advanced|experienced|expert|novice|learning)\b`), "", wordSet("level good skill experienced advanced beginner intermediate")},
	{regexp.MustCompile(`(?i)\b(?:what (?:does|do|is|are) .{1,30} (?:do(?: for (?:work|a living))?|job|work|profession)|line of work|occupation|profession|work as)\b`), regexp.MustCompile(`(?i)\b(?:works?|engineer|manager|teacher|nurse|doctor|designer|developer|founder|owner|director|student|retired|consultant|lawyer|accountant|artist|writer)\b`), "background", wordSet("work job profession occupation living line career")},
	{regexp.MustCompile(`(?i)\bwhat (?:other )?languages?\b|\blanguages? (?:does|do)\b`), regexp.MustCompile(`(?i)\b(?:speaks?|fluent|native)\b`), "", wordSet("language languages speak speaks")},
}

var askFiller = wordSet(`tell share know anything thing kind sort type want wants wanting like likes enjoy enjoys enjoying prefer prefers preferred interested open looking
mainly mostly usually primarily currently right now still ever also person agent human partner simply whether him her them himself herself does`)

// "Is he a morning person?" asks about character. Being free one morning does
// not answer it, and word matching cannot tell the difference.
var characterRE = regexp.MustCompile(`(?i)\ban? [a-z]+ (?:person|type|guy|woman|man)\b`)

// extractAnswer returns a fact only when it covers most of what was asked.
// Anything less is "unknown", because a near miss reads like an answer.
func (r *Rules) extractAnswer(in AnswerInput) AnswerResult {
	q, _ := dropInjection(cleanText(in.Question, MaxText))
	if q == "" || len(in.Facts) == 0 || characterRE.MatchString(q) {
		return unknownResult
	}
	var con *concept
	for i := range concepts {
		if concepts[i].ask.MatchString(q) {
			con = &concepts[i]
			break
		}
	}
	var asked []string
	for _, t := range tokenize(q) {
		if t.boundary() || stopWords[t.w] || askFiller[t.w] || genericWords[t.w] || con != nil && con.words[t.w] {
			continue
		}
		// A capitalised word inside the question is almost always the name.
		if first := q[t.start]; first >= 'A' && first <= 'Z' && t.start > 0 && len(r.c.topics.find([]token{t})) == 0 && dayWords[t.stem] == nil {
			continue
		}
		asked = append(asked, r.concept(t))
	}
	type hit struct {
		f     Fact
		score float64
	}
	var hits []hit
	for _, f := range in.Facts {
		if strings.TrimSpace(f.Text) == "" {
			continue
		}
		var have []string
		for _, t := range tokenize(f.Text) {
			have = append(have, r.concept(t))
		}
		cover := overlap(asked, have)
		score := 0.0
		if con != nil {
			fits := con.fact.MatchString(f.Text) || con.category != "" && f.Category == con.category
			if fits && (len(asked) == 0 || cover > 0 || con.category == "availability") {
				score = 1 + cover
			}
		} else if len(asked) > 0 && cover > 0.5 {
			score = cover
		}
		if score > 0 {
			hits = append(hits, hit{f, score})
		}
	}
	if len(hits) == 0 {
		return unknownResult
	}
	slices.SortStableFunc(hits, func(a, b hit) int {
		switch {
		case a.score > b.score:
			return -1
		case a.score < b.score:
			return 1
		}
		return strings.Compare(a.f.ID, b.f.ID)
	})
	var ids []string
	for _, h := range hits {
		if h.score == hits[0].score && len(ids) < 2 {
			ids = append(ids, h.f.ID)
		}
	}
	return answerFrom(in.Facts, ids)
}

// concept maps synonyms such as "jogging" and "running" to one word.
func (r *Rules) concept(t token) string {
	if hits := r.c.topics.find([]token{t}); len(hits) == 1 {
		return hits[0].ids[0]
	}
	return strings.TrimSuffix(t.stem, "ly")
}

// answerFrom builds the answer from fact text alone. Both engines end here, so
// no engine can put new words in another member's mouth.
func answerFrom(facts []Fact, ids []string) AnswerResult {
	out := AnswerResult{Certainty: "confirmed"}
	var body []string
	for _, id := range ids {
		for _, f := range facts {
			if f.ID != id || slices.Contains(out.FactIDs, id) {
				continue
			}
			out.FactIDs = append(out.FactIDs, id)
			body = append(body, sentence(f.Text))
			if f.Certainty != "confirmed" {
				out.Certainty = "inferred"
			}
		}
	}
	if len(out.FactIDs) == 0 {
		return unknownResult
	}
	out.Known = true
	out.Body = strings.Join(body, " ")
	return out
}
