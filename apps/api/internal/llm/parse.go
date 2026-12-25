package llm

import (
	"math"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"
)

// parse reads one sentence. Each reader marks the words it has explained, so a
// word counts once: "no crypto" is an exclusion and never also a topic.
type parse struct {
	c     *Catalog
	text  string
	ts    []token
	now   time.Time
	prior *Draft

	avail     availability
	distance  int
	distAsk   bool // a distance was meant but its size is unclear
	remote    *bool
	mode      string
	groupSize int
	groupAsk  bool
	level     string
	selfLevel string
	recur     string
	autonomy  string
	expires   *time.Time
	month     string
	excl      []Term
	reqs      []Term
	prefs     []Term
	topics    []string // subject of the intention
	termTopic []string // topics that only appear inside a condition
	scores    map[string]float64
	signals   int
	romance   bool
	perhapsRo bool
	fallback  string
	project   bool // they want to make something with the person they meet
	negTopics []string
}

func (p *parse) find(ws ...string) int {
	for i := range p.ts {
		if matchWords(p.ts, i, ws) {
			return i
		}
	}
	return -1
}

func (p *parse) has(phrases ...string) bool {
	for _, ph := range phrases {
		if p.find(strings.Fields(ph)...) >= 0 {
			return true
		}
	}
	return false
}

func (p *parse) markUsed(i, n int) {
	for j := i; j < i+n && j < len(p.ts); j++ {
		p.ts[j].used = true
	}
}

// take marks every occurrence of the phrases and reports whether any was there.
func (p *parse) take(phrases ...string) bool {
	found := false
	for _, ph := range phrases {
		ws := strings.Fields(ph)
		for i := range p.ts {
			if matchWords(p.ts, i, ws) {
				p.markUsed(i, len(ws))
				found = true
			}
		}
	}
	return found
}

func newParse(c *Catalog, text string, prior *Draft, now time.Time) *parse {
	p := &parse{c: c, text: text, ts: tokenize(text), now: now, prior: prior, scores: map[string]float64{}}
	c.repairSpelling(p.ts)
	return p
}

func (p *parse) read() {
	p.readRemote()
	p.readDistance()
	p.readGroup()
	p.readExpiry()
	p.readAvailability()
	p.readRecurrence()
	p.readExclusions()
	p.readConditions()
	p.readLevel()
	p.readTopics()
	p.readProject()
	p.scoreCategories()
}

func (p *parse) readRemote() {
	yes, no := true, false
	// Someone's working arrangement is not a wish to meet online.
	p.take("remote work", "remote job", "remote jobs", "remote worker", "remote workers", "working remotely", "work remotely", "works remotely", "online store", "online shop", "online dating", "online business", "online safety")
	for i := range p.ts {
		if p.ts[i].w == "online" || p.ts[i].w == "remote" || p.ts[i].w == "remotely" || p.ts[i].w == "virtual" || p.ts[i].w == "virtually" || p.ts[i].w == "zoom" {
			if p.ts[i].used {
				continue
			}
			p.ts[i].used = true
			if negatedAt(p.ts, i) {
				p.remote = &no
			} else if p.remote == nil {
				p.remote = &yes
			}
		}
	}
	if p.take("video call", "video calls", "over video", "by phone", "over the phone", "over the internet") && p.remote == nil {
		p.remote = &yes
	}
	if p.take("in person", "face to face", "offline", "irl", "in real life") && p.remote == nil {
		p.remote = &no
	}
}

var radiusBefore = wordSet("within inside under max maximum radius than")
var radiusAfter = wordSet("away from of radius max maximum or tops around distance")

func (p *parse) readDistance() {
	ts := p.ts
	if p.take("anywhere in the world", "worldwide", "any distance", "distance doesnt matter", "distance does not matter", "anywhere") {
		p.distance = maxDistance
	}
	for i := 0; i < len(ts); i++ {
		w := ts[i].w
		val, unit, n := 0.0, "", 0
		if m := gluedDistanceRE.FindStringSubmatch(w); m != nil {
			val, _ = strconv.ParseFloat(m[1], 64)
			unit, n = m[2], 1
		} else if v, ok := number(w); ok && i+1 < len(ts) && distanceUnits[ts[i+1].stem] != 0 {
			val, unit, n = v, ts[i+1].stem, 2
			if w == "a" && ts[i+1].stem != "mile" && ts[i+1].stem != "kilometre" {
				continue
			}
		} else {
			// "within 15" leaves the unit open.
			if ok && w != "a" && w != "an" && w != "one" && i > 0 && (ts[i-1].w == "within" || i > 1 && ts[i-2].w == "radius" && ts[i-1].w == "of") &&
				(i+1 == len(ts) || ts[i+1].boundary() || ts[i+1].w == "of" || ts[i+1].w == "from") {
				p.distAsk = true
				p.markUsed(i-1, 2)
			}
			continue
		}
		mult := distanceUnits[stem(unit)]
		if mult == 0 {
			continue
		}
		// "a 5 km run" is about the run. A radius says so, or stands alone.
		near := i+n == len(ts) && i == 0
		for j := i - 1; j >= 0 && j >= i-3; j-- {
			near = near || radiusBefore[ts[j].w] || ts[j].w == "to" && j > 0 && ts[j-1].w == "up"
		}
		if i+n < len(ts) {
			near = near || radiusAfter[ts[i+n].w]
		}
		if !near && p.prior != nil && len(ts) <= 6 {
			near = true
		}
		if !near {
			continue
		}
		p.distance = min(max(int(math.Round(val*mult)), 1), maxDistance)
		for j := i - 1; j >= 0 && j >= i-3 && (radiusBefore[ts[j].w] || ts[j].w == "up" || ts[j].w == "to" || ts[j].w == "about" || ts[j].w == "around" || ts[j].w == "less" || ts[j].w == "more" || ts[j].w == "no" || ts[j].w == "not" || ts[j].w == "at" || ts[j].w == "most"); j-- {
			ts[j].used = true
		}
		p.markUsed(i, n)
		for j := i + n; j < len(ts) && j < i+n+4 && (radiusAfter[ts[j].w] || ts[j].w == "me" || ts[j].w == "here" || ts[j].w == "my" || ts[j].w == "home" || ts[j].w == "less" || ts[j].w == "place"); j++ {
			ts[j].used = true
		}
		i += n - 1
	}
	if p.distance == 0 {
		for i := range ts {
			if v, ok := number(ts[i].w); ok && v > 0 && i+2 < len(ts) && (ts[i+1].stem == "minute" || ts[i+1].stem == "hour") && (ts[i+2].stem == "drive" || ts[i+2].stem == "walk" || ts[i+2].w == "away" || ts[i+2].stem == "ride") {
				p.distAsk = true
				p.markUsed(i, 3)
			}
		}
		if p.take("walking distance", "within walking distance") {
			p.distAsk = true
		}
	}
	if p.distance > 0 {
		p.distAsk = false
	}
}

