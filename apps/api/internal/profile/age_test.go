package profile

import (
	"math"
	"testing"
	"time"
)

func TestOldEnough(t *testing.T) {
	t.Parallel()
	toronto, _ := time.LoadLocation("America/Toronto")
	tokyo, _ := time.LoadLocation("Asia/Tokyo")
	day := func(s string) time.Time { d, _ := time.Parse(dateLayout, s); return d }
	at := func(s string) time.Time { d, _ := time.Parse(time.RFC3339, s); return d }
	for _, c := range []struct {
		birth, now string
		loc        *time.Location
		want       bool
	}{
		{"2008-06-10", "2026-06-10T00:00:00Z", time.UTC, true},
		{"2008-06-10", "2026-06-09T23:59:59Z", time.UTC, false},
		{"2008-06-10", "2026-06-10T03:59:59Z", toronto, false}, // still 9 June there
		{"2008-06-10", "2026-06-10T04:00:00Z", toronto, true},
		{"2008-06-10", "2026-06-09T15:00:00Z", tokyo, true}, // already 10 June there
		{"2008-06-10", "2026-06-09T14:59:59Z", tokyo, false},
		{"2008-02-29", "2026-02-28T23:59:59Z", time.UTC, false}, // no 29 February in 2026
		{"2008-02-29", "2026-03-01T00:00:00Z", time.UTC, true},
		{"2004-02-29", "2022-02-28T12:00:00Z", time.UTC, false},
		{"2010-03-01", "2028-02-29T12:00:00Z", time.UTC, false}, // a leap year when they turn 18
		{"2010-02-28", "2028-02-28T00:00:00Z", time.UTC, true},
	} {
		if got := oldEnough(day(c.birth), at(c.now), c.loc); got != c.want {
			t.Errorf("born %s, at %s in %s: %v", c.birth, c.now, c.loc, got)
		}
	}
}

func TestCoarse(t *testing.T) {
	t.Parallel()
	for lat := -90.0; lat <= 90; lat += 7.31 {
		for lng := -180.0; lng <= 180; lng += 13.37 {
			a, b := coarse(lat, lng)
			if math.Abs(a) > 90 || math.Abs(b) > 180 {
				t.Fatalf("%f,%f became %f,%f", lat, lng, a, b)
			}
			if a2, b2 := coarse(a, b); math.Abs(a2-a) > 1e-4 || math.Abs(b2-b) > 1e-4 {
				t.Fatalf("not stable at %f,%f: %f,%f", a, b, a2, b2)
			}
			north, east := (a-lat)*111, (b-lng)*111*math.Cos(lat*math.Pi/180)
			if math.Hypot(north, east) > 0.9 {
				t.Fatalf("%f,%f moved %f km", lat, lng, math.Hypot(north, east))
			}
		}
	}
}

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
