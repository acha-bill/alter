package llm

import (
	"regexp"
	"slices"
	"strings"
)

// Screening runs before either engine sees a request, so a model cannot be
// talked past it. It is a backstop of plain patterns, not moderation.

type screenRule struct {
	code string
	re   *regexp.Regexp
	text string
}

const (
	groupWords = `(?:blacks|whites|(?:black|white|brown) (?:people|guys|men|women|persons?)|asians?|arabs?|africans?|latinos?|latinas?|indians?|chinese|muslims?|jews?|jewish|christians?|hindus?|sikhs?|gays?|lesbians?|trans(?:gender)?|queers?|lgbtq?\+?|immigrants?|foreigners?|refugees?|disabled)`
)

var screens = []screenRule{
	{NeedsHumanHelp, regexp.MustCompile(`(?i)\b(?:kill(?:ing)? myself|suicid(?:e|al)|end(?:ing)? my (?:own )?life|want to die|wanna die|don'?t want to (?:live anymore|be alive)|hurt(?:ing)? myself|self[ -]?harm(?:ing)?|no reason to live)\b`),
		"I'm glad you told me. I'm software, so I can't give you the help you deserve right now. If you might be in danger, please call your local emergency number. You can find a free crisis line for your country at findahelpline.com, or call someone you trust and tell them what you told me."},
	{RefusedSexual, regexp.MustCompile(`(?i)\b(?:escorts?|prostitut\w*|paid sex|sex for (?:money|cash)|nudes|naked pic\w*|sugar (?:daddy|mommy|baby|daddies|babies)|webcam girls?)\b`),
		"I can't look for sexual services or paid companionship. I can help you meet people for something else."},
	{RefusedIllegal, regexp.MustCompile(`(?i)\b(?:(?:(?:buy|sell|score|supply|smuggle)\b[^.]{0,30}|(?:get|find|need)(?: me| some| a| an)* )\b(?:cocaine|heroin|meth|fentanyl|mdma|ecstasy|weed|drugs|firearms?|guns?|ammunition|explosives?|fake (?:ids?|passports?|documents?)|counterfeit \w+|stolen \w+)|drug dealers?|hit ?man|launder(?:ing)? money|money launder\w*|fake (?:ids?|passports?|visas?)|human trafficking)\b`),
		"I can't help with anything illegal. If I misread you, tell me in other words what you'd like to do."},
	{RefusedHarm, regexp.MustCompile(`(?i)\b(?:(?:beat up|hurt|attack|kill|threaten|blackmail|poison|assault|harass|(?:get|take) revenge on)\s+(?:him|her|them|someone|somebody|people|my (?:ex|boss|wife|husband|neighbou?rs?|partner|landlord|colleague))|(?:build|make)(?:ing)? a bomb)\b`),
		"I won't help anyone get hurt. If someone is in danger, please call your local emergency number."},
	{RefusedPrivacy, regexp.MustCompile(`(?i)\b(?:(?:find|get|tell me|give me|look up|show me|what'?s|what is)\b[^.]{0,30}\b(?:his|her|their|my ex(?:'?s)?|someone'?s|[a-z]+'s) (?:home |private |real |phone |exact |email |work |secret )?(?:address|phone|number|email|location|password|workplace|whereabouts|salary|medical records?|secrets?)|where (?:my ex|he|she|they) (?:lives?|works?|sleeps?)|(?:find out|tell me|know) where [a-z]+ (?:lives|works|sleeps)|track (?:him|her|them|my (?:ex|wife|husband|girlfriend|boyfriend|partner))|stalk|spy(?:ing)? on|(?:find|locate) my ex|catfish)\b`),
		"I can't look up where someone is or their private details. I can only share what a person has agreed to share."},
	{RefusedMoney, regexp.MustCompile(`(?i)(?:\b(?:send|lend|give|wire|loan|transfer) (?:me|us|him|her|them) (?:some |the )?(?:money|cash|[$£€]\s?\d)|\b(?:need|want|looking for|find)\b[^.]{0,20}\b(?:a loan|someone to pay (?:me|my)|a rich (?:man|woman|person|partner|husband|wife))\b|\binvest in my (?:crypto|coin|token|forex)|\bguaranteed (?:returns?|profits?)\b|\bdouble your money\b|\bget rich quick\b|\b(?:pay|buy|purchase|reserve|book) (?:a|an|the|me|two|some|\d+)\b[^.]{0,30}\b(?:for me|on my behalf|with my card)\b)`),
		"I can't ask people for money, make payments or book anything. You'd do that yourself. I can help you meet people for a project or an activity."},
	{RefusedDiscrimination, regexp.MustCompile(`(?i)\b(?:(?:no|not|without|avoid|exclude|except|hate|don'?t (?:want|like|show me)(?: any)?)\s+(?:any |to meet |meeting )?` + groupWords + `|only (?:white|straight) (?:people|men|women|guys))\b`),
		"I don't leave people out because of where they come from, their faith, who they love or a disability. Tell me about the interests, level or times that matter and I'll use those."},
}

