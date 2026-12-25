package llm

import (
	"context"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"
)

// ComposeDiscovery implements Engine.
func (r *Rules) ComposeDiscovery(ctx context.Context, in DiscoveryInput) (DiscoveryText, error) {
	if err := ctx.Err(); err != nil {
		return DiscoveryText{}, err
	}
	if strings.TrimSpace(in.Person) == "" {
		return DiscoveryText{}, ErrInput
	}
	return r.composeDiscovery(in), nil
}

func splitFacts(in DiscoveryInput) (confirmed, inferred []string) {
	for _, f := range in.Facts {
		if t := strings.Trim(strings.TrimSpace(f.Text), "."); t != "" {
			if f.Certainty == "confirmed" {
				confirmed = append(confirmed, t)
			} else {
				inferred = append(inferred, t)
			}
		}
	}
	for _, c := range in.Checks {
		if c.State == "met" && c.Label != "" && !slices.ContainsFunc(confirmed, func(s string) bool { return strings.EqualFold(s, c.Label) }) {
			confirmed = append(confirmed, strings.Trim(c.Label, " ."))
		}
	}
	return cleanPoints(confirmed), cleanPoints(inferred)
}

// openPoints gathers everything that does not fit or is not known, including
// checks the caller did not repeat in the lists.
func openPoints(in DiscoveryInput) (mismatches, unknowns []string) {
	trim := func(xs []string) []string {
		var out []string
		for _, x := range xs {
			if x = strings.Trim(x, " ."); x != "" {
				out = append(out, x)
			}
		}
		return out
	}
	mismatches, unknowns = trim(in.Mismatches), trim(in.Unknowns)
	for _, c := range in.Checks {
		if c.State == "unmet" && len(in.Mismatches) == 0 {
			mismatches = append(mismatches, strings.Trim(c.Label, " ."))
		}
		if c.State == "unknown" && len(in.Unknowns) == 0 {
			unknowns = append(unknowns, strings.Trim(c.Label, " ."))
		}
	}
	return cleanPoints(mismatches), cleanPoints(unknowns)
}

// cleanPoints removes contact details and sentences aimed at the software from
// text that other members wrote.
func cleanPoints(xs []string) []string {
	var out []string
	for _, x := range xs {
		x, _ = dropInjection(scrubContact(x))
		if x = strings.Trim(x, " ."); x != "" {
			out = append(out, x)
		}
	}
	return dedupe(out)
}

func (r *Rules) composeDiscovery(in DiscoveryInput) DiscoveryText {
	confirmed, inferred := splitFacts(in)
	mismatches, unknowns := openPoints(in)
	fit := "I haven't confirmed any details yet."
	if len(confirmed) > 0 {
		fit = "Here's what I've confirmed: " + strings.Join(confirmed, "; ") + "."
	}
	var open []string
	if len(inferred) > 0 {
		open = append(open, "This looks likely but isn't confirmed: "+strings.Join(inferred, "; ")+".")
	}
	if len(mismatches) > 0 {
		open = append(open, "This doesn't fit: "+strings.Join(mismatches, "; ")+".")
	}
	if len(unknowns) > 0 {
		open = append(open, "I don't know this yet: "+strings.Join(unknowns, "; ")+".")
	}
	if len(open) == 0 {
		open = append(open, "I have no open questions.")
	}
	out := DiscoveryText{Engine: "rules", Headline: discoveryHeadline(in)}
	if in.Objective != "" && !in.Serendipitous {
		out.Message = r.c.Phrase(in.Persona.PersonalityID, "discovery_found", map[string]string{
			"person": in.Person, "objective": in.Objective, "fit": fit, "open": strings.Join(open, " ")})
	}
	if out.Message == "" {
		out.Message = say(voiceOf(in.Persona.PersonalityID).ack, "You didn't ask me to look for this, but I came across "+in.Person+".", fit, strings.Join(open, " "), "Would you like an introduction, more details, or to pass?")
	}
	return out
}

func discoveryHeadline(in DiscoveryInput) string {
	name := in.Persona.AgentName
	if name == "" {
		name = "Your agent"
	}
	// The strongest confirmed point says more than how the two agents met.
	if point := mostPersonal(in); point != "" {
		return point
	}
	if in.Serendipitous || in.Objective == "" {
		return name + " came across someone unexpected"
	}
	return name + " found someone interesting"
}

