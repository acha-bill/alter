package catalog

// Dimension ids used by the personality check.
const (
	SocialEnergy = "social_energy"
	Initiative   = "initiative"
	Novelty      = "novelty"
	Breadth      = "breadth"
	Planning     = "planning"
	Directness   = "directness"
)

// Dimensions lists every scored dimension in its fixed order.
var Dimensions = []string{SocialEnergy, Initiative, Novelty, Breadth, Planning, Directness}

// Question kinds.
const (
	KindScored = "scored"
	KindOpen   = "open"
)

type questionFile struct {
	Version    int         `json:"version"`
	Intro      Intro       `json:"intro"`
	Run        Run         `json:"run"`
	Dimensions []Dimension `json:"dimensions"`
	Questions  []Question  `json:"questions"`
}

// Intro is the copy shown before the first question.
type Intro struct {
	Title      string `json:"title"`
	Purpose    string `json:"purpose"`
	Duration   string `json:"duration"`
	Minutes    int    `json:"minutes"`
	Skipping   string `json:"skipping"`
	Next       string `json:"next"`
	Privacy    string `json:"privacy"`
	StartLabel string `json:"start_label"`
	SkipLabel  string `json:"skip_label"`
}

// Run holds the limits of one personality check.
type Run struct {
	MinQuestions       int     `json:"min_questions"`
	MaxQuestions       int     `json:"max_questions"`
	TargetConfidence   float64 `json:"target_confidence"`
	MinKnownDimensions int     `json:"min_known_dimensions"`
}

// Dimension describes one scored preference. Scores run from -1 (Low) to 1 (High).
type Dimension struct {
	ID              string `json:"id"`
	Label           string `json:"label"`
	Low             string `json:"low"`
	High            string `json:"high"`
	LowStatement    string `json:"low_statement"`
	HighStatement   string `json:"high_statement"`
	MiddleStatement string `json:"middle_statement"`
}

// Question is one scenario. Dimension is empty for open questions.
type Question struct {
	ID        string   `json:"id"`
	Kind      string   `json:"kind"`
	Dimension string   `json:"dimension,omitempty"`
	Text      string   `json:"text"`
	Choices   []Choice `json:"choices"`
}

// Choice is one tap answer. Weights and Tag must never reach the client.
type Choice struct {
	ID         string         `json:"id"`
	Label      string         `json:"label"`
	Reflection string         `json:"reflection"`
	Weights    map[string]int `json:"weights,omitempty"`
	Tag        string         `json:"tag,omitempty"`
}

// Choice returns the choice with the given id.
func (q Question) Choice(id string) (Choice, bool) {
	for _, ch := range q.Choices {
		if ch.ID == id {
			return ch, true
		}
	}
	return Choice{}, false
}

type archetypeFile struct {
	Version    int         `json:"version"`
	Disclaimer string      `json:"disclaimer"`
	Archetypes []Archetype `json:"archetypes"`
	Unknown    Archetype   `json:"unknown"`
	Mixed      Archetype   `json:"mixed"`
}

// Pole is one end of a dimension: -1 for low, 1 for high.
type Pole struct {
	Dimension string `json:"dimension"`
	Pole      int    `json:"pole"`
}

// Archetype is one result of the personality check. Its text claims only the
// two leanings in DefinedBy.
type Archetype struct {
	ID             string   `json:"id"`
	Name           string   `json:"name"`
	DefinedBy      []Pole   `json:"defined_by,omitempty"`
	Interpretation string   `json:"interpretation"`
	Strengths      []string `json:"strengths"`
	WatchFor       string   `json:"watch_for"`
	CompanionHelps string   `json:"companion_helps"`
}

// PhraseID names one templated line of the no-model engine.
type PhraseID string