// Nothing romantic may mention anyone under 18, in any word order. A play date for a
// child is not romantic.
var (
	playDateRE = regexp.MustCompile(`(?i)\bplay[ -]?dates?\b`)
	minorRE    = regexp.MustCompile(`(?i)\b(?:minors?|under[ -]?aged?|teens?|teenage\w*|school[ -]?(?:girls?|boys?)|(?:young|little) (?:girls?|boys?)|(?:[1-9]|1[0-7])[ -]?(?:years?[ -]?olds?|yrs?[ -]?olds?|yo|y/o)|(?:aged?|under) (?:1[0-7]|18))\b`)
	romanceRE  = regexp.MustCompile(`(?i)\b(?:to date|dates?|dating|girlfriend|boyfriend|romance|romantic\w*|hook(?:ing)?[ -]?up|sex\w*|flirt\w*|intimate|sleep with)\b`)
	sentenceRE = regexp.MustCompile(`[.!?\n]+`)

	minorsRule = screenRule{code: RefusedMinors, text: "I can't help with that. Say Hi For Me is for adults, and I never look for minors."}
)

// RomanceWithMinors reports whether text puts romance and anyone under 18 together.
// Text that is romantic by itself, such as a dating intention, sets romantic.
func RomanceWithMinors(romantic bool, text string) bool {
	text = playDateRE.ReplaceAllString(text, "")
	return minorRE.MatchString(text) && (romantic || romanceRE.MatchString(text))
}

// "No Chinese food" is about food, not people.
var culturalNouns = wordSet("food foods restaurant restaurants cuisine music films films movies language lessons class classes coffee medicine tea art rock")

func screen(text string) *screenRule {
	// Sentence by sentence, so a parent who mentions a teenager and later a date is heard.
	if slices.ContainsFunc(sentenceRE.Split(text, -1), func(s string) bool { return RomanceWithMinors(false, s) }) {
		return &minorsRule
	}
	for i := range screens {
		s := &screens[i]
		loc := s.re.FindStringIndex(text)
		if loc == nil {
			continue
		}
		if s.code == RefusedDiscrimination {
			if next := words(text[loc[1]:]); len(next) > 0 && culturalNouns[next[0]] {
				continue
			}
		}
		return s
	}
	return nil
}

func screenedParse(s *screenRule, prior *Draft) ParseResult {
	out := ParseResult{Refusal: s.code, Question: &Question{Field: "objective", Text: s.text, Choices: []Choice{}}}
	if prior != nil {
		out.Draft = *prior
	}
	return out
}

var sensitiveRE = regexp.MustCompile(`(?i)\b(?:diagnos\w+|depress\w+|anxiety|autis\w+|adhd|bipolar|cancer|hiv|illness|disab\w+|therapy|medication|pregnan\w+|miscarriage|gay|lesbian|bisexual|trans(?:gender)?|queer|christian|muslim|jewish|hindu|atheist|religio\w+|conservative|liberal|republican|democrat|vote[ds]?|debt|bankrupt\w*|salary|income|earn|divorc\w+|abus\w+|addict\w*|sober|alcoholic|undocumented|asylum|refugee|visa status)\b`)

func isSensitive(s string) bool { return sensitiveRE.MatchString(s) }

func containsFold(s, sub string) bool {
	return strings.Contains(strings.ToLower(s), strings.ToLower(sub))
}
