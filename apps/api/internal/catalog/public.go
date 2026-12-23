package catalog

// Payload is the body of GET /v1/catalog, shaped by the Catalog schema in
// contracts/openapi.yaml. It leaves out the question bank, everything used for
// scoring or matching, phrase templates and model voice instructions.
type Payload struct {
	PersonalityCheck PublicCheck         `json:"personality_check"`
	Personalities    []PublicPersonality `json:"personalities"`
	Avatars          []PublicAvatar      `json:"avatars"`
	Categories       []PublicCategory    `json:"categories"`
	Districts        []PublicDistrict    `json:"districts"`
}

// PublicCheck introduces the personality check.
type PublicCheck struct {
	Title   string `json:"title"`
	Intro   string `json:"intro"`
	Minutes int    `json:"minutes"`
	Next    string `json:"next"`
}

// PublicPersonality is a personality with an example discovery message. The
// example uses made-up people, so label it as an example wherever it is shown.
type PublicPersonality struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Promise string `json:"promise"`
	Sample  string `json:"sample"`
}

// PublicAvatar is a companion look and its options.
type PublicAvatar struct {
	ID          string            `json:"id"`
	Name        string            `json:"name"`
	Description string            `json:"description"`
	Accents     []PublicAccent    `json:"accents"`
	Accessories []PublicAccessory `json:"accessories"`
}

// PublicAccent is a palette, shown by its primary colour.
type PublicAccent struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Colour string `json:"colour"`
}

// PublicAccessory is one optional item.
type PublicAccessory struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// PublicCategory is a category as the member sees it. District is where their
// own companion goes, never where others may see it.
type PublicCategory struct {
	ID          string   `json:"id"`
	Label       string   `json:"label"`
	Description string   `json:"description"`
	Examples    []string `json:"examples"`
	District    string   `json:"district"`
	Sensitive   bool     `json:"sensitive"`
}

// PublicDistrict is a district and what happens there.
type PublicDistrict struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Purpose string `json:"purpose"`
}

// PublicQuestion is a question without scoring data, shaped by the Question
// schema of the contract.
type PublicQuestion struct {
	ID      string         `json:"id"`
	Prompt  string         `json:"prompt"`
	Choices []PublicChoice `json:"choices"`
}

// PublicChoice is a tap answer without scoring data.
type PublicChoice struct {
	ID    string `json:"id"`
	Label string `json:"label"`
}

// Public returns the question without scoring data.
func (q Question) Public() PublicQuestion {
	p := PublicQuestion{ID: q.ID, Prompt: q.Text, Choices: make([]PublicChoice, 0, len(q.Choices))}
	for _, ch := range q.Choices {
		p.Choices = append(p.Choices, PublicChoice{ch.ID, ch.Label})
	}
	return p
}

func (c *Catalog) example(p Personality, id PhraseID) string {
	v := Values{}
	for _, s := range c.personalities.PhraseSpecs {
		if s.ID != id {
			continue
		}
		for _, name := range s.Placeholders {
			ph, _ := find(c.personalities.Placeholders, name, func(x *Placeholder) string { return x.ID })
			v[name] = ph.Example
		}
	}
	line, _ := c.Phrase(p.ID, id, v) // validate guarantees that examples render
	return line
}

// Public builds the client payload. Build it once at startup and reuse it.
func (c *Catalog) Public() Payload {
	in := c.questions.Intro
	p := Payload{PersonalityCheck: PublicCheck{Title: in.Title, Minutes: in.Minutes, Next: in.Next,
		Intro: in.Purpose + " " + in.Duration + " " + in.Skipping + " " + in.Privacy}}
	for _, x := range c.personalities.Personalities {
		p.Personalities = append(p.Personalities, PublicPersonality{x.ID, x.Name, x.Promise, c.example(x, DiscoveryFound)})
	}
	for _, x := range c.avatars.Avatars {
		a := PublicAvatar{ID: x.ID, Name: x.Name, Description: x.Description}
		for _, y := range x.Palettes {
			a.Accents = append(a.Accents, PublicAccent{y.ID, y.Name, y.Primary})
		}
		for _, y := range x.Accessories {
			a.Accessories = append(a.Accessories, PublicAccessory{y.ID, y.Name})
		}
		p.Avatars = append(p.Avatars, a)
	}
	for _, x := range c.categories.Categories {
		p.Categories = append(p.Categories, PublicCategory{x.ID, x.Label, x.Description, x.Examples, x.DistrictID, x.Sensitive})
	}
	for _, x := range c.districts.Districts {
		p.Districts = append(p.Districts, PublicDistrict{x.ID, x.Name, x.Purpose + ". " + x.Description})
	}
	return p
}
