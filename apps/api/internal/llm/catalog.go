package llm

import (
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"

	"alter/internal/catalog"
)

// Category, Clarifier, Topic and Personality mirror the catalog files. Fields
// this package does not need are left out.
type Category struct {
	ID           string   `json:"id"`
	Label        string   `json:"label"`
	Description  string   `json:"description"`
	Examples     []string `json:"examples"`
	Sensitive    bool     `json:"sensitive"`
	DistrictID   string   `json:"district_id"`
	ClarifierIDs []string `json:"clarifier_ids"`
	TopicGroups  []string `json:"topic_groups"`
	Signals      []string `json:"signals"`
}

type Clarifier struct {
	ID       string            `json:"id"`
	Text     string            `json:"text"`
	Multiple bool              `json:"multiple"`
	Answers  []ClarifierAnswer `json:"answers"`
}

type ClarifierAnswer struct {
	ID    string `json:"id"`
	Label string `json:"label"`
	Set   Draft  `json:"set"`
	empty bool
}

type Topic struct {
	ID       string   `json:"id"`
	Label    string   `json:"label"`
	Group    string   `json:"group"`
	Synonyms []string `json:"synonyms"`
	// Sensitive topics come only from the member's own words.
	Sensitive bool `json:"sensitive"`
}

type Personality struct {
	ID         string            `json:"id"`
	Name       string            `json:"name"`
	Voice      string            `json:"voice"`
	VoiceAvoid string            `json:"voice_avoid"`
	Phrases    map[string]string `json:"phrases"`
}

// Catalog is the vocabulary both engines work from.
type Catalog struct {
	Categories    []Category
	Clarifiers    []Clarifier
	Topics        []Topic
	Personalities []Personality
	world         *catalog.Catalog

	placeExamples map[string]string // exact editable example to its non-sensitive category
	places        []placePattern
	catByID       map[string]*Category
	clarByID      map[string]*Clarifier
	topicByID     map[string]*Topic
	persByID      map[string]*Personality
	topics        *phraseIndex
	signals       *phraseIndex
	vocab         map[string]bool
	fuzzy         []string
}

// LoadCatalog reads the contents of categories.json and personalities.json.
func LoadCatalog(categories, personalities []byte) (*Catalog, error) {
	var c struct {
		Categories []Category  `json:"categories"`
		Clarifiers []Clarifier `json:"clarifiers"`
		Topics     []Topic     `json:"topics"`
	}
	if err := json.Unmarshal(categories, &c); err != nil {
		return nil, fmt.Errorf("llm: categories: %w", err)
	}
	var p struct {
		Personalities []Personality `json:"personalities"`
	}
	if err := json.Unmarshal(personalities, &p); err != nil {
		return nil, fmt.Errorf("llm: personalities: %w", err)
	}
	cat := &Catalog{Categories: c.Categories, Clarifiers: c.Clarifiers, Topics: c.Topics, Personalities: p.Personalities}
	if len(cat.Categories) == 0 || len(cat.Personalities) == 0 {
		return nil, errors.New("llm: the catalog has no categories or no personalities")
	}
	cat.index()
	return cat, nil
}

