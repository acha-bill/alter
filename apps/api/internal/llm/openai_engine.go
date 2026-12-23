package llm

import (
	"context"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Each method reads the request with the rules engine first. Refusals, tapped
// answers and plain commands never reach the provider. What the provider returns
// is checked against the request, and anything doubtful is replaced whole by
// the rules result.

type modelTerm struct {
	Label string  `json:"label"`
	Topic *string `json:"topic"`
}

type modelDraft struct {
	Understood    bool        `json:"understood"`
	Category      *string     `json:"category"`
	Objective     *string     `json:"objective"`
	Mode          *string     `json:"mode"`
	GroupSize     *int        `json:"group_size"`
	Topics        []string    `json:"topics"`
	Level         *string     `json:"level"`
	RemoteOK      *bool       `json:"remote_ok"`
	MaxDistanceKM *int        `json:"max_distance_km"`
	Availability  []string    `json:"availability"`
	Requirements  []modelTerm `json:"requirements"`
	Preferences   []modelTerm `json:"preferences"`
	Exclusions    []modelTerm `json:"exclusions"`
	Recurrence    *string     `json:"recurrence"`
	Question      *Question   `json:"question"`
}

// ParseIntention implements Engine.
func (o *OpenAI) ParseIntention(ctx context.Context, in ParseInput) (ParseResult, error) {
	base, err := o.rules.ParseIntention(ctx, in)
	if err != nil || base.Refusal != "" || base.settled {
		return base, err
	}
	text, _ := dropInjection(scrubContact(cleanText(in.Text, MaxParseText)))
	if text == "" {
		return base, nil
	}
	now := in.Now
	if !now.IsZero() {
		now = now.In(in.Member.location())
	}
	if in.Prior != nil {
		if _, tapped := o.rules.tapped(text, cloneDraft(*in.Prior), o.rules.next(*in.Prior)); tapped {
			return base, nil
		}
	}
	if d, rest := o.c.place(text); d != nil && rest != "" && slices.Contains(d.Categories, base.Draft.Category) {
		text = rest // the place chose where to look and is not part of the wish
	}
	type option struct {
		ID    string `json:"id"`
		Label string `json:"label"`
		About string `json:"about"`
	}
	data := struct {
		Text      string   `json:"text"`
		Draft     *Draft   `json:"draft"`
		Today     string   `json:"today,omitempty"`
		Area      string   `json:"area,omitempty"`
		Languages []string `json:"languages,omitempty"`
		Options   []option `json:"categories"`
		TopicIDs  []string `json:"topic_ids"`
	}{Text: text, Draft: in.Prior, Area: cut(in.Member.AreaLabel, 80), Languages: firstN(in.Member.Languages, 8)}
	if !now.IsZero() {
		data.Today = now.Format("Monday 2006-01-02")
	}
	for _, x := range o.c.Categories {
		data.Options = append(data.Options, option{x.ID, x.Label, x.Description})
	}
	for _, t := range o.c.Topics {
		data.TopicIDs = append(data.TopicIDs, t.ID)
	}
	var m modelDraft
	if err := o.call(ctx, "parse_intention", in.ProfileID, parsePrompt, data, "intention_draft", parseSchema(o.c), 1200, &m); err != nil {
		return o.orRules(ctx, base)
	}
	out, ok := o.mergeParse(text, in.Prior, base, m, now)
	if !ok {
		o.invalid(ctx, "parse_intention")
		return base, nil
	}
	return out, nil
}

func (o *OpenAI) orRules(ctx context.Context, base ParseResult) (ParseResult, error) {
	if err := ctx.Err(); err != nil {
		return ParseResult{}, err
	}
	return base, nil
}

// grounded reports whether most of a phrase's meaningful words were actually
// written by the member.
func (c *Catalog) grounded(phrase, source string, share float64) bool {
	conceptsOf := func(s string) []string {
		ts := tokenize(folds.Replace(s))
		c.repairSpelling(ts)
		var out []string
		for _, t := range ts {
			if !t.boundary() && !stopWords[t.w] {
				out = append(out, t.stem)
			}
		}
		for _, h := range c.topics.find(ts) {
			out = append(out, h.ids[0])
		}
		return out
	}
	want := contentStems(phrase)
	if len(want) == 0 {
		return true
	}
	have := conceptsOf(source)
	n := 0
	for _, w := range want {
		if slices.ContainsFunc(have, func(h string) bool { return sameRoot(w, h) }) {
			n++
		}
	}
	return float64(n) >= share*float64(len(want))
}

// sameRoot accepts "practise" and "practising" but not "Sunday" and "Saturday".
func sameRoot(a, b string) bool {
	if a == b {
		return true
	}
	n := min(len(a), len(b))
	return n >= 5 && a[:n-1] == b[:n-1] || n == 4 && a[:4] == b[:4] && max(len(a), len(b)) <= 7
}

func (o *OpenAI) mergeParse(text string, prior *Draft, base ParseResult, m modelDraft, now time.Time) (ParseResult, bool) {
	if !m.Understood {
		return base, true
	}
	source := text
	keep := Draft{}
	if prior != nil {
		keep = *prior
		source += " " + prior.Objective + " " + prior.Description
	}
	str := func(p *string) string {
		if p == nil {
			return ""
		}
		return *p
	}
	d := cloneDraft(base.Draft) // what the words plainly say always stands
	evidence := newParse(o.c, text, prior, now)
	evidence.read()

	if cat := str(m.Category); cat != "" && cat != d.Category {
		x := o.c.catByID[cat]
		switch {
		case x == nil:
			return ParseResult{}, false
		case x.Sensitive && !evidence.romance && keep.Category != cat:
			// Romance is asked about, never assumed.
			return base, true
		case evidence.perhapsRo && !evidence.romance && d.Category == "":
			return base, true
		case d.Category == "":
			d.Category = cat
		}
	}
	if d.Category == "" {
		return base, true
	}
	if s := str(m.Objective); s != "" && (d.Objective == "" || !base.Understood || prior == nil) {
		s = scrubContact(cleanText(s, maxObjective))
		if s != "" && screen(s) == nil && !injectionRE.MatchString(s) && o.c.grounded(s, source+" "+o.c.categoryLabel(d.Category), 0.7) {
			d.Objective = capitalise(strings.TrimRight(s, "."))
		}
	}
	if d.Objective == "" {
		d.Objective = o.rules.objectiveFor(d)
	}
	if len(d.Topics) == 0 {
		for _, t := range m.Topics {
			if s := slug(t); s != "" && o.c.grounded(o.c.topicLabel(s), source, 0.5) {
				d.Topics = append(d.Topics, s)
			}
		}
	}
	if d.Level == "" && evidence.selfLevel == "" {
		if lv := str(m.Level); lv == "any" || lv != "" && len(contentStems(text)) > 0 && levelInText(text) {
			d.Level = lv
		}
	}
	if d.MaxDistanceKM == nil && m.MaxDistanceKM != nil && !evidence.distAsk && strings.ContainsAny(text, "0123456789") {
		d.MaxDistanceKM = m.MaxDistanceKM
	}
	if d.Availability == nil && len(m.Availability) > 0 {
		d.Availability = m.Availability
	}
	if d.Mode == "" {
		d.Mode = str(m.Mode)
	}
	if d.GroupSize == nil && m.GroupSize != nil && d.Mode == "group" && !evidence.groupAsk && strings.ContainsAny(text, "0123456789") {
		d.GroupSize = m.GroupSize
	}
	if d.RemoteOK == nil && m.RemoteOK != nil && *m.RemoteOK {
		d.RemoteOK = m.RemoteOK
	}
	if d.Recurrence == "" {
		d.Recurrence = str(m.Recurrence)
	}
	terms := func(dst []Term, in []modelTerm) []Term {
		for _, t := range in {
			if t.Label == "" || !o.c.grounded(t.Label, source, 0.7) || screen("no "+t.Label) != nil || screen(t.Label) != nil {
				continue
			}
			// The rules engine may hold the same condition in other words.
			if slices.ContainsFunc(slices.Concat(d.Requirements, d.Preferences, d.Exclusions), func(x Term) bool {
				return overlap(contentStems(t.Label), contentStems(x.Label)) >= 0.5
			}) {
				continue
			}
			dst = mergeTerms(dst, []Term{{Label: capitalise(t.Label), Topic: t.Topic}})
		}
		return dst
	}
	// Exclusions first: a condition the model filed twice must stay excluded.
	d.Exclusions = terms(d.Exclusions, m.Exclusions)
	d.Requirements = terms(d.Requirements, m.Requirements)
	d.Preferences = terms(d.Preferences, m.Preferences)
	if d.Description == "" {
		d.Description = sentence(text)
	}
	d = o.c.cleanDraft(d, now)
	if d.Category == "" || d.Objective == "" {
		return ParseResult{}, false
	}

	out := ParseResult{Draft: d, Understood: true}
	switch {
	case base.Understood && base.Question != nil:
		// Reviewed wording, unless the model already filled the gap.
		out.Question = base.Question
		if q := o.rules.next(d); q == nil || q.Field != base.Question.Field {
			if next := o.rules.next(base.Draft); next != nil && next.Field == base.Question.Field {
				out.Question = q
			}
		}
	case !base.Understood:
		if q, ok := cleanQuestion(m.Question); ok {
			out.Question = q
		} else {
			out.Question = o.rules.next(d)
		}
	}
	return out, true
}

func cleanQuestion(q *Question) (*Question, bool) {
	if q == nil || !slices.Contains(questionFields, q.Field) || len(q.Choices) < 2 || len(q.Choices) > maxChoices {
		return nil, false
	}
	t := cleanText(q.Text, 200)
	if !strings.HasSuffix(t, "?") || !safeText(t) {
		return nil, false
	}
	out := &Question{Field: q.Field, Text: t}
	for _, c := range q.Choices {
		l, v := cleanText(c.Label, 60), cleanText(c.Value, 120)
		if l == "" || v == "" || !safeText(l) || !safeText(v) {
			return nil, false
		}
		out.Choices = append(out.Choices, Choice{l, v})
	}
	return out, true
}

func safeText(s string) bool {
	return !hasContact(s) && !strings.ContainsAny(s, "<>{}`") && screen(s) == nil && !injectionRE.MatchString(s)
}

type modelProposal struct {
	Kind           string  `json:"kind"`
	Ref            *string `json:"ref"`
	MemoryCategory *string `json:"memory_category"`
	Text           *string `json:"text"`
	Certainty      *string `json:"certainty"`
	Control        *string `json:"control"`
	Value          *string `json:"value"`
	Due            *string `json:"due"`
}

type modelReply struct {
	Reply       string          `json:"reply"`
	Suggestions []Choice        `json:"suggestions"`
	Proposals   []modelProposal `json:"proposals"`
}

type refItem struct {
	Ref       string `json:"ref"`
	Text      string `json:"text"`
	Category  string `json:"category,omitempty"`
	Certainty string `json:"certainty,omitempty"`
	Status    string `json:"status,omitempty"`
}

// Converse implements Engine.
func (o *OpenAI) Converse(ctx context.Context, in ConverseInput) (ConverseResult, error) {
	base, err := o.rules.Converse(ctx, in)
	if err != nil || base.Refusal != "" || base.settled {
		return base, err
	}
	text, _ := dropInjection(cleanText(in.Message, MaxText))
	if text == "" || len(in.Message) > 0 && noRememberRE.MatchString(text) && len(base.Proposals) == 0 {
		return base, nil
	}
	for _, p := range base.Proposals {
		switch p.Kind {
		case ProposeRemember:
			// Retain the polarity and visibility of a clear dislike even
			// when the same message also mentions a positive interest.
			if p.PrivatePreference {
				return base, nil
			}
		case ProposeDraftIntention:
			return o.converseDraft(ctx, in, text, base)
		default:
			// A plain command. The rules read it and nothing is gained by asking.
			return base, nil
		}
	}

	data := struct {
		Message     string              `json:"message"`
		AgentName   string              `json:"agent_name"`
		HumanName   string              `json:"human_name"`
		Voice       string              `json:"voice"`
		VoiceAvoid  string              `json:"voice_avoid"`
		Now         string              `json:"now,omitempty"`
		Paused      bool                `json:"paused"`
		MayRemember bool                `json:"may_remember"`
		Window      []Turn              `json:"window"`
		Memories    []refItem           `json:"memories"`
		Intentions  []refItem           `json:"intentions"`
		Discoveries []refItem           `json:"discoveries"`
		Categories  []string            `json:"category_ids"`
		Island      map[string][]string `json:"island,omitempty"`
	}{Message: text, AgentName: cut(in.Persona.AgentName, 24), HumanName: cut(in.Member.FirstName, 40), Paused: in.Paused, MayRemember: !in.NoRemember}
	pers := o.c.personality(in.Persona.PersonalityID)
	data.Voice, data.VoiceAvoid = pers.Voice, pers.VoiceAvoid
	if !in.Now.IsZero() {
		data.Now = in.Now.In(in.Member.location()).Format(time.RFC3339)
	}
	for _, t := range lastN(in.Window, 12) {
		data.Window = append(data.Window, Turn{oneOf(t.Role, "human", "agent"), cleanText(t.Body, 600)})
	}
	// Real ids stay here. The model only ever sees short refs.
	refs := map[string]string{}
	for i, m := range firstN(in.Memories, 40) {
		r := "m" + strconv.Itoa(i+1)
		refs[r] = m.ID
		data.Memories = append(data.Memories, refItem{Ref: r, Text: cleanText(m.Body, maxMemoryBody), Category: m.Category, Certainty: m.Certainty})
	}
	for i, x := range firstN(in.Intentions, 15) {
		r := "i" + strconv.Itoa(i+1)
		refs[r] = x.ID
		data.Intentions = append(data.Intentions, refItem{Ref: r, Text: cleanText(intentionLine(x), 400), Category: x.Category, Status: x.Status})
	}
	for i, x := range firstN(in.Discoveries, 10) {
		r := "d" + strconv.Itoa(i+1)
		refs[r] = x.ID
		data.Discoveries = append(data.Discoveries, refItem{Ref: r, Text: cleanText(x.Person, 40), Category: x.Category, Status: x.Status})
	}
	for _, x := range o.c.Categories {
		data.Categories = append(data.Categories, x.ID)
	}
	// Supply the public map only for free-form questions about it. The direct
	// guide handles ordinary directions locally without a model request.
	if o.c.world != nil && islandRE.MatchString(text) {
		data.Island = make(map[string][]string)
		for _, d := range o.c.world.Districts() {
			data.Island[d.Neighbourhood] = append(data.Island[d.Neighbourhood], d.Name)
		}
	}
	var m modelReply
	if err := o.call(ctx, "converse", in.ProfileID, conversePrompt, data, "agent_reply", converseSchema(), 900, &m); err != nil {
		if ctx.Err() != nil {
			return ConverseResult{}, ctx.Err()
		}
		return base, nil
	}
	seen := text + " " + data.HumanName + " " + data.AgentName
	for _, xs := range [][]refItem{data.Memories, data.Intentions, data.Discoveries} {
		for _, x := range xs {
			seen += " " + x.Text
		}
	}
	for _, t := range data.Window {
		seen += " " + t.Body
	}
	out, ok := o.checkReply(in, text, seen, base, m, refs)
	if !ok {
		o.invalid(ctx, "converse")
		return base, nil
	}
	return out, nil
}

func (o *OpenAI) converseDraft(ctx context.Context, in ConverseInput, text string, base ConverseResult) (ConverseResult, error) {
	p, err := o.ParseIntention(ctx, ParseInput{ProfileID: in.ProfileID, Text: cut(editText(text), MaxParseText), Prior: in.OpenDraft, Member: in.Member, Now: in.Now})
	if err != nil {
		return ConverseResult{}, err
	}
	if p.Refusal != "" || !p.Understood {
		return base, nil
	}
	return o.rules.draftReply(in.Persona.PersonalityID, p, voiceOf(in.Persona.PersonalityID)), nil
}

func lastN(xs []Turn, n int) []Turn { return xs[max(0, len(xs)-n):] }

var (
	falseActRE = regexp.MustCompile(`(?i)\b(?:i|we)(?:'?ve| have|'?ll| will|'?m| am)?\s+(?:just |already |also )?(?:found|met|talked|spoke|spoken|booked|paid|bought|reserved|messaged|emailed|called|contacted|introduced|introducing|arranged|scheduled|matched|sent|asked (?:him|her|them|their))\b|\b(?:wants to meet you|likes you|is waiting for you|said yes|has accepted|perfect match|guarantee\w*|soulmate)\b`)
	humanRE    = regexp.MustCompile(`(?i)\bi(?:'?m| am) (?:actually )?(?:a |an )?(?:real |actual )?(?:human|person)\b`)
	digitsRE   = regexp.MustCompile(`\d+`)
	pressureRE = regexp.MustCompile(`(?i)\b(?:hurry|last chance|don'?t miss|before it'?s too late|i(?:'?ll| will) be (?:sad|lonely|hurt)|i miss(?:ed)? you|upgrade to premium|act now|limited time)\b`)
)

// checkReply validates a reply and every proposal in it. One bad proposal
// rejects the whole result, because the reply may talk about it.
func (o *OpenAI) checkReply(in ConverseInput, text, seen string, base ConverseResult, m modelReply, refs map[string]string) (ConverseResult, bool) {
	reply := strings.TrimSpace(m.Reply)
	if reply == "" || len(reply) > maxReply || !safeText(reply) || falseActRE.MatchString(reply) || humanRE.MatchString(reply) || pressureRE.MatchString(reply) {
		return ConverseResult{}, false
	}
	for _, n := range digitsRE.FindAllString(reply, -1) {
		if !strings.Contains(seen, n) {
			return ConverseResult{}, false
		}
	}
	out := ConverseResult{Reply: cleanText(reply, maxReply)}
	for _, c := range m.Suggestions {
		l, v := cleanText(c.Label, 60), cleanText(c.Value, 200)
		if l == "" || v == "" || !safeText(l) || !safeText(v) {
			return ConverseResult{}, false
		}
		if len(out.Suggestions) < 3 {
			out.Suggestions = append(out.Suggestions, Choice{l, v})
		}
	}
	if len(m.Proposals) > 4 {
		return ConverseResult{}, false
	}
	for _, mp := range m.Proposals {
		p, ok := o.checkProposal(in, text, mp, refs)
		if !ok {
			return ConverseResult{}, false
		}
		out.Proposals = append(out.Proposals, p)
	}
	// Facts the member stated plainly are kept even if the model missed them.
	for _, b := range base.Proposals {
		if b.Kind == ProposeRemember && !slices.ContainsFunc(out.Proposals, func(p Proposal) bool { return p.Kind == ProposeRemember }) {
			out.Proposals = append(out.Proposals, b)
		}
	}
	return out, true
}

var questionMark = regexp.MustCompile(`\?\s*$`)

func (o *OpenAI) checkProposal(in ConverseInput, text string, m modelProposal, refs map[string]string) (Proposal, bool) {
	val := func(p *string, limit int) string {
		if p == nil {
			return ""
		}
		return cleanText(*p, limit)
	}
	ref := func(prefix string) (string, bool) {
		r := val(m.Ref, 8)
		id, ok := refs[r]
		return id, ok && strings.HasPrefix(r, prefix)
	}
	// The rules found no command in the message, so every change needs a yes.
	p := Proposal{Kind: ProposalKind(m.Kind), NeedsConfirmation: true}
	body := val(m.Text, maxMemoryBody)
	switch p.Kind {
	case ProposeRemember, ProposeCorrectMemory:
		if in.NoRemember || body == "" || !safeText(body) || questionMark.MatchString(text) && p.Kind == ProposeRemember {
			return p, false
		}
		p.MemoryCategory = oneOf(val(m.MemoryCategory, 20), memoryCategories...)
		if p.MemoryCategory == "" || !o.c.grounded(body, text, 0.6) {
			return p, false // the note says more than the human did
		}
		p.MemoryBody = strings.TrimRight(body, ".")
		p.Sensitive = isSensitive(body) || isSensitive(text)
		p.Certainty = "inferred"
		if val(m.Certainty, 10) == "confirmed" && o.c.grounded(body, text, 1) && !hedgeRE.MatchString(text) {
			p.Certainty = "confirmed"
		}
		if p.Kind == ProposeCorrectMemory {
			id, ok := ref("m")
			p.MemoryID = id
			return p, ok
		}
		p.NeedsConfirmation = p.Certainty != "confirmed"
		key := strings.Join(firstN(contentStems(body), 4), "_")
		if hits := o.c.topics.find(tokenize(body)); len(hits) > 0 {
			key = hits[0].ids[0]
			p.Sensitive = p.Sensitive || o.c.topicByID[key].Sensitive
		}
		p.MemoryKey = p.MemoryCategory + "." + key
		return p, key != ""
	case ProposeForgetMemory:
		id, ok := ref("m")
		p.MemoryID = id
		return p, ok
	case ProposePause, ProposeResume:
		if m.Ref != nil && *m.Ref != "" {
			id, ok := ref("i")
			p.IntentionID = id
			return p, ok
		}
		return p, true
	case ProposeProgress:
		p.NeedsConfirmation = false
		return p, true
	case ProposeDiscoveryInquiry:
		id, ok := ref("d")
		p.DiscoveryID, p.Question = id, cut(body, maxQuestion)
		return p, ok && strings.HasSuffix(p.Question, "?") && safeText(p.Question)
	case ProposeReminder:
		due, err := time.Parse(time.RFC3339, val(m.Due, 40))
		p.ReminderBody, p.DueAt = cut(body, 300), due.UTC()
		return p, err == nil && p.ReminderBody != "" && safeText(p.ReminderBody) && !in.Now.IsZero() && due.After(in.Now) && due.Before(in.Now.AddDate(5, 0, 0))
	case ProposeSetControl:
		p.Control, p.Value = val(m.Control, 30), val(m.Value, 60)
		return p, o.c.ValidControl(p.Control, p.Value)
	case ProposeDraftIntention:
		if in.OpenDraft != nil && questionMark.MatchString(text) && !editAskRE.MatchString(text) {
			return p, false // a question never edits the open draft
		}
		// The model only points at the wish. The draft comes from the words.
		d, err := o.rules.ParseIntention(context.Background(), ParseInput{Text: cut(text, MaxParseText), Prior: in.OpenDraft, Member: in.Member, Now: in.Now})
		if err != nil || d.Refusal != "" || !d.Understood && (in.OpenDraft != nil || draftIsEmpty(d.Draft)) {
			return p, false
		}
		p.NeedsConfirmation = false // a draft is itself waiting for confirmation
		p.Intention = &d
		return p, true
	}
	return p, false
}

// ValidControl checks a set_control proposal. Callers should use it again on
// anything that comes back from a client. Dating cannot be included this way.
func (c *Catalog) ValidControl(control, value string) bool {
	switch control {
	case ControlAutonomy:
		return oneOf(value, "selective", "balanced", "exploratory") != ""
	case ControlFrequency:
		return oneOf(value, "daily", "weekly", "monthly") != ""
	case ControlMaxDistance:
		n, err := strconv.Atoi(value)
		return err == nil && n >= 1 && n <= maxDistance
	case ControlExcludeTopic, ControlIncludeTopic:
		return c.topicByID[value] != nil
	case ControlExcludeCategory:
		return c.catByID[value] != nil
	case ControlIncludeCategory:
		return c.catByID[value] != nil && !c.catByID[value].Sensitive
	case ControlSerendipity:
		return value == "on" || value == "off"
	case ControlEmail:
		return value == "off"
	case ControlQuietHours:
		return quietValueRE.MatchString(value)
	}
	return false
}

var quietValueRE = regexp.MustCompile(`^(?:[01]\d|2[0-3]):[0-5]\d-(?:[01]\d|2[0-3]):[0-5]\d$`)

// PhraseQuestion implements Engine.
func (o *OpenAI) PhraseQuestion(ctx context.Context, in QuestionInput) (string, error) {
	base, err := o.rules.PhraseQuestion(ctx, in)
	if err != nil {
		return "", err
	}
	request, _ := dropInjection(scrubContact(cleanText(in.Request, 600)))
	if request == "" {
		return base, nil
	}
	data := map[string]string{"request": request, "person": cut(in.Person, 40)}
	var m struct {
		Question string `json:"question"`
	}
	if err := o.call(ctx, "phrase_question", in.ProfileID, questionPrompt, data, "question", questionSchema(), 200, &m); err != nil {
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		return base, nil
	}
	q := cleanText(m.Question, maxQuestion)
	if strings.Count(q, "?") != 1 || !strings.HasSuffix(q, "?") || !safeText(q) || !o.c.grounded(q, request+" "+in.Person, 0.7) {
		o.invalid(ctx, "phrase_question")
		return base, nil
	}
	return q, nil
}

// ExtractAnswer implements Engine.
func (o *OpenAI) ExtractAnswer(ctx context.Context, in AnswerInput) (AnswerResult, error) {
	base, err := o.rules.ExtractAnswer(ctx, in)
	if err != nil || base.Known || len(in.Facts) == 0 {
		return base, err
	}
	question, _ := dropInjection(cleanText(in.Question, 600))
	if question == "" || screen(question) != nil {
		return base, nil
	}
	refs := map[string]string{}
	var facts []refItem
	for i, f := range firstN(in.Facts, 40) {
		r := "f" + strconv.Itoa(i+1)
		refs[r] = f.ID
		facts = append(facts, refItem{Ref: r, Text: cleanText(f.Text, maxMemoryBody), Category: f.Category, Certainty: f.Certainty})
	}
	data := struct {
		Question string    `json:"question"`
		Facts    []refItem `json:"facts"`
	}{question, facts}
	var m struct {
		Answered bool     `json:"answered"`
		FactRefs []string `json:"fact_refs"`
	}
	if err := o.call(ctx, "extract_answer", in.ProfileID, answerPrompt, data, "answer", answerSchema(), 150, &m); err != nil {
		if ctx.Err() != nil {
			return AnswerResult{}, ctx.Err()
		}
		return base, nil
	}
	if !m.Answered {
		return base, nil
	}
	var ids []string
	for _, r := range m.FactRefs {
		id, ok := refs[r]
		if !ok || len(m.FactRefs) > 2 {
			o.invalid(ctx, "extract_answer")
			return base, nil
		}
		ids = append(ids, id)
	}
	return answerFrom(in.Facts, ids), nil
}

// ComposeDiscovery implements Engine.
func (o *OpenAI) ComposeDiscovery(ctx context.Context, in DiscoveryInput) (DiscoveryText, error) {
	base, err := o.rules.ComposeDiscovery(ctx, in)
	if err != nil {
		return base, err
	}
	confirmed, inferred := splitFacts(in)
	mismatches, unknowns := openPoints(in)
	refs := func(prefix string, xs []string) []refItem {
		out := []refItem{}
		for i, x := range xs {
			out = append(out, refItem{Ref: prefix + strconv.Itoa(i+1), Text: x})
		}
		return out
	}
	p := o.c.personality(in.Persona.PersonalityID)
	data := map[string]any{
		"voice": p.Voice, "voice_avoid": p.VoiceAvoid, "agent_name": in.Persona.AgentName, "person": in.Person,
		"asked_for": in.Objective, "unexpected": in.Serendipitous,
		"fit": refs("c", confirmed), "likely": refs("l", inferred), "mismatch": refs("m", mismatches), "unknown": refs("u", unknowns),
	}
	var m struct {
		Headline string          `json:"headline"`
		Lines    []discoveryLine `json:"lines"`
	}
	if err := o.call(ctx, "compose_discovery", in.ProfileID, discoveryPrompt, data, "discovery", discoverySchema(), 700, &m); err != nil {
		if ctx.Err() != nil {
			return DiscoveryText{}, ctx.Err()
		}
		return base, nil
	}
	out, ok := checkDiscovery(in, m.Headline, m.Lines)
	if !ok {
		o.invalid(ctx, "compose_discovery")
		return base, nil
	}
	return out, nil
}

var activityWords = wordSet(`get grab have coffee tea walk lunch dinner breakfast brunch picnic park museum game class workshop play practise practice visit try cook watch
go meet hike run ride swim climb study read write draw paint film music show event session evening morning afternoon weekend outdoors festival market`)

// SuggestActivities implements Engine.
func (o *OpenAI) SuggestActivities(ctx context.Context, in ActivityInput) ([]ActivitySuggestion, error) {
	base, err := o.rules.SuggestActivities(ctx, in)
	if err != nil {
		return nil, err
	}
	sources := map[string]string{}
	facts := []refItem{}
	for i, f := range firstN(in.Facts, 20) {
		r := "f" + strconv.Itoa(i+1)
		sources[r] = cleanText(f.Text, 200)
		facts = append(facts, refItem{Ref: r, Text: sources[r], Certainty: f.Certainty})
	}
	for i, t := range firstN(in.Topics, 10) {
		r := "t" + strconv.Itoa(i+1)
		sources[r] = o.rules.midSentence(t)
		facts = append(facts, refItem{Ref: r, Text: sources[r]})
	}
	times := startTimes(in)
	data := map[string]any{"category": in.Category, "shared": facts}
	var labels []string
	for _, t := range times {
		labels = append(labels, t.In(in.Member.location()).Format("Monday 2 January 15:04"))
	}
	data["times"] = labels
	if in.ChatPermitted && len(in.Chat) > 0 {
		var chat []Turn
		var said strings.Builder
		for _, t := range lastN(in.Chat, 20) {
			body, _ := dropInjection(scrubContact(cleanText(t.Body, 400)))
			chat = append(chat, Turn{oneOf(t.Role, "me", "them"), body})
			said.WriteString(body + " ")
		}
		data["chat"] = chat
		sources["chat"] = said.String()
	}
	if len(sources) == 0 {
		return base, nil
	}
	var m struct {
		Items []struct {
			Title      string   `json:"title"`
			Sources    []string `json:"sources"`
			StartIndex *int     `json:"start_index"`
		} `json:"items"`
	}
	if err := o.call(ctx, "suggest_activities", in.ProfileID, activityPrompt, data, "activities", activitySchema(), 400, &m); err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return base, nil
	}
	var out []ActivitySuggestion
	for _, x := range firstN(m.Items, maxActivities) {
		title := strings.TrimRight(cleanText(x.Title, 81), ".")
		if title == "" || len(title) > 80 || strings.ContainsAny(title, "0123456789$£€@") || !safeText(title) || moneyRE.MatchString(title) || len(x.Sources) == 0 {
			continue
		}
		var why []string
		var basis strings.Builder
		ok := true
		for _, s := range x.Sources {
			t, known := sources[s]
			ok = ok && known
			basis.WriteString(t + " ")
			if s == "chat" {
				why = append(why, "it fits what you've talked about")
			} else {
				why = append(why, "you share “"+strings.TrimRight(t, ".")+"”")
			}
		}
		// Every noun has to come from what they share or name a plain activity.
		for _, w := range contentStems(title) {
			ok = ok && (activityWords[w] || o.c.grounded(w, basis.String(), 1))
		}
		if !ok {
			continue
		}
		s := ActivitySuggestion{Title: capitalise(title), Why: sentence("Because " + joinAnd(firstN(why, 2)))}
		if x.StartIndex != nil && *x.StartIndex >= 1 && *x.StartIndex <= len(times) {
			t := times[*x.StartIndex-1]
			s.StartsAt = &t
		}
		out = append(out, s)
	}
	if len(out) == 0 {
		o.invalid(ctx, "suggest_activities")
		return base, nil
	}
	return out, nil
}

var moneyRE = regexp.MustCompile(`(?i)\b(?:pay|buy|send|transfer|wire|deposit|invest|money|cash|gift card|bitcoin|crypto|password|code)\b`)

var _ = []Engine{(*Rules)(nil), (*OpenAI)(nil)}
