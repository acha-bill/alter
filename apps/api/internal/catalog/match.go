package catalog

import (
	"slices"
	"sort"
	"strings"
	"unicode"
)

// CategorySuggestion is one likely category for a request. Matched holds the
// words that led to it, so the companion can explain itself.
type CategorySuggestion struct {
	CategoryID string   `json:"category_id"`
	Score      int      `json:"score"`
	Matched    []string `json:"matched"`
}

type termRef struct {
	term string
	refs []string
}

type matcher struct {
	topics, signals, places, activities map[string]termRef
	longest                             int
}

var foldRunes = strings.NewReplacer("á", "a", "à", "a", "â", "a", "ä", "a", "ã", "a", "å", "a", "é", "e", "è", "e", "ê", "e", "ë", "e",
	"í", "i", "ì", "i", "î", "i", "ï", "i", "ó", "o", "ò", "o", "ô", "o", "ö", "o", "õ", "o", "ú", "u", "ù", "u", "û", "u", "ü", "u",
	"ç", "c", "ñ", "n", "'", "", "’", "")

// words lowercases, removes common accents and splits on anything that is not a
// letter, a digit, "+" or "&". Hyphens separate words.
func words(s string) []string {
	return strings.FieldsFunc(foldRunes.Replace(strings.ToLower(s)), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r) && !unicode.IsMark(r) && r != '+' && r != '&'
	})
}

func newMatcher(f categoryFile, districts []District) matcher {
	m := matcher{topics: map[string]termRef{}, signals: map[string]termRef{}, places: map[string]termRef{}, activities: map[string]termRef{}}
	add := func(into map[string]termRef, term, ref string) {
		w := words(term)
		if len(w) == 0 {
			return
		}
		m.longest = max(m.longest, len(w))
		k := strings.Join(w, " ")
		r := into[k]
		r.term = term
		r.refs = append(r.refs, ref)
		into[k] = r
	}
	for _, t := range f.Topics {
		add(m.topics, t.Label, t.ID)
		for _, s := range t.Synonyms {
			add(m.topics, s, t.ID)
		}
	}
	for _, c := range f.Categories {
		for _, s := range c.Signals {
			add(m.signals, s, c.ID)
		}
	}
	// These words choose a setting for the member's own map. They never
	// influence the category, matching permissions or candidate selection.
	for _, d := range districts {
		if d.ID == HomeDistrict {
			continue
		}
		add(m.places, d.Name, d.ID)
		for _, alias := range d.Aliases {
			add(m.places, alias, d.ID)
		}
		for _, term := range d.Keywords {
			add(m.activities, term, d.ID)
		}
	}
	return m
}

// Destination selects the setting for an authorised search on its owner's map.
// A private category always stays at its assigned location, even if the request
// mentions another place. Public views still use PublicDistrict.
func (c *Catalog) Destination(category, objective string) string {
	cat, ok := c.Category(category)
	if !ok {
		return HomeDistrict
	}
	if cat.Sensitive {
		return cat.DistrictID
	}
	if d, ok := c.PlaceFor(category, objective); ok {
		return d.ID
	}
	return cat.DistrictID
}

// PlaceFor looks up the island setting for a name or activity, without implying
// any category or sharing what anyone does there. An empty category is a guide
// question. Public place suggestions never contain sensitive categories.
func (c *Catalog) PlaceFor(category, text string) (District, bool) {
	ws := words(text)
	for _, index := range []map[string]termRef{c.matcher.places, c.matcher.activities} {
		best, length := "", 0
		for _, h := range c.matcher.scan(ws, index) {
			for _, id := range h.refs {
				d, _ := c.District(id)
				if h.length > length && (category == "" || category == GeneralCategory || slices.Contains(d.Categories, category)) {
					best, length = id, h.length
				}
			}
		}
		if best != "" {
			return c.District(best)
		}
	}
	return District{}, false
}

type hit struct {
	termRef
	length int
}

// scan finds terms from left to right, always taking the longest that fits.
func (m matcher) scan(ws []string, terms map[string]termRef) []hit {
	var out []hit
	for i := 0; i < len(ws); {
		n := min(m.longest, len(ws)-i)
		for ; n > 0; n-- {
			if r, ok := terms[strings.Join(ws[i:i+n], " ")]; ok {
				out = append(out, hit{r, n})
				break
			}
		}
		i += max(n, 1)
	}
	return out
}

// MatchTopics returns the topics named in text, in order of appearance, without
// repeats. It matches whole words only and never guesses.
func (c *Catalog) MatchTopics(text string) []Topic {
	var out []Topic
	seen := map[string]bool{}
	for _, h := range c.matcher.scan(words(text), c.matcher.topics) {
		for _, id := range h.refs {
			if !seen[id] {
				seen[id] = true
				t, _ := c.Topic(id)
				out = append(out, t)
			}
		}
	}
	return out
}

// SuggestCategories ranks categories for a request, best first. It returns the
// general category when nothing matches. A sensitive category appears only if
// the text asks for it in explicit words.
func (c *Catalog) SuggestCategories(text string) []CategorySuggestion {
	ws := words(text)
	byID := map[string]*CategorySuggestion{}
	add := func(id, term string, score int) {
		s := byID[id]
		if s == nil {
			s = &CategorySuggestion{CategoryID: id}
			byID[id] = s
		}
		s.Score += score
		s.Matched = append(s.Matched, term)
	}
	for _, h := range c.matcher.scan(ws, c.matcher.signals) {
		for _, id := range h.refs {
			add(id, h.term, 3+h.length)
		}
	}
	for _, t := range c.MatchTopics(text) {
		for _, cat := range c.categories.Categories {
			for i, g := range cat.TopicGroups {
				if g != t.Group || cat.ID == GeneralCategory || (cat.Sensitive && byID[cat.ID] == nil) {
					continue
				}
				score := 1
				if i == 0 {
					score = 3
				}
				add(cat.ID, t.Label, score)
			}
		}
	}
	var out []CategorySuggestion
	for _, cat := range c.categories.Categories { // catalog order breaks ties
		if s := byID[cat.ID]; s != nil {
			out = append(out, *s)
		}
	}
	if len(out) == 0 {
		return []CategorySuggestion{{CategoryID: GeneralCategory, Matched: []string{}}}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Score > out[j].Score })
	return out
}
