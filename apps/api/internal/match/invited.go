package match

import (
	"context"
	"regexp"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"alter/internal/platform/db"
)

// Invited looks at one goal whose owner shared a link to it. Everything that protects
// either person still applies. Only the caps on how many people may be waiting do not:
// its owner asked for these people by name, so nobody is dropped without an answer.
func Invited(ctx context.Context, q db.Querier, w Want, now time.Time, owner, goal uuid.UUID) (*Candidate, error) {
	a := args(w, now, &owner, 1)
	a["goal"] = goal
	rows, err := q.Query(ctx, invited, a)
	if err != nil {
		return nil, err
	}
	list, err := pgx.CollectRows(rows, pgx.RowToStructByPos[Candidate])
	if err != nil || len(list) == 0 {
		return nil, err
	}
	return &list[0], nil
}

var invited = strings.NewReplacer(waitingCaps, "", "i.category = @category AND", "i.category = @category AND i.id = @goal AND").Replace(counterparts)

// Reply is the goal that answers a shared one, before its new owner edits it. Two
// people who want the same thing get the same goal. Someone answering a person who
// needs a mentor gets the goal of a mentor. text is the goal as the page shows it.
func (m *Matcher) Reply(w Want, text string) (objective string, preferences []Term) {
	text = theirWords(text)
	r, _ := m.roleOf(Side{Want: &w}, w.Category)
	subject := m.subject(w)
	switch {
	case w.Category == "mentorship" && r.is == "mentee":
		return "Be a mentor" + prefixed(" in ", subject), []Term{{Label: "Looking for a mentor"}}
	case w.Category == "mentorship":
		return "Find a mentor" + prefixed(" in ", subject), []Term{{Label: "Willing to mentor"}}
	case w.Category == "learning" && r.is == "teacher":
		return "Learn " + either(subject, "something new") + " from someone experienced", []Term{{Label: "Is experienced"}}
	case w.Category == "learning" && r.needs == "teacher":
		return "Teach " + either(subject, "someone what I know"), nil
	case w.Category == "learning" && r.is == "exchanger":
		preferences = []Term{{Label: "Wants a skills exchange"}}
	case w.Category == "travel" && r.is == "local":
		return "Meet a local while travelling", []Term{{Label: "Lives at the destination"}}
	case w.Category == "travel" && r.needs == "local":
		return "Show visitors around", nil
	case usesSkills(w.Category) && len(soughtSkills(&w)) > 0:
		// Two people looking for the same missing half cannot help each other.
		if m := somebody.FindStringSubmatch(text); m != nil {
			return clip("Be " + m[1]), nil
		}
		var offers []string
		for _, id := range soughtSkills(&w) {
			offers = append(offers, skillLabel(id))
		}
		return clip("Offer " + Join(offers)), nil
	}
	return clip(text), preferences
}

// Answers reports whether a goal could answer a shared one: the same kind and subject,
// from the side the other person needs. Only the agents can say whether they fit.
func (m *Matcher) Answers(shared, own Want) bool {
	if shared.Category != own.Category {
		return false
	}
	if len(shared.Topics) > 0 && len(own.Topics) > 0 && len(intersect(shared.Topics, own.Topics)) == 0 && shared.Category != "travel" {
		return false
	}
	a, hasA := m.roleOf(Side{Want: &shared}, shared.Category)
	b, hasB := m.roleOf(Side{Want: &own}, own.Category)
	if hasA && hasB && (a.needs != b.is || b.needs != a.is) {
		return false
	}
	return !usesSkills(own.Category) || len(intersect(soughtSkills(&shared), soughtSkills(&own))) == 0
}

func (m *Matcher) subject(w Want) string {
	var known []string
	for _, id := range w.Topics {
		if t, ok := m.cat.Topic(id); ok && !t.Sensitive && len(known) < 2 {
			label := t.Label
			// Names keep their capital, as in "Spanish" and "Japan".
			if t.Group != "languages" && t.Group != "travel" && t.Group != "communities" && strings.ToUpper(label) != label {
				label = strings.ToLower(label[:1]) + label[1:]
			}
			known = append(known, label)
		}
	}
	return Join(known)
}

func prefixed(with, s string) string {
	if s == "" {
		return ""
	}
	return with + s
}

func either(s, fallback string) string {
	if s == "" {
		return fallback
	}
	return s
}

func clip(s string) string {
	if r := []rune(s); len(r) > 200 {
		return string(r[:200])
	}
	return s
}

var (
	opening  = regexp.MustCompile(`(?i)^(?:i|we)(?:['’]?m| am|['’]?d| would)?\s+(?:(?:want|like|love|hope|need|trying|try)\s+to\s+)?`)
	somebody = regexp.MustCompile(`(?i)^(?:(?:find|meet|look(?:ing)? for|search(?:ing)? for|need|want|hire)\s+(?:me\s+)?)?((?:an?|another|someone|somebody)\s.+)$`)
	swaps    = []struct {
		re *regexp.Regexp
		to string
	}{
		{regexp.MustCompile(`(?i)\b(?:I['’]m|we['’]re)\b`), "they’re"}, {regexp.MustCompile(`(?i)\b(?:I am|we are)\b`), "they are"}, {regexp.MustCompile(`(?i)\bI was\b`), "they were"},
		{regexp.MustCompile(`(?i)\b(?:I|we)['’](ve|d|ll)\b`), "they’$1"}, {regexp.MustCompile(`\b(?:I|[Ww]e)\b`), "they"},
		{regexp.MustCompile(`(?i)\b(?:my|our)\b`), "their"}, {regexp.MustCompile(`(?i)\b(?:myself|ourselves)\b`), "themselves"},
	}
)

// theirWords keeps what an owner says about themselves, such as "my first startup",
// from becoming the reader's. "With me" stays, because it is just as true for them.
func theirWords(s string) string {
	s = strings.TrimRight(strings.TrimSpace(s), ".! ")
	if cut := opening.ReplaceAllString(s, ""); cut != "" {
		s = cut
	}
	s = Theirs(s)
	if strings.HasPrefix(s, "a ") || strings.HasPrefix(s, "an ") || strings.HasPrefix(s, "some") {
		return "Find " + s // "a tennis partner"
	}
	r, n := utf8.DecodeRuneInString(s)
	return string(unicode.ToUpper(r)) + s[n:]
}

// Theirs turns what somebody says about themselves into words about them. It leaves
// "me" alone, because "with me" can be true for the reader too.
func Theirs(s string) string {
	for _, x := range swaps {
		s = x.re.ReplaceAllString(s, x.to)
	}
	return s
}