var gluedDistanceRE = regexp.MustCompile(`^(\d+(?:\.\d+)?)(km|kms|k|mi|miles?|m)$`)
var distanceUnits = map[string]float64{"km": 1, "kms": 1, "k": 1, "kilometre": 1, "kilometer": 1, "mi": 1.609344, "mile": 1.609344, "m": 0.001, "metre": 0.001, "meter": 0.001}

var peopleWords = wordSet("people person others other friends players folks members of us adults guys girls women men parents runners musicians")

func (p *parse) readGroup() {
	ts := p.ts
	set := func(n int) {
		p.mode = "group"
		switch {
		case n > maxGroup:
			p.groupAsk = true
		case n >= minGroup:
			p.groupSize = n
		case n == 2:
			p.groupSize = minGroup
		}
	}
	us := 0
	for i := range ts {
		w := ts[i].stem
		switch {
		case w == "group" || w == "club" || w == "band" || w == "team" || w == "crew":
			if i > 0 && (ts[i-1].w == "age" || ts[i-1].w == "book" || ts[i-1].w == "night" || ts[i-1].w == "in") || i > 1 && ts[i-1].w == "a" && ts[i-2].w == "in" {
				continue
			}
			if negatedAt(ts, i) {
				p.mode = "one_to_one"
				p.markUsed(i, 1)
				continue
			}
			p.mode = "group"
			for j := i + 1; j < len(ts) && j <= i+4; j++ {
				if n, ok := number(ts[j].w); ok && ts[j].w != "a" && ts[j].w != "an" {
					hi := int(n)
					// "4 to 6" and "4-6": plan for the larger group.
					for k := j + 1; k <= j+2 && k < len(ts); k++ {
						if m, ok := number(ts[k].w); ok && m > n && m <= 30 && (k+1 >= len(ts) || distanceUnits[ts[k+1].stem] == 0) {
							hi = int(m)
						}
					}
					if ts[j-1].w == "of" || ts[j-1].w == "about" || ts[j-1].w == "around" || ts[j-1].w == "to" || ts[j-1].w == "maximum" || ts[j-1].w == "max" {
						set(hi)
						p.markUsed(i, j-i+1)
					}
					break
				}
			}
		case (w == "partner" || w == "person" || w == "someone") && i > 0 && ts[i-1].w == "one":
			p.mode = "one_to_one"
		}
		n, ok := number(ts[i].w)
		if !ok || ts[i].used || ts[i].w == "a" || ts[i].w == "an" || n < 1 || n > 100 || i+1 >= len(ts) {
			continue
		}
		j := i + 1
		if m, ok2 := number(ts[j].w); (ts[j].w == "or" || ts[j].w == "to") && j+1 < len(ts) {
			if m2, ok3 := number(ts[j+1].w); ok3 && m2 > n && m2 <= 30 {
				n, j = m2, j+2
			}
		} else if ok2 && m > n && m <= 30 {
			n, j = m, j+1
		}
		more := false
		for j < len(ts) && (ts[j].w == "more" || ts[j].w == "other" || ts[j].w == "new" || ts[j].w == "or" || ts[j].w == "so") {
			more = more || ts[j].w == "more" || ts[j].w == "other"
			j++
		}
		if j < len(ts) && (peopleWords[ts[j].w] || peopleWords[ts[j].stem]) || more {
			if j+1 < len(ts) && ts[j].w == "of" && ts[j+1].w != "us" {
				continue
			}
			if us > 0 && more && j < len(ts) && ts[j].w != "of" {
				set(us + int(n)) // "four of us need two more"
				p.markUsed(i, j-i)
				continue
			}
			if n == 1 {
				if ts[i].w == "one" || ts[i].w == "1" {
					p.mode = "one_to_one"
				}
				continue
			}
			if j < len(ts) && ts[j].w == "of" {
				us = int(n)
				set(us) // "four of us" already counts the member
			} else if (p.mode == "group" || p.prior != nil && p.prior.Mode == "group") && !more {
				set(int(n)) // "a group, 4 to 6 people"
			} else {
				set(int(n) + 1) // "three people" plus the member
			}
			p.markUsed(i, j-i)
		}
	}
	if p.take("one on one", "one to one", "1 on 1", "1:1", "just one person", "one person") {
		p.mode, p.groupSize = "one_to_one", 0
	}
}

