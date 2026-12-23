package catalog

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io/fs"
	"regexp"
	"strings"

	catalogdata "alter/catalog"
)

// GeneralCategory is the fallback for requests that fit no other category.
const GeneralCategory = "general"

// HomeDistrict is where idle and paused companions are.
const HomeDistrict = "home"

// Catalog is the validated, read-only product content.
type Catalog struct {
	questions     questionFile
	archetypes    archetypeFile
	personalities personalityFile
	avatars       avatarFile
	categories    categoryFile
	districts     districtFile
	matcher       matcher
}

// Load reads and validates the embedded catalog.
func Load() (*Catalog, error) { return LoadFS(catalogdata.Files) }

// LoadFS reads and validates a catalog from fsys.
func LoadFS(fsys fs.FS) (*Catalog, error) {
	c := &Catalog{}
	for _, f := range []struct {
		name string
		into any
	}{
		{"questions.json", &c.questions},
		{"archetypes.json", &c.archetypes},
		{"personalities.json", &c.personalities},
		{"avatars.json", &c.avatars},
		{"categories.json", &c.categories},
		{"districts.json", &c.districts},
	} {
		raw, err := fs.ReadFile(fsys, f.name)
		if err != nil {
			return nil, fmt.Errorf("catalog: %w", err)
		}
		dec := json.NewDecoder(bytes.NewReader(raw))
		dec.DisallowUnknownFields()
		if err := dec.Decode(f.into); err != nil {
			return nil, fmt.Errorf("catalog: %s: %w", f.name, err)
		}
	}
	if err := c.validate(); err != nil {
		return nil, err
	}
	c.matcher = newMatcher(c.categories, c.districts.Districts)
	return c, nil
}

func find[T any](items []T, id string, key func(*T) string) (T, bool) {
	for i := range items {
		if key(&items[i]) == id {
			return items[i], true
		}
	}
	var zero T
	return zero, false
}

// BankVersion is the version to store with a member's answers.
func (c *Catalog) BankVersion() int { return c.questions.Version }

// Run returns the limits of one personality check.
func (c *Catalog) Run() Run { return c.questions.Run }

// Questions returns the whole bank, including scoring data. Server use only.
func (c *Catalog) Questions() []Question { return c.questions.Questions }

// Question returns one question, including scoring data. Server use only.
func (c *Catalog) Question(id string) (Question, bool) {
	return find(c.questions.Questions, id, func(q *Question) string { return q.ID })
}

// DimensionInfo returns the copy for one dimension.
func (c *Catalog) DimensionInfo(id string) (Dimension, bool) {
	return find(c.questions.Dimensions, id, func(d *Dimension) string { return d.ID })
}

// Archetypes returns the 12 distinct results.
func (c *Catalog) Archetypes() []Archetype { return c.archetypes.Archetypes }

// UnknownArchetype is the result when there are too few answers.
func (c *Catalog) UnknownArchetype() Archetype { return c.archetypes.Unknown }

// MixedArchetype is the result when enough answers show no clear pattern.
func (c *Catalog) MixedArchetype() Archetype { return c.archetypes.Mixed }

// Disclaimer is shown with every result.
func (c *Catalog) Disclaimer() string { return c.archetypes.Disclaimer }

// Archetype returns any result, including the unknown and mixed ones.
func (c *Catalog) Archetype(id string) (Archetype, bool) {
	for _, a := range []Archetype{c.archetypes.Unknown, c.archetypes.Mixed} {
		if a.ID == id {
			return a, true
		}
	}
	return find(c.archetypes.Archetypes, id, func(a *Archetype) string { return a.ID })
}

// Personalities returns every companion personality.
func (c *Catalog) Personalities() []Personality { return c.personalities.Personalities }

// Personality returns one companion personality.
func (c *Catalog) Personality(id string) (Personality, bool) {
	return find(c.personalities.Personalities, id, func(p *Personality) string { return p.ID })
}

// DefaultRecommendations are suggested when answers give no basis for a match,
// always with the returned reason.
func (c *Catalog) DefaultRecommendations() (ids []string, reason string) {
	return c.personalities.DefaultRecommendations, c.personalities.DefaultReason
}

// PhraseSpecs documents every phrase and its required facts.
func (c *Catalog) PhraseSpecs() []PhraseSpec { return c.personalities.PhraseSpecs }

// Placeholders documents every placeholder and the form its value must take.
func (c *Catalog) Placeholders() []Placeholder { return c.personalities.Placeholders }

