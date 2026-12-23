// Package catalog loads and validates the product's static content: check
// questions, results, companion personalities, avatars, categories, topics and
// districts. The data lives in apps/api/catalog and is embedded in the binary.
//
// Call Load once at startup and stop if it returns an error. A *Catalog is
// read-only and safe for concurrent use. Callers must not modify what the
// accessors return.
//
//	func Load() (*Catalog, error)
//	func (c *Catalog) Public() Payload                     // body of GET /v1/catalog, no scoring data
//	func (c *Catalog) Phrase(personalityID string, id PhraseID, v Values) (string, error)
//	func (c *Catalog) CheckLook(avatarID, accent, accessory string) error
//	func (c *Catalog) MatchTopics(text string) []Topic     // deterministic, in order of appearance
//	func (c *Catalog) SuggestCategories(text string) []CategorySuggestion
//	func (c *Catalog) Clarifiers(categoryID string) []Clarifier
//	func (c *Catalog) Destination(category, objective string) string // owner only
//	func (c *Catalog) PublicDistrict(categoryID string) string
//	Question, Archetype, Personality, Avatar, Category, Topic, District: (id) (T, bool)
//
// # Privacy rules for callers
//
// Category.DistrictID may be shown only to the companion's own member. Anything
// another member can see must use PublicDistrict. Dating maps to "home" there,
// which is also where idle and paused companions are, so a location never
// reveals dating. SuggestCategories never suggests a sensitive category unless
// the text asks for it in explicit words, and a suggestion is not an opt-in:
// check Category.RequiredChecks before activating the intention.
//
// Topics marked Sensitive (faith, sexuality, disability) come only from the
// member's own words. Never infer them, and never store them as shareable
// without asking.
package catalog
