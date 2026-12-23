package personality

import (
	"cmp"
	"errors"
	"fmt"
	"math"
	"slices"

	"alter/internal/catalog"
)

// ErrInvalidAnswers wraps every problem with the supplied answers.
var ErrInvalidAnswers = errors.New("invalid personality answers")

const (
	firstOpenAfter = 4    // the first open question is the fifth
	knownEvidence  = 2    // evidence needed to describe a dimension: one main answer or two side ones
	leaningAt      = 0.3  // score beyond which a statement picks a side
	skipFactor     = 0.85 // confidence kept for each skipped question
	helpWeight     = 0.35 // weight of an open answer in a recommendation
)

// Answer is one asked question. A nil Choice means the member skipped it.
type Answer struct {
	Question string  `json:"question"`
	Choice   *string `json:"choice"`
}

// Next is the next step of a run. Question is nil when Done.
// It marshals to the body of POST /v1/personality/next.
type Next struct {
	Reflection string                  `json:"reflection,omitempty"`
	Done       bool                    `json:"-"`
	Question   *catalog.PublicQuestion `json:"question"`
	Answered   int                     `json:"answered"`
	// ExpectedTotal is the best estimate of the run's length. It can grow.
	ExpectedTotal int `json:"expected_total"`
}

// Reading is what the answers say about one dimension.
type Reading struct {
	Score      float64 `json:"score"`
	Confidence float64 `json:"confidence"`
	Statement  string  `json:"statement"`
}

// Evidence is one of the member's own answers.
type Evidence struct {
	QuestionID   string `json:"question_id"`
	QuestionText string `json:"question_text"`
	ChoiceID     string `json:"choice_id"`
	ChoiceLabel  string `json:"choice_label"`
	Reflection   string `json:"reflection"`
}

// Result explains itself: every claim is backed by an entry in Because.
type Result struct {
	BankVersion int                `json:"bank_version"`
	Known       bool               `json:"known"` // false when there were too few answers
	Archetype   catalog.Archetype  `json:"-"`
	Summary     string             `json:"summary"`
	Disclaimer  string             `json:"disclaimer"`
	Dimensions  map[string]Reading `json:"dimensions"`
	Because     []Evidence         `json:"because"`
	ButAlso     []Evidence         `json:"but_also"`
	Answers     []Evidence         `json:"answers"` // everything answered, in order
	Skipped     int                `json:"skipped"`
}

// Recommendation is one suggested companion personality.
type Recommendation struct {
	PersonalityID string    `json:"personality_id"`
	Name          string    `json:"name"`
	Promise       string    `json:"promise"`
	Reason        string    `json:"reason"`
	BasedOn       *Evidence `json:"based_on"` // nil when the reason is not based on an answer
}

// Engine runs the check over one catalog.
type Engine struct{ c *catalog.Catalog }

// New returns an engine. The catalog must come from catalog.Load.
func New(c *catalog.Catalog) *Engine { return &Engine{c} }

type answered struct {
	q  catalog.Question
	ch *catalog.Choice
}

func (e *Engine) resolve(answers []Answer) ([]answered, error) {
	if m := e.c.Run().MaxQuestions; len(answers) > m {
		return nil, fmt.Errorf("%w: at most %d answers", ErrInvalidAnswers, m)
	}
	seen := map[string]bool{}
	out := make([]answered, 0, len(answers))
	for _, a := range answers {
		q, ok := e.c.Question(a.Question)
		if !ok {
			return nil, fmt.Errorf("%w: unknown question %q", ErrInvalidAnswers, a.Question)
		}
		if seen[q.ID] {
			return nil, fmt.Errorf("%w: question %q answered twice", ErrInvalidAnswers, q.ID)
		}
		seen[q.ID] = true
		r := answered{q: q}
		if a.Choice != nil {
			ch, ok := q.Choice(*a.Choice)
			if !ok {
				return nil, fmt.Errorf("%w: question %q has no choice %q", ErrInvalidAnswers, q.ID, *a.Choice)
			}
			r.ch = &ch
		}
		out = append(out, r)
	}
	return out, nil
}

// Validate reports whether the answers fit the current question bank.
func (e *Engine) Validate(answers []Answer) error {
	_, err := e.resolve(answers)
	return err
}

type reading struct {
	score, confidence, evidence float64
	skips                       int
}

// known reports whether there is enough evidence to describe this dimension.
func (r reading) known() bool { return r.evidence >= knownEvidence }

