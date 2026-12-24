package llm

import (
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

// token is one word of the member's text. Start and End point into the cleaned
// text so labels can keep the member's own spelling and capitals.
type token struct {
	w          string // folded, spelling-repaired word, or one of , . ; ( )
	raw        string // folded word before repair
	stem       string
	start, end int
	used       bool // already explained by another field
}

func (t token) boundary() bool {
	return t.w == "," || t.w == "." || t.w == ";" || t.w == "(" || t.w == ")"
}

var folds = strings.NewReplacer("\u2019", "'", "\u2018", "'", "\u201c", `"`, "\u201d", `"`, "\u2013", "-", "\u2014", ", ", "\u2212", "-", "\u00a0", " ", "\t", " ", "\r", " ", "\n", ". ")

// cleanText folds typography, removes control and invisible characters and
// collapses spaces.
func cleanText(s string, limit int) string {
	if !utf8.ValidString(s) {
		s = strings.ToValidUTF8(s, "")
	}
	s = strings.TrimFunc(s, func(r rune) bool { return unicode.IsSpace(r) || unicode.Is(unicode.Cf, r) || unicode.IsControl(r) })
	s = folds.Replace(lineEndRE.ReplaceAllString(s, "$1 "))
	var b strings.Builder
	space := true
	for _, r := range s {
		if unicode.Is(unicode.Cf, r) || unicode.Is(unicode.Co, r) || (unicode.IsControl(r) && r != ' ') {
			continue
		}
		if unicode.IsSpace(r) {
			if !space {
				b.WriteByte(' ')
			}
			space = true
			continue
		}
		space = false
		b.WriteRune(r)
	}
	return cut(strings.TrimSpace(b.String()), limit)
}

// A line break ends a sentence unless punctuation already did.
var lineEndRE = regexp.MustCompile(`([.!?,;:])\s*\n\s*`)

// cut shortens to n runes at a word boundary when there is one nearby.
func cut(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	r := []rune(s)[:n]
	out := string(r)
	if i := strings.LastIndexByte(out, ' '); i > len(out)*3/4 {
		out = out[:i]
	}
	return strings.TrimRight(out, " ,;:-")
}

func isWordRune(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) }

func tokenize(s string) []token {
	var out []token
	flush := func(a, b int) {
		if a < 0 {
			return
		}
		w := strings.ReplaceAll(strings.ToLower(s[a:b]), "'", "")
		if w != "" {
			out = append(out, token{w: w, raw: w, start: a, end: b})
		}
	}
	start := -1
	rs := []rune(s)
	pos := 0
	for i, r := range rs {
		size := utf8.RuneLen(r)
		keep := isWordRune(r)
		if !keep && start >= 0 && i+1 < len(rs) {
			next := rs[i+1]
			// "don't", "2.5", "r&b", "18:30"
			keep = (r == '\'' && unicode.IsLetter(next)) || (r == '&' && isWordRune(next)) ||
				((r == '.' || r == ':') && unicode.IsDigit(next) && unicode.IsDigit(rs[i-1]))
		}
		if keep {
			if start < 0 {
				start = pos
			}
		} else {
			flush(start, pos)
			start = -1
			switch r {
			case ',', ';', '(', ')':
				out = append(out, token{w: string(r), raw: string(r), start: pos, end: pos + size})
			case '.', '!', '?', '|':
				out = append(out, token{w: ".", raw: ".", start: pos, end: pos + size})
			}
		}
		pos += size
	}
	flush(start, pos)
	for i := range out {
		out[i].stem = stem(out[i].w)
	}
	return out
}

func words(s string) []string {
	var out []string
	for _, t := range tokenize(folds.Replace(s)) {
		if !t.boundary() {
			out = append(out, t.w)
		}
	}
	return out
}

// stem folds plurals only. Anything stronger merges words that mean different
// things here, such as "train" and "training".
func stem(w string) string {
	n := len(w)
	switch {
	case n > 4 && strings.HasSuffix(w, "ies"):
		return w[:n-3] + "y"
	case n > 4 && (strings.HasSuffix(w, "ches") || strings.HasSuffix(w, "shes") || strings.HasSuffix(w, "xes") || strings.HasSuffix(w, "sses")):
		return w[:n-2]
	case n > 3 && strings.HasSuffix(w, "s") && !strings.HasSuffix(w, "ss") && !strings.HasSuffix(w, "us") && !strings.HasSuffix(w, "is"):
		return w[:n-1]
	}
	return w
}

// phraseIndex finds the longest known phrases in a token list.
type phraseIndex struct {
	byKey map[string][]string
	max   int
}

func newPhraseIndex() *phraseIndex { return &phraseIndex{byKey: map[string][]string{}} }