func (p *parse) readExpiry() {
	if p.now.IsZero() {
		return
	}
	ts := p.ts
	set := func(t time.Time) {
		e := time.Date(t.Year(), t.Month(), t.Day(), 23, 59, 59, 0, t.Location())
		p.expires = &e
	}
	for i := range ts {
		if (ts[i].w == "next" || ts[i].w == "this") && i+1 < len(ts) {
			base := 0
			if ts[i].w == "next" {
				base = 1
			}
			switch ts[i+1].w {
			case "week":
				toSunday := (7 - int(p.now.Weekday())) % 7
				set(p.now.AddDate(0, 0, toSunday+7*base))
				p.markUsed(i, 2)
			case "month":
				first := time.Date(p.now.Year(), p.now.Month()+time.Month(base)+1, 0, 0, 0, 0, 0, p.now.Location())
				set(first)
				p.month = "next month"
				if base == 0 {
					p.month = "this month"
				}
				p.markUsed(i, 2)
			}
		}
		// "for the next two weeks", "in three months"
		if v, ok := number(ts[i].w); ok && i+1 < len(ts) && i > 0 && (ts[i-1].w == "next" || ts[i-1].w == "for" || ts[i-1].w == "in" || ts[i-1].w == "within") {
			d := 0
			switch ts[i+1].stem {
			case "day":
				d = int(v)
			case "week":
				d = 7 * int(v)
			case "month":
				d = 30 * int(v)
			}
			if i+2 < len(ts) && ts[i+2].w == "of" || ts[i-1].w == "for" && (ts[i].w == "a" || ts[i].w == "an") {
				d = 0 // "for a week of hiking" is the trip, not a deadline
			}
			if d > 0 && d <= 730 {
				set(p.now.AddDate(0, 0, d))
				p.markUsed(i-1, 3)
				if i > 1 && ts[i-2].w == "the" {
					p.ts[i-2].used = true
				}
			}
		}
		if m, ok := months[ts[i].w]; ok && (i > 0 && (ts[i-1].w == "in" || ts[i-1].w == "until" || ts[i-1].w == "during" || ts[i-1].w == "by" || ts[i-1].w == "early" || ts[i-1].w == "late" || ts[i-1].w == "mid") || i > 0 && clockLike(ts[i-1].w)) {
			year := p.now.Year()
			if m < p.now.Month() {
				year++
			}
			p.month = "in " + m.String()
			end := time.Date(year, m+1, 0, 0, 0, 0, 0, p.now.Location())
			if d, err := strconv.Atoi(strings.TrimRight(ts[i-1].w, "stndrh")); err == nil && d >= 1 && d <= 31 {
				end = time.Date(year, m, d, 0, 0, 0, 0, p.now.Location())
			}
			set(end)
			p.markUsed(i-1, 2)
		}
	}
}

func clockLike(w string) bool {
	n, err := strconv.Atoi(strings.TrimRight(w, "stndrh"))
	return err == nil && n >= 1 && n <= 31
}

func (p *parse) readRecurrence() {
	if p.has("regular", "regularly", "every", "weekly", "monthly", "fortnightly", "ongoing", "routine", "long term", "longterm", "each week", "once a week", "twice a week", "times a week", "repeat") {
		p.recur = "recurring"
	}
	if p.has("one off", "just once", "only once", "one time", "this once", "a single session") || p.avail.date != nil && p.recur == "" {
		p.recur = "one_time"
	}
	p.take("once a week", "twice a week", "every week", "each week", "times a week", "one off", "just once", "only once", "one time")
	// Ignore urgency so it cannot become a topic or a condition on a match.
	p.take("top priority", "high priority", "low priority", "not urgent", "urgent", "urgently", "asap", "as soon as possible",
		"most important", "really important", "no rush", "no hurry", "when you get a chance")
	if p.take("only strong matches", "be picky", "be selective", "be very selective", "only great matches") {
		p.autonomy = "selective"
	}
	if p.take("surprise me", "cast a wide net", "be adventurous", "open to surprises", "unexpected suggestions") {
		p.autonomy = "exploratory"
	}
	if p.has("someone", "partner", "somebody", "cofounder", "co founder", "a mentor", "a friend") && p.mode == "" {
		p.mode = "one_to_one"
	}
}

var notExclusion = wordSet(`idea problem rush experience preference matter worry worries thanks strings pressure sure know only just
too far necessarily important really need one more much long hurry clue interested mind have good able particularly fussed that then
right yet so bad here there where when what how longer less now wrong quite very allergic trying play played done been`)
var exclTrim = wordSet("any a an the into in of for more to about on with looking want like fan be and or nor either please at all people who are type kind stuff things events event suggestions meeting going")

func (p *parse) boundaryAt(i int) bool {
	t := p.ts[i]
	if t.boundary() && t.w != "," {
		return true
	}
	switch t.w {
	case "but", "please", "because", "though", "although", "preferably", "ideally", "must", "actually", "instead", "whereas", "while":
		return true
	case "and":
		if i+1 < len(p.ts) {
			switch p.ts[i+1].w {
			case "find", "must", "prefer", "want", "i", "im", "close", "near", "within", "looking", "someone", "only", "should", "speaks", "is", "are", "available", "free", "has", "likes", "no", "not", "id", "who":
				return true
			}
			return p.ts[i+1].used
		}
	}
	return false
}