// read turns answers into one reading per dimension, in catalog.Dimensions order.
func read(as []answered) []reading {
	out := make([]reading, len(catalog.Dimensions))
	for i, d := range catalog.Dimensions {
		var sum, abs, evidence float64
		r := &out[i]
		for _, a := range as {
			primary := a.q.Dimension == d
			if a.ch == nil {
				if primary {
					r.skips++
				}
				continue
			}
			w := float64(a.ch.Weights[d])
			switch {
			case w == 0:
				continue
			case primary:
				evidence += 2
			default:
				w /= 2
				evidence++
			}
			sum += w
			abs += math.Abs(w)
		}
		if evidence > 0 {
			agreement := math.Abs(sum) / abs
			r.evidence = evidence
			r.score = sum / evidence
			r.confidence = evidence / (evidence + 2) * (0.5 + agreement/2)
		}
		r.confidence *= math.Pow(skipFactor, float64(r.skips))
	}
	return out
}

// NextQuestion picks the next question. It covers the dimension it is least
// sure about, moves on after a skip and never repeats a question. The two open
// questions are the fifth and the last.
func (e *Engine) NextQuestion(answers []Answer) (Next, error) {
	as, err := e.resolve(answers)
	if err != nil {
		return Next{}, err
	}
	run := e.c.Run()
	n := len(as)
	var reflection string
	if n > 0 && as[n-1].ch != nil {
		reflection = as[n-1].ch.Reflection
	}
	finish := func() (Next, error) {
		return Next{Reflection: reflection, Done: true, Answered: n, ExpectedTotal: n}, nil
	}
	ask := func(q catalog.Question, total int) (Next, error) {
		p := q.Public()
		return Next{Reflection: reflection, Question: &p, Answered: n, ExpectedTotal: total}, nil
	}
	// The last open question still follows any scored one.
	expected := min(max(run.MinQuestions, n+2), run.MaxQuestions)
	if n >= run.MaxQuestions {
		return finish()
	}

	asked := map[string]bool{}
	for _, a := range as {
		asked[a.q.ID] = true
	}
	var open []catalog.Question
	for _, q := range e.c.Questions() {
		if q.Kind == catalog.KindOpen && !asked[q.ID] {
			open = append(open, q)
		}
	}
	if len(open) == 2 && n >= firstOpenAfter {
		return ask(open[0], expected)
	}
	readings := read(as)
	sure := true
	for _, r := range readings {
		sure = sure && r.confidence >= run.TargetConfidence
	}
	if len(open) == 0 && n >= run.MinQuestions {
		return finish()
	}
	if len(open) == 1 && (n == run.MaxQuestions-1 || (sure && n >= run.MinQuestions-1)) {
		return ask(open[0], n+1)
	}
	if q, ok := e.mostUseful(asked, readings); ok {
		return ask(q, expected)
	}
	return finish()
}

func (e *Engine) mostUseful(asked map[string]bool, readings []reading) (catalog.Question, bool) {
	order := make([]int, len(readings))
	for i := range order {
		order[i] = i
	}
	slices.SortStableFunc(order, func(a, b int) int {
		x, y := readings[a], readings[b]
		return cmp.Or(cmp.Compare(x.confidence, y.confidence), cmp.Compare(x.skips, y.skips),
			cmp.Compare(math.Abs(x.score), math.Abs(y.score)))
	})
	for _, i := range order {
		var best catalog.Question
		bestGain := -1.0
		for _, q := range e.c.Questions() {
			if asked[q.ID] || q.Dimension != catalog.Dimensions[i] {
				continue
			}
			// Among questions on this dimension, prefer the one that also says
			// most about the other uncertain ones.
			gain := 0.0
			for j, d := range catalog.Dimensions {
				for _, ch := range q.Choices {
					if j != i && ch.Weights[d] != 0 {
						gain += (1 - readings[j].confidence) / float64(len(q.Choices))
					}
				}
			}
			if gain > bestGain+1e-9 {
				best, bestGain = q, gain
			}
		}
		if bestGain >= 0 {
			return best, true
		}
	}
	return catalog.Question{}, false
}

func evidence(a answered) Evidence {
	return Evidence{a.q.ID, a.q.Text, a.ch.ID, a.ch.Label, a.ch.Reflection}
}

func round(f float64) float64 { return math.Round(f*1000) / 1000 }