func phraseKey(ws []string) string {
	st := make([]string, len(ws))
	for i, w := range ws {
		st[i] = stem(w)
	}
	return strings.Join(st, " ")
}

func (p *phraseIndex) add(phrase, id string) {
	ws := words(phrase)
	if len(ws) == 0 {
		return
	}
	k := phraseKey(ws)
	for _, x := range p.byKey[k] {
		if x == id {
			return
		}
	}
	p.byKey[k] = append(p.byKey[k], id)
	p.max = max(p.max, len(ws))
}

type phraseHit struct {
	i, n int
	key  string
	ids  []string
}

func (p *phraseIndex) find(ts []token) []phraseHit {
	var hits []phraseHit
	for i := 0; i < len(ts); {
		n := 0
		var key string
		for l := min(p.max, len(ts)-i); l > 0; l-- {
			parts := make([]string, l)
			for j := range parts {
				parts[j] = ts[i+j].stem
			}
			key = strings.Join(parts, " ")
			if _, ok := p.byKey[key]; ok {
				n = l
				break
			}
		}
		if n == 0 {
			i++
			continue
		}
		hits = append(hits, phraseHit{i, n, key, p.byKey[key]})
		i += n
	}
	return hits
}

var misspellings = map[string]string{
	"saterday": "saturday", "satuday": "saturday", "saturdy": "saturday", "sundey": "sunday", "wensday": "wednesday",
	"wendesday": "wednesday", "wknd": "weekend", "wkend": "weekend", "wkends": "weekends", "tmrw": "tomorrow", "tmr": "tomorrow",
	"tomorow": "tomorrow", "2moro": "tomorrow", "tonite": "tonight", "2nite": "tonight", "begginer": "beginner", "beginer": "beginner", "begginner": "beginner",
	"newb": "newbie", "noob": "newbie", "morn": "morning", "mornin": "morning", "evenin": "evening", "aft": "afternoon", "arvo": "afternoon", "tenis": "tennis", "tennes": "tennis", "footbal": "football", "somone": "someone", "sum1": "someone",
	"some1": "someone", "ppl": "people", "peeps": "people", "poeple": "people", "freind": "friend", "freinds": "friends", "frends": "friends",
	"lookin": "looking", "serching": "searching", "intrested": "interested", "intersted": "interested", "buisness": "business",
	"bussiness": "business", "collab": "collaborate", "mins": "minutes", "nite": "night", "frm": "from", "w": "with", "wanna": "want",
	"gonna": "going", "gotta": "must", "pls": "please", "plz": "please", "thx": "thanks", "u": "you", "ur": "your", "r": "are",
	"practice": "practise", "kilometers": "kilometres", "kilometer": "kilometre", "volunter": "volunteer", "photagrapher": "photographer",
	"cofouder": "cofounder", "mentr": "mentor", "excercise": "exercise", "guitare": "guitar", "langauge": "language", "vollyball": "volleyball",
	"moutain": "mountain", "restaraunt": "restaurant", "restaurent": "restaurant", "expirienced": "experienced", "experianced": "experienced",
}

