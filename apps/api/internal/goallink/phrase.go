package goallink

import (
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

var (
	asks     = regexp.MustCompile(`(?i)^(?:(?:i|we)(?:['’]?m| am|['’]?d| would)?\s+)?(?:(?:want|like|love|hope|need|trying|try)\s+to\s+)?(?:find|meet|look(?:ing)? for|search(?:ing)? for|get|need|want|hire|join)\s+(?:me\s+)?`)
	wishes   = regexp.MustCompile(`(?i)^(?:i|we)(?:['’]?m| am|['’]?d| would)?\s+(?:want|like|love|hope|need|trying|try)\s+to\s+`)
	withWho  = regexp.MustCompile(`(?i)^(.+?)\s+with\s+(someone|somebody|people|others)\b\s*(.*)$`)
	someoneX = regexp.MustCompile(`(?i)^(\w+)\s+(someone|somebody)\b\s*(.*)$`)
	who      = regexp.MustCompile(`(?i)^(?:[\w-]+\s+){1,2}(?:people|partners?|friends?|players?|teammates?|mentors?|buddy|buddies)\b`)
	mentorX  = regexp.MustCompile(`(?i)^(?:be|become)\s+a\s+mentor\b\s*(.*)$`)
	noun     = regexp.MustCompile(`(?i)^(?:an?|the|one|some|someone|somebody|anyone|people|others?|friends?|partners?|players?|teammates?|new|\d+)\b`)
	withMe   = regexp.MustCompile(`(?i)\s+with (?:me|us)$`)
	swaps    = []struct {
		re *regexp.Regexp
		to string
	}{
		{regexp.MustCompile(`(?i)\bI['’]m\b`), "they’re"}, {regexp.MustCompile(`(?i)\bI am\b`), "they are"}, {regexp.MustCompile(`(?i)\bI['’]ve\b`), "they’ve"},
		{regexp.MustCompile(`\b[Ii]\b`), "they"}, {regexp.MustCompile(`(?i)\bme\b`), "them"}, {regexp.MustCompile(`(?i)\bmy\b`), "their"},
		{regexp.MustCompile(`(?i)\bmyself\b`), "themselves"},
	}
)

// phrase turns a goal into the words after "Ana is looking for", as a first version
// the owner edits. "Play squash with someone nearby" becomes "someone nearby to play
// squash with".
func phrase(objective string) string {
	s := strings.TrimRight(strings.TrimSpace(objective), ".! ")
	rest := asks.ReplaceAllString(s, "")
	switch {
	case rest != s && rest != "":
		s = rest
	case noun.MatchString(s):
		s = lower(s)
	case who.MatchString(s) && !withWho.MatchString(s) && !mentorX.MatchString(s):
		s = lower(s) // "UX people to talk to"
	default:
		if cut := wishes.ReplaceAllString(s, ""); cut != "" {
			s = cut
		}
		s = lower(s)
		if m := mentorX.FindStringSubmatch(s); m != nil {
			s = "someone to mentor " + m[1]
		} else if m := withWho.FindStringSubmatch(s); m != nil {
			s = strings.TrimSpace(m[2]+" "+m[3]) + " to " + m[1] + " with"
		} else if m := someoneX.FindStringSubmatch(s); m != nil {
			s = m[2] + " to " + m[1] + " " + m[3]
		} else if s != "" {
			s = "someone to " + strings.TrimSuffix(s, " with") + " with"
		}
	}
	s = withMe.ReplaceAllString(s, " with")
	for _, x := range swaps {
		s = x.re.ReplaceAllString(s, x.to)
	}
	s = strings.Join(strings.Fields(s), " ")
	if r := []rune(s); len(r) > maxText {
		s = string(r[:maxText])
		if i := strings.LastIndex(s, " "); i > 0 {
			s = s[:i]
		}
	}
	return s
}

// lower keeps names and abbreviations: only an ordinary first word changes.
func lower(s string) string {
	r, n := utf8.DecodeRuneInString(s)
	next, _ := utf8.DecodeRuneInString(s[n:])
	if unicode.IsUpper(r) && !unicode.IsUpper(next) {
		return string(unicode.ToLower(r)) + s[n:]
	}
	return s
}