// Score turns answers into an explained result.
func (e *Engine) Score(answers []Answer) (Result, error) {
	as, err := e.resolve(answers)
	if err != nil {
		return Result{}, err
	}
	readings := read(as)
	r := Result{BankVersion: e.c.BankVersion(), Disclaimer: e.c.Disclaimer(), Dimensions: map[string]Reading{},
		Because: []Evidence{}, ButAlso: []Evidence{}, Answers: []Evidence{}}
	for _, a := range as {
		if a.ch == nil {
			r.Skipped++
		} else {
			r.Answers = append(r.Answers, evidence(a))
		}
	}
	known := 0
	at := map[string]reading{}
	for i, d := range catalog.Dimensions {
		x := readings[i]
		at[d] = x
		info, _ := e.c.DimensionInfo(d)
		s := info.MiddleStatement
		switch {
		case !x.known():
			s = "There aren't enough answers to say."
		case x.score >= leaningAt:
			s = info.HighStatement
		case x.score <= -leaningAt:
			s = info.LowStatement
		}
		if x.known() {
			known++
		}
		r.Dimensions[d] = Reading{round(x.score), round(x.confidence), s}
	}

	chosen := e.c.UnknownArchetype()
	if known >= e.c.Run().MinKnownDimensions {
		r.Known = true
		chosen = e.c.MixedArchetype()
		best := 0.0
		for _, a := range e.c.Archetypes() {
			total := 0.0
			for _, p := range a.DefinedBy {
				x := at[p.Dimension]
				v := float64(p.Pole) * x.score * x.confidence
				if v <= 0 || !x.known() {
					total = math.Inf(-1)
					break
				}
				total += v
			}
			if total > best+1e-9 {
				best, chosen = total, a
			}
		}
	}
	r.Archetype = chosen
	r.Summary = chosen.Interpretation

	type weighted struct {
		Evidence
		w int
	}
	var because, but []weighted
	for _, a := range as {
		if a.ch == nil {
			continue
		}
		w := 0
		for _, p := range chosen.DefinedBy {
			w += p.Pole * a.ch.Weights[p.Dimension]
		}
		if w > 0 {
			because = append(because, weighted{evidence(a), w})
		} else if w < 0 {
			but = append(but, weighted{evidence(a), -w})
		}
	}
	collect := func(in []weighted) []Evidence {
		slices.SortStableFunc(in, func(a, b weighted) int { return b.w - a.w })
		out := make([]Evidence, 0, len(in))
		for _, x := range in {
			out = append(out, x.Evidence)
		}
		return out
	}
	r.Because, r.ButAlso = collect(because), collect(but)
	return r, nil
}

// Recommend ranks three companion personalities. Each reason quotes one of the
// member's own answers, or says plainly that it is not based on one. Every
// personality stays available to choose.
func (e *Engine) Recommend(r Result) []Recommendation {
	type reason struct {
		value float64
		on    Evidence
		offer string
	}
	type candidate struct {
		p       catalog.Personality
		total   float64
		reasons []reason
	}
	choice := func(ev Evidence) catalog.Choice {
		q, _ := e.c.Question(ev.QuestionID)
		ch, _ := q.Choice(ev.ChoiceID)
		return ch
	}
	var cands []candidate
	for _, p := range e.c.Personalities() {
		x := candidate{p: p}
		for _, m := range p.Complements {
			d := r.Dimensions[m.Dimension]
			v := float64(m.Pole.Pole) * d.Score * d.Confidence
			x.total += v
			if v <= 0 {
				continue
			}
			best, bestW := Evidence{}, 0
			for _, ev := range r.Answers {
				if w := m.Pole.Pole * choice(ev).Weights[m.Dimension]; w > bestW {
					best, bestW = ev, w
				}
			}
			if bestW > 0 {
				x.reasons = append(x.reasons, reason{v, best, m.Offer})
			}
		}
		for _, h := range p.HelpsWith {
			for _, ev := range r.Answers {
				if choice(ev).Tag == h.Tag {
					x.total += helpWeight
					x.reasons = append(x.reasons, reason{helpWeight, ev, h.Offer})
				}
			}
		}
		if x.total > 0 && len(x.reasons) > 0 {
			slices.SortStableFunc(x.reasons, func(a, b reason) int { return cmp.Compare(b.value, a.value) })
			cands = append(cands, x)
		}
	}
	slices.SortStableFunc(cands, func(a, b candidate) int { return cmp.Compare(b.total, a.total) })

	out := make([]Recommendation, 0, 3)
	taken, quoted := map[string]bool{}, map[string]bool{}
	for _, x := range cands {
		if len(out) == 3 {
			break
		}
		pick := x.reasons[0]
		for _, y := range x.reasons { // prefer an answer not quoted yet
			if !quoted[y.on.QuestionID] {
				pick = y
				break
			}
		}
		quoted[pick.on.QuestionID], taken[x.p.ID] = true, true
		on := pick.on
		out = append(out, Recommendation{x.p.ID, x.p.Name, x.p.Promise, on.Reflection + " " + x.p.Name + " " + pick.offer, &on})
	}
	ids, why := e.c.DefaultRecommendations()
	for _, id := range ids {
		if len(out) == 3 {
			break
		}
		if p, ok := e.c.Personality(id); ok && !taken[id] {
			out = append(out, Recommendation{p.ID, p.Name, p.Promise, why, nil})
		}
	}
	return out
}