// readExclusions handles "no crypto", "not into clubbing or drinking" and
// "anything but golf".
func (p *parse) readExclusions() {
	ts := p.ts
	for i := 0; i < len(ts); i++ {
		if ts[i].used {
			continue
		}
		start := -1
		switch ts[i].w {
		case "no", "without", "avoid", "except", "excluding", "nor":
			start = i + 1
		case "not", "never":
			start = i + 1
			if i+1 < len(ts) && ts[i+1].w == "interested" && i+2 < len(ts) && ts[i+2].w == "in" {
				start = i + 3
			} else if matchWords(ts, i+1, []string{"looking", "for"}) || matchWords(ts, i+1, []string{"keen", "on"}) || matchWords(ts, i+1, []string{"fond", "of"}) {
				start = i + 3
			} else if matchWords(ts, i+1, []string{"a", "fan", "of"}) || matchWords(ts, i+1, []string{"a", "big", "fan"}) {
				start = i + 4
			}
		case "dont":
			if i+1 < len(ts) && (i == 0 || ts[i-1].w != "who") {
				switch ts[i+1].w {
				case "want", "like", "enjoy", "include", "show":
					start = i + 2
				}
			}
		case "hate", "dislike", "nothing", "arent", "isnt":
			start = i + 1
		case "nobody":
			if i+1 < len(ts) && (ts[i+1].w == "who" || ts[i+1].w == "into" || ts[i+1].w == "with") {
				start = i + 1
			}
		case "anything":
			if i+1 < len(ts) && ts[i+1].w == "but" {
				start = i + 2
			}
		case "other":
			if i > 0 && ts[i-1].w == "anything" && i+1 < len(ts) && ts[i+1].w == "than" {
				start = i + 2
			}
		}
		if start < 0 || start >= len(ts) || ts[start].used || ts[start].boundary() {
			continue
		}
		if matchWords(ts, i, []string{"no", "one", "who"}) {
			start = i + 2
		} else if start == i+1 && (notExclusion[ts[start].w] || strings.HasSuffix(ts[start].w, "ing") && ts[i].w == "without") {
			continue
		}
		end := start
		for end < len(ts) && !ts[end].used {
			if end > start && p.boundaryAt(end) {
				break
			}
			if ts[end].w == "," && !p.listContinues(end) {
				break
			}
			end++
		}
		if n := p.addTerms(&p.excl, start, end); n > 0 {
			p.markUsed(i, end-i)
			i = end - 1
		}
	}
}

// listContinues looks past a comma for "or", as in "no crypto, golf or poker".
func (p *parse) listContinues(i int) bool {
	for j := i + 1; j < len(p.ts) && j <= i+4; j++ {
		if p.ts[j].w == "or" || p.ts[j].w == "nor" {
			return true
		}
		if p.ts[j].boundary() || p.ts[j].used || p.ts[j].w == "and" {
			return false
		}
	}
	return false
}

// addTerms splits ts[a:b] on "or", "and" and commas and keeps the member's own
// words as labels.
func (p *parse) addTerms(dst *[]Term, a, b int) int {
	added := 0
	flush := func(x, y int) {
		for x < y && (exclTrim[p.ts[x].w] || p.ts[x].boundary()) {
			x++
		}
		for y > x && (exclTrim[p.ts[y-1].w] || p.ts[y-1].boundary()) {
			y--
		}
		if x >= y || y-x > 12 {
			return
		}
		t := p.term(x, y)
		if t.Label == "" {
			return
		}
		*dst = append(*dst, t)
		added++
	}
	x := a
	for i := a; i < b; i++ {
		if w := p.ts[i].w; w == "or" || w == "nor" || w == "," || w == "and" && !p.andInsidePhrase(i) {
			flush(x, i)
			x = i + 1
		}
	}
	flush(x, b)
	return added
}

func (p *parse) andInsidePhrase(i int) bool {
	if i < 1 || i+1 >= len(p.ts) {
		return false
	}
	return len(p.c.topics.find([]token{p.ts[i-1], p.ts[i], p.ts[i+1]})) == 1 && p.c.topics.find([]token{p.ts[i-1], p.ts[i], p.ts[i+1]})[0].n == 3
}

func (p *parse) term(x, y int) Term {
	label := cut(strings.TrimSpace(p.text[p.ts[x].start:p.ts[y-1].end]), maxLabel)
	t := Term{Label: capitalise(label)}
	for _, h := range p.c.topics.find(p.ts[x:y]) {
		// "Close to Mississauga" is about where, not about travel.
		if id := h.ids[0]; !placeTopics[id] || p.has(travelCue...) {
			t.Topic = &id
			break
		}
	}
	return t
}

var hardWho = wordSet("speaks speak can has have must knows know owns own doesnt dont isnt lives works drives")
var softWho = wordSet("likes like loves love enjoys enjoy is are wants want shares appreciates")

