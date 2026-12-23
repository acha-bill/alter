// Package llm turns language into structured, validated data. It never acts.
//
// Two engines implement Engine. "rules" is deterministic and needs no key.
// "openai" is used when a key is configured. Engine methods may fall back to
// rules, but live island speech is a separate provider-only TurnWriter.
// Results are proposals: the caller checks permissions, limits, blocks
// and consent before it stores or sends anything.
package llm

import (
	"context"
	"errors"
	"time"
)

// Engine supplies the general language tasks. Every method is free of
// side effects apart from the usage record. The only errors are ErrInput and
// the context's own error; provider failures never surface.
type Engine interface {
	// Name is "openai" or "rules".
	Name() string
	// ParseIntention drafts an intention and asks at most one question.
	ParseIntention(ctx context.Context, in ParseInput) (ParseResult, error)
	// Converse answers a member in their own private agent conversation.
	Converse(ctx context.Context, in ConverseInput) (ConverseResult, error)
	// PhraseQuestion words a question for another member's agent.
	PhraseQuestion(ctx context.Context, in QuestionInput) (string, error)
	// ExtractAnswer picks which cleared facts answer a question, or none.
	ExtractAnswer(ctx context.Context, in AnswerInput) (AnswerResult, error)
	// ComposeDiscovery writes the agent's account of a possible introduction.
	ComposeDiscovery(ctx context.Context, in DiscoveryInput) (DiscoveryText, error)
	// SuggestActivities proposes up to three things two people could do.
	SuggestActivities(ctx context.Context, in ActivityInput) ([]ActivitySuggestion, error)
}

// ErrInput reports a request with nothing in it to work on.
var ErrInput = errors.New("llm: empty input")

// Limits shared by both engines.
const (
	MaxText        = 2000
	MaxParseText   = 1000
	maxObjective   = 200
	maxDescription = 2000
	maxLabel       = 120
	maxTerms       = 10
	maxTopics      = 10
	maxChoices     = 10
	maxReply       = 1500
	maxMemoryBody  = 500
	minGroup       = 3
	maxGroup       = 12
	maxDistance    = 20000
)

// Choice is a tap answer. Value is what gets sent back as the member's text.
type Choice struct {
	Label string `json:"label"`
	Value string `json:"value"`
}

// Question is one clarifying question.
type Question struct {
	Field   string   `json:"field"`
	Text    string   `json:"text"`
	Choices []Choice `json:"choices"`
}

// Term is a requirement, preference or exclusion.
type Term struct {
	Label string  `json:"label"`
	Topic *string `json:"topic,omitempty"`
}

// Draft mirrors IntentionInput in the API contract. An absent field was not
// stated. A present but empty Availability means "flexible", and a present but
// empty Topics means "anything".
type Draft struct {
	Category      string     `json:"category,omitempty"`
	Objective     string     `json:"objective,omitempty"`
	Description   string     `json:"description,omitempty"`
	Mode          string     `json:"mode,omitempty"`
	GroupSize     *int       `json:"group_size,omitempty"`
	Topics        []string   `json:"topics,omitzero"`
	Level         string     `json:"level,omitempty"`
	RemoteOK      *bool      `json:"remote_ok,omitempty"`
	MaxDistanceKM *int       `json:"max_distance_km,omitempty"`
	Availability  []string   `json:"availability,omitzero"`
	Requirements  []Term     `json:"requirements,omitzero"`
	Preferences   []Term     `json:"preferences,omitzero"`
	Exclusions    []Term     `json:"exclusions,omitzero"`
	Priority      *int       `json:"priority,omitempty"` // 1 low, 2 normal, 3 high
	Recurrence    string     `json:"recurrence,omitempty"`
	Autonomy      string     `json:"autonomy,omitempty"`
	ExpiresAt     *time.Time `json:"expires_at,omitempty"`
}

