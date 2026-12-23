package llm

import (
	"encoding/json"
	"fmt"
	"math"
	"strconv"
	"strings"

	"alter/internal/catalog"
	"alter/internal/platform"
)

// New returns the engine for this process: OpenAI when a key is configured and
// rules otherwise. Build it once and pass it to every service that needs it,
// because the circuit breaker belongs to the instance.
func New(d platform.Deps, c *catalog.Catalog, getenv func(string) string) (Engine, error) {
	cat, err := FromCatalog(c)
	if err != nil {
		return nil, err
	}
	if d.Config.OpenAI.APIKey == "" {
		return NewRules(cat), nil
	}
	o, err := optionsFrom(getenv)
	if err != nil {
		return nil, err
	}
	o.APIKey, o.Model = d.Config.OpenAI.APIKey, d.Config.OpenAI.Model
	return NewOpenAI(cat, o, PGUsage{DB: d.DB}, d.Clock, d.Log)
}

// optionsFrom reads the optional limits. All are in US dollars.
//
//	LLM_MEMBER_DAILY_USD    default 0.05
//	LLM_MONTHLY_USD         default 50
//	OPENAI_INPUT_USD_PER_MTOK and OPENAI_OUTPUT_USD_PER_MTOK, for a model
//	whose price this package does not know
func optionsFrom(getenv func(string) string) (Options, error) {
	var o Options
	var firstErr error
	dollars := func(key string) int64 {
		v := strings.TrimSpace(getenv(key))
		if v == "" {
			return 0
		}
		f, err := strconv.ParseFloat(v, 64)
		if err != nil || math.IsNaN(f) || f <= 0 || f > 100_000 {
			if firstErr == nil {
				firstErr = fmt.Errorf("%s must be a positive amount in US dollars", key)
			}
			return 0
		}
		return int64(f * 1_000_000)
	}
	o.MemberDaily = dollars("LLM_MEMBER_DAILY_USD")
	o.GlobalMonthly = dollars("LLM_MONTHLY_USD")
	in, out := dollars("OPENAI_INPUT_USD_PER_MTOK"), dollars("OPENAI_OUTPUT_USD_PER_MTOK")
	if firstErr != nil {
		return o, firstErr
	}
	if (in > 0) != (out > 0) {
		return o, fmt.Errorf("set both OPENAI_INPUT_USD_PER_MTOK and OPENAI_OUTPUT_USD_PER_MTOK, or neither")
	}
	if in > 0 {
		o.Price = &Price{Input: in, Output: out}
	}
	return o, nil
}

// FromCatalog adapts the validated product catalog.
func FromCatalog(c *catalog.Catalog) (*Catalog, error) {
	var clarifiers []catalog.Clarifier
	seen := map[string]bool{}
	for _, x := range c.Categories() {
		for _, cl := range c.Clarifiers(x.ID) {
			if !seen[cl.ID] {
				seen[cl.ID] = true
				clarifiers = append(clarifiers, cl)
			}
		}
	}
	categories, err := json.Marshal(map[string]any{"categories": c.Categories(), "clarifiers": clarifiers, "topics": c.Topics()})
	if err != nil {
		return nil, err
	}
	personalities, err := json.Marshal(map[string]any{"personalities": c.Personalities()})
	if err != nil {
		return nil, err
	}
	out, err := LoadCatalog(categories, personalities)
	if err != nil {
		return nil, err
	}
	for _, d := range c.Districts() {
		out.Districts = append(out.Districts, District{ID: d.ID, Name: d.Name, Description: d.Description})
	}
	out.indexPlaces()
	return out, nil
}
