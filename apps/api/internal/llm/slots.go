package llm

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

var allSlots = []string{"weekday_morning", "weekday_afternoon", "weekday_evening", "sat_morning", "sat_afternoon", "sat_evening", "sun_morning", "sun_afternoon", "sun_evening"}

var dayWords = map[string][]string{
	"saturday": {"sat"}, "sunday": {"sun"}, "weekend": {"sat", "sun"},
	"weekday": {"weekday"}, "weeknight": {"weekday"}, "weekdays": {"weekday"},
	"monday": {"weekday"}, "tuesday": {"weekday"}, "wednesday": {"weekday"}, "thursday": {"weekday"}, "friday": {"weekday"},
	"mon": {"weekday"}, "tue": {"weekday"}, "tues": {"weekday"}, "wed": {"weekday"}, "thu": {"weekday"}, "thur": {"weekday"}, "thurs": {"weekday"}, "fri": {"weekday"},
	"sat": {"sat"}, "sun": {"sun"},
}

var weekdayOf = map[string]time.Weekday{"monday": 1, "tuesday": 2, "wednesday": 3, "thursday": 4, "friday": 5, "saturday": 6, "sunday": 0, "mon": 1, "tue": 2, "tues": 2, "wed": 3, "thu": 4, "thur": 4, "thurs": 4, "fri": 5, "sat": 6, "sun": 0}

var partWords = map[string]string{
	"morning": "morning", "afternoon": "afternoon", "evening": "evening", "night": "evening", "lunchtime": "afternoon", "lunch": "afternoon", "noon": "afternoon", "daytime": "daytime", "am": "morning", "breakfast": "morning", "brunch": "", "weeknight": "evening",
}

// shortDays are also ordinary words or abbreviations, so they need a neighbour
// that is clearly about time.
var shortDays = wordSet("sat sun mon tue wed thu fri")

var clockRE = regexp.MustCompile(`^(\d{1,2})(?::(\d{2}))?(am|pm)?$`)

// clockPart reads "7pm", "18:30" or "7" followed by "pm".
func clockPart(ts []token, i int) (part string, n int) {
	m := clockRE.FindStringSubmatch(ts[i].w)
	if m == nil {
		return "", 0
	}
	h, _ := strconv.Atoi(m[1])
	half := m[3]
	n = 1
	if half == "" && i+1 < len(ts) && (ts[i+1].w == "am" || ts[i+1].w == "pm") {
		half, n = ts[i+1].w, 2
	}
	if half == "" && m[2] == "" || h > 23 {
		return "", 0
	}
	if half == "pm" && h < 12 {
		h += 12
	}
	if half == "am" && h == 12 {
		h = 0
	}
	switch {
	case h < 5:
		return "evening", n
	case h < 12:
		return "morning", n
	case h < 17:
		return "afternoon", n
	}
	return "evening", n
}

type availability struct {
	stated   bool // any day, part or "flexible" was mentioned
	flexible bool
	slots    []string
	minus    []string
	days     []string // named weekdays the slots cannot express
	date     *time.Time
}

type slotGroup struct {
	days, parts []string
	partFirst   bool
	neg         bool
	lastDayAt   int
	lastWasPart bool
}

func negatedAt(ts []token, i int) bool {
	for j := i - 1; j >= 0 && j >= i-4; j-- {
		switch ts[j].w {
		case "not", "except", "excluding", "no", "never", "cant", "cannot", "wont", "dont", "without", "avoid", "isnt", "arent", "nor":
			return true
		case ",", ".", ";", "but", "actually", "instead", "only", "now":
			return false
		}
		if ts[j].used && ts[j].w != "or" && ts[j].w != "and" && ts[j].w != "on" && ts[j].w != "in" && ts[j].w != "the" {
			// "no Sundays or Mondays" carries the negation along the list.
			if _, day := dayWords[ts[j].stem]; !day {
				return false
			}
		}
	}
	return false
}