// readConditions reads "who speaks Spanish", "must be over 30", "with marketing
// experience" and "ideally a morning person".
func (p *parse) readConditions() {
	ts := p.ts
	clauseEnd := func(from int) int {
		e := from
		for e < len(ts) && !(e > from && p.boundaryAt(e)) && ts[e].w != "," {
			if e > from && (ts[e].w == "who" || ts[e].w == "for" && e+1 < len(ts) && ts[e+1].w == "a") {
				break
			}
			e++
		}
		return e
	}
	content := func(a, b int) (int, int) {
		for a < b && (ts[a].used || conditionGlue[ts[a].w]) {
			a++
		}
		// Stop at the first word another field already explained.
		for j := a; j < b; j++ {
			if ts[j].used {
				b = j
			}
		}
		for b > a && conditionGlue[ts[b-1].w] {
			b--
		}
		return a, b
	}
	inWho := false
	add := func(dst *[]Term, a, b int) {
		a, b = content(a, b)
		if a >= b {
			return
		}
		t := p.term(a, b)
		if len(p.c.topics.find(ts[a:b])) > 0 {
			for _, h := range p.c.topics.find(ts[a:b]) {
				if !placeTopics[h.ids[0]] || p.has(travelCue...) {
					p.termTopic = append(p.termTopic, h.ids[0])
				}
			}
		} else if b-a == 1 && (genericWords[ts[a].w] || stopWords[ts[a].w]) {
			return
		}
		*dst = append(*dst, t)
		for j := a; j < b; j++ {
			ts[j].used = true
		}
	}
	for i := 0; i < len(ts); i++ {
		if ts[i].used {
			continue
		}
		next := ""
		if i+1 < len(ts) {
			next = ts[i+1].w
		}
		if ts[i].w == "who" {
			inWho = true
		} else if ts[i].boundary() {
			inWho = false
		}
		if ts[i].w == "and" && inWho && hardWho[next] {
			add(&p.reqs, i+1, clauseEnd(i+1)) // "who is free on weekdays and has a car"
			continue
		}
		switch ts[i].w {
		case "must", "should":
			e := clauseEnd(i + 1)
			if ts[i].w == "must" {
				add(&p.reqs, i+1, e)
			} else {
				add(&p.prefs, i+1, e)
			}
		case "who", "that":
			if ts[i].w == "that" && !hardWho[next] {
				continue
			}
			e := clauseEnd(i + 1)
			switch {
			case next == "is" || next == "are":
				// "who is a beginner" and "who is free Saturdays" belong to
				// other fields; what is left over is a preference.
				if i+2 < len(ts) && levelWords[ts[i+2].w] == "" && (i+3 >= len(ts) || levelWords[ts[i+3].w] == "") {
					add(&p.prefs, i+2, e)
				}
			case hardWho[next]:
				add(&p.reqs, i+1, e)
			case strings.HasSuffix(next, "ed") || next == "became" || next == "grew" || next == "built" || next == "went":
				add(&p.reqs, i+1, e)
			case softWho[next] || strings.HasSuffix(next, "s") && next != "was":
				add(&p.prefs, i+1, e)
			}
		case "with":
			e := clauseEnd(i + 1)
			for j := i + 1; j < e; j++ {
				if ts[j].stem == "experience" || ts[j].stem == "skill" || ts[j].stem == "background" || ts[j].stem == "knowledge" {
					add(&p.reqs, i+1, j+1)
					break
				}
			}
		case "preferably", "ideally", "prefer", "prefers", "bonus":
			if i > 0 && (ts[i-1].w == "would" || ts[i-1].w == "dont") && p.prior == nil && ts[i-1].w == "dont" {
				continue
			}
			add(&p.prefs, i+1, clauseEnd(i+1))
		}
	}
}

var conditionGlue = wordSet("available free be to a an the if they he she is are it would also and or on in at someone person of")

var levelWords = map[string]string{
	"beginner": "beginner", "beginners": "beginner", "novice": "beginner", "newbie": "beginner", "newbies": "beginner", "rookie": "beginner",
	"intermediate": "intermediate", "advanced": "advanced", "expert": "advanced", "experts": "advanced", "experienced": "advanced", "pro": "advanced", "skilled": "advanced", "fluent": "advanced", "native": "advanced",
}

func (p *parse) readLevel() {
	if p.take("any level", "all levels", "level doesnt matter", "level does not matter", "any ability", "any standard", "whatever level", "mixed ability") {
		p.level = "any"
	}
	ts := p.ts
	for i := range ts {
		lv := levelWords[ts[i].w]
		if lv == "" || ts[i].used {
			continue
		}
		self := false
		for j := i - 1; j >= 0 && j >= i-5; j-- {
			if ts[j].boundary() || ts[j].w == "another" || ts[j].w == "fellow" || ts[j].w == "other" || ts[j].w == "for" || ts[j].w == "with" || ts[j].w == "find" || ts[j].w == "someone" || ts[j].w == "prefer" {
				break
			}
			if ts[j].w == "im" || ts[j].w == "am" || ts[j].w == "ive" || ts[j].w == "as" {
				self = true
				break
			}
			if ts[j].w == "not" && p.level == "" {
				lv = ""
				break
			}
		}
		if lv == "" {
			continue
		}
		if self {
			p.selfLevel = lv
		} else if p.level == "" {
			p.level = lv
		}
	}
	if p.selfLevel == "" && p.has("dont know how to", "never played", "never tried", "never done", "just starting", "just started", "starting out", "new to", "complete novice", "havent played", "never been good") {
		p.selfLevel = "beginner"
	}
	if p.selfLevel != "" && p.has("like me", "my level", "same level", "similar level") {
		p.level = p.selfLevel
	}
}

var travelCue = []string{"visiting", "visit", "travel", "travelling", "traveling", "trip", "trips", "holiday", "vacation", "backpacking", "itinerary", "travellers", "travelers", "going to", "flying to", "moving to", "while im in", "when im in", "interrailing", "road trip", "solo travel", "knows"}

func (p *parse) readTopics() {
	travelling := p.has(travelCue...)
	free := p.freeTokens()
	placeAt := func(i int) bool {
		return i > 0 && (p.ts[i-1].w == "near" || p.ts[i-1].w == "around" || p.ts[i-1].w == "in" || p.ts[i-1].w == "to" && i > 1 && p.ts[i-2].w == "close" || p.ts[i-1].w == "from")
	}
	for _, h := range p.c.topics.find(free) {
		if free[h.i].used || h.key == "" {
			continue
		}
		id := h.ids[0]
		t := p.c.topicByID[id]
		if t.Group == "travel" && placeTopics[id] && (!travelling || placeAt(h.i) && !p.has("visiting", "travelling", "traveling", "trip", "holiday", "vacation", "travel")) {
			continue
		}
		if t.Group == "communities" && p.has("food", "cuisine", "restaurant", "music") {
			continue
		}
		// "no longer tennis" and "instead of tennis" name what to drop.
		if h.i > 1 && p.ts[h.i-1].w == "of" && p.ts[h.i-2].w == "instead" || h.i > 0 && p.ts[h.i-1].w == "than" {
			p.negTopics = append(p.negTopics, id)
			continue
		}
		if !slices.Contains(p.topics, id) {
			p.topics = append(p.topics, id)
		}
	}
	if len(p.topics) == 0 && len(p.termTopic) == 0 {
		p.fallback = p.readFallbackTopic()
	}
}