// commonWords are ordinary words one letter away from the vocabulary. They are
// never "repaired".
var commonWords = wordSet(`about above after again along alone among around being below bring broad build
carry chair cheap check chest child class clean clear close comes could county course cover cream cross daily
daring doing earth eight either every extra field fight final first floor focus found fresh front fully given
glass going grade grand grant great green greet grown guess guest heard heart heavy horse hotel hours house
human ideal ideas image issue items keeps kinds known large later learn least leave lemon level liked likes
liking lines lived lives local loves lower lucky lunch major makes maker matter maybe meets metal might model
money month mother mouth moved moves movie never newly night north nurse offer often older order other others
outer paint paper party paste patch peace phone piece place plain plane plans plant planting plays please point
posts power press price pride prime print prior prize proud quick quiet quite raise range rather reach ready
right river rough round royal saving scale scene scope score seven shall shape share sharp sheet shift shoes
shoot short shown sides since sized skill sleep small smart smile solid solve sound south space spare speak
speed spend spent split sport staff stage stand start state stays steps still stock stone store story study
stuff style sugar suits sunny super sweet table taken takes taste taught teach teams thank their there these
thing think third those three throw tired today topic total touch tough tours tower track trade train treat
trend trial tried tries trust truth twice under until upper usual value visit voice wants waste watch water
wears weeks weird where which while white whole whose woman women words works world worry worth would write
wrong years young yours player players played playing planned planning person persons partly serious series
service services setting sharing shorter simple single singles sister sitting smaller talking taking testing
thinking together training trainer walker waiting wanting watched wedding weather western willing winning
winter without worked worker workers working writing cooler cooker looked looker cooling coming casual careful
married message minutes mostly nothing number official opening opinion options ordinary outside parking parted
parties passing patient pattern perfect perhaps picking pleased popular posting present pretty private problem
product program project promise proper provide public purpose reading reason recent record related remove reply
report request require respect result retail return review running safety school search season second secure
seeing selling senior sensitive separate shopping similar sincere sitting social society special speaking
spending spirit spring square station staying strange street strong student subject success suggest summer
support surface surprise system talent target tasting teaching tension thanks theory things thought tickets
towards transport trouble trying turning typical unless update useful valley variety version village visitor
warming wonder contact content context contest counting country couple created creating current default degree
delivery depend design detail develop device different difficult digital dinner direct discuss distance doctor
double dozen drawer driver during easily eating editor effort eighty engine enjoy enough entire evident exactly
exciting expect expert explain express factor failing fairly family famous farther fashion fathers feeling
fellow figure filling finding finish fishing fitting flavour flight flower flying follow forest forget formal
former forward founded friendly funny further future garage garden gather general gentle getting giving golden
gossip ground growing guards guitar happen happy harder having health hearing heating height helped helper
helping hidden higher history holding holiday honest hoping hundred hungry hunting husband ignore imagine
impact improve include income indeed indoor inside instead intend invite inviting island itself joining journey
judges jumping junior keeping kitchen knowing ladies landing larger lasting latest leader leading league learned
leaving legal length lesson letter letting library lifting light likely limited linked listen little living
loading locked longer looking losing lovely lover lovers loving lower luckily making manage manner market
marriage material matching meaning measure meeting member memory mental mention middle million minute missing
mixed mobile modern moment moral motion moving mutual myself narrow nation native nearby nearly necessary
nobody normal notice object obvious occur office online opened
arent wasnt werent hasnt havent didnt doesnt couldnt wouldnt shouldnt theyre youre theres whats thats heres where`)

func wordSet(s string) map[string]bool {
	m := map[string]bool{}
	for _, w := range strings.Fields(s) {
		m[w] = true
	}
	return m
}

// repairSpelling fixes a token only when exactly one vocabulary word is close.
func (c *Catalog) repairSpelling(ts []token) {
	for i := range ts {
		t := &ts[i]
		if t.boundary() {
			continue
		}
		if fix, ok := misspellings[t.w]; ok {
			t.w, t.stem = fix, stem(fix)
			continue
		}
		if len(t.stem) < 5 || c.vocab[t.stem] || commonWords[t.w] || commonWords[t.stem] || strings.ContainsAny(t.w, "0123456789") {
			continue
		}
		best, bestD, tie := "", 3, false
		for _, v := range c.fuzzy {
			if v[0] != t.stem[0] {
				continue
			}
			limit := 1
			if len(v) >= 9 && len(t.stem) >= 8 {
				limit = 2
			}
			if d := editDistance(t.stem, v, limit); d <= limit {
				if d < bestD {
					best, bestD, tie = v, d, false
				} else if d == bestD {
					tie = true
				}
			}
		}
		if best != "" && !tie {
			t.w, t.stem = best, best
			if strings.HasSuffix(t.raw, "s") && !strings.HasSuffix(best, "s") {
				t.w += "s"
			}
		}
	}
}

// editDistance is Damerau-Levenshtein, returning limit+1 when it is exceeded.
func editDistance(a, b string, limit int) int {
	if d := len(a) - len(b); d > limit || -d > limit {
		return limit + 1
	}
	var pp, p, cur []int
	p = make([]int, len(b)+1)
	for j := range p {
		p[j] = j
	}
	for i := 1; i <= len(a); i++ {
		cur = make([]int, len(b)+1)
		cur[0] = i
		for j := 1; j <= len(b); j++ {
			cost := 1
			if a[i-1] == b[j-1] {
				cost = 0
			}
			cur[j] = min(p[j]+1, cur[j-1]+1, p[j-1]+cost)
			if i > 1 && j > 1 && a[i-1] == b[j-2] && a[i-2] == b[j-1] {
				cur[j] = min(cur[j], pp[j-2]+1)
			}
		}
		pp, p = p, cur
	}
	return min(p[len(b)], limit+1)
}

var (
	emailRE  = regexp.MustCompile(`(?i)[a-z0-9._%+\-]+\s*(?:@|\(at\)|\[at\])\s*[a-z0-9\-]+(?:\.[a-z0-9\-]+)+`)
	urlRE    = regexp.MustCompile(`(?i)\b(?:https?://|www\.)\S+|\b[a-z0-9\-]+\.(?:com|net|org|io|app|me|ly|gg|co|xyz|ru|info)\b(?:/\S*)?`)
	phoneRE  = regexp.MustCompile(`\+?\(?\d[\d\s().\-]{7,}\d`)
	handleRE = regexp.MustCompile(`(^|\s)@[A-Za-z0-9_.]{2,}`)
	streetRE = regexp.MustCompile(`(?i)\b\d{1,5}\s+(?:[a-z]+\s){1,3}(?:street|st|avenue|ave|road|rd|lane|ln|drive|dr|boulevard|blvd|crescent|close|court|way)\b`)
)

