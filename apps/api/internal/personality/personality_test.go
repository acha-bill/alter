package personality

import (
	"encoding/json"
	"math/rand"
	"reflect"
	"slices"
	"strings"
	"testing"

	"alter/internal/catalog"
)

func engine(t *testing.T) *Engine {
	t.Helper()
	c, err := catalog.Load()
	if err != nil {
		t.Fatal(err)
	}
	return New(c)
}

// run plays a whole check. pick returns a choice index, or -1 to skip.
func run(t *testing.T, e *Engine, pick func(catalog.PublicQuestion) int) []Answer {
	t.Helper()
	var as []Answer
	for {
		n, err := e.NextQuestion(as)
		if err != nil {
			t.Fatal(err)
		}
		if n.Done {
			if n.Question != nil || len(as) < 8 || len(as) > 10 {
				t.Fatalf("run ended after %d questions", len(as))
			}
			return as
		}
		if n.Answered != len(as) || n.ExpectedTotal <= len(as) || n.ExpectedTotal > 10 {
			t.Fatalf("%+v after %d answers", n, len(as))
		}
		a := Answer{Question: n.Question.ID}
		if i := pick(*n.Question); i >= 0 {
			a.Choice = &n.Question.Choices[i].ID
		}
		as = append(as, a) // Validate inside NextQuestion rejects repeats
	}
}

func uniform(r *rand.Rand) func(catalog.PublicQuestion) int {
	return func(q catalog.PublicQuestion) int { return r.Intn(len(q.Choices)) }
}

