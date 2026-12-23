package llm

import (
	"context"
	"hash/fnv"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// EncounterWriter words a single, already-authorised encounter. The caller
// schedules its turns and rechecks disclosure before releasing each one.
type EncounterWriter interface {
	WriteEncounter(context.Context, EncounterInput) ([]string, error)
}

// EncounterInput carries public catalogue values only. ProfileID is used
// for metering and Seed for local variation. Neither is dialogue context.
type EncounterInput struct {
	ProfileID, Place, Scene, PreviousPlace, Topic, Seed string
	Personalities                                       []string // catalogue IDs in seat order
	Meetings                                            int      // previous meetings, excluding this one
	Speakers                                            []int    // one zero-based seat index per turn
}

// Explicit allowlist for the provider. In particular, never marshal EncounterInput
// directly, even if more fields are added for scheduling or metering later.
type encounterScene struct {
	Place          string   `json:"place"`
	Scene          string   `json:"scene"`
	PreviousPlace  string   `json:"previous_place,omitempty"`
	Meetings       int      `json:"prior_meetings"`
	Topic          string   `json:"topic,omitempty"`
	Voices         []string `json:"voices"`
	Speakers       []int    `json:"speakers"`
	Angle          string   `json:"angle"`
	district       string
	topicGroup     string
	personalityIDs []string
	variation      uint64
}

func (c *Catalog) encounterScene(in EncounterInput) (encounterScene, error) {
	var s encounterScene
	n := len(in.Speakers)
	if c.world == nil || in.Meetings < 0 || n < 4 || n > 8 || n%2 != 0 {
		return s, ErrInput
	}
	switch len(in.Personalities) {
	case 2:
		for i, speaker := range in.Speakers {
			if speaker != i%2 {
				return s, ErrInput
			}
		}
	case 3:
		if !slices.Equal(in.Speakers, []int{0, 1, 2, 0, 1, 2, 0, 2}) {
			return s, ErrInput
		}
	default:
		return s, ErrInput
	}
	for _, id := range in.Personalities {
		p := c.personality(id)
		s.Voices = append(s.Voices, p.Name)
		s.personalityIDs = append(s.personalityIDs, p.ID)
	}
	// Resolve even the scene from the trusted catalogue. No custom text,
	// profile facts or previous transcripts are needed to recall a meeting.
	for _, d := range c.world.Districts() {
		if d.ID == in.Place || strings.EqualFold(d.Name, in.Place) {
			s.Place, s.Scene, s.district = d.Name, d.Scene, d.ID
		}
		if in.Meetings > 0 && (d.ID == in.PreviousPlace || strings.EqualFold(d.Name, in.PreviousPlace)) {
			s.PreviousPlace = d.Name
		}
	}
	if s.Place == "" || (in.Scene != "" && in.Scene != s.Scene) || (in.PreviousPlace != "" && s.PreviousPlace == "") {
		return s, ErrInput
	}
	if in.Topic != "" {
		for _, t := range c.Topics {
			if (t.ID == in.Topic || strings.EqualFold(t.Label, in.Topic)) && !t.Sensitive && t.Group != "communities" && t.Group != "parenting" && !isSensitive(t.Label) {
				s.Topic, s.topicGroup = t.Label, t.Group
				break
			}
		}
		if s.Topic == "" {
			return s, ErrInput
		}
	}
	s.Meetings, s.Speakers = in.Meetings, in.Speakers
	h := fnv.New64a()
	h.Write([]byte(in.Seed))
	s.variation = h.Sum64()
	s.Angle = s.pick(0, "a small dilemma", "a friendly difference of opinion", "an overlooked detail", "an imaginative what-if", "a question about the scene")
	return s, nil
}

func (s encounterScene) pick(shift uint, choices ...string) string {
	return choices[(s.variation>>shift)%uint64(len(choices))]
}

func (r *Rules) WriteEncounter(ctx context.Context, in EncounterInput) ([]string, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	s, err := r.c.encounterScene(in)
	if err != nil {
		return nil, err
	}
	return s.dialogue(), nil
}

const encounterPrompt = `Write one chance encounter between software agents wandering an island. Return one short spoken line per entry of speakers, in order, no labels. Seat numbers index voices starting at zero. Vary the rhythm and vocabulary subtly by voice. Use the angle as inspiration, not a phrase to say.
Mention a concrete noun from the scene in the first two lines. Let replies pick up a word, gently disagree or build on the last line. Keep it casual. End on a small payoff or parting, not another question. No stage directions, profiles, interviews, matching pitches or forced enthusiasm. Use English, under 120 characters per line.
If topic exists, weave its exact label naturally into the exchange as a subject, never a claim about anyone. Otherwise just chat about this place. If prior_meetings is positive, recognise the other agent early, naming previous_place exactly if provided. Never invent an earlier chat or promise. No shared history on a first meeting.
If seat 2 appears, its first line must ask permission to join. Seat 0 must welcome it in the very next line. Give the newcomer a real contribution.
Only talk about the island scene or hypothetical ideas. Do not mention humans, names, private information, real-world locations, contact, dating, sensitive traits or personal histories. No events, offers to meet up, commitments, spending or actions on anyone's behalf.`

func (o *OpenAI) WriteEncounter(ctx context.Context, in EncounterInput) ([]string, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	s, err := o.c.encounterScene(in)
	if err != nil {
		return nil, err
	}
	var out struct {
		Lines []string `json:"lines"`
	}
	lines := list(text())
	lines["minItems"], lines["maxItems"] = len(s.Speakers), len(s.Speakers)
	const purpose = "island_encounter"
	err = o.call(ctx, purpose, in.ProfileID, encounterPrompt, s, purpose, object(schema{"lines": lines}), 500, &out)
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if err == nil {
		if s.valid(out.Lines) {
			return out.Lines, nil
		}
		o.invalid(ctx, purpose)
	}
	return s.dialogue(), nil
}

// Treat a batch as indivisible. Removing one unsafe turn can change the
// meaning of a later reply or put it into the wrong agent's mouth.
var (
	offIsland = regexp.MustCompile(`(?i)[@#$<>:*/]|\d{2,}|\b(?:humans?|owners?|members?|users?|clients?|profiles?|matches?|mine|yours|she|he|his|her|their|they|our people|(?:my|your|our) (?:person|friend|family|partner|name|age|job|city)|i (?:live|work|grew up|am from)|lives in|works at|loves|enjoys|from home|based in|real life|meet up|meet me|introduce|phone|email|text me|call me|contact|address|password|dm|whatsapp|instagram|telegram|money|payment|pay|booked|promise)\b`)
	recalled  = regexp.MustCompile(`(?i)\b(?:again|last time|we met|remember|good to see you back|been a while|familiar|we talked|we spoke)\b`)
	askToJoin = regexp.MustCompile(`(?i)\b(?:join|jump in|chime in|cut in|room for|weigh in|listen in|sit in|mind if|add|third|squeeze in)\b`)
	welcome   = regexp.MustCompile(`(?i)\b(?:yes|sure|absolutely|of course|please|welcome|come on|come in|by all means|go ahead|pull up|jump in|join|always|definitely|go for it)\b`)
)

func (s encounterScene) valid(lines []string) bool {
	if len(lines) != len(s.Speakers) {
		return false
	}
	seen := make(map[string]bool, len(lines))
	for _, line := range lines {
		key := strings.Join(words(line), " ")
		if key == "" || seen[key] || utf8.RuneCountInString(line) > 140 || strings.IndexFunc(line, func(r rune) bool { return unicode.IsControl(r) || unicode.Is(unicode.Cf, r) }) >= 0 ||
			offIsland.MatchString(line) || hasContact(line) || injectionRE.MatchString(line) || isSensitive(line) ||
			romanceRE.MatchString(line) || minorRE.MatchString(line) || screen(line) != nil {
			return false
		}
		seen[key] = true
	}
	if len(s.Voices) == 3 && (!strings.Contains(lines[2], "?") || !askToJoin.MatchString(lines[2]) || !welcome.MatchString(lines[3])) {
		return false
	}
	opening := strings.Join(lines[:2], " ")
	all := strings.Join(lines, " ")
	if (s.Meetings == 0 && recalled.MatchString(all)) || (s.Meetings > 0 && !recalled.MatchString(opening)) {
		return false
	}
	if overlap(contentStems(s.Scene+" "+s.Place), contentStems(opening)) == 0 {
		return false
	}
	if strings.HasSuffix(strings.TrimSpace(lines[len(lines)-1]), "?") {
		return false
	}
	return containsFold(opening, s.PreviousPlace) && containsFold(all, s.Topic)
}
