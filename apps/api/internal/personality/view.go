package personality

import "alter/internal/catalog"

// DimensionView is one dimension in the Personality response.
type DimensionView struct {
	ID         string  `json:"id"`
	Low        string  `json:"low"`
	High       string  `json:"high"`
	Score      float64 `json:"score"`
	Confidence float64 `json:"confidence"`
	Statement  string  `json:"statement"`
}

// EvidenceView is one answer in the Personality response.
type EvidenceView struct {
	Question   string `json:"question"`
	Reflection string `json:"reflection"`
}

// View is the Personality schema of contracts/openapi.yaml.
type View struct {
	ArchetypeID       string           `json:"archetype_id"`
	Name              string           `json:"name"`
	Summary           string           `json:"summary"`
	Edited            bool             `json:"edited"`
	Strengths         []string         `json:"strengths"`
	WatchFor          string           `json:"watch_for"`
	CompanionHelp     string           `json:"companion_help"`
	EnoughInformation bool             `json:"enough_information"`
	Evidence          []EvidenceView   `json:"evidence"`
	Dimensions        []DimensionView  `json:"dimensions"`
	Recommendations   []Recommendation `json:"recommendations"`
	Answers           []Answer         `json:"answers"`
}

// View scores the answers and builds the response body. editedSummary is the
// member's own wording, or nil. Evidence lists the answers behind the result,
// or every answer when the result claims no leaning.
func (e *Engine) View(answers []Answer, editedSummary *string) (View, error) {
	r, err := e.Score(answers)
	if err != nil {
		return View{}, err
	}
	a := r.Archetype
	v := View{ArchetypeID: a.ID, Name: a.Name, Summary: r.Summary, Strengths: a.Strengths, WatchFor: a.WatchFor,
		CompanionHelp: a.CompanionHelps, EnoughInformation: r.Known, Evidence: []EvidenceView{},
		Recommendations: e.Recommend(r), Answers: append([]Answer{}, answers...)}
	if editedSummary != nil {
		v.Summary, v.Edited = *editedSummary, true
	}
	because := r.Because
	if len(because) == 0 {
		because = r.Answers
	}
	for _, x := range because {
		v.Evidence = append(v.Evidence, EvidenceView{x.QuestionText, x.Reflection})
	}
	for _, id := range catalog.Dimensions {
		d, _ := e.c.DimensionInfo(id)
		x := r.Dimensions[id]
		v.Dimensions = append(v.Dimensions, DimensionView{id, d.Low, d.High, x.Score, x.Confidence, x.Statement})
	}
	return v, nil
}
