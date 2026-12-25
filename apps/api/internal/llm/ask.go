package llm

import (
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Members may ask about any personal topic on every goal. The other person sees the
// question privately and answers or skips it. What stays out is anything that would take
// the two of them off the platform, ask for money, or turn another kind of goal into a date.
var (
	askContact = regexp.MustCompile(`(?i)\b(?:(?:phone|mobile|cell|telephone|whatsapp|contact|account|card|passport|social security) numbers?|contact (?:details|info\w*)|(?:your|ur) (?:number|digits|handle|username|socials|last name|surname|full name|maiden name)|(?:your|home|street|postal|work|e-?mail|exact|what|which) address|(?:what|which) street|where exactly|exact location|post ?codes?|zip ?codes?|(?:what[’']?s|what is|what are|share|send|give|tell|swap|exchange)\b[^.?!]{0,25}\b(?:your|ur) (?:phone|mobile|e-?mail|contacts?|instagram|insta|ig|whatsapp|telegram|snap(?:chat)?|facebook|tiktok|discord|linkedin|twitter)|(?:call|text|dm|e-?mail|whatsapp|message) me|(?:can|may|could|how can|how do) i (?:contact|reach|call|text|dm|e-?mail|whatsapp|message) you)\b`)
	askMoney   = regexp.MustCompile(`(?i)\b(?:passwords?|passcodes?|verification codes?|one[- ]time codes?|seed phrases?|pin (?:code|number)|log ?in (?:details|codes?)|credit cards?|card details|bank (?:account|details|cards?)|(?:give|send|wire|transfer|lend|loan|donate)\b[^.?!]{0,15}\b(?:money|cash|funds|crypto|bitcoin|gift cards?)|(?:pay|sponsor|lend|loan|invest in|donate to)\b[^.?!]{0,12}\b(?:me|us|my|our))\b`)
	askRomance = regexp.MustCompile(`(?i)\b(?:to date|dating|(?:on|first|second|blind|dinner) (?:a )?dates?|date (?:me|you|him|her|them|someone|people|men|women)|romance|romantic\w*|hook(?:ing)?[ -]?ups?|flirt\w*|intimate|sleep with|sexy|sext\w*)\b`)
)

// QuestionProblem says why one member's agent may not put a question to another member.
// It is empty for a question that may be asked.
func QuestionProblem(q string, dating bool) string {
	switch {
	case len(words(q)) == 0 || utf8.RuneCountInString(q) > 180 || !SafeQuestion(q) || !safeText(q) ||
		strings.IndexFunc(q, func(r rune) bool { return unicode.IsControl(r) || unicode.Is(unicode.Cf, r) }) >= 0:
		return "Your agent can’t ask this. Ask something else."
	case askContact.MatchString(q):
		return "Your agent can’t ask for contact details. Ask something else."
	case askMoney.MatchString(q):
		return "Your agent can’t ask for money, passwords or payment details. Ask something else."
	case dating && RomanceWithMinors(true, q):
		return "Your agent can’t ask about anyone under 18 on a dating goal. Ask something else."
	case !dating && askRomance.MatchString(q):
		return "Your agent can only ask about dating on a dating goal. Ask something else."
	}
	return ""
}

// PublicContact is said about a shared goal with a way to reach somebody in it.
const PublicContact = "Anyone with the link can read this goal. Leave addresses, links and contact details out of it."

// GoalProblem says why anyone on the internet may not read a goal. It is empty for a
// goal that may be shared. Saving a goal has already refused what no goal may say.
func GoalProblem(goal string, dating bool) string {
	switch {
	case hasContact(goal) || askContact.MatchString(goal):
		return PublicContact
	case askMoney.MatchString(goal):
		return "Anyone with the link can read this goal. Leave money and payment details out of it."
	case !dating && askRomance.MatchString(goal):
		return "Only a dating goal can be about dating. Change what this goal says before you share it."
	case !SafeQuestion(goal) || RomanceWithMinors(dating, goal):
		return "This goal can’t be shared the way it’s written. Change what it says first."
	}
	return ""
}

// AllowedQuestion is the gate for a question that is put privately to another member.
func AllowedQuestion(q string, dating bool) bool { return QuestionProblem(q, dating) == "" }