var placeTopics = wordSet("japan portugal spain france italy united_kingdom germany_travel the_alps greece morocco cameroon nigeria ghana kenya south_africa egypt canada united_states mexico brazil india china south_korea thailand vietnam indonesia australia new_zealand")

// freeTokens keeps positions but hides words that already mean something else.
func (p *parse) freeTokens() []token {
	out := make([]token, len(p.ts))
	copy(out, p.ts)
	for i := range out {
		if out[i].used {
			out[i].stem = ""
		}
	}
	return out
}

var (
	topicCues    = wordSet("about into play playing learn learning practise practising try trying love loves enjoy enjoys visiting visit called do doing attend attending watch watching discuss study studying")
	genericWords = wordSet(`people person someone somebody anyone friend friends partner partners buddy others other something anything everything things thing
new more fun time times interested interest interests looking find meet meeting regular regularly together same good nice cool great group groups
event events activity activities project projects sport sports stuff life work business language hobby hobbies place places day week lot
friendship relationship casual serious particular certain some connection connections world community help play playing go going out
who whom them it this that these those there here casually really just only maybe`)
	stopWords = wordSet(`a an the and or but with for from to of in on at by near around within i im me my mine we us our you your he she they their his her
is are was were be been being am do does did have has had can could would should will id ill ive as if so than then too very also not no who
whom which what where when why how please it its this that these those some any all each every`)
)

func (p *parse) readFallbackTopic() string {
	ts := p.ts
	for i := range ts {
		cue := topicCues[ts[i].w] || ts[i].w == "in" && i > 0 && ts[i-1].w == "interested"
		if !cue || ts[i].used {
			continue
		}
		j := i + 1
		for j < len(ts) && (ts[j].w == "a" || ts[j].w == "an" || ts[j].w == "the" || ts[j].w == "some" || ts[j].w == "to" || ts[j].w == "how" || topicCues[ts[j].w]) {
			j++
		}
		var got []string
		for ; j < len(ts) && len(got) < 3; j++ {
			w := ts[j].w
			if ts[j].used || ts[j].boundary() || stopWords[w] || genericWords[w] || len(w) < 3 || levelWords[w] != "" {
				break
			}
			got = append(got, w)
		}
		if len(got) > 0 {
			return strings.Join(got, "_")
		}
	}
	return ""
}

// weakSignals appear in many unrelated requests.
var weakSignals = wordSet("event match team practise course exam industry speaker holiday")

var weakPhrases = map[string]bool{"this friday": true, "this weekend": true, "work in": true, "working on": true, "works in": true, "event": true, "match": true, "team": true, "practise": true, "kid": true, "child": true, "date": true, "relationship": true, "husband": true, "wife": true, "neighbour": true, "join me": true, "spend time with": true, "go out": true, "advice from": true, "guidance": true, "lesson": true, "living nearby": true, "people from": true, "speaker": true, "friend": true, "holiday": true, "network": true, "professional": true, "career": true, "course": true}

func (p *parse) bump(id string, by float64) {
	if p.c.catByID[id] != nil {
		p.scores[id] += by
	}
}

// projectRE finds a thing the member wants to make with the person they meet,
// such as "work on an app with me" or "a designer for my website". It leaves
// out "working on", which usually describes the other person's work.
var projectRE = regexp.MustCompile(`(?i)\b(?:(work on|build|make|create|develop|design|code|start|launch|finish|(?:i'?m|i am|we'?re|we are) (?:building|making|creating|developing|working on))(?: an?| my| our| the| this| some| another)|for (?:an?|my|our)) (?:[a-z0-9-]+ ){0,2}?(app|apps|website|web ?site|web app|software|game|side project|project)\b(?: ([a-z]+))?`)

// projectTopics gives a kind of project its catalog topic. Others have none.
var projectTopics = map[string]string{"app": "mobile_apps", "website": "web_development", "web site": "web_development", "web app": "web_development", "software": "software_engineering", "game": "game_development"}

// readProject notices when someone wants to make something together. A search
// for a business, for guidance or for a group night keeps its own meaning.
func (p *parse) readProject() {
	if p.has("cofounder", "co founder", "cofounders", "business partner", "startup", "start up", "business", "mentor", "mentoring", "mentorship", "learn", "learning", "teach", "study", "class", "course", "volunteer", "volunteers", "volunteering", "charity", "community project", "community projects") {
		return
	}
	m := projectRE.FindStringSubmatch(strings.ReplaceAll(p.text, "’", "'"))
	if m == nil {
		return
	}
	verb, thing := strings.ToLower(m[1]), strings.TrimSuffix(strings.ToLower(m[2]), "s")
	if thing == "game" {
		// "Start a board game night", "for a casual game" and "work on my tennis game" are about playing.
		sport := slices.ContainsFunc(p.topics, func(id string) bool { return p.c.topicByID[id].Group == "sports" })
		if sport || verb == "" || verb == "start" || slices.Contains([]string{"night", "nights", "group", "club", "day", "evening", "plan"}, strings.ToLower(m[3])) {
			return
		}
	}
	p.project, p.fallback = true, ""
	if id := projectTopics[thing]; id != "" && p.c.topicByID[id] != nil && !slices.Contains(p.topics, id) {
		p.topics = append(p.topics, id)
	}
}