const (
	Greeting              PhraseID = "greeting"
	Clarify               PhraseID = "clarify"
	ConfirmIntention      PhraseID = "confirm_intention"
	SearchStarted         PhraseID = "search_started"
	NothingYet            PhraseID = "nothing_yet"
	DiscoveryFound        PhraseID = "discovery_found"
	InvestigationFollowup PhraseID = "investigation_followup"
	PermissionRequest     PhraseID = "permission_request"
	WaitingForReply       PhraseID = "waiting_for_reply"
	IntroductionAccepted  PhraseID = "introduction_accepted"
	PoliteNo              PhraseID = "polite_no"
	IntroductionClosed    PhraseID = "introduction_closed"
	Paused                PhraseID = "paused"
	Resumed               PhraseID = "resumed"
	CheckinAfterMeeting   PhraseID = "checkin_after_meeting"
)

// PhraseIDs lists every phrase a personality must provide.
var PhraseIDs = []PhraseID{Greeting, Clarify, ConfirmIntention, SearchStarted, NothingYet, DiscoveryFound,
	InvestigationFollowup, PermissionRequest, WaitingForReply, IntroductionAccepted, PoliteNo, IntroductionClosed,
	Paused, Resumed, CheckinAfterMeeting}

// Values maps placeholder ids, without braces, to text.
type Values map[string]string

// Placeholder documents what a caller must supply. Form is "name", "title",
// "list" or "full sentence".
type Placeholder struct {
	ID          string `json:"id"`
	Form        string `json:"form"`
	Description string `json:"description"`
	Example     string `json:"example"`
}

// PhraseSpec states when a phrase is used and the facts every voice must keep.
type PhraseSpec struct {
	ID           PhraseID `json:"id"`
	When         string   `json:"when"`
	Placeholders []string `json:"placeholders"`
	MustSay      []string `json:"must_say"`
}

type personalityFile struct {
	Version                int           `json:"version"`
	Placeholders           []Placeholder `json:"placeholders"`
	PhraseSpecs            []PhraseSpec  `json:"phrase_specs"`
	DefaultRecommendations []string      `json:"default_recommendations"`
	DefaultReason          string        `json:"default_reason"`
	Personalities          []Personality `json:"personalities"`
}

// Complement says what a personality offers a member who leans one way. Offer
// completes a sentence that starts with the personality's name.
type Complement struct {
	Pole
	Offer string `json:"offer"`
}

// Help says what a personality offers for an open answer. Offer completes a
// sentence that starts with the personality's name.
type Help struct {
	Tag   string `json:"tag"`
	Offer string `json:"offer"`
}

// Personality is a companion's voice. It never changes facts, permissions or autonomy.
type Personality struct {
	ID          string              `json:"id"`
	Name        string              `json:"name"`
	Promise     string              `json:"promise"`
	Traits      []string            `json:"traits"`
	Voice       string              `json:"voice"`
	VoiceAvoid  string              `json:"voice_avoid"`
	Complements []Complement        `json:"complements"`
	HelpsWith   []Help              `json:"helps_with"`
	Phrases     map[PhraseID]string `json:"phrases"`
}

type avatarFile struct {
	Version int      `json:"version"`
	Avatars []Avatar `json:"avatars"`
}

// Palette is one accent colour set of an avatar.
type Palette struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Primary   string `json:"primary"`
	Secondary string `json:"secondary"`
	Accent    string `json:"accent"`
}

// Accessory is one optional item an avatar can wear or carry.
type Accessory struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
}

// Avatar is a companion's look. It is chosen independently of personality.
type Avatar struct {
	ID               string            `json:"id"`
	Name             string            `json:"name"`
	Kind             string            `json:"kind"`
	Description      string            `json:"description"`
	Silhouette       string            `json:"silhouette"`
	ReadAt48px       string            `json:"read_at_48px"`
	Colors           map[string]string `json:"colors"`
	Materials        []string          `json:"materials"`
	Movement         string            `json:"movement"`
	Palettes         []Palette         `json:"palettes"`
	DefaultPalette   string            `json:"default_palette"`
	Accessories      []Accessory       `json:"accessories"`
	DefaultAccessory string            `json:"default_accessory"`
}

