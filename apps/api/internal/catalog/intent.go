package catalog

// IntentPersonality is a starting voice. A member can change it independently
// of their agent’s appearance and the voice used in private chat.
func IntentPersonality(category string) string {
	switch category {
	case "dating":
		return "playful_sidekick"
	case "entrepreneurship", "professional_networking":
		return "straight_shooter"
	case "travel", "sports", "fitness", "shared_activities":
		return "practical_planner"
	case "learning", "creative_collaboration":
		return "curious_explorer"
	default:
		return "warm_encourager"
	}
}