func (p *parse) scoreCategories() {
	c := p.c
	// Score on the words left after exclusions; conditions still count.
	view := make([]token, len(p.ts))
	copy(view, p.ts)
	for i := range view {
		if p.inExclusion(i) {
			view[i].stem = ""
		}
	}
	for _, h := range c.signals.find(view) {
		for _, id := range h.ids {
			if c.catByID[id].Sensitive {
				continue // decided below, on stricter evidence
			}
			w := 1.6 + 0.8*float64(h.n)
			if weakPhrases[h.key] {
				w = 1
			}
			p.scores[id] += w
			p.signals++
		}
	}
	topicWeight := func(id string, scale float64) {
		t := c.topicByID[id]
		if t == nil {
			return
		}
		owners := 0
		for _, x := range c.Categories {
			if slices.Contains(x.TopicGroups, t.Group) {
				owners++
			}
		}
		for _, x := range c.Categories {
			if x.Sensitive {
				continue
			}
			if i := slices.Index(x.TopicGroups, t.Group); i >= 0 {
				p.scores[x.ID] += scale * 2.4 / (1 + 0.6*float64(i)) / math.Sqrt(float64(owners))
			}
		}
	}
	for _, id := range p.topics {
		topicWeight(id, 1)
	}
	for _, id := range p.termTopic {
		topicWeight(id, 0.5)
	}
	p.scoreRoles()
	p.scoreRomance()
	if len(p.ts) > 0 {
		p.scoreExtras()
	}
}

func (p *parse) inExclusion(i int) bool {
	for _, t := range p.excl {
		at := strings.Index(strings.ToLower(p.text), strings.ToLower(t.Label))
		if at >= 0 && p.ts[i].start >= at && p.ts[i].end <= at+len(t.Label) {
			return true
		}
	}
	return false
}

// scoreRoles covers wording that says plainly what the search is for.
func (p *parse) scoreRoles() {
	if p.has("cofounder", "co founder", "business partner", "cofounders") {
		p.bump("entrepreneurship", 3)
	}
	if p.has("mentor", "mentors", "mentoring", "mentorship", "mentee") {
		p.bump("mentorship", 3)
	}
	if p.has("has successfully", "who has built", "whos built", "who has already", "been through it", "learn from someone", "learn from people") {
		p.bump("mentorship", 2.5)
	}
	if p.has("volunteer", "volunteers", "volunteering", "community project", "community projects", "charity") {
		p.bump("volunteering", 2.5)
	}
	if p.has("practise") {
		for _, id := range p.topics {
			if g := p.c.topicByID[id].Group; g == "languages" || g == "learning_subjects" {
				p.bump("learning", 2)
			}
		}
	}
	if p.project {
		p.bump("creative_collaboration", 3.2)
		p.signals++
	}
	if p.has("code with", "coding buddy", "coding partner", "program with", "pair programming") {
		p.bump("creative_collaboration", 1.5)
		p.bump("learning", 1.5)
	}
	if p.has("learn", "learning", "study", "studying", "exam") {
		p.bump("learning", 1.5)
	}
	if p.has("creative project", "collaborate", "collaboration", "band", "co write", "jam with", "illustrate", "photo shoot", "shoot a", "for my book", "make a film", "make music") {
		p.bump("creative_collaboration", 2)
	}
	for _, id := range append(slices.Clone(p.topics), p.termTopic...) {
		t := p.c.topicByID[id]
		switch t.Group {
		case "communities":
			if p.has("other", "fellow", "nearby", "local", "community", "living") {
				p.bump("community", 1.2)
			}
		case "professions", "technology":
			if p.has("connect", "network", "talk to", "meet", "chat with", "speak to", "experience", "working on", "work in", "works in", "who work", "who works", "engineers", "developers", "professionals", "people in", "meetup", "traders") {
				p.bump("professional_networking", 1.5)
			}
		case "travel":
			if p.has(travelCue...) {
				p.bump("travel", 2.5)
			}
		case "languages":
			if p.has("speakers", "speaker", "speaking") && !p.has("practise", "learn") {
				p.bump("community", 1.5)
			}
		case "business":
			if p.has("start", "starting", "launch", "launching", "build", "opening", "idea", "raised", "raise") && !p.has("has successfully") {
				p.bump("entrepreneurship", 1.5)
			}
		case "sports", "fitness":
			if p.has("partner", "buddy", "play", "sessions", "game", "team", "group") {
				if t.Group == "sports" {
					p.bump("sports", 1.5)
				} else {
					p.bump("fitness", 1.5)
				}
			}
		case "music", "entertainment", "creative_arts", "hobbies", "games":
			if p.has("class", "workshop", "ticket", "tickets", "spare ticket", "go with", "go to", "going to", "attend", "attending") {
				p.bump("shared_activities", 1.5)
			}
			if t.Group == "entertainment" && p.has("to see", "see") {
				p.bump("entertainment", 1.5)
			}
			if p.has("photographer", "illustrator", "musician", "filmmaker", "singer", "guitarist", "drummer", "bassist", "pianist", "songwriter", "producer", "animator", "sculptor", "actor", "actors", "bandmate", "co write") {
				p.bump("creative_collaboration", 2)
			}
			if t.Group == "creative_arts" && p.has("start a", "make a", "record a", "write a", "create a") {
				p.bump("creative_collaboration", 2)
			}
			if p.has("go dancing", "going dancing", "out dancing") {
				p.bump("entertainment", 3)
			}
			if p.has("night", "nights", "night out") && t.Group != "creative_arts" {
				p.bump("entertainment", 1.5)
			}
		}
	}
	if p.has("moved to my city", "recently moved", "just moved", "new in town", "new to the city", "new to the area", "newcomer", "newcomers") {
		p.bump("community", 1.5)
	}
	if p.has("make friends", "making friends", "new friends", "a friend", "friends", "friendship", "hang out", "spend time with", "regularly spend time") {
		p.bump("friendship", 1.5)
	}
	if p.has("going out", "go out", "night out") {
		p.bump("entertainment", 1.5)
	}
	if p.has("parents", "parent", "mums", "moms", "dads", "playdate", "playdates") {
		p.bump("parenthood", 2.5)
	}
}

