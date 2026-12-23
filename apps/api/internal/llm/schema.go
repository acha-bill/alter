package llm

import "slices"

// Strict structured outputs need every property to be required and no others
// to be allowed. Optional values are nullable instead.

type schema = map[string]any

func object(props schema) schema {
	req := make([]string, 0, len(props))
	for k := range props {
		req = append(req, k)
	}
	// Order does not matter to the API, but a stable request can be cached.
	slices.Sort(req)
	return schema{"type": "object", "properties": props, "required": req, "additionalProperties": false}
}

func list(item schema) schema { return schema{"type": "array", "items": item} }
func text() schema            { return schema{"type": "string"} }
func optText() schema         { return schema{"type": []string{"string", "null"}} }
func optInt() schema          { return schema{"type": []string{"integer", "null"}} }
func boolean() schema         { return schema{"type": "boolean"} }
func enum(v ...string) schema { return schema{"type": "string", "enum": v} }
func optEnum(v ...string) schema {
	all := make([]any, 0, len(v)+1)
	for _, x := range v {
		all = append(all, x)
	}
	return schema{"type": []string{"string", "null"}, "enum": append(all, nil)}
}

var questionFields = []string{"category", "topics", "level", "availability", "max_distance_km", "group_size", "preferences", "requirements", "exclusions", "description"}

func parseSchema(c *Catalog) schema {
	ids := make([]string, len(c.Categories))
	for i, x := range c.Categories {
		ids[i] = x.ID
	}
	term := object(schema{"label": text(), "topic": optText()})
	choice := object(schema{"label": text(), "value": text()})
	question := object(schema{"field": enum(questionFields...), "text": text(), "choices": list(choice)})
	question["type"] = []string{"object", "null"}
	return object(schema{
		"understood":      boolean(),
		"category":        optEnum(ids...),
		"objective":       optText(),
		"mode":            optEnum("one_to_one", "group"),
		"group_size":      optInt(),
		"topics":          list(text()),
		"level":           optEnum("beginner", "intermediate", "advanced", "any"),
		"remote_ok":       schema{"type": []string{"boolean", "null"}},
		"max_distance_km": optInt(),
		"availability":    list(enum(allSlots...)),
		"requirements":    list(term),
		"preferences":     list(term),
		"exclusions":      list(term),
		"recurrence":      optEnum("one_time", "recurring"),
		"question":        question,
	})
}

var memoryCategories = []string{"identity", "background", "interests", "personality", "objectives", "availability", "relationships", "experiences", "preferences", "boundaries", "feedback"}

func converseSchema() schema {
	return object(schema{
		"reply":       text(),
		"suggestions": list(object(schema{"label": text(), "value": text()})),
		"proposals": list(object(schema{
			"kind": enum(string(ProposeDraftIntention), string(ProposeRemember), string(ProposeCorrectMemory), string(ProposeForgetMemory),
				string(ProposeSetControl), string(ProposePause), string(ProposeResume), string(ProposeReminder), string(ProposeProgress), string(ProposeDiscoveryInquiry)),
			"ref":             optText(),
			"memory_category": optEnum(memoryCategories...),
			"text":            optText(),
			"certainty":       optEnum("confirmed", "inferred"),
			"control": optEnum(ControlAutonomy, ControlFrequency, ControlMaxDistance, ControlExcludeTopic, ControlIncludeTopic,
				ControlExcludeCategory, ControlIncludeCategory, ControlSerendipity, ControlEmail, ControlQuietHours),
			"value": optText(),
			"due":   optText(),
		})),
	})
}

func questionSchema() schema { return object(schema{"question": text()}) }

func answerSchema() schema {
	return object(schema{"answered": boolean(), "fact_refs": list(text())})
}

func discoverySchema() schema {
	return object(schema{
		"headline": text(),
		"lines": list(object(schema{
			"kind":    enum("opening", "fit", "likely", "mismatch", "unknown", "closing"),
			"text":    text(),
			"sources": list(text()),
		})),
	})
}

func activitySchema() schema {
	return object(schema{"items": list(object(schema{
		"title": text(), "sources": list(text()), "start_index": optInt(),
	}))})
}