func (p *parse) readAvailability() {
	ts := p.ts
	a := &p.avail
	var groups []slotGroup
	var g slotGroup
	flush := func() {
		if len(g.days) > 0 || len(g.parts) > 0 {
			groups = append(groups, g)
		}
		g = slotGroup{lastDayAt: -9}
	}
	g.lastDayAt = -9
	mark := func(i, n int) {
		for j := i; j < i+n; j++ {
			ts[j].used = true
		}
		a.stated = true
	}
	lastTime := -9
	for i := 0; i < len(ts); i++ {
		t := ts[i]
		if t.boundary() || t.used {
			continue
		}
		// Greetings and phrases that only look like times.
		if (t.w == "good" || t.w == "night" || t.w == "morning" || t.w == "evening") && i+1 < len(ts) {
			n := ts[i+1].stem
			if t.w == "good" && partWords[n] != "" {
				ts[i].used, ts[i+1].used = true, true
				i++
				continue
			}
			if n == "shift" || n == "person" || n == "class" || n == "school" || n == "owl" || n == "out" || n == "life" || n == "market" {
				continue
			}
		}
		if t.stem == "night" && i > 0 && nightCompounds[ts[i-1].stem] {
			continue
		}
		if n := flexibleAt(ts, i); n > 0 {
			mark(i, n)
			a.flexible = true
			i += n - 1
			continue
		}
		if n := p.relativeDay(i, &groups); n > 0 {
			mark(i, n)
			i += n - 1
			continue
		}
		if i+1 < len(ts) && (t.w == "after" || t.w == "before") && (ts[i+1].w == "work" || ts[i+1].w == "school") {
			part := "evening"
			if t.w == "before" {
				part = "morning"
			}
			neg := negatedAt(ts, i)
			if len(g.days) == 0 || g.neg != neg {
				flush()
				g.neg = neg
				g.days = []string{"weekday"}
			}
			g.parts = append(g.parts, part)
			mark(i, 2)
			i++
			continue
		}
		days, isDay := dayWords[t.stem]
		if isDay && shortDays[t.w] && !timeNeighbour(ts, i) {
			isDay = false
		}
		part, isPart := partWords[t.stem]
		n := 1
		if part == "" {
			isPart = false
		}
		if t.stem == "lunch" || t.stem == "breakfast" || t.w == "am" {
			isPart = isPart && lastTime >= i-3
		}
		if !isPart {
			if cp, cn := clockPart(ts, i); cn > 0 {
				part, isPart, n = cp, true, cn
			}
		}
		if !isDay && !isPart {
			continue
		}
		if cn := n; isPart && cn >= 1 && i >= 1 {
			// "between 6 and 8pm", "6-8pm"
			if _, ok := number(ts[i-1].w); ok && !isDay {
				ts[i-1].used = true
			} else if i >= 2 && !isDay && (ts[i-1].w == "and" || ts[i-1].w == "to" || ts[i-1].w == "or") {
				if _, ok := number(ts[i-2].w); ok {
					ts[i-1].used, ts[i-2].used = true, true
				}
			}
		}
		lastTime = i
		neg := negatedAt(ts, i)
		if neg {
			for j := i - 1; j >= 0 && j >= i-4; j-- {
				if ts[j].w == "not" || ts[j].w == "except" || ts[j].w == "excluding" || ts[j].w == "no" || ts[j].w == "never" || ts[j].w == "without" || ts[j].w == "avoid" {
					ts[j].used = true
				}
			}
		}
		if g.neg != neg && (len(g.days) > 0 || len(g.parts) > 0) {
			flush()
		}
		g.neg = neg
		if isDay {
			if len(g.parts) > 0 && len(g.days) > 0 && g.lastWasPart {
				flush()
				g.neg = neg
			}
			if len(g.days) == 0 && len(g.parts) > 0 {
				g.partFirst = true
			}
			g.days = append(g.days, days...)
			g.lastDayAt, g.lastWasPart = i, false
			if wd, ok := weekdayOf[t.stem]; ok && wd != 0 && wd != 6 && !neg {
				a.days = append(a.days, weekdayName(wd))
			}
			if t.stem == "weeknight" {
				isPart, part = true, "evening"
			}
		}
		if isPart {
			// "evenings on weekdays and Saturday mornings"
			if g.partFirst && len(g.days) > 0 && !g.lastWasPart {
				if g.lastDayAt == i-1 {
					d := dayWords[ts[i-1].stem]
					g.days = g.days[:len(g.days)-len(d)]
					flush()
					g.neg, g.days = neg, slices.Clone(d)
				} else {
					flush()
					g.neg = neg
				}
			}
			if part == "daytime" {
				g.parts = append(g.parts, "morning", "afternoon")
			} else {
				g.parts = append(g.parts, part)
			}
			g.lastWasPart = true
		}
		mark(i, n)
		i += n - 1
	}
	flush()
	for _, g := range groups {
		days, parts := g.days, g.parts
		if len(days) == 0 {
			days = []string{"weekday", "sat", "sun"}
		}
		if len(parts) == 0 {
			parts = []string{"morning", "afternoon", "evening"}
		}
		for _, d := range days {
			for _, pt := range parts {
				if g.neg {
					a.minus = append(a.minus, d+"_"+pt)
				} else {
					a.slots = append(a.slots, d+"_"+pt)
				}
			}
		}
	}
	a.slots, a.minus = orderSlots(a.slots), orderSlots(a.minus)
	if len(a.slots) > 0 {
		a.flexible = false
	}
	// Absorb the small words that joined times together.
	for i := range ts {
		if !ts[i].used && timeGlue[ts[i].w] && (i+1 < len(ts) && ts[i+1].used || i > 0 && ts[i-1].used && ts[i].w != "on") {
			if i+1 < len(ts) && ts[i+1].used && a.stated {
				ts[i].used = true
			}
		}
	}
}