func (c *Catalog) index() {
	c.catByID = map[string]*Category{}
	c.clarByID = map[string]*Clarifier{}
	c.topicByID = map[string]*Topic{}
	c.persByID = map[string]*Personality{}
	c.topics = newPhraseIndex()
	c.signals = newPhraseIndex()
	c.vocab = map[string]bool{}
	for i := range c.Categories {
		x := &c.Categories[i]
		c.catByID[x.ID] = x
		for _, s := range x.Signals {
			c.signals.add(s, x.ID)
		}
	}
	for i := range c.Clarifiers {
		x := &c.Clarifiers[i]
		c.clarByID[x.ID] = x
		for j := range x.Answers {
			x.Answers[j].empty = draftIsEmpty(x.Answers[j].Set)
		}
	}
	for i := range c.Topics {
		x := &c.Topics[i]
		c.topicByID[x.ID] = x
		if !ambiguousTopicWords[strings.ToLower(x.Label)] {
			c.topics.add(x.Label, x.ID)
		}
		for _, s := range x.Synonyms {
			c.topics.add(s, x.ID)
		}
	}
	for i := range c.Personalities {
		c.persByID[c.Personalities[i].ID] = &c.Personalities[i]
	}
	for alias, id := range extraTopicAliases {
		if c.topicByID[id] != nil {
			c.topics.add(alias, id)
		}
	}
	// Spelling repair never leads towards dating or a community: guessing
	// either from a typo would be wrong in a way that matters.
	noFuzzy := map[string]bool{}
	for _, x := range c.Categories {
		if x.Sensitive {
			for _, s := range x.Signals {
				for _, w := range words(s) {
					noFuzzy[stem(w)] = true
				}
			}
		}
	}
	seen := map[string]bool{}
	add := func(phrase string, repair bool) {
		for _, w := range words(phrase) {
			s := stem(w)
			c.vocab[s] = true
			if repair && len(s) >= 5 && !noFuzzy[s] && !seen[s] {
				seen[s] = true
				c.fuzzy = append(c.fuzzy, s)
			}
		}
	}
	for _, x := range c.Categories {
		for _, s := range x.Signals {
			add(s, !x.Sensitive)
		}
	}
	for _, t := range c.Topics {
		for _, s := range append([]string{t.Label}, t.Synonyms...) {
			add(s, t.Group != "communities" && t.Group != "travel")
		}
	}
	for _, w := range strings.Fields(functionalWords) {
		add(w, true)
	}
	sort.Strings(c.fuzzy)
}

// ambiguousTopicWords are labels that are ordinary words on their own.
var ambiguousTopicWords = map[string]bool{"nature": true, "go": true, "collecting": true}

var extraTopicAliases = map[string]string{
	"bookclub": "reading", "nature walks": "nature", "photo": "photography", "guitarist": "guitar", "pianist": "piano",
	"drummer": "drums", "runner": "running", "hiker": "hiking", "cyclist": "cycling", "swimmer": "swimming",
	"climber": "climbing", "footballer": "football", "footy": "football", "painter": "painting",
	"weights": "gym", "lift weights": "gym", "crypto networking": "blockchain", "bitcoin": "blockchain",
	"nft": "blockchain", "nfts": "blockchain", "dancer": "dance", "actor": "acting", "bike": "cycling",
	"jog": "running", "run": "running",
}

const functionalWords = `saturday sunday monday tuesday wednesday thursday friday weekend weekday morning
afternoon evening tonight tomorrow beginner intermediate advanced experience experienced online remote someone people
partner friend regular weekly monthly kilometre kilometer within interested looking please group cofounder
founder mentor volunteer photographer musician engineer business marketing children parent language practise
practice concert travel preferably ideally`

func draftIsEmpty(d Draft) bool {
	b, _ := json.Marshal(d)
	return string(b) == "{}"
}

func (c *Catalog) personality(id string) *Personality {
	if p := c.persByID[id]; p != nil {
		return p
	}
	return &c.Personalities[0]
}

func (c *Catalog) topicLabel(id string) string {
	if t := c.topicByID[id]; t != nil {
		return t.Label
	}
	return strings.ReplaceAll(id, "_", " ")
}

func (c *Catalog) categoryLabel(id string) string {
	if x := c.catByID[id]; x != nil {
		return x.Label
	}
	return id
}

// Phrase fills one of a personality's templates. It returns "" if the template
// is missing or a placeholder has no value, so a caller never shows a gap.
func (c *Catalog) Phrase(personalityID, phraseID string, values map[string]string) string {
	t := c.personality(personalityID).Phrases[phraseID]
	if t == "" {
		return ""
	}
	pairs := make([]string, 0, 2*len(values))
	for k, v := range values {
		if v == "" && strings.Contains(t, "{"+k+"}") {
			return ""
		}
		pairs = append(pairs, "{"+k+"}", v)
	}
	// Replace in one pass, so a value containing "{person}" stays literal.
	out := strings.NewReplacer(pairs...).Replace(t)
	for _, k := range placeholders {
		if _, ok := values[k]; !ok && strings.Contains(t, "{"+k+"}") {
			return ""
		}
	}
	return out
}

var placeholders = []string{"human", "agent", "person", "question", "objective", "summary", "reason", "fit", "open", "finding", "detail", "activity"}
