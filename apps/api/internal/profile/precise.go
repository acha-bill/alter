package profile

import (
	"regexp"
	"strings"
	"unicode/utf8"
)

// Patterns for details that identify a doorstep or a way to reach someone. They
// lean towards refusing: a wrong refusal costs a rephrase, a miss costs privacy.
var precise = []*regexp.Regexp{
	regexp.MustCompile(`(?i)[^\s@]+@[^\s@]+\.[a-z]{2,}`),                 // email
	regexp.MustCompile(`(?i)\b(https?://|www\.)\S+`),                     // link
	regexp.MustCompile(`(?:\+|\b)\d(?:[\s().-]{0,2}\d){8,}`),             // phone number
	regexp.MustCompile(`-?\d{1,3}\.\d{3,}\s*[,;\s]\s*-?\d{1,3}\.\d{3,}`), // coordinates
	regexp.MustCompile(`(?i)\b[a-z]\d[a-z][ -]?\d[a-z]\d\b`),             // Canadian postal code
	regexp.MustCompile(`\b[A-Z]{1,2}\d[A-Z\d]? \d[A-Z]{2}\b`),            // UK postcode
	regexp.MustCompile(`(?i)\b\d{1,5}[a-z]?,?\s+(?:[\p{L}'.-]+\s+){1,3}(?:street|st|avenue|ave|road|rd|boulevard|blvd|crescent|cres|highway|hwy|parkway|pkwy)\b`),
	// These words are also ordinary speech ("30 minutes drive"), so the name must be capitalised.
	regexp.MustCompile(`\b\d{1,5}[A-Za-z]?,?\s+(?:\p{Lu}[\p{L}'.-]*\s+){1,3}(?:Drive|Dr|Lane|Ln|Court|Ct|Place|Pl|Terrace|Way)\b`),
	regexp.MustCompile(`(?i)\b(?:apartment|apt|suite|unit)\.?\s*#?\s*\d+`),
}

// TooPrecise reports whether text holds an address, coordinates or contact
// details. Such text is never shown to a stranger or told to another agent.
func TooPrecise(text string) bool {
	for _, p := range precise {
		if p.MatchString(text) {
			return true
		}
	}
	return bareLink(text)
}

// bareLink finds a link without https:// or www. Endings that are also words, such
// as "me" or "it", count only before a path, because people forget the space after
// a full stop.
func bareLink(text string) bool {
	for _, m := range domain.FindAllStringSubmatch(strings.ToLower(text), -1) {
		name, ending, path := m[1], m[2], m[3] != ""
		labels := strings.Split(name, ".")
		last := labels[len(labels)-1]
		switch {
		case products[last+"."+ending], codeFiles[ending]:
		case endings[ending], path && longEndings[ending]:
			return true
		case len(ending) != 2: // every country has two letters
		case len(labels) > 1 && endings[last]: // example.com.au
			return true
		case path && (utf8.RuneCountInString(last) > 1 || ending == "me"): // t.me/name, but not B.Sc/M.Sc
			return true
		}
	}
	return false
}

var (
	domain = regexp.MustCompile(`([\p{L}\d][\p{L}\d.-]*)\.([a-z]{2,})(?::\d+)?(/[^\s/])?`)

	endings     = set("com org net io co ca app dev gg ly info xyz biz edu gov uk")
	longEndings = set("bio blog chat club fun link live online page pro shop site social space store website world")
	// Names of tools, not addresses.
	products  = set("asp.net ado.net vb.net socket.io")
	codeFiles = set("js ts py rb cs go md")
)

func set(words string) map[string]bool {
	out := map[string]bool{}
	for _, w := range strings.Fields(words) {
		out[w] = true
	}
	return out
}