var nightCompounds = wordSet("game film movie quiz trivia poker date open mic comedy karaoke wedding club")
var timeGlue = wordSet("on in at every each during this next the most any between around after before from until by early late")

func weekdayName(d time.Weekday) string { return d.String() + "s" }

func timeNeighbour(ts []token, i int) bool {
	for _, j := range []int{i - 1, i + 1, i + 2} {
		if j < 0 || j >= len(ts) {
			continue
		}
		s := ts[j].stem
		if _, ok := partWords[s]; ok {
			return true
		}
		if _, ok := dayWords[s]; ok {
			return true
		}
	}
	return i > 0 && (ts[i-1].w == "on" || ts[i-1].w == "every" || ts[i-1].w == "actually") || len(ts) == 1
}

func flexibleAt(ts []token, i int) int {
	for _, f := range [][]string{
		{"my", "times", "are", "flexible"}, {"any", "time"}, {"anytime"}, {"any", "day"}, {"every", "day"}, {"flexible"}, {"whenever"}, {"all", "week"}, {"im", "free", "most", "days"}, {"most", "days"}, {"daily"},
	} {
		if matchWords(ts, i, f) {
			return len(f)
		}
	}
	return 0
}

func matchWords(ts []token, i int, ws []string) bool {
	if i+len(ws) > len(ts) {
		return false
	}
	for j, w := range ws {
		if ts[i+j].w != w {
			return false
		}
	}
	return true
}