// sharedPoints are the confirmed points that read alike on many cards, as
// match/compare.go words them, from the most to the least telling. A point that
// matches none of them is about the other person alone.
var sharedPoints = []*regexp.Regexp{
	regexp.MustCompile(`^About ["“]`), // an answer, which needs its question to make sense
	regexp.MustCompile(`^You (?:share an interest in |both chose [^"“])`),
	regexp.MustCompile(`^(?:Looking for a mentor|Willing to mentor|Happy to teach|Wants to learn from someone experienced|Wants a skills exchange|Also learning|Knows the place and is happy to meet visitors|Visiting|Travelling there too|Is also looking for someone at .+ level|You can each teach .+|One of you knows .+)$`),
	regexp.MustCompile(`^You both chose ["“]`),
	regexp.MustCompile(`^You both speak `),
	regexp.MustCompile(`^(?:Both free on |Your times can fit)`),
	regexp.MustCompile(`^(?:Within the distance|In an area that includes|Too far to meet|Both happy to talk online)`),
}

// everyday facts are personal but say little about who somebody is.
var everydayRE = regexp.MustCompile(`(?i)^(?:lives (?:in|near)|based in|from|speaks|usually (?:free|busy)|free on|available)\b`)

// mostPersonal picks the confirmed point that tells this person from the next
// one. It returns the point as it stands, so a headline never adds a claim.
func mostPersonal(in DiscoveryInput) string {
	confirmed, _ := splitFacts(in)
	best, rank := "", len(sharedPoints)+2
	for _, point := range slices.Backward(confirmed) { // conditions the member set come last
		if utf8.RuneCountInString(point) > 80 {
			continue
		}
		at := slices.IndexFunc(sharedPoints, func(re *regexp.Regexp) bool { return re.MatchString(point) }) + 2
		if at == 1 { // about them alone
			at = 0
			if everydayRE.MatchString(point) && !strings.Contains(point, "wants to practise") {
				at = 1
			}
		}
		if at < rank {
			best, rank = point, at
		}
	}
	return best
}

// Traceability. A model may choose the order and the tone. It may not add a
// claim. Each sentence cites the points it rests on, and every meaningful word
// must come from those points, the names, or a short list of connecting words.

type discoveryLine struct {
	Kind    string   `json:"kind"` // opening, fit, likely, mismatch, unknown, closing
	Text    string   `json:"text"`
	Sources []string `json:"sources"`
}

// connecting holds words that carry no claim about the other person. Verbs such
// as "likes", "wants" and "said" are left out on purpose: "Daniel would like to
// meet you" would otherwise pass without a source. So are "he" and "she",
// because nobody told us.
var connecting = wordSet(`found met came across someone person people agent introduction introduce details detail more pass
let know knows known yet still confirmed confirm checked check fit fits match matches matching doesnt dont isnt arent havent
hasnt likely looks seems seem might may possibly unclear unsure sure open question questions point points one two both same
here heres there theres that thats what whats lets first next so because while though although but however only just quite around about
your you youre yours i ive im ill id my me they theyre their them it its this these those who when where which how why as if than then
and or nor not no a an the of in on at to for from with by into is are was were be been have has had do does did can will
your part far keep mind noting difference gap mismatch`)

// asking adds the words an opening or closing needs. Those lines cite nothing,
// so opinionated also has to clear them.
var asking = wordSet("would could should shall like want happy hello hi decide decision choose choice ask meet anything something now good interesting unexpected")

var hedges = regexp.MustCompile(`(?i)\b(?:likely|might|may|seems?|looks?|possibly|not confirmed|isn'?t confirmed|unconfirmed|haven'?t confirmed|probably)\b`)
var negations = regexp.MustCompile(`(?i)\b(?:not|no|never|n'?t|cannot|without|doesn'?t|isn'?t|don'?t|won'?t|can'?t|aren'?t)\b`)
var unknownMarks = regexp.MustCompile(`(?i)\b(?:don'?t know|do not know|not sure|unclear|unknown|haven'?t (?:confirmed|found out|checked)|still open|open question|yet to)\b`)

func traceable(text string, sources, names []string, extra map[string]bool) bool {
	allowed := map[string]bool{}
	for _, s := range append(slices.Clone(sources), names...) {
		for _, w := range words(s) {
			allowed[stem(w)] = true
		}
	}
	for _, t := range tokenize(text) {
		if t.boundary() || allowed[t.stem] {
			continue
		}
		if connecting[t.w] || extra[t.w] {
			continue
		}
		return false
	}
	return true
}

