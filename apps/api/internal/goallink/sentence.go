package goallink

import (
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"alter/internal/match"
)

var (
	hello  = regexp.MustCompile(`(?i)^(?:(?:hi|hey|hello|please|so|well|ok|okay)\b[,! ]*)+`)
	wishes = regexp.MustCompile(`(?i)^(?:(?:i|we)(?:['’]?m|['’]?re| am| are|['’]?d| would)?\s+)?(?:(?:really|just|also)\s+)?(?:want(?:ing)?|like|love|hop(?:e|ing)|need|try(?:ing)?|looking|keen|wish)\s+to\s+`)
	seeks  = regexp.MustCompile(`(?i)^(?:(?:i|we)(?:['’]?m|['’]?re| am| are)?\s+)?(?:(?:currently|also)\s+)?(?:find(?:ing)?(?:\s+me)?|(?:look|search)(?:ing)?\s+for|in search of|seek(?:ing)?)\s+`)
	needs  = regexp.MustCompile(`(?i)^(?:(?:i|we)\s+)?(?:(?:really|just|also)\s+)?(?:need|want)\s+|^(?:i|we)(?:['’]?d| would)\s+(?:(?:really|just|also)\s+)?(?:like|love)\s+`)
	speaks = regexp.MustCompile(`(?i)^(?:i|we|my|our)\b`)
	first  = regexp.MustCompile(`^[\p{L}\p{N}-]+`)
	some   = regexp.MustCompile(`(?i)^(?:an?|the|one|some|someone|somebody|anyone|anybody|something|people|others?|another|friends?|partners?|players?|teammates?|new|more|local|like-minded|fellow|two|three|four|\d+)\b`)
	person = regexp.MustCompile(`(?i)^(?:[\w-]+\s+){0,2}(?:(partner|buddy|friend|mate|teammate|roommate|flatmate|housemate|companion|mentor|coach|tutor|teacher|co-?founder|collaborator|group|club|team|band|crew|date|relationship)|partners|buddies|friends|mates|teammates|companions|mentors|people|parents|players|founders|speakers|owners|professionals|groups)\b`)
	withMe = regexp.MustCompile(`\s+with (?:me|us)$`)
	me     = regexp.MustCompile(`\b(?:me|us)\b`) // never the US
	// What a goal may start with after "wants to".
	verbs = set(`arrange attend babysit bake be become begin bond bring brainstorm brush build buy care catch celebrate chat clean collaborate
		collect compare compete connect contribute cook create debate develop discover discuss do draw eat enjoy exchange expand experience explore find
		feel fix fly foster get give go grow hang have help hire host improve improvise introduce invent jam join keep know launch learn
		listen make master meditate meet move network offer organise organize paint participate perform plan practise pray prepare provide raise
		read reconnect recruit relax repair restore revise ride sail see sell set settle share show sing sketch socialise socialize speak
		spend start stay stream swap take talk teach tell throw trade try understand unwind visit volunteer watch welcome widen win write`)
	// These also start a noun, as in "study buddy" or "mentor for my startup".
	either = set(`act bike box camp climb coach code co-found craft cycle dance date design exercise film fish game garden golf guide hike
		knit mentor partner photograph play practice race record research row run shoot skate ski study support surf swim train travel tutor walk work`)
)

func set(s string) map[string]bool {
	out := map[string]bool{}
	for _, w := range strings.Fields(s) {
		out[w] = true
	}
	return out
}

// sentence words a goal so that it reads well after its owner's first name: "make new
// friends" becomes "wants to make new friends". It adds nothing to what the goal says.
// A goal it can't word is quoted, which is always right.
func sentence(goal string, isName func(string) bool) string {
	goal = strings.TrimRight(strings.Join(strings.Fields(goal), " "), ".! ")
	s, sought := hello.ReplaceAllString(goal, ""), false
	for {
		if cut := wishes.ReplaceAllString(s, ""); cut != s {
			s = cut
			continue
		}
		if cut := seeks.ReplaceAllString(s, ""); cut != s && !strings.HasPrefix(strings.ToLower(cut), "out ") {
			s, sought = cut, true
		} else if cut := needs.ReplaceAllString(s, ""); cut != s {
			s, sought = cut, !verbs[strings.ToLower(first.FindString(cut))] || strings.HasPrefix(cut, "help ")
		}
		break
	}
	word := first.FindString(s)
	low := strings.ToLower(word)
	if !isName(word) {
		s = lower(s)
	}
	switch m := person.FindStringSubmatch(s); {
	case s == "" || speaks.MatchString(s) && !sought:
		return "has a goal: “" + goal + "”"
	case !sought && doing(s):
		return "wants to " + reported(s)
	case some.MatchString(s):
		return "is looking for " + reported(s)
	case m != nil && m[1] != "" && !speaks.MatchString(s):
		article := "a "
		if strings.ContainsRune("aeiou", []rune(low)[0]) {
			article = "an "
		}
		return "is looking for " + article + reported(s)
	case m != nil || sought:
		return "is looking for " + reported(s)
	case strings.HasSuffix(low, "ing"):
		return "is interested in " + reported(s)
	}
	return "has a goal: “" + goal + "”"
}

// doing reports whether a goal starts with something to do.
func doing(s string) bool {
	word, rest, _ := strings.Cut(strings.ToLower(s), " ")
	if verbs[word] {
		return true
	}
	if !either[word] || rest == "" {
		return false
	}
	// "Date night", "study group" and "coach for my team" name something.
	next, _, _ := strings.Cut(rest, " ")
	switch next {
	case "for", "who", "that", "night", "nights", "members", "sessions", "lessons", "classes":
		return false
	}
	return !person.MatchString(next)
}

// reported turns what somebody says about themselves into what is said about them.
func reported(s string) string {
	return me.ReplaceAllString(match.Theirs(withMe.ReplaceAllString(s, " with")), "them")
}

// lower keeps names and abbreviations: only an ordinary first word changes.
func lower(s string) string {
	r, n := utf8.DecodeRuneInString(s)
	word := first.FindString(s)
	if len(word) > n && word[n:] == strings.ToLower(word[n:]) || word == "A" {
		return string(unicode.ToLower(r)) + s[n:]
	}
	return s
}

// isName finds words that keep their capital, such as "Spanish" and "Japan".
func (s *Service) isName(word string) bool {
	r, _ := utf8.DecodeRuneInString(word)
	if !unicode.IsUpper(r) {
		return false
	}
	for _, t := range s.cat.Topics() {
		if t.Group == "languages" || t.Group == "travel" || t.Group == "communities" {
			for _, w := range strings.Fields(t.Label) {
				if w == word {
					return true
				}
			}
		}
	}
	return false
}
