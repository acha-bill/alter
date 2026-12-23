package agent

import "alter/internal/catalog"

// premiumAccessories are the ones a Free member sees but cannot choose: the most
// elaborate item of each avatar. Every avatar keeps three free ones.
var premiumAccessories = map[string]bool{
	"moss-rain-cape": true, "reed-reed-hat": true, "ember-travel-strap": true, "cairn-pebble-pendant": true,
	"sprig-trailing-vine": true, "quill-linen-collar": true, "coil-travel-blanket": true, "fold-string-bow": true,
	"skein-thimble-hat": true, "umber-knitted-vest": true, "dusk-star-thread": true, "orbit-glass-beads": true,
}

type accessory struct {
	catalog.PublicAccessory
	Premium bool `json:"premium"`
}

type avatar struct {
	catalog.PublicAvatar
	Accessories []accessory `json:"accessories"` // replaces the embedded list
}

type category struct {
	catalog.PublicCategory
	Notice *string `json:"notice"`
}

type payload struct {
	catalog.Payload
	Avatars    []avatar   `json:"avatars"`
	Categories []category `json:"categories"`
}

// publicCatalog adds what the contract shows besides the catalog's own payload:
// which accessories need Premium and the notice of a sensitive category.
func publicCatalog(c *catalog.Catalog) payload {
	p := payload{Payload: c.Public()}
	for _, a := range p.Payload.Avatars {
		v := avatar{PublicAvatar: a}
		for _, x := range a.Accessories {
			v.Accessories = append(v.Accessories, accessory{x, premiumAccessories[x.ID]})
		}
		p.Avatars = append(p.Avatars, v)
	}
	for _, x := range p.Payload.Categories {
		v := category{PublicCategory: x}
		if full, ok := c.Category(x.ID); ok && full.Notice != "" {
			v.Notice = &full.Notice
		}
		p.Categories = append(p.Categories, v)
	}
	return p
}