// Avatars returns every companion look.
func (c *Catalog) Avatars() []Avatar { return c.avatars.Avatars }

// Avatar returns one companion look.
func (c *Catalog) Avatar(id string) (Avatar, bool) {
	return find(c.avatars.Avatars, id, func(a *Avatar) string { return a.ID })
}

// CheckLook reports whether an appearance can be saved. Accent "default" and
// accessory "none" are always valid.
func (c *Catalog) CheckLook(avatarID, accent, accessory string) error {
	a, ok := c.Avatar(avatarID)
	if !ok {
		return fmt.Errorf("catalog: unknown avatar %q", avatarID)
	}
	if _, ok := find(a.Palettes, accent, func(p *Palette) string { return p.ID }); !ok && accent != "default" {
		return fmt.Errorf("catalog: avatar %q has no palette %q", avatarID, accent)
	}
	if _, ok := find(a.Accessories, accessory, func(x *Accessory) string { return x.ID }); !ok && accessory != "none" {
		return fmt.Errorf("catalog: avatar %q has no accessory %q", avatarID, accessory)
	}
	return nil
}

// Categories returns every intention category, with the general fallback last.
func (c *Catalog) Categories() []Category { return c.categories.Categories }

// Category returns one intention category.
func (c *Catalog) Category(id string) (Category, bool) {
	return find(c.categories.Categories, id, func(x *Category) string { return x.ID })
}

// Clarifiers returns a category's default questions in the order to ask them.
// An unknown category gets the general questions.
func (c *Catalog) Clarifiers(categoryID string) []Clarifier {
	cat, ok := c.Category(categoryID)
	if !ok {
		cat, _ = c.Category(GeneralCategory)
	}
	out := make([]Clarifier, 0, len(cat.ClarifierIDs))
	for _, id := range cat.ClarifierIDs {
		if q, ok := find(c.categories.Clarifiers, id, func(x *Clarifier) string { return x.ID }); ok {
			out = append(out, q)
		}
	}
	return out
}

// Topics returns the whole topic vocabulary.
func (c *Catalog) Topics() []Topic { return c.categories.Topics }

// Topic returns one topic.
func (c *Catalog) Topic(id string) (Topic, bool) {
	return find(c.categories.Topics, id, func(t *Topic) string { return t.ID })
}

// Districts returns every district of the World.
func (c *Catalog) Districts() []District { return c.districts.Districts }

// DistrictID resolves a saved location without changing the original record.
// Unknown IDs are left intact so District can reject them.
func (c *Catalog) DistrictID(id string) string {
	if current, ok := c.districts.Redirects[id]; ok {
		return current
	}
	return id
}

// District accepts current and former island IDs.
func (c *Catalog) District(id string) (District, bool) {
	return find(c.districts.Districts, c.DistrictID(id), func(d *District) string { return d.ID })
}

// PublicDistrict returns the district other members may see a companion in
// while it works on this category. Unknown categories return home.
func (c *Catalog) PublicDistrict(categoryID string) string {
	if cat, ok := c.Category(categoryID); ok {
		return cat.PublicDistrictID
	}
	return HomeDistrict
}

var placeholderRE = regexp.MustCompile(`\{([^{}]*)\}`)

// Phrase renders one line in a personality's voice. Every placeholder of the
// phrase needs a non-blank value, and unexpected values are rejected, so a line
// never reaches a member incomplete. Values are inserted as they are and never
// expanded again.
func (c *Catalog) Phrase(personalityID string, id PhraseID, v Values) (string, error) {
	p, ok := c.Personality(personalityID)
	if !ok {
		return "", fmt.Errorf("catalog: unknown personality %q", personalityID)
	}
	tmpl, ok := p.Phrases[id]
	if !ok {
		return "", fmt.Errorf("catalog: unknown phrase %q", id)
	}
	used := map[string]bool{}
	var missing []string
	out := placeholderRE.ReplaceAllStringFunc(tmpl, func(m string) string {
		key := m[1 : len(m)-1]
		used[key] = true
		val := strings.TrimSpace(v[key])
		if val == "" {
			missing = append(missing, key)
		}
		return val
	})
	if len(missing) > 0 {
		return "", fmt.Errorf("catalog: phrase %q needs %s", id, strings.Join(missing, ", "))
	}
	for key := range v {
		if !used[key] {
			return "", fmt.Errorf("catalog: phrase %q does not use %q", id, key)
		}
	}
	return out, nil
}
