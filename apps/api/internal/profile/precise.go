package profile

import "regexp"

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
	return false
}