func score(t *testing.T, e *Engine, as []Answer) Result {
	t.Helper()
	r, err := e.Score(as)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func TestDistributionReachabilityAndRunLength(t *testing.T) {
	e := engine(t)
	r := rand.New(rand.NewSource(1))
	const n = 20000
	results, lengths, recommended, first := map[string]int{}, map[int]int{}, map[string]int{}, map[string]int{}
	for range n {
		as := run(t, e, uniform(r))
		lengths[len(as)]++
		res := score(t, e, as)
		results[res.Archetype.ID]++
		for i, x := range e.Recommend(res) {
			recommended[x.PersonalityID]++
			if i == 0 {
				first[x.PersonalityID]++
			}
		}
	}
	t.Logf("lengths %v", lengths)
	t.Logf("results %v", results)
	t.Logf("in top three %v", recommended)
	t.Logf("first %v", first)
	for _, a := range e.c.Archetypes() {
		if share := float64(results[a.ID]) / n; share < 0.03 || share > 0.20 {
			t.Errorf("%s: share %.3f", a.ID, share)
		}
	}
	if share := float64(results[e.c.MixedArchetype().ID]) / n; share > 0.05 {
		t.Errorf("many-sided share %.3f", share)
	}
	if results[e.c.UnknownArchetype().ID] != 0 {
		t.Error("a fully answered run must not be unknown")
	}
	for _, p := range e.c.Personalities() {
		if recommended[p.ID] == 0 || first[p.ID] == 0 {
			t.Errorf("%s is never recommended first", p.ID)
		}
	}
	if lengths[8] == 0 || lengths[10] == 0 {
		t.Error("run length does not adapt")
	}
}

func TestDeterministic(t *testing.T) {
	e, other := engine(t), engine(t)
	for seed := range int64(200) {
		a := run(t, e, uniform(rand.New(rand.NewSource(seed))))
		b := run(t, other, uniform(rand.New(rand.NewSource(seed))))
		if !reflect.DeepEqual(a, b) {
			t.Fatal("different questions for the same answers")
		}
		x, y := score(t, e, a), score(t, other, b)
		if !reflect.DeepEqual(x, y) || !reflect.DeepEqual(e.Recommend(x), other.Recommend(y)) {
			t.Fatal("different results for the same answers")
		}
	}
}

func TestResultsAreBackedByAnswers(t *testing.T) {
	e := engine(t)
	r := rand.New(rand.NewSource(2))
	for range 3000 {
		as := run(t, e, func(q catalog.PublicQuestion) int { return r.Intn(len(q.Choices)+1) - 1 })
		res := score(t, e, as)
		a, _ := e.c.Archetype(res.Archetype.ID)
		for _, p := range a.DefinedBy {
			d := res.Dimensions[p.Dimension]
			if d.Score*float64(p.Pole) <= 0 || strings.Contains(d.Statement, "enough answers") {
				t.Fatalf("%s claims %s without support: %+v", a.ID, p.Dimension, d)
			}
		}
		if len(a.DefinedBy) > 0 && len(res.Because) == 0 {
			t.Fatalf("%s has no explanation", a.ID)
		}
		recs := e.Recommend(res)
		if len(recs) != 3 || recs[0].PersonalityID == recs[1].PersonalityID || recs[1].PersonalityID == recs[2].PersonalityID ||
			recs[0].PersonalityID == recs[2].PersonalityID {
			t.Fatalf("want 3 different personalities, got %+v", recs)
		}
		for _, x := range recs {
			if x.BasedOn != nil && (!slices.Contains(res.Answers, *x.BasedOn) || !strings.HasPrefix(x.Reason, x.BasedOn.Reflection)) {
				t.Fatalf("reason is not tied to an answer: %+v", x)
			}
		}
	}
}

func TestSkipAllIsHonest(t *testing.T) {
	e := engine(t)
	as := run(t, e, func(catalog.PublicQuestion) int { return -1 })
	res := score(t, e, as)
	if res.Known || res.Archetype.ID != "still_getting_to_know_you" || len(res.Because) != 0 || res.Skipped != len(as) {
		t.Fatalf("%+v", res)
	}
	for d, x := range res.Dimensions {
		if x.Score != 0 || x.Confidence != 0 || x.Statement != "There aren't enough answers to say." {
			t.Errorf("%s: invented a trait: %+v", d, x)
		}
	}
	_, why := e.c.DefaultRecommendations()
	for _, x := range e.Recommend(res) {
		if x.BasedOn != nil || x.Reason != why {
			t.Errorf("%+v", x)
		}
	}
	v, err := e.View(as, nil)
	if err != nil || v.EnoughInformation || v.Edited || len(v.Evidence) != 0 || len(v.Dimensions) != 6 || len(v.Recommendations) != 3 {
		t.Errorf("view %+v %v", v, err)
	}
	b, _ := json.Marshal(v)
	if strings.Contains(string(b), `"strengths":null`) || strings.Contains(string(b), `"evidence":null`) {
		t.Errorf("lists must not be null: %s", b)
	}
	own := "My own words."
	if v, _ := e.View(as, &own); !v.Edited || v.Summary != own {
		t.Error("the edited summary was ignored")
	}
	if empty := score(t, e, nil); empty.Known || empty.Archetype.ID != res.Archetype.ID {
		t.Error("no answers must be unknown")
	}
}

func TestSkipLowersConfidenceOnly(t *testing.T) {
	e := engine(t)
	pick := "crowd"
	before := score(t, e, []Answer{{"dinner_guests", &pick}}).Dimensions[catalog.SocialEnergy]
	after := score(t, e, []Answer{{"dinner_guests", &pick}, {"after_long_week", nil}}).Dimensions[catalog.SocialEnergy]
	if after.Confidence >= before.Confidence || after.Score != before.Score {
		t.Fatalf("before %+v, after %+v", before, after)
	}
}

func TestNextQuestionTargetsLeastCertain(t *testing.T) {
	e := engine(t)
	seen := map[string]bool{}
	var as []Answer
	opens := 0
	for len(as) < 7 { // six dimensions and the first open question
		n, err := e.NextQuestion(as)
		if err != nil {
			t.Fatal(err)
		}
		q, _ := e.c.Question(n.Question.ID)
		if q.Kind == catalog.KindOpen {
			opens++
			if len(as) != firstOpenAfter {
				t.Errorf("open question at position %d", len(as)+1)
			}
		} else if seen[q.Dimension] {
			t.Errorf("%s asked twice before every dimension was covered", q.Dimension)
		}
		seen[q.Dimension] = true
		as = append(as, Answer{Question: q.ID}) // a skip must also move on
	}
	if opens != 1 {
		t.Errorf("%d open questions", opens)
	}
}

func TestInvalidAnswers(t *testing.T) {
	e := engine(t)
	ok, bad := "two", "nope"
	var many []Answer
	for _, q := range e.c.Questions()[:11] {
		many = append(many, Answer{Question: q.ID})
	}
	for name, as := range map[string][]Answer{
		"question": {{"nope", nil}}, "choice": {{"dinner_guests", &bad}},
		"repeat": {{"dinner_guests", &ok}, {"dinner_guests", nil}}, "too many": many,
	} {
		if e.Validate(as) == nil {
			t.Errorf("%s accepted", name)
		}
		if _, err := e.Score(as); err == nil {
			t.Errorf("%s scored", name)
		}
		if _, err := e.NextQuestion(as); err == nil {
			t.Errorf("%s continued", name)
		}
	}
}

func TestConversationReflectsOnlyTheLastAnswer(t *testing.T) {
	e := engine(t)
	picked := "two"
	answers := []Answer{{Question: "dinner_guests", Choice: &picked}}
	next, err := e.NextQuestion(answers)
	if err != nil || next.Reflection == "" {
		t.Fatalf("missing reflection: %v", err)
	}
	next, err = e.NextQuestion(append(answers, Answer{Question: next.Question.ID}))
	if err != nil || next.Reflection != "" {
		t.Fatalf("reflected a skipped choice: %v", err)
	}
}