// scoreRomance never infers dating. It needs an unmistakable word; softer hints
// make the engine ask.
func (p *parse) scoreRomance() {
	var id string
	for _, x := range p.c.Categories {
		if x.Sensitive && x.ID == "dating" {
			id = x.ID
		}
	}
	if id == "" {
		return
	}
	for i, t := range p.ts {
		prev, next := "", ""
		if i > 0 {
			prev = p.ts[i-1].w
		}
		if i+1 < len(p.ts) {
			next = p.ts[i+1].w
		}
		own := prev == "my" || prev == "our" || prev == "his" || prev == "her" || prev == "your"
		switch t.w {
		case "dating", "romantic", "romantically", "romance", "girlfriend", "boyfriend", "soulmate", "matchmaking":
			if !own && !negatedAt(p.ts, i) {
				p.romance = true
			}
		case "husband", "wife":
			if !own && (prev == "a" || prev == "future" || prev == "find") {
				p.romance = true
			}
		case "date", "dates":
			if (prev == "to" && next != "with" || prev == "a" && next != "for" || prev == "go" || prev == "on" || prev == "dinner" || prev == "blind") && !p.has("up to date", "to date with", "due date", "release date") {
				p.romance = p.romance || prev == "to" || prev == "blind" || p.has("a date", "go on a date", "on dates", "go on dates")
			}
		case "relationship", "relationships":
			switch prev {
			case "serious", "term", "committed", "romantic", "loving", "monogamous":
				p.romance = true
			case "business", "professional", "working", "mentoring":
			default:
				p.perhapsRo = true
			}
		case "partner":
			if prev == "life" || prev == "romantic" {
				p.romance = true
			}
		case "single", "singles":
			if next != "parent" && next != "parents" && next != "mum" && next != "mums" && next != "mom" && next != "moms" && next != "dad" && next != "dads" && next != "session" {
				p.perhapsRo = true
			}
		case "love":
			if prev == "find" || prev == "true" {
				p.romance = true
			}
		case "girl", "girls", "guy", "guys", "lady", "ladies", "chemistry", "cute", "attractive", "hot":
			if t.w != "chemistry" || prev == "with" || prev == "real" {
				p.perhapsRo = p.perhapsRo || t.w != "guys" && t.w != "hot"
			}
		}
	}
	if p.has("who also wants children", "who wants children", "wants kids", "also wants children", "settle down", "get married", "marriage") {
		if p.has("my age", "date", "meet someone", "marriage", "settle down", "get married") && !p.has("marriage advice") {
			p.romance = true
		}
	}
	if p.has("just friends", "not dating", "no dating", "nothing romantic", "not romantic", "platonic", "purely friends", "only friends") {
		p.romance, p.perhapsRo = false, false
	}
	if p.romance {
		p.scores[id] += 6
	}
}

// scoreExtras supports categories added to the catalog later: their own label,
// examples and description are enough to be recognised.
func (p *parse) scoreExtras() {
	seen := map[string]bool{}
	for _, t := range p.ts {
		if !t.used && !stopWords[t.w] && !genericWords[t.w] && len(t.w) > 3 {
			seen[t.stem] = true
		}
	}
	for _, x := range p.c.Categories {
		if x.Sensitive {
			continue
		}
		n := 0
		for _, w := range words(x.Label + " " + strings.Join(x.Examples, " ")) {
			if s := stem(w); seen[s] && !stopWords[w] && !genericWords[w] && len(w) > 3 {
				n++
				delete(seen, s)
			}
		}
		if n >= 2 {
			p.scores[x.ID] += 0.4 * float64(n)
		}
		for w := range seenCopy(words(x.Label), p) {
			if !weakSignals[w] {
				p.scores[x.ID] += 1.2
			}
		}
	}
}

func seenCopy(label []string, p *parse) map[string]bool {
	out := map[string]bool{}
	for _, w := range label {
		if genericWords[w] || stopWords[w] || len(w) < 4 {
			continue
		}
		for _, t := range p.ts {
			if t.stem == stem(w) && !t.used {
				out[w] = true
			}
		}
	}
	return out
}

type ranked struct {
	id    string
	score float64
}

func (p *parse) ranking() []ranked {
	var out []ranked
	for id, s := range p.scores {
		if s > 0 {
			out = append(out, ranked{id, s})
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if d := out[i].score - out[j].score; math.Abs(d) > 1e-9 {
			return d > 0
		}
		return out[i].id < out[j].id
	})
	return out
}

// category returns the one clear category, or the candidates to ask about.
func (p *parse) category() (string, []string) {
	r := p.ranking()
	if p.perhapsRo && !p.romance {
		if len(r) == 0 || r[0].score < 3 || r[0].id == "friendship" || r[0].id == "entertainment" {
			ask := []string{"friendship", "dating"}
			for _, x := range r {
				if !slices.Contains(ask, x.id) && len(ask) < 5 {
					ask = append(ask, x.id)
				}
			}
			return "", ask
		}
	}
	if len(r) == 0 {
		if p.has("who", "someone who", "people who") && (len(p.reqs) > 0 || len(p.fallback) > 0) && p.c.catByID["general"] != nil && len(p.ts) >= 5 {
			return "general", nil
		}
		return "", nil
	}
	if p.signals == 0 && r[0].score < 2 && len(p.reqs) > 0 && p.has("who") && len(p.topics) == 0 && p.scores["general"] > 0 {
		return "general", nil
	}
	if len(r) == 1 && r[0].id == "general" {
		return "general", nil
	}
	if len(r) > 1 && r[1].score >= 4.5 && r[0].score-r[1].score < 2.5 {
		return "", []string{r[0].id, r[1].id} // two requests in one sentence
	}
	if r[0].score >= 1.5 && (len(r) == 1 || r[0].score-r[1].score >= 0.6) {
		return r[0].id, nil
	}
	var ask []string
	for _, x := range r {
		if len(ask) < 5 && (x.score >= r[0].score*0.35 || len(ask) < 2) {
			ask = append(ask, x.id)
		}
	}
	return "", ask
}