// relativeDay handles "tonight", "tomorrow morning", "this Friday" and "this
// weekend". These name one occasion, so they also set when the search ends.
func (p *parse) relativeDay(i int, groups *[]slotGroup) int {
	ts, now := p.ts, p.now
	w := ts[i].w
	add := func(d time.Time, parts []string) {
		key := "weekday"
		switch d.Weekday() {
		case time.Saturday:
			key = "sat"
		case time.Sunday:
			key = "sun"
		}
		*groups = append(*groups, slotGroup{days: []string{key}, parts: parts})
		end := time.Date(d.Year(), d.Month(), d.Day(), 23, 59, 59, 0, d.Location())
		if p.avail.date == nil || end.After(*p.avail.date) {
			p.avail.date = &end
		}
	}
	followingPart := func(j int) ([]string, int) {
		if j < len(ts) {
			if pt := partWords[ts[j].stem]; pt != "" && pt != "daytime" {
				return []string{pt}, 1
			}
		}
		return nil, 0
	}
	if now.IsZero() {
		return 0
	}
	switch w {
	case "tonight":
		add(now, []string{"evening"})
		return 1
	case "today", "tomorrow":
		if w == "today" && i > 0 && ts[i-1].w != "for" && !timeGlue[ts[i-1].w] && i != len(ts)-1 {
			return 0
		}
		d := now
		if w == "tomorrow" {
			d = now.AddDate(0, 0, 1)
		}
		parts, n := followingPart(i + 1)
		add(d, parts)
		return 1 + n
	case "this", "next", "coming":
		if i+1 >= len(ts) {
			return 0
		}
		s := ts[i+1].stem
		if s == "coming" && i+2 < len(ts) {
			return 0
		}
		if s == "weekend" {
			ahead := (6 - int(now.Weekday()) + 7) % 7
			if now.Weekday() == time.Sunday {
				ahead = -1
			}
			if w == "next" {
				ahead += 7
			}
			parts, n := followingPart(i + 2)
			add(now.AddDate(0, 0, ahead), parts)
			add(now.AddDate(0, 0, ahead+1), parts)
			return 2 + n
		}
		if wd, ok := weekdayOf[s]; ok {
			ahead := (int(wd) - int(now.Weekday()) + 7) % 7
			if w == "next" && ahead == 0 {
				ahead = 7
			}
			parts, n := followingPart(i + 2)
			d := now.AddDate(0, 0, ahead)
			add(d, parts)
			if wd != 0 && wd != 6 {
				p.avail.days = append(p.avail.days, d.Format("Monday 2 January"))
			}
			return 2 + n
		}
	}
	return 0
}

func orderSlots(in []string) []string {
	var out []string
	for _, s := range allSlots {
		if slices.Contains(in, s) {
			out = append(out, s)
		}
	}
	return out
}

func subtract(from, minus []string) []string {
	var out []string
	for _, s := range from {
		if !slices.Contains(minus, s) {
			out = append(out, s)
		}
	}
	return out
}

// describeSlots says slots the way a person would.
func describeSlots(slots []string) string {
	if len(slots) == 0 {
		return "flexible times"
	}
	if len(slots) == len(allSlots) {
		return "any day"
	}
	day := map[string]string{"weekday": "weekday", "sat": "Saturday", "sun": "Sunday"}
	var out []string
	for _, d := range []string{"weekday", "sat", "sun"} {
		var parts []string
		for _, pt := range []string{"morning", "afternoon", "evening"} {
			if slices.Contains(slots, d+"_"+pt) {
				parts = append(parts, pt+"s")
			}
		}
		switch len(parts) {
		case 0:
		case 3:
			out = append(out, day[d]+"s")
		default:
			out = append(out, day[d]+" "+joinAnd(parts))
		}
	}
	return joinAnd(out)
}

var months = map[string]time.Month{"january": 1, "february": 2, "march": 3, "april": 4, "may": 5, "june": 6, "july": 7, "august": 8, "september": 9, "october": 10, "november": 11, "december": 12, "jan": 1, "feb": 2, "apr": 4, "aug": 8, "sept": 9, "oct": 10, "nov": 11, "dec": 12}

var numberWords = map[string]int{"a": 1, "an": 1, "one": 1, "two": 2, "couple": 2, "three": 3, "few": 3, "four": 4, "five": 5, "six": 6, "seven": 7, "eight": 8, "nine": 9, "ten": 10, "eleven": 11, "twelve": 12, "fifteen": 15, "twenty": 20, "thirty": 30, "forty": 40, "fifty": 50, "hundred": 100}

func number(w string) (float64, bool) {
	if n, ok := numberWords[w]; ok && w != "few" && w != "couple" {
		return float64(n), true
	}
	f, err := strconv.ParseFloat(strings.TrimSuffix(w, "."), 64)
	return f, err == nil && f >= 0
}
