package seed

var LocalAuth = localAuth

// Members returns what the tests check about each test member.
func Members() (all []struct {
	Name, Category, Avatar, Personality, Login string
	Topics                                     []string
}) {
	for _, p := range people {
		all = append(all, struct {
			Name, Category, Avatar, Personality, Login string
			Topics                                     []string
		}{p.name, p.want.category, p.avatar, p.personality, p.login, p.want.topics})
	}
	return all
}
