package analytics

// Event names. Record each one in the transaction that makes it true.
const (
	// Things a member does. They count as activity.
	AppOpened          = "app_opened" // use Seen
	OnboardingStep     = "onboarding_step_completed"
	PersonalityDone    = "personality_completed"
	AgentCreated       = "agent_created"
	AgentMessageSent   = "agent_message_sent"
	IntentionCreated   = "intention_created"
	IntentionActivated = "intention_activated"
	IntentionPaused    = "intention_paused"
	IntentionCompleted = "intention_completed"
	GoalShared         = "goal_shared" // made a link to a goal
	InviteSent         = "invite_sent" // sent their agent to somebody's shared goal
	DiscoveryOpened    = "discovery_opened"
	DiscoverySaved     = "discovery_saved"
	DiscoveryPassed    = "discovery_passed"
	DiscoveryAccepted  = "discovery_accepted"
	FollowUpAsked      = "follow_up_asked"
	FeedbackGiven      = "feedback_given"
	MessageSent        = "message_sent"
	GroupJoined        = "group_joined"
	ActivityProposed   = "activity_proposed"
	ActivityAnswered   = "activity_answered"
	ActivityReviewed   = "activity_reviewed"
	NotificationOpened = "notification_opened"
	MemberBlocked      = "member_blocked"
	ReportFiled        = "report_filed"
	CheckoutStarted    = "checkout_started"

	// Things that happen to a member.
	DiscoveryDelivered = "discovery_delivered"
	ConnectionMade     = "connection_made"
	GroupFormed        = "group_formed"
	LimitHit           = "limit_reached"
	PremiumStarted     = "premium_started"
	PremiumEnded       = "premium_ended"
	PaymentFailed      = "payment_failed"
)

type event struct {
	member bool // done by the member, so it counts as activity
	props  map[string]rule
}

var (
	origin   = oneOf("intentional", "serendipitous")
	mode     = oneOf("one_to_one", "group")
	yesNo    = oneOf("yes", "no", "maybe")
	chatKind = oneOf("direct", "group")
)

// events is the whole allowlist.
var events = map[string]event{
	AppOpened: {member: true},
	OnboardingStep: {true, map[string]rule{
		"step": oneOf("eligibility", "about", "criteria", "agent", "privacy", "intention", "done")}},
	PersonalityDone:    {true, map[string]rule{"answered": number(100), "skipped": number(100)}},
	AgentCreated:       {member: true},
	AgentMessageSent:   {member: true},
	IntentionCreated:   {true, map[string]rule{"mode": mode}},
	IntentionActivated: {true, map[string]rule{"mode": mode, "recurrence": oneOf("one_time", "recurring")}},
	IntentionPaused:    {member: true},
	IntentionCompleted: {member: true},
	GoalShared:         {member: true},
	InviteSent:         {member: true},
	DiscoveryOpened:    {true, map[string]rule{"origin": origin}},
	DiscoverySaved:     {true, map[string]rule{"origin": origin}},
	DiscoveryPassed: {true, map[string]rule{"origin": origin,
		"reason": oneOf("too_far", "wrong_level", "wrong_time", "not_my_kind_of_person", "wrong_topic", "already_know_them", "other")}},
	DiscoveryAccepted: {true, map[string]rule{"origin": origin}},
	FollowUpAsked:     {member: true},
	FeedbackGiven: {true, map[string]rule{
		"reason": oneOf("too_far", "wrong_level", "wrong_time", "not_my_kind_of_person", "wrong_topic", "already_know_them", "other")}},
	MessageSent:      {true, map[string]rule{"chat": chatKind}},
	GroupJoined:      {member: true},
	ActivityProposed: {true, map[string]rule{"chat": chatKind}},
	ActivityAnswered: {true, map[string]rule{"response": yesNo}},
	ActivityReviewed: {true, map[string]rule{"feedback": oneOf("great", "okay", "not_for_me", "did_not_happen")}},
	NotificationOpened: {true, map[string]rule{"kind": oneOf("discovery", "introduction", "investigation", "clarification",
		"group", "activity", "follow_up", "intention", "summary", "billing", "safety")}},
	MemberBlocked: {member: true},
	ReportFiled: {true, map[string]rule{
		"reason": oneOf("harassment", "fake_profile", "unsafe_meeting", "inappropriate", "underage", "spam", "other")}},
	CheckoutStarted: {member: true},

	DiscoveryDelivered: {false, map[string]rule{"origin": origin, "direction": oneOf("outgoing", "incoming")}},
	ConnectionMade:     {},
	GroupFormed:        {false, map[string]rule{"size": number(12)}},
	LimitHit: {false, map[string]rule{
		"kind": oneOf("intention", "agent_message", "proactive_discovery", "investigation", "exploration")}},
	PremiumStarted: {},
	PremiumEnded:   {},
	PaymentFailed:  {},
}
