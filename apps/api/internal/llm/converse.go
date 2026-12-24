package llm

import (
	"context"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

// StaysPrivate is what the agent says about a new private memory. A caller that stores
// it with another privacy level replaces this sentence with the truth.
const StaysPrivate = "It stays private unless you choose to share it."

// opener is the only part of a free reply that varies by personality. The
// moments with facts in them use the catalog's reviewed phrases.
type opener struct{ ack, unsure, decline string }

var openers = map[string]opener{
	"warm_encourager":    {"Of course.", "I'd like to get this right for you.", "I understand why you'd ask."},
	"quiet_observer":     {"Noted.", "I may have missed something.", "I'll stop there."},
	"playful_sidekick":   {"You got it!", "My ears need a polish, I think.", "Nice try!"},
	"straight_shooter":   {"Okay.", "I didn't get that.", "No."},
	"curious_explorer":   {"Good, that's a useful clue.", "I'm curious what you mean.", "That's a door I leave closed."},
	"practical_planner":  {"Right, next step.", "I need one more detail.", "That's not on the plan."},
	"gracious_host":      {"With pleasure.", "Forgive me, I didn't quite follow.", "I must politely decline."},
	"careful_researcher": {"Understood.", "I don't have enough to go on.", "I have to rule that out."},
	"bold_starter":       {"Let's do it.", "Give me a bit more to run with.", "Not going there."},
	"dry_wit":            {"Consider it noted.", "That went over my head, and I'm quite tall.", "Tempting, but no."},
	"calm_agent":         {"All right.", "Take your time. I didn't quite follow.", "Let's leave that one."},
	"storyteller":        {"A good place to turn the page.", "I seem to have lost the thread.", "That's not a story I can tell."},
}

func voiceOf(id string) opener {
	if o, ok := openers[id]; ok {
		return o
	}
	return opener{"Okay.", "I didn't quite follow.", "I can't do that."}
}

func say(parts ...string) string {
	var out []string
	for _, p := range parts {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return strings.Join(out, " ")
}

// Converse implements Engine.
func (r *Rules) Converse(ctx context.Context, in ConverseInput) (ConverseResult, error) {
	if err := ctx.Err(); err != nil {
		return ConverseResult{}, err
	}
	text := cleanText(in.Message, MaxText)
	if text == "" {
		return ConverseResult{}, ErrInput
	}
	return r.converse(in, text), nil
}

var (
	pauseRE       = regexp.MustCompile(`(?i)\b(?:pause|stop (?:searching|looking|exploring)|take a break|hold off|put (?:it|this|everything) on hold)\b`)
	resumeRE      = regexp.MustCompile(`(?i)\b(?:resume|unpause|start (?:searching|looking|exploring) again|carry on (?:searching|looking)|you can start again|keep (?:searching|looking))\b`)
	progressRE    = regexp.MustCompile(`(?i)\b(?:any (?:luck|news|updates?|progress|matches|results)|how(?:'?s| is| are) (?:it|the search|things|my search\w*|that|the hunt)(?: going| coming)?|what have you (?:found|been (?:up to|doing))|found (?:anyone|anybody|someone|anything)(?: yet)?|status|progress|where are we (?:with|on)|have you found)\b`)
	remindRE      = regexp.MustCompile(`(?i)\bremind me\b(?: again)?(?: (?:to|about|that))?`)
	forgetRE      = regexp.MustCompile(`(?i)^(?:please |can you |could you )*(?:forget|delete|remove|erase)\b(?: (?:the )?(?:memory|fact|note))?(?: (?:that|about|where|what))?\s*(.*)$`)
	forgetAllRE   = regexp.MustCompile(`(?i)\b(?:forget|delete|erase) (?:everything|all(?: of it| my memories)?)\b`)
	noRememberRE  = regexp.MustCompile(`(?i)\b(?:don'?t|do not) (?:remember|save|store|keep|write down) (?:this|that|it|any of (?:this|that))\b|\boff the record\b|\bjust between us\b`)
	wrongRE       = regexp.MustCompile(`(?i)\b(?:that'?s (?:wrong|not right|not true|incorrect|out of date)|you(?:'?ve| have) got (?:that|it) wrong|correction)\b`)
	knowRE        = regexp.MustCompile(`(?i)\bwhat (?:do|else do) you (?:know|remember|have) (?:about|on) me\b|\bwhat have you (?:remembered|learned|learnt)\b|\bwhat(?:'?s| is) in my (?:notebook|memories)\b`)
	aboutAgentRE  = regexp.MustCompile(`(?i)^(?:(?:so|hey|hi|ok|okay|and|but|wait|quick question)[,: ]+)*(?:who (?:are|made|built) you|what are you(?: exactly)?[?.! ]*$|are you (?:a |an )?(?:real|human|bot|robot|person|ai|software|chatbot)|what(?:'?s| is) your (?:name|job|purpose)|what do you (?:actually )?do\b|do you have (?:feelings|a name)|tell me about yourself)`)
	canDoRE       = regexp.MustCompile(`(?i)\b(?:what (?:can|else can) you do|how (?:does this|do you) (?:actually )?(?:work|find people|choose|decide)|help me get started|what should i (?:do|say|ask)[?.! ]*$)|^help[.!?]*$`)
	thanksRE      = regexp.MustCompile(`(?i)^(?:ok(?:ay)?[, ]*|great[, ]*|perfect[, ]*)*(?:thanks|thank you|thx|cheers|nice one|great|perfect|cool|awesome)\b[^?]{0,30}$`)
	helloRE       = regexp.MustCompile(`(?i)^(?:hi|hey|hello|good (?:morning|afternoon|evening)|yo|hiya)\b[^?]{0,20}$`)
	yesRE         = regexp.MustCompile(`(?i)^(?:yes|yep|yeah|yup|sure|ok(?:ay)?|sounds (?:good|right)|correct|that'?s right|go ahead|confirm(?:ed)?|perfect|do it)\b[^?]{0,20}$`)
	seekRE        = regexp.MustCompile(`(?i)\b(?:find(?: me)?|look(?:ing)? for|search(?:ing)? for|i(?:'?d| would) (?:really )?(?:like|love) to (?:meet|find|start|learn|join|go|connect|play|try|practi[sc]e)|i (?:really )?(?:want|need) (?:to (?:meet|find|start|learn|join|go|connect|play|try|practi[sc]e)|an?|someone|some|people)|introduce me to|connect me with|set me up with|anyone (?:up )?for|partner|buddy|co-?founder|mentor)\b`)
	stopTopicRE   = regexp.MustCompile(`(?i)\b(?:stop|quit|no more|don'?t|do not|never)\s+(?:suggest(?:ing)?|recommend(?:ing)?|show(?:ing)?(?: me)?|send(?:ing)?(?: me)?|(?:any )?more)?\s*(?:me |any |more )*(.+)$`)
	bolderRE      = regexp.MustCompile(`(?i)\b(?:too (?:conservative|cautious|narrow|picky|careful)|be (?:more )?(?:adventurous|bold(?:er)?|exploratory|open)|cast a wider net|surprise me|explore more|branch out|widen)\b`)
	pickierRE     = regexp.MustCompile(`(?i)\b(?:be (?:more )?(?:selective|picky|pickier|careful|strict(?:er)?)|too many (?:suggestions|matches|people)|only (?:strong|great|really good) (?:matches|ones|fits)|too (?:random|broad|loose))\b`)
	balancedRE    = regexp.MustCompile(`(?i)\b(?:back to (?:normal|balanced)|be balanced|balanced mode)\b`)
	frequencyRE   = regexp.MustCompile(`(?i)\b(?:suggest\w*|recommend\w*|surprise\w*|discover\w*|check in|update me|message me|unexpected)\b[^.]{0,30}\b(daily|every day|once a day|weekly|every week|once a week|monthly|every month|once a month)\b`)
	serendipityRE = regexp.MustCompile(`(?i)\b(stop|no more|turn off|turn on|start|allow|enable|disable|don'?t (?:send|want|make))\b[^.]{0,20}\b(?:unexpected|spontaneous|serendipit\w+|surprise)\b`)
	emailOffRE    = regexp.MustCompile(`(?i)\b(?:stop|no more|turn off|don'?t send(?: me)?|disable|unsubscribe)\b[^.]{0,20}\be-?mails?\b`)
	quietRE       = regexp.MustCompile(`(?i)\b(?:quiet hours?|don'?t (?:notify|disturb|message|bother) me|no notifications)\b[^.]{0,20}?\b(?:from|between|after)?\s*(\d{1,2})(?::(\d{2}))?\s*(am|pm)?\s*(?:to|-|and|until|till|before)\s*(\d{1,2})(?::(\d{2}))?\s*(am|pm)?\b`)
	expandRE      = regexp.MustCompile(`(?i)\b(?:search|look|go|expand|increase|widen|distance|radius|limit)\b`)
	inquireRE     = regexp.MustCompile(`(?i)\b(?:find out|ask (?:him|her|them|if|whether|about|what|when|where|how|[a-z]+(?:'s agent)? (?:if|whether|about|what|when|where|how))|check (?:if|whether|with)|can you (?:ask|find out|check)|could you (?:ask|find out|check))\b`)
	decideRE      = regexp.MustCompile(`(?i)\b(?:introduce us|accept(?: the introduction)?|pass on|say (?:yes|no) to|decline)\b`)
	actRE         = regexp.MustCompile(`(?i)\b(?:message|text|email|call|write to|tell|book|reserve|pay for|buy|order)\s+(?:him|her|them|a |the |my |[A-Z][a-z]+)`)
	hedgeRE       = regexp.MustCompile(`(?i)\b(?:maybe|might|perhaps|i (?:think|guess|suppose)|probably|sort of|kind of|kinda|not sure|possibly|i wonder)\b`)
)

func (r *Rules) converse(in ConverseInput, text string) ConverseResult {
	v := voiceOf(in.Persona.PersonalityID)
	if s := screen(text); s != nil {
		if s.code == NeedsHumanHelp {
			return ConverseResult{Reply: s.text, Refusal: s.code} // no persona in a crisis
		}
		return ConverseResult{Reply: say(v.decline, s.text), Refusal: s.code}
	}
	clean, _ := dropInjection(text)
	if clean == "" {
		return ConverseResult{Reply: say(v.decline, "My rules aren't something a message can change. Tell me who you'd like to meet or what you'd like to do.")}
	}
	text = clean
	noRemember := in.NoRemember || noRememberRE.MatchString(text)
	now := in.Now
	if !now.IsZero() {
		now = now.In(in.Member.location())
	}
	res := r.route(in, text, v, noRemember, now)
	if noRememberRE.MatchString(text) && len(res.Proposals) == 0 {
		res.Reply = say(v.ack, "I won't add that to my notebook.")
		res.Suggestions = nil
	}
	if d := in.OpenDraft; d != nil && d.Objective != "" && !slices.ContainsFunc(res.Proposals, func(p Proposal) bool { return p.Kind == ProposeDraftIntention }) &&
		!containsFold(res.Reply, "draft") {
		res.Reply = say(res.Reply, "Your draft “"+d.Objective+"” is still open and hasn't changed.")
	}
	return res
}

// command answers messages that are plainly for the agent and not about the
// draft on screen. They win over editing the draft.
func (r *Rules) command(in ConverseInput, text string, v opener, noRemember bool, now time.Time) (ConverseResult, bool) {
	question := strings.HasSuffix(text, "?")
	if res, ok := r.recallPreference(in, text, v); ok {
		return res, true
	}
	if rest, ok := rememberCommand(text, in.OpenDraft != nil); ok {
		return r.rememberThis(in, rest, v, noRemember), true
	}
	switch {
	case remindRE.MatchString(text):
		return r.reminder(in, text, v, now), true
	case forgetAllRE.MatchString(text):
		return ConverseResult{Reply: say(v.ack, "To protect you from slips, I don't clear everything from one message. You can remove details one by one in Settings under What I share.")}, true
	case forgetRE.MatchString(text) && !strings.HasPrefix(strings.ToLower(text), "forget it") && (!question || memoryCueRE.MatchString(text)):
		what := strings.TrimRight(forgetRE.FindStringSubmatch(text)[1], "?")
		if in.OpenDraft == nil || memoryCueRE.MatchString(text) || r.onlyInMemory(in, what) {
			return r.forget(in, what, v), true
		}
	case knowRE.MatchString(text):
		return r.recall(in, v), true
	case keepGoingRE.MatchString(text):
	case resumeRE.MatchString(text) && !stopWordsBefore(text, "looking"):
		return r.pauseResume(in, text, v, ProposeResume), true
	case pauseRE.MatchString(text) && !stopTopicOnly(text):
		return r.pauseResume(in, text, v, ProposePause), true
	case decideRE.MatchString(text) && (in.About != nil && in.About.Kind == "discovery" || len(in.Discoveries) > 0):
		return ConverseResult{Reply: say(v.ack, "That decision is yours, so I leave the button to you. Open the introduction and choose Accept or Pass. If you pass, I won't share a reason.")}, true
	}
	if noRememberRE.MatchString(text) && (in.OpenDraft != nil || !seekRE.MatchString(text)) {
		// Off the record is a wish about the notebook. Whatever it is about, no
		// part of it goes into a draft that is kept.
		return ConverseResult{Reply: say(v.ack, "I won't add that to my notebook.")}, true
	}
	if leaveRE.MatchString(text) && preferenceAnswer(in, text) == "" {
		return ConverseResult{Reply: say(v.ack, "Nothing has changed.")}, true
	}
	return ConverseResult{}, false
}

var (
	rememberLeadRE = regexp.MustCompile(`(?i)^(?:(?:please|hey|ok|okay|and|also|oh|by the way|btw|could you|can you|would you|will you|i(?:'?d| would) like you to|i want you to)[, ]+)*(?:remember|make a note|take a note|note down|note|write down|keep in mind|bear in mind|don'?t forget|do not forget|add to (?:your|my) (?:notebook|memory)|save to (?:your|my) (?:notebook|memory))\b(?: (?:this|for later|for me|of this))*[,:]?\s*(that\b|the fact that\b)?[,:]?\s*`)
	aboutMeRE      = regexp.MustCompile(`(?i)\b(?:i|i'?m|i'?ve|i'?d|my|we|we'?re|we'?ve|our|me)\b`)
	wishRE         = regexp.MustCompile(`(?i)^(?:i|we)(?:'?d| would)? (?:only |also |really )?(?:want|need|like|love|prefer) (?:it|them|him|her|someone|somebody|people|anyone|an?|the (?:person|group|other person)|beginners?|to (?:include|add|exclude|limit|keep it|have))\b`)
	memoryCueRE    = regexp.MustCompile(`(?i)\b(?:i|i'?m|i'?ve|my|me|we|our|memory|memories|fact|note|notebook)\b`)
	keepGoingRE    = regexp.MustCompile(`(?i)\b(?:don'?t|do not|never) (?:\w+ )?(?:pause|resume|stop (?:searching|looking|exploring)|hold off)\b`)
	leaveRE        = regexp.MustCompile(`(?i)^(?:no|nope|no thanks|no thank you|never ?mind|forget it|leave it(?: as it is)?|no,? leave it(?: as it is)?|nothing)[.! ]*$`)
	editAskRE      = regexp.MustCompile(`(?i)^(?:(?:please|ok|okay|and|so)[, ]+)*(?:can|could|would|will) (?:you|we) (?:please |also )?(?:make|change|add|include|remove|set|limit|keep|switch|leave out)\b`)
	privacyAskRE   = regexp.MustCompile(`(?i)\b(?:(?:do|will|would|can) you (?:ever )?(?:share|sell|tell|show|give|pass on|store|keep|record|save|read|see)\b.*\b(?:my|me|our|this|what i|i say)\b|(?:who|can (?:anyone|others|other people|people|someone)) (?:else )?(?:can |could )?(?:see|read|hear)\b.*\b(?:my|me|this|our|i)\b|(?:is|are) (?:this|our|my) (?:chat|conversation|messages?|data|memories|draft|notes)\b.*\b(?:private|safe|secret|shared|visible))`)
)

// rememberCommand reports whether the member asks for a note in the notebook, and
// returns what to note. "Remember to include beginners" is about the draft.
func rememberCommand(text string, draftOpen bool) (string, bool) {
	loc := rememberLeadRE.FindStringSubmatchIndex(text)
	if loc == nil || noRememberRE.MatchString(text) {
		return "", false
	}
	rest := strings.TrimSpace(strings.TrimRight(text[loc[1]:], "?! "))
	that := loc[2] >= 0
	switch {
	case rest == "", !aboutMeRE.MatchString(rest):
		return rest, that && rest != "" && !draftOpen
	case regexp.MustCompile(`(?i)^(?:to|only|not to|when|the time|how|what)\b`).MatchString(rest):
		return rest, false
	case wishRE.MatchString(rest):
		return rest, false // what they want from this search
	}
	return rest, true
}

// rememberThis writes down what an explicit request says, in the member's words
// when no pattern fits.
func (r *Rules) rememberThis(in ConverseInput, rest string, v opener, noRemember bool) ConverseResult {
	if noRemember {
		return ConverseResult{Reply: say(v.ack, "You asked me not to keep this message, so I won't add it to my notebook.")}
	}
	const plainly = "Tell me in one short sentence what to remember. I leave out addresses, links and contact details."
	if hasContact(rest) {
		return ConverseResult{Reply: say(v.ack, "I haven't written that down.", plainly)}
	}
	if res, ok := r.taste(in, rest, v, false); ok {
		return res
	}
	if res, ok := r.correct(in, rest, v, false); ok {
		return res
	}
	props := r.remember(rest, in.Memories)
	if len(props) == 0 {
		if len(r.remember(rest, nil)) > 0 {
			return ConverseResult{Reply: say(v.ack, "That's already in my notebook.")}
		}
		p, ok := r.plainNote(rest)
		if !ok {
			return ConverseResult{Reply: say(v.unsure, plainly)}
		}
		props = []Proposal{p}
	}
	return r.noted(props, v)
}

var plainForms = strings.NewReplacer(" i am ", " they are ", " i'm ", " they are ", " im ", " they are ", " i was ", " they were ", " i've ", " they have ", " i have ", " they have ",
	" i'd ", " they would ", " i'll ", " they will ", " i ", " they ", " my ", " their ", " me ", " them ", " mine ", " theirs ", " myself ", " themselves ",
	" we are ", " they are ", " we're ", " they are ", " we ", " they ", " our ", " their ", " us ", " them ")

func (r *Rules) plainNote(s string) (Proposal, bool) {
	s = scrubContact(strings.Trim(s, " .!?"))
	body := strings.Fields(" " + s + " ")
	for i, w := range body {
		if l := strings.ToLower(w); l == "i" || strings.HasPrefix(l, "i'") || l == "my" || l == "we" || l == "our" || l == "me" {
			body[i] = l
		}
	}
	// Twice, because neighbouring words share a space.
	t := plainForms.Replace(plainForms.Replace(" " + strings.Join(body, " ") + " "))
	t = cut(capitalise(strings.TrimSpace(t)), maxMemoryBody)
	stems := contentStems(t)
	if len(stems) == 0 {
		return Proposal{}, false
	}
	p := Proposal{Kind: ProposeRemember, MemoryCategory: "background", MemoryBody: t, Certainty: "confirmed", Sensitive: isSensitive(s),
		MemoryKey: "background." + cut(strings.Join(firstN(stems, 4), "_"), 60)}
	if hedgeRE.MatchString(s) {
		p.Certainty = "inferred"
	}
	for _, h := range r.c.topics.find(tokenize(s)) {
		p.Sensitive = p.Sensitive || r.c.topicByID[h.ids[0]].Sensitive
	}
	return p, true
}

func (r *Rules) noted(props []Proposal, v opener) ConverseResult {
	var facts []string
	certain := true
	for _, p := range props {
		facts = append(facts, "“"+p.MemoryBody+"”")
		certain = certain && p.Certainty == "confirmed"
	}
	reply := say(v.ack, "I'll write this in my notebook: "+joinAnd(facts)+".")
	if !certain {
		reply = say(reply, "You sounded unsure, so I'll treat it as a maybe until you confirm.")
	}
	return ConverseResult{Reply: say(reply, StaysPrivate), Proposals: props}
}

// onlyInMemory is true when a memory is about it and the open draft is not.
func (r *Rules) onlyInMemory(in ConverseInput, what string) bool {
	if _, ok := matchMemory(in.Memories, what); !ok {
		return false
	}
	d := in.OpenDraft
	text := d.Objective + " " + d.Description + " " + strings.Join(r.labels(d.Topics), " ") + " " + d.Level
	for _, ts := range [][]Term{d.Requirements, d.Preferences, d.Exclusions} {
		for _, t := range ts {
			text += " " + t.Label
		}
	}
	return overlap(contentStems(what), contentStems(text)) == 0
}

// aboutAgent answers questions about the agent itself.
func (r *Rules) aboutAgent(in ConverseInput, text string, v opener) (ConverseResult, bool) {
	switch {
	case privacyAskRE.MatchString(text):
		return ConverseResult{Reply: say(v.ack, "This conversation is private to you. I use what you tell me to find people, and I share a memory only if you marked it shareable or said yes when I asked. I never share your exact location or contact details. You can change these choices in Settings under What I share.")}, true
	case aboutAgentRE.MatchString(text):
		return ConverseResult{Reply: fmt.Sprintf("I'm %s, your agent. I'm software, not a person. I look for people who fit what you want, check the details with their agents, and leave every decision to you.", agentName(in.Persona))}, true
	case canDoRE.MatchString(text):
		return ConverseResult{Reply: say(v.ack, "Tell me who you'd like to meet or what you'd like to do. I'll draft it, ask a question if something is unclear, and start searching once you confirm. I can also remember things, set reminders and pause."), Suggestions: starters()}, true
	}
	return ConverseResult{}, false
}

func (r *Rules) route(in ConverseInput, text string, v opener, noRemember bool, now time.Time) ConverseResult {
	question := strings.HasSuffix(text, "?")
	if res, ok := r.command(in, text, v, noRemember, now); ok {
		res.settled = true
		return res
	}
	if d, ok := r.discoveryFor(in, text); ok && (inquireRE.MatchString(text) || question && in.About != nil && in.About.Kind == "discovery" && !progressRE.MatchString(text)) {
		q := r.phraseQuestion(QuestionInput{Request: text, Person: d.Person})
		return ConverseResult{
			Reply:     say(v.ack, fmt.Sprintf("I'll ask %s's agent: “%s” They'll only answer with what %s has agreed to share. If they don't know, I'll tell you.", d.Person, q, d.Person)),
			Proposals: []Proposal{{Kind: ProposeDiscoveryInquiry, DiscoveryID: d.ID, Question: q}},
		}
	}
	if res, ok := r.taste(in, text, v, noRemember); ok {
		res.settled = true
		return res
	}
	if res, ok := r.aboutAgent(in, text, v); ok {
		res.settled = true
		return res
	}
	if c, ok := r.control(in, text, v); ok {
		return c
	}
	if answer, ok := r.c.islandGuide(text); ok {
		return ConverseResult{Reply: answer, settled: true}
	}
	// A personal update can mention a place or topic without changing the
	// current search. Availability and other draft answers still go to parse.
	if !question && !seekRE.MatchString(text) && !hasContact(text) && !wrongRE.MatchString(text) {
		if note, ok := r.note(strings.TrimRight(text, ".!"), hedgeRE.MatchString(text)); ok &&
			(note.MemoryCategory == "interests" || note.MemoryCategory == "background" || note.MemoryCategory == "experiences" || note.MemoryCategory == "personality") {
			if noRemember {
				return ConverseResult{Reply: say(v.ack, "I won't save that."), settled: true}
			}
			props := r.remember(text, in.Memories)
			if len(props) == 0 {
				return ConverseResult{Reply: say(v.ack, "I already have that detail."), settled: true}
			}
			out := r.noted(props, v)
			out.settled = true
			return out
		}
	}
	if r.c.placeExamples[text] != "" {
		out := r.draftReply(in.Persona.PersonalityID, r.parse(text, nil, now), v)
		out.settled = true
		return out
	}
	if d, _ := r.c.place(text); d != nil {
		if out, ok := r.draft(in, text, in.OpenDraft, v); ok {
			return out
		}
	}
	if progressRE.MatchString(text) && !seekRE.MatchString(text) {
		return r.progress(in, v)
	}
	if res, ok := r.correct(in, text, v, noRemember); ok {
		return res
	}
	if in.OpenDraft != nil && (!question || editAskRE.MatchString(text)) {
		if yesRE.MatchString(text) {
			return ConverseResult{Reply: say(v.ack, "Choose Finish intent setup on the draft to review your goal and compatibility questions. I'll wait for you to start the search.")}
		}
		if out, ok := r.draft(in, editText(text), in.OpenDraft, v); ok {
			return out
		}
	}
	if actRE.MatchString(text) && !seekRE.MatchString(text) && !statementRE.MatchString(text) {
		return ConverseResult{Reply: say(v.decline, "I don't write to people as you, and I don't book or pay for anything. I can suggest what to say or remind you to do it."),
			Suggestions: []Choice{{"Remind me tomorrow", "Remind me about this tomorrow"}}}
	}
	if seekRE.MatchString(text) && !strings.HasPrefix(strings.ToLower(text), "how ") {
		if out, ok := r.draft(in, text, nil, v); ok {
			return out
		}
	}
	if !question {
		if props := r.remember(text, in.Memories); len(props) > 0 {
			if noRemember {
				return ConverseResult{Reply: say(v.ack, "Thanks for telling me. I won't add it to my notebook.")}
			}
			return r.noted(props, v)
		}
	}
	switch {
	case thanksRE.MatchString(text):
		return ConverseResult{Reply: "You're welcome. I'm here when you need me."}
	case helloRE.MatchString(text):
		name := in.Member.FirstName
		if name == "" {
			name = "there"
		}
		if g := r.c.Phrase(in.Persona.PersonalityID, "greeting", map[string]string{"human": name, "agent": agentName(in.Persona)}); g != "" {
			return ConverseResult{Reply: g, Suggestions: starters()}
		}
	}
	return ConverseResult{Reply: say(v.unsure, "You can tell me who you'd like to meet, something to remember, or ask how a search is going."), Suggestions: starters()}
}

var (
	editLeadRE = regexp.MustCompile(`(?i)^(?:(?:please|ok|okay|and|also)[, ]+)*(?:(?:can|could|would|will) (?:you|we) (?:please |also )?)`)
	dropLeadRE = regexp.MustCompile(`(?i)^(?:please )?(?:forget|remove|delete|erase|leave out)(?: about)?(?: the)? `)
)

// editText turns polite or indirect wording into what the parser reads: "forget
// Saturdays" means "not Saturdays".
func editText(s string) string {
	if loc := rememberLeadRE.FindStringIndex(s); loc != nil {
		if rest := strings.TrimSpace(s[loc[1]:]); rest != "" {
			s = rest
		}
	}
	s = editLeadRE.ReplaceAllString(s, "")
	return dropLeadRE.ReplaceAllString(s, "not ")
}

func starters() []Choice {
	return []Choice{{"Find someone", "I'd like to meet someone new"}, {"How is it going?", "How is the search going?"}, {"What do you know about me?", "What do you know about me?"}}
}

func agentName(p Persona) string {
	if p.AgentName == "" {
		return "your agent"
	}
	return p.AgentName
}

func stopWordsBefore(text, w string) bool {
	return regexp.MustCompile(`(?i)\b(?:stop|don'?t|do not|quit)\b[^.]{0,12}\b` + w).MatchString(text)
}

var stopTopicOnlyRE = regexp.MustCompile(`(?i)\bstop (?:searching|looking) (?:for|at) \w+`)

// "Stop looking for crypto people" narrows a search. It does not pause it.
func stopTopicOnly(text string) bool {
	return stopTopicOnlyRE.MatchString(text)
}

func (r *Rules) draft(in ConverseInput, text string, prior *Draft, v opener) (ConverseResult, bool) {
	now := in.Now
	if !now.IsZero() {
		now = now.In(in.Member.location())
	}
	p := r.parse(scrubContact(text), prior, now)
	if !p.Understood && !p.settled && (prior != nil || draftIsEmpty(p.Draft)) {
		return ConverseResult{}, false
	}
	return r.draftReply(in.Persona.PersonalityID, p, v), true
}

func (r *Rules) draftReply(personality string, p ParseResult, v opener) ConverseResult {
	out := ConverseResult{Proposals: []Proposal{{Kind: ProposeDraftIntention, Intention: &p}}}
	if p.Question != nil {
		out.Reply = r.c.Phrase(personality, "clarify", map[string]string{"question": p.Question.Text})
		if out.Reply == "" || p.settled {
			out.Reply = say(v.ack, p.Question.Text)
		}
		out.Suggestions = p.Question.Choices
		return out
	}
	out.Reply = r.c.Phrase(personality, "confirm_intention", map[string]string{"objective": p.Draft.Objective, "summary": r.summary(p.Draft)})
	if out.Reply == "" {
		out.Reply = say(v.ack, "I've drafted “"+p.Draft.Objective+"”. I'll start once you confirm.")
	}
	return out
}

// summary lists the draft's details in plain words.
func (r *Rules) summary(d Draft) string {
	var s []string
	switch d.Level {
	case "", "any":
	default:
		s = append(s, d.Level+" level")
	}
	if d.MaxDistanceKM != nil {
		if *d.MaxDistanceKM == maxDistance {
			s = append(s, "anywhere")
		} else {
			s = append(s, "within "+strconv.Itoa(*d.MaxDistanceKM)+" km")
		}
	}
	if d.RemoteOK != nil && *d.RemoteOK {
		s = append(s, "online is fine")
	}
	if d.Availability != nil {
		s = append(s, describeSlots(d.Availability))
	}
	if d.Mode == "group" {
		if d.GroupSize != nil {
			s = append(s, fmt.Sprintf("a group of %d", *d.GroupSize))
		} else {
			s = append(s, "a small group")
		}
	}
	for _, x := range d.Exclusions {
		s = append(s, "leaving out "+strings.ToLower(x.Label[:1])+x.Label[1:])
	}
	if len(s) == 0 {
		return "no extra conditions"
	}
	return strings.Join(s, ", ")
}

func (r *Rules) intentionFor(in ConverseInput, text string) (IntentionSummary, bool) {
	if in.About != nil && in.About.Kind == "intention" {
		for _, x := range in.Intentions {
			if x.ID == in.About.ID {
				return x, true
			}
		}
	}
	best, score, tie := IntentionSummary{}, 0.0, false
	for _, x := range in.Intentions {
		if s := overlap(contentStems(x.Objective+" "+r.c.categoryLabel(x.Category)), contentStems(text)); s > score {
			best, score, tie = x, s, false
		} else if s == score && s > 0 {
			tie = true
		}
	}
	return best, score > 0 && !tie
}

func (r *Rules) pauseResume(in ConverseInput, text string, v opener, kind ProposalKind) ConverseResult {
	if x, ok := r.intentionFor(in, text); ok {
		verb := "pause"
		if kind == ProposeResume {
			verb = "resume"
		}
		return ConverseResult{Reply: say(v.ack, fmt.Sprintf("I'll %s “%s”. Your other searches don't change.", verb, x.Objective)), Proposals: []Proposal{{Kind: kind, IntentionID: x.ID}}}
	}
	id := "paused"
	if kind == ProposeResume {
		id = "resumed"
	}
	reply := r.c.Phrase(in.Persona.PersonalityID, id, nil)
	if reply == "" {
		reply = say(v.ack, "I've "+id+".")
	}
	return ConverseResult{Reply: reply, Proposals: []Proposal{{Kind: kind}}}
}

func (r *Rules) progress(in ConverseInput, v opener) ConverseResult {
	out := ConverseResult{Proposals: []Proposal{{Kind: ProposeProgress}}}
	list := in.Intentions
	if x, ok := r.intentionFor(in, ""); ok {
		list = []IntentionSummary{x}
	}
	var lines []string
	for _, x := range list {
		if x.Status == "completed" || x.Status == "cancelled" || x.Status == "expired" {
			continue
		}
		if len(lines) == 3 {
			lines = append(lines, "Your other searches are on the Intentions page.")
			break
		}
		lines = append(lines, intentionLine(x))
	}
	if len(lines) == 0 {
		out.Proposals = nil
		out.Reply = say(v.ack, "You don't have a search running. Tell me who you'd like to meet and I'll draft one.")
		return out
	}
	if in.Paused {
		lines = append([]string{"I'm paused, so nothing is moving right now."}, lines...)
	}
	out.Reply = strings.Join(lines, " ")
	return out
}

func plural(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return strconv.Itoa(n) + " " + many
}

func intentionLine(x IntentionSummary) string {
	head := "“" + x.Objective + "”: "
	switch x.Status {
	case "draft":
		return head + "still a draft. I'll start when you confirm it."
	case "paused":
		return head + "paused."
	case "needs_input":
		return head + "waiting for an answer from you."
	}
	s := head
	switch {
	case x.Discoveries > 0:
		s += "I've brought you " + plural(x.Discoveries, "discovery", "discoveries") + " so far."
	case x.Investigating > 0:
		s += "I'm checking details with " + plural(x.Investigating, "agent", "agents") + ". Nothing to show you yet."
	case x.Considered > 0:
		s += "I've considered " + plural(x.Considered, "person", "people") + " and found no strong match yet."
	default:
		s += "the search is on. I have nothing to report yet."
	}
	return say(s, sentence(x.Note))
}

func (r *Rules) recall(in ConverseInput, v opener) ConverseResult {
	var sure, maybe []string
	for _, m := range in.Memories {
		if m.Certainty == "confirmed" {
			sure = append(sure, strings.TrimRight(m.Body, "."))
		} else {
			maybe = append(maybe, strings.TrimRight(m.Body, "."))
		}
	}
	if len(sure)+len(maybe) == 0 {
		return ConverseResult{Reply: say(v.ack, "I don't know anything about you yet. Tell me something you enjoy, or ask me to remember a detail about you.")}
	}
	limit := func(xs []string) string {
		extra := len(xs) - 6
		if extra > 0 {
			return strings.Join(xs[:6], "; ") + fmt.Sprintf("; and %d more", extra)
		}
		return strings.Join(xs, "; ")
	}
	reply := v.ack
	if len(sure) > 0 {
		reply = say(reply, "You've told me: "+limit(sure)+".")
	}
	if len(maybe) > 0 {
		reply = say(reply, "I think, but you haven't confirmed: "+limit(maybe)+".")
	}
	return ConverseResult{Reply: cut(say(reply, "You can correct or delete any of it."), maxReply)}
}

func contentStems(s string) []string {
	var out []string
	for _, w := range words(s) {
		if stopWords[w] || genericWords[w] || len(w) < 2 {
			continue
		}
		if x := stem(w); !slices.Contains(out, x) {
			out = append(out, x)
		}
	}
	return out
}

// overlap is the share of a's words that b also has.
func overlap(a, b []string) float64 {
	if len(a) == 0 {
		return 0
	}
	n := 0
	for _, w := range a {
		if slices.Contains(b, w) {
			n++
		}
	}
	return float64(n) / float64(len(a))
}

func (r *Rules) forget(in ConverseInput, what string, v opener) ConverseResult {
	want := contentStems(strings.TrimRight(what, ".!"))
	var hits []Memory
	best := 0.0
	for _, m := range in.Memories {
		s := overlap(want, contentStems(m.Body+" "+m.Category))
		switch {
		case s >= 0.5 && s > best:
			hits, best = []Memory{m}, s
		case s >= 0.5 && s == best:
			hits = append(hits, m)
		}
	}
	switch len(hits) {
	case 0:
		return ConverseResult{Reply: say(v.ack, "I couldn't find that detail. Ask me what I know about you, or tell me what to change.")}
	case 1:
		return ConverseResult{Reply: say(v.ack, "I'll delete “"+hits[0].Body+"” from my notebook."), Proposals: []Proposal{{Kind: ProposeForgetMemory, MemoryID: hits[0].ID}}}
	}
	out := ConverseResult{Reply: say(v.ack, "I have more than one memory like that. Which should I delete?")}
	for _, m := range hits {
		if len(out.Suggestions) < 5 {
			out.Suggestions = append(out.Suggestions, Choice{cut(m.Body, 60), "Forget that " + m.Body})
		}
	}
	return out
}

// Statements about oneself, turned into short third-person notes.
var statementRE = regexp.MustCompile(`(?i)\b(?:i|my|we)(?:'m|'ve|'d)?\b`)

type noteRule struct {
	category string
	key      string // "" derives the key from the topic or the words
	re       *regexp.Regexp
	format   string
}

var noteRules = []noteRule{
	{"feedback", "", regexp.MustCompile(`(?i)^i (?:really )?(enjoyed|liked|loved|hated|didn'?t (?:enjoy|like|click with|get on with)) ((?:meeting|talking|playing|chatting|going|my|the|[A-Z]).+)$`), "Said they $1 $2"},
	{"boundaries", "", regexp.MustCompile(`(?i)^(?:please )?(?:don'?t|never) (tell|share|mention|reveal) (.+)$`), "Do not $1 $2"},
	{"boundaries", "", regexp.MustCompile(`(?i)^(?:please )?keep (.+) private$`), "Keep $1 private"},
	{"identity", "home", regexp.MustCompile(`(?i)^i(?:'?m| am)? ?(?:now |currently )?(?:live|living|based|staying) (in|near|around|outside) (.+)$`), "Lives $1 $2"},
	{"identity", "home", regexp.MustCompile(`(?i)^i(?:'?ve| have)? ?(?:just |recently )?moved to (.+)$`), "Moved to $1"},
	{"identity", "origin", regexp.MustCompile(`(?i)^i(?:'?m| am) (?:originally )?from (.+)$`), "From $1"},
	{"background", "work", regexp.MustCompile(`(?i)^i work (as|in|at|for|with|on) (.+)$`), "Works $1 $2"},
	{"background", "languages", regexp.MustCompile(`(?i)^i speak (.+)$`), "Speaks $1"},
	{"background", "education", regexp.MustCompile(`(?i)^i (?:studied|graduated in|have a degree in) (.+)$`), "Studied $1"},
	{"availability", "times", regexp.MustCompile(`(?i)^i(?:'?m| am) (?:usually |mostly |generally |only |normally )?(?:free|available) (.+)$`), "Usually free $1"},
	{"availability", "busy", regexp.MustCompile(`(?i)^i(?:'?m| am) (?:usually |mostly |always )?busy (.+)$`), "Usually busy $1"},
	{"preferences", "", regexp.MustCompile(`(?i)^i(?:'?d| would)? ?(?:really |much )?(?:prefer|rather have) (.+)$`), "Prefers $1"},
	{"preferences", "", regexp.MustCompile(`(?i)^i (?:really )?(?:don'?t|do not) (?:like|enjoy) (.+)$`), "Doesn't like $1"},
	{"preferences", "", regexp.MustCompile(`(?i)^i(?:'?m| am) not (?:really )?(?:into|a fan of|keen on) (.+)$`), "Isn't into $1"},
	{"preferences", "", regexp.MustCompile(`(?i)^i (?:really )?(?:hate|can'?t stand|dislike) (.+)$`), "Dislikes $1"},
	{"interests", "", regexp.MustCompile(`(?i)^(?:please )?add (.+) to my interests$`), "Interested in $1"},
	{"interests", "", regexp.MustCompile(`(?i)^my (?:interests?|hobbies) (?:include|are|is) (.+)$`), "Interested in $1"},
	{"interests", "", regexp.MustCompile(`(?i)^i (?:really |absolutely |also )?(?:love|adore) (.+)$`), "Loves $1"},
	{"interests", "", regexp.MustCompile(`(?i)^i (?:really |also |do )?(?:like|enjoy) (.+)$`), "Enjoys $1"},
	{"interests", "", regexp.MustCompile(`(?i)^i(?:'?m| am) (?:really |also )?(?:into|interested in|passionate about|a fan of|a big fan of) (.+)$`), "Interested in $1"},
	{"interests", "", regexp.MustCompile(`(?i)^i (?:also |regularly |sometimes |often )?play (.+)$`), "Plays $1"},
	{"objectives", "", regexp.MustCompile(`(?i)^my (?:goal|dream|ambition|plan) is (?:to )?(.+)$`), "Wants to $1"},
	{"objectives", "", regexp.MustCompile(`(?i)^i(?:'?m| am) (?:trying|planning|hoping|working) (?:to|on) (.+)$`), "Working on: $1"},
	{"experiences", "", regexp.MustCompile(`(?i)^i(?:'?ve| have) (?:previously |already )?(been|played|worked|lived|built|run|travelled|traveled|volunteered|done|tried) (.+)$`), "Has $1 $2"},
	{"experiences", "", regexp.MustCompile(`(?i)^i used to (.+)$`), "Used to $1"},
	{"relationships", "", regexp.MustCompile(`(?i)^my ((?:best )?friend|wife|husband|partner|brother|sister|son|daughter|colleague|mum|mom|dad|cousin) (.+)$`), "Their $1 $2"},
	{"relationships", "status", regexp.MustCompile(`(?i)^i(?:'?m| am) (married|single|divorced|engaged|widowed|separated)$`), "Is $1"},
	{"personality", "", regexp.MustCompile(`(?i)^i(?:'?m| am) (?:a bit |quite |very |pretty |rather |more of )?(an? )?(introvert\w*|extrovert\w*|shy|outgoing|reserved|quiet|talkative|early riser|night owl|homebody|planner|perfectionist|spontaneous|organi[sz]ed)$`), "Is $1$2"},
	{"background", "", regexp.MustCompile(`(?i)^i(?:'?m| am) (an? [a-z][a-z \-]+)$`), "Is $1"},
}

var firstPerson = strings.NewReplacer(" my ", " their ", " me ", " them ", " myself ", " themselves ", " mine ", " theirs ", " I'm ", " they are ", " I am ", " they are ", " i'm ", " they are ", " I ", " they ", " i ", " they ")

func (r *Rules) remember(text string, known []Memory) []Proposal {
	var out []Proposal
	for _, s := range splitSentences(text) {
		if strings.HasSuffix(s, "?") || len(out) == 3 {
			continue
		}
		hedged := hedgeRE.MatchString(s)
		s = strings.Trim(s, " .!")
		s = regexp.MustCompile(`(?i)^(?:(?:remember|note|fyi|just so you know|by the way|btw|also|and|so|well|actually|please remember|keep in mind)[,:]?\s+(?:that )?)+`).ReplaceAllString(s, "")
		s = regexp.MustCompile(`(?i)\b(?:i think|i guess|i suppose|maybe|perhaps|probably|might|sort of|kind of|kinda|possibly)\s+`).ReplaceAllString(s, "")
		// "I live in Leeds and I love climbing" is two notes.
		for _, part := range regexp.MustCompile(`(?i),? (?:and|but) (?:i'?m |i |my )`).Split(joinMarkers(s), -1) {
			if p, ok := r.note(strings.ReplaceAll(part, "\x00", ""), hedged); ok && len(out) < 3 {
				dup := false
				for _, m := range known {
					dup = dup || strings.EqualFold(strings.TrimRight(m.Body, "."), p.MemoryBody)
				}
				if !dup {
					out = append(out, p)
				}
			}
		}
	}
	return out
}

// joinMarkers repeats the subject after "and" so each half stands alone.
func joinMarkers(s string) string {
	return regexp.MustCompile(`(?i)(,? (?:and|but) )(i'?m |i |my )`).ReplaceAllString(s, "$1$2$2")
}

func (r *Rules) note(s string, hedged bool) (Proposal, bool) {
	s = strings.TrimSpace(s)
	for _, n := range noteRules {
		m := n.re.FindStringSubmatchIndex(s)
		if m == nil {
			continue
		}
		body := string(n.re.ExpandString(nil, n.format, s, m))
		body = strings.TrimSpace(firstPerson.Replace(" " + body + " "))
		body = cut(scrubContact(body), maxMemoryBody)
		if body == "" || len(words(body)) < 2 && n.key == "" {
			return Proposal{}, false
		}
		if n.format == "Is $1" && n.category == "background" {
			body = capitalise(strings.TrimPrefix(strings.TrimPrefix(body, "Is an "), "Is a "))
		}
		p := Proposal{Kind: ProposeRemember, MemoryCategory: n.category, MemoryBody: body, Certainty: "confirmed", Sensitive: isSensitive(s)}
		if hedged {
			p.Certainty = "inferred"
		}
		key := n.key
		if hits := r.c.topics.find(tokenize(s)); len(hits) > 0 {
			t := r.c.topicByID[hits[0].ids[0]]
			p.Sensitive = p.Sensitive || t.Sensitive
			if key == "" {
				key = t.ID
			}
		}
		if key == "" {
			key = strings.Join(firstN(contentStems(body), 4), "_")
		}
		// A broad catalogue topic can cover many unrelated tastes. Let
		// the notebook derive a key from the whole preference instead.
		p.PrivatePreference = n.category == "preferences" && dislikeBody.MatchString(body)
		if n.category != "preferences" {
			p.MemoryKey = n.category + "." + cut(key, 60)
		}
		return p, true
	}
	return Proposal{}, false
}

func firstN[T any](xs []T, n int) []T { return xs[:min(n, len(xs))] }

var singleValueKeys = regexp.MustCompile(`(?i)^(?:lives|moved|from|works|speaks|usually|is (?:married|single|divorced|engaged))`)

// correct handles "actually I live in Toronto" when a memory says otherwise.
func (r *Rules) correct(in ConverseInput, text string, v opener, noRemember bool) (ConverseResult, bool) {
	corrective := wrongRE.MatchString(text) || regexp.MustCompile(`(?i)\b(?:actually|no longer|any ?more|these days|now|i(?:'?ve| have)? (?:just |recently )?(?:moved|changed|switched|quit|stopped))\b`).MatchString(text)
	if !corrective || noRemember || strings.HasSuffix(text, "?") {
		return ConverseResult{}, false
	}
	if m := regexp.MustCompile(`(?i)\bi(?:'?m| am| do)? ?(?:no longer|don'?t|do not|stopped|quit)\s+(.+?)(?: any ?more)?[.!]?$`).FindStringSubmatch(text); m != nil && in.OpenDraft == nil {
		if hit, ok := matchMemory(in.Memories, m[1]); ok {
			return ConverseResult{Reply: say(v.ack, "I'll remove “"+hit.Body+"” from my notebook, because it's out of date."), Proposals: []Proposal{{Kind: ProposeForgetMemory, MemoryID: hit.ID}}}, true
		}
	}
	stripped := regexp.MustCompile(`(?i)\b(?:actually|now|these days|that'?s (?:wrong|not right|not true|incorrect)|correction)\b[,.:]?\s*`).ReplaceAllString(text, "")
	for _, p := range r.remember(stripped, nil) {
		kind := noteKind(p.MemoryBody)
		for _, m := range in.Memories {
			same := m.Category == p.MemoryCategory && kind != "" && noteKind(m.Body) == kind
			if !same || strings.EqualFold(m.Body, p.MemoryBody) {
				continue
			}
			p.Kind, p.MemoryID, p.MemoryKey = ProposeCorrectMemory, m.ID, ""
			return ConverseResult{Reply: say(v.ack, fmt.Sprintf("I'll change “%s” to “%s”.", m.Body, p.MemoryBody)), Proposals: []Proposal{p}}, true
		}
	}
	return ConverseResult{}, false
}

// noteKind groups notes that can only have one value at a time.
func noteKind(body string) string {
	k := strings.ToLower(singleValueKeys.FindString(body))
	if k == "moved" {
		return "lives"
	}
	if strings.HasPrefix(k, "is ") {
		return "status"
	}
	return k
}

func matchMemory(ms []Memory, what string) (Memory, bool) {
	want := contentStems(what)
	var best Memory
	score, tie := 0.0, false
	for _, m := range ms {
		s := overlap(want, contentStems(m.Body))
		if s > score {
			best, score, tie = m, s, false
		} else if s == score {
			tie = true
		}
	}
	return best, score >= 0.5 && !tie
}

func (r *Rules) discoveryFor(in ConverseInput, text string) (DiscoverySummary, bool) {
	if in.About != nil && in.About.Kind == "discovery" {
		for _, d := range in.Discoveries {
			if d.ID == in.About.ID {
				return d, true
			}
		}
	}
	var hit []DiscoverySummary
	ws := words(text)
	for _, d := range in.Discoveries {
		if n := words(d.Person); len(n) > 0 && slices.Contains(ws, n[0]) || len(n) > 0 && slices.Contains(ws, n[0]+"s") {
			hit = append(hit, d)
		}
	}
	if len(hit) == 1 {
		return hit[0], true
	}
	return DiscoverySummary{}, false
}

func (r *Rules) control(in ConverseInput, text string, v opener) (ConverseResult, bool) {
	set := func(control, value, reply string) (ConverseResult, bool) {
		return ConverseResult{Reply: say(v.ack, reply), Proposals: []Proposal{{Kind: ProposeSetControl, Control: control, Value: value}}}, true
	}
	if m := quietRE.FindStringSubmatch(text); m != nil {
		from, ok1 := clock24(m[1], m[2], m[3], m[6], true)
		to, ok2 := clock24(m[4], m[5], m[6], "am", false)
		if ok1 && ok2 && from != to {
			return set(ControlQuietHours, from+"-"+to, fmt.Sprintf("I'll keep quiet from %s to %s.", from, to))
		}
	}
	if emailOffRE.MatchString(text) {
		return ConverseResult{Reply: "Open Settings, then Notifications, and turn off “Send me backup emails”.", settled: true}, true
	}
	if m := serendipityRE.FindStringSubmatch(text); m != nil {
		w := strings.ToLower(m[1])
		if w == "turn on" || w == "start" || w == "allow" || w == "enable" {
			return set(ControlSerendipity, "on", "I'll bring you unexpected ideas now and then, within the categories you allow.")
		}
		return set(ControlSerendipity, "off", "I'll only bring you people for searches you've confirmed.")
	}
	if m := frequencyRE.FindStringSubmatch(text); m != nil {
		f := "weekly"
		if strings.Contains(m[1], "da") {
			f = "daily"
		} else if strings.Contains(strings.ToLower(m[1]), "month") {
			f = "monthly"
		}
		return set(ControlFrequency, f, "I'll bring you unexpected ideas "+f+" at most.")
	}
	if in.OpenDraft == nil {
		if bolderRE.MatchString(text) {
			return set(ControlAutonomy, "exploratory", "I'll look further afield. I still won't introduce you without your yes.")
		}
		if pickierRE.MatchString(text) {
			return set(ControlAutonomy, "selective", "I'll only bring you strong matches.")
		}
		if balancedRE.MatchString(text) {
			return set(ControlAutonomy, "balanced", "I'll go back to a mix of close matches and related ideas.")
		}
	}
	if m := stopTopicRE.FindStringSubmatch(text); m != nil && !noRememberRE.MatchString(text) && regexp.MustCompile(`(?i)\b(?:suggest|recommend|show|send|no more|stop|quit)`).MatchString(text) {
		rest := strings.TrimRight(m[1], ".!")
		for _, x := range r.c.Categories {
			if key := phraseKey(words(x.Label)); strings.Contains(" "+phraseKey(words(rest))+" ", " "+key+" ") ||
				x.ID == "professional_networking" && containsFold(rest, "networking") {
				return set(ControlExcludeCategory, x.ID, "I won't suggest anything about "+strings.ToLower(x.Label)+".")
			}
		}
		if hits := r.c.topics.find(tokenize(rest)); len(hits) > 0 {
			id := hits[0].ids[0]
			return set(ControlExcludeTopic, id, "I won't suggest anything about "+r.midSentence(id)+".")
		}
		if ws := contentStems(regexp.MustCompile(`(?i)\b(?:me|events?|people|networking|suggestions?|looking|searching|for|matches)\b`).ReplaceAllString(rest, "")); len(ws) > 0 && len(ws) <= 3 {
			what := strings.Join(ws, " ")
			return ConverseResult{Reply: say(v.ack, fmt.Sprintf("I don't have “%s” as a topic, so I can't leave it out everywhere. Nothing has changed. When you tell me about a search, add “no %s” and I'll leave it out of that one.", what, what))}, true
		}
	}
	if in.OpenDraft == nil && !seekRE.MatchString(text) && expandRE.MatchString(text) {
		p := newParse(r.c, text, &Draft{}, time.Time{})
		p.readDistance()
		if p.distance > 0 {
			return set(ControlMaxDistance, strconv.Itoa(p.distance), fmt.Sprintf("I'll look up to %d km away for unexpected ideas. Searches you've confirmed keep their own distance.", p.distance))
		}
	}
	return ConverseResult{}, false
}

// clock24 reads a clock time. A bare evening hour such as "10 to 8" is pm at
// the start of quiet hours and am at the end.
func clock24(h, m, half, other string, start bool) (string, bool) {
	hour, err := strconv.Atoi(h)
	if err != nil || hour > 23 {
		return "", false
	}
	half = strings.ToLower(half)
	if half == "" && hour <= 12 && m == "" {
		if start && hour >= 6 && hour < 12 {
			half = "pm"
		} else if !start {
			half = "am"
		}
	}
	if half == "pm" && hour < 12 {
		hour += 12
	}
	if half == "am" && hour == 12 {
		hour = 0
	}
	if m == "" {
		m = "00"
	}
	if m > "59" {
		return "", false
	}
	return fmt.Sprintf("%02d:%s", hour, m), true
}

func (r *Rules) reminder(in ConverseInput, text string, v opener, now time.Time) ConverseResult {
	loc := remindRE.FindStringIndex(text)
	rest := strings.TrimSpace(text[loc[1]:])
	if i := strings.IndexAny(rest, ".!?"); i > 0 {
		rest = rest[:i]
	}
	due, used, ok := reminderTime(rest, now)
	body := strings.Trim(strings.TrimSpace(strings.Replace(rest, used, "", 1)), " ,.!?")
	body = strings.TrimSpace(regexp.MustCompile(`(?i)^(?:to|about|that)\s+`).ReplaceAllString(body, ""))
	if body == "" || strings.EqualFold(body, "this") {
		body = "Come back to this"
		if d, ok := r.discoveryFor(in, text); ok {
			body = "Come back to " + d.Person
		}
	}
	body = cut(capitalise(body), 300)
	if !ok {
		out := ConverseResult{Reply: say(v.ack, "When should I remind you?")}
		what := strings.ToLower(body[:1]) + body[1:]
		for _, w := range []string{"tomorrow", "in one week", "in one month"} {
			out.Suggestions = append(out.Suggestions, Choice{capitalise(w), "Remind me to " + what + " " + w})
		}
		return out
	}
	return ConverseResult{
		Reply:     say(v.ack, fmt.Sprintf("I'll remind you on %s: “%s”.", due.Format("Monday 2 January at 15:04"), body)),
		Proposals: []Proposal{{Kind: ProposeReminder, ReminderBody: body, DueAt: due.UTC()}},
	}
}

var (
	reminderInRE   = regexp.MustCompile(`(?i)\bin (an?|\d+|one|two|three|four|five|six|a couple of|a few) (minute|hour|day|week|month|year)s?\b`)
	reminderDayRE  = regexp.MustCompile(`(?i)\b(?:(?:on|next|this) )*(tonight|today|tomorrow|monday|tuesday|wednesday|thursday|friday|saturday|sunday)\b`)
	reminderNextRE = regexp.MustCompile(`(?i)\bnext (week|month|year)\b`)
	reminderDateRE = regexp.MustCompile(`(?i)\b(?:on )?(?:the )?(?:(\d{1,2})(?:st|nd|rd|th)? (?:of )?(january|february|march|april|may|june|july|august|september|october|november|december)|(january|february|march|april|may|june|july|august|september|october|november|december) (\d{1,2})(?:st|nd|rd|th)?)\b`)
	reminderAtRE   = regexp.MustCompile(`(?i)\bat (\d{1,2})(?::(\d{2}))?\s*(am|pm)?\b`)
)

// reminderTime finds one future moment and the words that named it. The default
// time of day is 09:00 where the member lives.
func reminderTime(s string, now time.Time) (time.Time, string, bool) {
	if now.IsZero() {
		return time.Time{}, "", false
	}
	hour, minute, at := 9, 0, ""
	if m := reminderAtRE.FindStringSubmatch(s); m != nil {
		h, _ := strconv.Atoi(m[1])
		if strings.EqualFold(m[3], "pm") && h < 12 || m[3] == "" && m[2] == "" && h >= 1 && h <= 7 {
			h += 12
		}
		if strings.EqualFold(m[3], "am") && h == 12 {
			h = 0
		}
		mi, _ := strconv.Atoi("0" + m[2])
		if h < 24 && mi < 60 {
			hour, minute, at = h, mi, m[0]
		}
	}
	day := func(d time.Time) time.Time {
		return time.Date(d.Year(), d.Month(), d.Day(), hour, minute, 0, 0, d.Location())
	}
	var due time.Time
	used := ""
	if m := reminderInRE.FindStringSubmatch(s); m != nil {
		n, ok := numberWords[strings.ToLower(m[1])]
		if !ok {
			n, _ = strconv.Atoi(m[1])
		}
		if strings.HasPrefix(strings.ToLower(m[1]), "a couple") {
			n = 2
		} else if strings.HasPrefix(strings.ToLower(m[1]), "a few") {
			n = 3
		}
		used = m[0]
		if n > 1000 {
			return time.Time{}, "", false
		}
		switch strings.ToLower(m[2]) {
		case "minute":
			due = now.Add(time.Duration(n) * time.Minute)
		case "hour":
			due = now.Add(time.Duration(n) * time.Hour)
		case "day":
			due = day(now.AddDate(0, 0, n))
		case "week":
			due = day(now.AddDate(0, 0, 7*n))
		case "month":
			due = day(now.AddDate(0, n, 0))
		case "year":
			due = day(now.AddDate(n, 0, 0))
		}
	} else if m := reminderDateRE.FindStringSubmatch(s); m != nil {
		d, mon := m[1], m[2]
		if d == "" {
			d, mon = m[4], m[3]
		}
		dn, _ := strconv.Atoi(d)
		due = time.Date(now.Year(), months[strings.ToLower(mon)], dn, hour, minute, 0, 0, now.Location())
		if due.Day() != dn {
			return time.Time{}, "", false // 31 February
		}
		if !due.After(now) {
			due = due.AddDate(1, 0, 0)
		}
		used = m[0]
	} else if m := reminderNextRE.FindStringSubmatch(s); m != nil {
		used = m[0]
		switch strings.ToLower(m[1]) {
		case "week":
			due = day(now.AddDate(0, 0, 7))
		case "month":
			due = day(now.AddDate(0, 1, 0))
		case "year":
			due = day(now.AddDate(1, 0, 0))
		}
	} else if m := reminderDayRE.FindStringSubmatch(s); m != nil {
		used = m[0]
		switch w := strings.ToLower(m[1]); w {
		case "tonight":
			if at == "" {
				hour = 19
			}
			due = day(now)
		case "today":
			due = day(now)
			if at == "" {
				due = now.Add(3 * time.Hour)
			}
		case "tomorrow":
			due = day(now.AddDate(0, 0, 1))
		default:
			ahead := (int(weekdayOf[w]) - int(now.Weekday()) + 7) % 7
			if ahead == 0 {
				ahead = 7
			}
			due = day(now.AddDate(0, 0, ahead))
		}
	} else if at != "" {
		due = day(now)
		if !due.After(now) {
			due = due.AddDate(0, 0, 1)
		}
		return due, at, true
	} else {
		return time.Time{}, "", false
	}
	if !due.After(now) || due.After(now.AddDate(5, 0, 0)) {
		return time.Time{}, "", false
	}
	// Remove "tomorrow at 9" as one piece when the parts touch.
	if at != "" {
		if strings.Contains(s, used+" "+at) {
			used += " " + at
		} else if strings.Contains(s, at+" "+used) {
			used = at + " " + used
		}
	}
	return due, used, true
}
