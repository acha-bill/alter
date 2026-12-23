package world

import (
	"cmp"
	_ "embed"
	"encoding/binary"
	"encoding/json"
	"math/rand/v2"
	"slices"
	"time"

	"github.com/google/uuid"

	"alter/internal/catalog"
	"alter/internal/match"
)

// The art build supplies landmark positions in island pixels. These are
// independent of anyone's actual city or location.
//
//go:embed coordinates.json
var coordinates []byte

// Where the agent can walk next from each landmark. The empty key holds
// possible starting points for an outing.
type island map[string][]*catalog.District

func newIsland(cat *catalog.Catalog) island {
	var xy map[string][2]int
	if err := json.Unmarshal(coordinates, &xy); err != nil {
		panic(err)
	}
	walks := island{}
	for i, d := range cat.Districts() {
		if _, ok := xy[d.ID]; !ok {
			panic("missing island coordinates for " + d.ID)
		}
		// The agent can stroll through the Botanical Garden, but that private
		// stop is never recorded in the public walk history or shared in chats.
		if d.ID != catalog.HomeDistrict && d.ID != "worship" && (!d.OwnerOnly || d.ID == "garden") {
			walks[""] = append(walks[""], &cat.Districts()[i])
		}
	}
	for _, place := range cat.Districts() {
		id, position := place.ID, xy[place.ID]
		distance := func(d *catalog.District) int {
			p := xy[d.ID]
			x, y := p[0]-position[0], p[1]-position[1]
			return x*x + y*y
		}
		near := slices.Clone(walks[""])
		near = slices.DeleteFunc(near, func(d *catalog.District) bool { return d.ID == id })
		slices.SortStableFunc(near, func(a, b *catalog.District) int { return cmp.Compare(distance(a), distance(b)) })
		walks[id] = near[:min(8, len(near))]
	}
	return walks
}

// Favourites belong to the companion, not the member. They never affect
// matching, disclosures, recommendation frequency or what we say about a person.
var favourites = map[string][]string{
	"warm_encourager":    {"greenhouse", "community", "dogpark"},
	"quiet_observer":     {"library", "museum", "pier"},
	"playful_sidekick":   {"games", "arcade", "amusement"},
	"straight_shooter":   {"gym", "trail", "bowling"},
	"curious_explorer":   {"waterfall", "aquarium", "trail"},
	"practical_planner":  {"market", "district", "station"},
	"gracious_host":      {"restaurant", "bakery", "cafe"},
	"careful_researcher": {"museum", "university", "bookshop"},
	"bold_starter":       {"surf", "district", "workshop"},
	"dry_wit":            {"theatre", "games", "bowling"},
	"calm_agent":         {"spa", "park", "beach"},
	"storyteller":        {"studio", "theatre", "lighthouse"},
}

func usualStops(hour int) []string {
	switch {
	case hour < 5:
		return []string{"boardwalk", "lighthouse", "residential", "station", "harbour"}
	case hour < 11:
		return []string{"cafe", "bakery", "market", "gym", "dogpark", "park"}
	case hour < 17:
		return []string{"park", "museum", "campground", "plaza", "beach", "library", "trail"}
	default:
		return []string{"theatre", "games", "restaurant", "studio", "pub", "arcade", "nightclub"}
	}
}

// visit reconstructs the current stop from a short, per-agent itinerary. The
// same instant gives the same stop across tabs, reloads and API replicas.
// Only real work belongs in replay. Walking never writes an event, contacts
// anyone, infers a member interest, or consumes a discovery or model call.
func (walks island) visit(a agent, now time.Time, zone, origin string) activity {
	seed := binary.LittleEndian.Uint64(a.ID[:8])
	// Stagger departures so a crowd doesn't move in unison. Every half hour
	// the agent can head across town, otherwise it visits nearby places.
	offset := int64(seed % 1800)
	minute := (now.Unix() + offset) / 60
	block, step := minute/30, minute%30
	if origin != "" {
		block, step = minute, 0 // one stop on a break from a search
	}
	rng := rand.New(rand.NewPCG(seed, uint64(block)))
	start := time.Unix((minute-step)*60-offset, 0).UTC()
	if loc, err := time.LoadLocation(zone); err == nil {
		start = start.In(loc)
	}
	stops := usualStops(start.Hour())
	recent := [4]string{}
	var selected *catalog.District
	for i := int64(0); i <= step; i++ {
		// Weighted reservoir sampling, skipping the last four visits to avoid
		// retracing a short loop. All public stops retain a chance of a visit.
		total := 0
		for _, d := range walks[origin] {
			if slices.Contains(recent[:], d.ID) {
				continue
			}
			weight := 1
			if slices.Contains(favourites[a.PersonalityID], d.ID) {
				weight += 4
			}
			if slices.Contains(stops, d.ID) {
				weight += 3
			}
			total += weight
			if rng.IntN(total) < weight {
				selected = d
			}
		}
		origin = selected.ID
		recent[i%4] = origin
	}
	return activity{State: "exploring", District: &origin, Text: a.Name + " " + selected.Activity + ".", Checks: []match.Check{}}
}

// WalkStop locates an idle agent on the same itinerary used by the map.
func (s *Service) WalkStop(agentID uuid.UUID, personalityID, zone string, now time.Time) string {
	return *s.walks.visit(agent{ID: agentID, PersonalityID: personalityID}, now, zone, "").District
}

// Give the search the first few minutes, then take occasional one-minute
// breaks nearby. Pin the stop to the start of the break until work resumes.
func strollStart(autonomy string, since, now time.Time, category string) (time.Time, bool) {
	if autonomy == "selective" || category == "dating" {
		return time.Time{}, false
	}
	interval := 5
	if autonomy == "exploratory" {
		interval = 3
	}
	elapsed := int(now.Sub(since) / time.Minute)
	return since.Add(time.Duration(elapsed) * time.Minute), elapsed >= 2 && elapsed%interval == 2
}
