package profile

import "testing"

func TestTooPrecise(t *testing.T) {
	t.Parallel()
	for text, want := range map[string]bool{
		"I live at 12 Elm Street": true, "45b king st west": true, "1200 Lakeshore Rd": true, "7 Oak Lane": true, "apt 4": true,
		"43.58912, -79.64456": true, "L5B 3C2": true, "l5b3c2": true, "SW1A 1AA": true,
		"write to maya@example.com": true, "see www.example.com/me": true, "call 416-555-0199 ext 2 or +44 20 7946 0958": true,
		"example.com/x": true, "find me at Example.com": true, "docs.example.org/a/b": true, "t.me/maya": true, "linktr.ee/maya": true,
		"example.com.au": true, "see example.com, please": true, "instagram.com/maya": true, "(discord.gg/abc)": true, "maya.club/join": true,
		"localhost.example.co:8080/x": true, "e.g. tennis, i.e. racket sports": false, "e.g./i.e.": false, "Node.js": false, "Node.js/React": false,
		"Vue.js, Next.js and ASP.NET/C#": false, "I use .NET and Socket.io": false, "B.Sc/M.Sc in biology": false, "Mr. Smith/Jones": false,
		"I love tennis.It is fun": false, "Tell me.me too": false, "9 a.m./p.m.": false, "and/or": false, "3.5/5": false, "St. John's": false,
		"I like chess.No golf": false, "Works in the U.S. and U.K.": false, "main.py/tests": false,
		"Mississauga": false, "Free on 2 evenings in my week": false, "Within 30 minutes drive": false, "I ran 10 km on my way home": false,
		"Plays tennis at level 3.5": false, "Saturday 9 to 11": false, "Worked there 2015-2019": false, "Has 3 cats and 1 dog": false,
		"Lives around Port Credit": false, "Prefers groups of 4 people": false,
	} {
		if got := TooPrecise(text); got != want {
			t.Errorf("%q: %v", text, got)
		}
	}
}