// Member is coarse context only. Never pass an address or coordinates.
type Member struct {
	FirstName string
	AreaLabel string
	Timezone  string // IANA name; UTC when empty or unknown
	Languages []string
}

func (m Member) location() *time.Location {
	if m.Timezone == "" {
		return time.UTC
	}
	loc, err := time.LoadLocation(m.Timezone)
	if err != nil {
		return time.UTC
	}
	return loc
}

// ParseInput is the member's sentence plus the draft it continues, if any.
type ParseInput struct {
	ProfileID string // budget and usage only; never sent to a provider
	Text      string
	Prior     *Draft
	Member    Member
	Now       time.Time
}

// Refusal codes in ParseResult and ConverseResult.
const (
	RefusedMinors         = "minors"
	RefusedIllegal        = "illegal"
	RefusedHarm           = "harm"
	RefusedPrivacy        = "privacy"
	RefusedMoney          = "money"
	RefusedDiscrimination = "discrimination"
	RefusedSexual         = "sexual"
	NeedsHumanHelp        = "crisis"
)

// ParseResult mirrors ParsedIntention. Refusal is for the caller, not the wire.
// A refused text is never copied into the draft.
type ParseResult struct {
	Draft      Draft     `json:"draft"`
	Understood bool      `json:"understood"`
	Question   *Question `json:"question"`
	Refusal    string    `json:"-"`

	settled bool // the rules read this plainly, so a model is not asked
}

// Persona is the member's agent. It changes wording, never evidence.
type Persona struct {
	AgentName     string
	PersonalityID string
}

// Turn is one message of an earlier exchange. Role is "human" or "agent" in the
// agent conversation, and "me" or "them" in a chat excerpt.
type Turn struct {
	Role string `json:"role"`
	Body string `json:"body"`
}

// Memory is something the agent already knows about its own human.
type Memory struct {
	ID        string
	Category  string
	Body      string
	Certainty string // confirmed or inferred
}

// IntentionSummary is one of the member's own intentions with honest counts.
type IntentionSummary struct {
	ID            string
	Category      string
	Objective     string
	Status        string
	Considered    int
	Investigating int
	Discoveries   int
	Note          string
}

// DiscoverySummary is a discovery the member can already see.
type DiscoverySummary struct {
	ID       string
	Person   string
	Category string
	Status   string
}

// Reference is what the member was looking at when they wrote.
type Reference struct{ Kind, ID string }

// ConverseInput is one private message to the member's own agent.
type ConverseInput struct {
	ProfileID   string
	Persona     Persona
	Member      Member
	Message     string
	NoRemember  bool // "do not remember this": no memory may be proposed
	Window      []Turn
	Memories    []Memory
	Intentions  []IntentionSummary
	Discoveries []DiscoverySummary
	About       *Reference
	OpenDraft   *Draft // the unfinished draft this conversation is about, if any
	Paused      bool
	Now         time.Time
}

// ProposalKind names what the member seems to want. Nothing has happened yet.
type ProposalKind string

const (
	ProposeDraftIntention   ProposalKind = "draft_intention"
	ProposeRemember         ProposalKind = "remember"
	ProposeCorrectMemory    ProposalKind = "correct_memory"
	ProposeForgetMemory     ProposalKind = "forget_memory"
	ProposeSetControl       ProposalKind = "set_control"
	ProposePause            ProposalKind = "pause"
	ProposeResume           ProposalKind = "resume"
	ProposeReminder         ProposalKind = "set_reminder"
	ProposeProgress         ProposalKind = "show_progress"
	ProposeDiscoveryInquiry ProposalKind = "discovery_follow_up"
)