type categoryFile struct {
	Version     int          `json:"version"`
	Checks      []Check      `json:"checks"`
	Clarifiers  []Clarifier  `json:"clarifiers"`
	Categories  []Category   `json:"categories"`
	TopicGroups []TopicGroup `json:"topic_groups"`
	Topics      []Topic      `json:"topics"`
}

// Check is something a member must have done before using a sensitive category.
type Check struct {
	ID    string `json:"id"`
	Label string `json:"label"`
}

// Clarifier is a question about an intention with tap answers.
type Clarifier struct {
	ID       string            `json:"id"`
	Text     string            `json:"text"`
	Multiple bool              `json:"multiple"`
	Answers  []ClarifierAnswer `json:"answers"`
}

// ClarifierAnswer states exactly which intention fields a tap sets.
type ClarifierAnswer struct {
	ID    string `json:"id"`
	Label string `json:"label"`
	Set   Patch  `json:"set"`
}

// Preference is a desirable characteristic. Topic is optional.
type Preference struct {
	Label string `json:"label"`
	Topic string `json:"topic,omitempty"`
}

// Patch holds intention fields. A nil field is left unchanged. A non-nil empty
// Availability means flexible. Append Preferences and Description to what the
// intention already has. Union Availability across answers to one question.
type Patch struct {
	Level         *string      `json:"level,omitempty"`
	Availability  []string     `json:"availability,omitzero"`
	MaxDistanceKM *int         `json:"max_distance_km,omitempty"`
	RemoteOK      *bool        `json:"remote_ok,omitempty"`
	Mode          *string      `json:"mode,omitempty"`
	GroupSize     *int         `json:"group_size,omitempty"`
	Recurrence    *string      `json:"recurrence,omitempty"`
	Preferences   []Preference `json:"preferences,omitempty"`
	Description   *string      `json:"description,omitempty"`
}

// Category is a kind of intention.
type Category struct {
	ID               string   `json:"id"`
	Label            string   `json:"label"`
	Description      string   `json:"description"`
	Examples         []string `json:"examples"`
	DistrictID       string   `json:"district_id"`
	PublicDistrictID string   `json:"public_district_id"`
	Sensitive        bool     `json:"sensitive"`
	Notice           string   `json:"notice,omitempty"`
	RequiredChecks   []string `json:"required_checks"`
	ClarifierIDs     []string `json:"clarifier_ids"`
	TopicGroups      []string `json:"topic_groups"`
	Signals          []string `json:"signals"`
	MemoryCategories []string `json:"memory_categories"`
}

// TopicGroup labels a set of related topics.
type TopicGroup struct {
	ID    string `json:"id"`
	Label string `json:"label"`
}

// Topic is a normalised subject. Its ID is stored in intentions.topics.
type Topic struct {
	ID        string   `json:"id"`
	Label     string   `json:"label"`
	Group     string   `json:"group"`
	Synonyms  []string `json:"synonyms"`
	Sensitive bool     `json:"sensitive,omitempty"`
}

type districtFile struct {
	Redirects map[string]string `json:"redirects"`
	Version   int               `json:"version"`
	Districts []District        `json:"districts"`
}

// District is a place in the World. Only the companion's own member may be told
// that the companion is in an OwnerOnly district.
type District struct {
	ID            string   `json:"id"`
	Name          string   `json:"name"`
	Purpose       string   `json:"purpose"`
	Description   string   `json:"description"`
	Scene         string   `json:"scene"`
	OwnerOnly     bool     `json:"owner_only"`
	Neighbourhood string   `json:"neighbourhood"`
	Example       string   `json:"example"`
	Activity      string   `json:"activity"`
	Categories    []string `json:"categories"` // non-sensitive search suggestions, example category first
	Aliases       []string `json:"aliases"`
	Keywords      []string `json:"keywords"`
}