// checkDiscovery accepts model output only if every point is present, hedged
// where it must be, and nothing else is claimed.
func checkDiscovery(in DiscoveryInput, headline string, lines []discoveryLine) (DiscoveryText, bool) {
	confirmed, inferred := splitFacts(in)
	mismatches, unknowns := openPoints(in)
	byID := map[string]string{}
	kindOf := map[string]string{}
	index := func(prefix, kind string, xs []string) {
		for i, x := range xs {
			id := prefix + strconv.Itoa(i+1)
			byID[id], kindOf[id] = x, kind
		}
	}
	index("c", "fit", confirmed)
	index("l", "likely", inferred)
	index("m", "mismatch", mismatches)
	index("u", "unknown", unknowns)
	names := []string{in.Person, in.Persona.AgentName}

	cited := map[string]bool{}
	var body []string
	for i, l := range lines {
		text := cleanText(l.Text, 400)
		if text == "" || hasContact(text) || strings.ContainsAny(text, "<>{}[]") {
			return DiscoveryText{}, false
		}
		var src []string
		for _, id := range l.Sources {
			if byID[id] == "" || kindOf[id] != l.Kind {
				return DiscoveryText{}, false
			}
			src = append(src, byID[id])
			cited[id] = true
		}
		// "Free on Sunday" must not pass by citing "Free on Saturday" beside a
		// point about Sunday, so only cited points count for this sentence.
		var extra map[string]bool
		if l.Kind == "opening" || l.Kind == "closing" {
			extra = asking
		}
		known := names
		if l.Kind == "opening" {
			// Only the opening may mention what was asked for. Elsewhere those
			// words would read as a fact about the person.
			known = append(slices.Clone(names), in.Objective)
		}
		if !traceable(text, src, known, extra) {
			return DiscoveryText{}, false
		}
		sourceText := strings.Join(src, " ")
		switch l.Kind {
		case "opening":
			if len(src) > 0 || i != 0 || negations.MatchString(text) || opinionated(text) {
				return DiscoveryText{}, false
			}
		case "fit":
			if len(src) == 0 || negations.MatchString(text) && !negations.MatchString(sourceText) || unknownMarks.MatchString(text) {
				return DiscoveryText{}, false
			}
		case "likely":
			if len(src) == 0 || !hedges.MatchString(text) {
				return DiscoveryText{}, false
			}
		case "mismatch":
			if len(src) == 0 || !negations.MatchString(text) && !contrast.MatchString(text) {
				return DiscoveryText{}, false
			}
		case "unknown":
			if len(src) == 0 || !unknownMarks.MatchString(text) {
				return DiscoveryText{}, false
			}
		case "closing":
			if len(src) > 0 || i != len(lines)-1 || !strings.HasSuffix(text, "?") || !closingRE.MatchString(text) || closingClaimRE.MatchString(text) {
				return DiscoveryText{}, false
			}
		default:
			return DiscoveryText{}, false
		}
		body = append(body, sentence(text))
	}
	if len(lines) < 2 || lines[0].Kind != "opening" || lines[len(lines)-1].Kind != "closing" {
		return DiscoveryText{}, false
	}
	// Gaps may not be left out. Confirmed points may be, but not all of them.
	for id, kind := range kindOf {
		if kind != "fit" && !cited[id] {
			return DiscoveryText{}, false
		}
	}
	if len(confirmed) > 0 && !slices.ContainsFunc(lines, func(l discoveryLine) bool { return l.Kind == "fit" }) {
		return DiscoveryText{}, false
	}
	msg := strings.Join(body, " ")
	if !containsFold(msg, in.Person) || len(msg) > maxReply {
		return DiscoveryText{}, false
	}
	if point := mostPersonal(in); point != "" {
		// The same rule whichever engine wrote the message.
		return DiscoveryText{Headline: point, Message: msg, Engine: "openai"}, true
	}
	headline = strings.TrimRight(cleanText(headline, 90), ".")
	if headline == "" || !traceable(headline, nil, append(slices.Clone(names), in.Objective), asking) || negations.MatchString(headline) || hasContact(headline) || opinionated(headline) {
		headline = discoveryHeadline(in)
	}
	return DiscoveryText{Headline: headline, Message: msg, Engine: "openai"}, true
}

// opinionated catches uncited sentences that sneak in a claim using only
// harmless words, such as "Daniel would like to meet you".
func opinionated(s string) bool { return opinionRE.MatchString(s) }

var opinionRE = regexp.MustCompile(`(?i)\b(?:they|who|and|also|both|[A-Z][a-z]+)(?:'?d| would| could| is| are| might| may)?\s+(?:also\s+|really\s+)?(?:like|want|happy|good|ask|meet|open|sure|has|have|is|are|knows?)\b[^?]*$|\b(?:matches|fits?|match|confirmed|both)\b`)
var contrast = regexp.MustCompile(`(?i)\b(?:but|however|only|difference|gap|mismatch|though|although)\b`)

// A closing asks the member something and says nothing about the other person.
var closingRE = regexp.MustCompile(`(?i)^(?:would you|do you want|shall i|should i|what would you|what should i)\b`)
var closingClaimRE = regexp.MustCompile(`(?i)\b(?:who|they|their|because|since|as|so|though|while|although|but)\b`)