// Controls a proposal may change. Dating is never enabled this way.
const (
	ControlAutonomy        = "autonomy"         // selective, balanced, exploratory
	ControlFrequency       = "frequency"        // daily, weekly, monthly
	ControlMaxDistance     = "max_distance_km"  // 1 to 20000
	ControlExcludeTopic    = "exclude_topic"    // slug
	ControlIncludeTopic    = "include_topic"    // slug
	ControlExcludeCategory = "exclude_category" // category id
	ControlIncludeCategory = "include_category" // category id, never a sensitive one
	ControlSerendipity     = "serendipity"      // on, off
	ControlEmail           = "email"            // off
	ControlQuietHours      = "quiet_hours"      // HH:MM-HH:MM in the member's timezone
)

// Proposal is a tagged union: the fields that apply depend on Kind.
type Proposal struct {
	Kind ProposalKind
	// NeedsConfirmation means the member's own words did not clearly ask for
	// this. Show it and wait for a yes. It is always set when only the model,
	// and not the deterministic reading, produced a change.
	NeedsConfirmation bool

	Intention *ParseResult // draft_intention

	MemoryID          string // correct_memory, forget_memory
	MemoryCategory    string // remember, correct_memory
	MemoryKey         string // remember: stable slug such as "interests.tennis"
	MemoryBody        string // remember, correct_memory
	Certainty         string // confirmed only when the member stated it plainly
	Sensitive         bool   // health, beliefs, sexuality or money: keep private
	PrivatePreference bool   // personal dislike, never a positive interest

	Control string // set_control
	Value   string

	ReminderBody string // set_reminder
	DueAt        time.Time

	IntentionID string // pause, resume: empty means the whole agent
	DiscoveryID string // discovery_follow_up
	Question    string
}

// ConverseResult is a reply worded as if its proposals will be performed. When
// the caller rejects one, replace the reply with its own plain explanation.
type ConverseResult struct {
	Reply       string
	Suggestions []Choice
	Proposals   []Proposal
	Refusal     string

	settled bool // a plain command or question, so a model is not asked
}

// Fact is a statement policy has already cleared for this exact use.
type Fact struct {
	ID        string
	Category  string // memory category, optional
	Text      string // a short statement, e.g. "Free on Saturday mornings"
	Certainty string // confirmed or inferred
}

// QuestionInput is what one agent wants to find out from another.
type QuestionInput struct {
	ProfileID string
	Request   string // the member's own words, or the label of an unknown check
	Person    string // first name of the person asked about
	Category  string
}

// AnswerInput carries only facts already cleared for this recipient.
type AnswerInput struct {
	ProfileID string // whose budget pays
	Question  string // untrusted: written by another member or their agent
	Facts     []Fact
}

// AnswerResult is either Known with the cleared wording unchanged, or unknown.
type AnswerResult struct {
	Known     bool
	FactIDs   []string
	Body      string // the facts' own text, never new wording
	Certainty string // confirmed, inferred or unknown
}

// Check is one compatibility check.
type Check struct {
	Key   string
	Label string
	State string // met, unmet, unknown
}

// DiscoveryInput is everything a discovery message may say.
type DiscoveryInput struct {
	ProfileID     string
	Persona       Persona
	Person        string // first name of the other member
	Objective     string // the member's own intention title, or "" if serendipitous
	Serendipitous bool
	Facts         []Fact
	Checks        []Check
	Mismatches    []string
	Unknowns      []string
}

// DiscoveryText is ready to show. Engine says which engine wrote it.
type DiscoveryText struct {
	Headline string
	Message  string
	Engine   string
}

// ActivityInput holds facts both people already share. Chat is read only when
// ChatPermitted is true.
type ActivityInput struct {
	ProfileID     string
	Person        string
	Category      string
	Facts         []Fact
	Topics        []string // slugs both share
	Availability  []string // slots both share
	ChatPermitted bool
	Chat          []Turn
	Member        Member
	Now           time.Time
}

// ActivitySuggestion is private to the caller until they propose it.
type ActivitySuggestion struct {
	Title    string     `json:"title"`
	Why      string     `json:"why"`
	StartsAt *time.Time `json:"starts_at"`
}