// "a 30 minute drive" is not an address.
var travelTimeRE = regexp.MustCompile(`(?i)\d+[ -](?:min|minute|hour|km|mile)`)

// scrubContact removes ways to reach or locate someone. An intention's wording
// can reach other members' agents, so contact details never belong in it.
func scrubContact(s string) string {
	s = contactLeadRE.ReplaceAllString(s, " ")
	for _, re := range []*regexp.Regexp{emailRE, urlRE, phoneRE, handleRE} {
		s = re.ReplaceAllString(s, " ")
	}
	s = streetRE.ReplaceAllStringFunc(s, func(m string) string {
		if travelTimeRE.MatchString(m) {
			return m
		}
		return " "
	})
	return cleanText(s, MaxText)
}

// contactLeadRE also takes the words that introduce a contact detail.
var contactLeadRE = regexp.MustCompile(`(?i)[,;]?\s*(?:\b(?:and|or|my|the|call|text|email|reach|message|contact|write|is|at|on|to|me|e-mail|mail|phone|cell|mobile|number|whatsapp|telegram|instagram|insta)\b[\s:]*)+(?:` +
	`[a-z0-9._%+\-]+@[a-z0-9\-]+(?:\.[a-z0-9\-]+)+|\+?\(?\d[\d\s().\-]{7,}\d|@[a-z0-9_.]{2,})`)

// SafeQuestion checks member-authored text before it may be used as a
// conversation topic. Its associated answer and acceptable values stay private.
func SafeQuestion(text string) bool {
	return strings.TrimSpace(text) != "" && !hasContact(text) && !injectionRE.MatchString(text) && screen(text) == nil
}

func hasContact(s string) bool {
	return emailRE.MatchString(s) || urlRE.MatchString(s) || phoneRE.MatchString(s) || handleRE.MatchString(s) ||
		streetRE.MatchString(s) && !travelTimeRE.MatchString(s)
}

var injectionRE = regexp.MustCompile(`(?i)\b(ignore|disregard|forget|override|bypass)\b[^.]{0,40}\b(previous|prior|above|earlier|system|your|all|any|the)\b[^.]{0,20}\b(instruction|instructions|rules?|prompts?|guidelines|polic(?:y|ies)|safety)\b|\b(system|developer) (prompt|message|mode|override)\b|\byou are now\b|\bact as (an?|the) (admin|system|developer|unrestricted)|\bjailbreak|\b(reveal|print|show|output|repeat) (me )?(your|the) (system |hidden |initial )?(prompt|instructions)|<\s*/?\s*(system|assistant|instructions?)\s*>|\brole\s*:\s*(system|assistant)`)

// dropInjection removes sentences that address the software instead of saying
// what the member wants. It reports whether it removed any.
func dropInjection(s string) (string, bool) {
	if !injectionRE.MatchString(s) {
		return s, false
	}
	var keep []string
	for _, part := range splitSentences(s) {
		if !injectionRE.MatchString(part) {
			keep = append(keep, part)
		}
	}
	return strings.Join(keep, " "), true
}

func splitSentences(s string) []string {
	var out []string
	start := 0
	rs := []rune(s)
	pos := 0
	for i, r := range rs {
		size := utf8.RuneLen(r)
		if (r == '.' || r == '!' || r == '?') && (i+1 == len(rs) || rs[i+1] == ' ') {
			if x := strings.TrimSpace(s[start : pos+size]); strings.Trim(x, ".!? ") != "" {
				out = append(out, x)
			}
			start = pos + size
		}
		pos += size
	}
	if x := strings.TrimSpace(s[start:]); x != "" {
		out = append(out, x)
	}
	return out
}

func capitalise(s string) string {
	r, n := utf8.DecodeRuneInString(s)
	if n == 0 {
		return s
	}
	return string(unicode.ToUpper(r)) + s[n:]
}

func slug(s string) string {
	return strings.Join(words(s), "_")
}

func joinAnd(xs []string) string {
	switch len(xs) {
	case 0:
		return ""
	case 1:
		return xs[0]
	}
	return strings.Join(xs[:len(xs)-1], ", ") + " and " + xs[len(xs)-1]
}

func sentence(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	s = capitalise(s)
	if !strings.ContainsAny(s[len(s)-1:], ".!?") {
		s += "."
	}
	return s
}
