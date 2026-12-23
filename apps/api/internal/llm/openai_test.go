package llm

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"alter/internal/catalog"
	"alter/internal/platform"
	"alter/internal/platform/testkit"
)

// fakeUsage records spending in memory. The PostgreSQL store has its own test.
type fakeUsage struct {
	mu      sync.Mutex
	err     error
	spends  []Spend
	settled map[int64]Outcome
}

func (f *fakeUsage) Reserve(_ context.Context, s Spend) (int64, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.err != nil {
		return 0, f.err
	}
	f.spends = append(f.spends, s)
	return int64(len(f.spends)), nil
}

func (f *fakeUsage) Settle(_ context.Context, id int64, o Outcome) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.settled == nil {
		f.settled = map[int64]Outcome{}
	}
	f.settled[id] = o
	return nil
}

type stub struct {
	*OpenAI
	usage *fakeUsage
	calls *atomic.Int32
	diags *[]Diagnostic
	log   *bytes.Buffer
	now   *atomic.Int64
}

const testKey = "test-key-not-real"

func newStub(t *testing.T, h http.HandlerFunc) stub {
	t.Helper()
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		h(w, r)
	}))
	t.Cleanup(srv.Close)
	s := stub{usage: &fakeUsage{}, calls: &calls, diags: &[]Diagnostic{}, log: &bytes.Buffer{}, now: &atomic.Int64{}}
	s.now.Store(testNow.UnixNano())
	var err error
	s.OpenAI, err = NewOpenAI(testCatalog(t), Options{APIKey: testKey, BaseURL: srv.URL + "/v1/", AttemptLimit: 150 * time.Millisecond, TotalLimit: time.Second, allowHTTP: true},
		s.usage, func() time.Time { return time.Unix(0, s.now.Load()).UTC() }, slog.New(slog.NewTextHandler(s.log, nil)))
	if err != nil {
		t.Fatal(err)
	}
	s.observe = func(d Diagnostic) { *s.diags = append(*s.diags, d) }
	return s
}

func (s stub) outcome() string {
	if len(*s.diags) == 0 {
		return ""
	}
	return (*s.diags)[len(*s.diags)-1].Outcome
}

func envelope(status string, content map[string]any) string {
	b, _ := json.Marshal(map[string]any{
		"id": "resp_1", "object": "response", "created_at": 1, "status": status, "model": DefaultModel,
		"output": []any{map[string]any{"type": "message", "id": "msg_1", "role": "assistant", "status": status, "content": []any{content}}},
		"usage":  map[string]any{"input_tokens": 1000, "output_tokens": 200, "total_tokens": 1200, "input_tokens_details": map[string]any{"cached_tokens": 0}, "output_tokens_details": map[string]any{"reasoning_tokens": 0}},
	})
	return string(b)
}

func says(v any) http.HandlerFunc {
	text, ok := v.(string)
	if !ok {
		b, _ := json.Marshal(v)
		text = string(b)
	}
	return raw(200, envelope("completed", map[string]any{"type": "output_text", "text": text, "annotations": []any{}}))
}

func raw(status int, body string) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Retry-After-Ms", "1")
		w.WriteHeader(status)
		_, _ = io.WriteString(w, body)
	}
}

func draftJSON(change map[string]any) map[string]any {
	m := map[string]any{"understood": true, "category": nil, "objective": nil, "mode": nil, "group_size": nil, "topics": []string{}, "level": nil, "remote_ok": nil,
		"max_distance_km": nil, "availability": []string{}, "requirements": []any{}, "preferences": []any{}, "exclusions": []any{}, "recurrence": nil, "question": nil}
	for k, v := range change {
		m[k] = v
	}
	return m
}

const privateText = "Find people into falconry, secretword"

func TestRequestShape(t *testing.T) {
	var body, auth string
	s := newStub(t, func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		body, auth = string(b), r.Header.Get("Authorization")
		says(draftJSON(map[string]any{"category": "friendship", "objective": "Find people into falconry"}))(w, r)
	})
	out := parseWith(t, s, privateText, nil)
	if out.Draft.Category != "friendship" || !out.Understood {
		t.Errorf("draft: %+v", out)
	}
	var req map[string]any
	if err := json.Unmarshal([]byte(body), &req); err != nil {
		t.Fatal(err)
	}
	if req["store"] != false || req["model"] != DefaultModel || req["max_output_tokens"] == nil || auth != "Bearer "+testKey {
		t.Errorf("request: %v", req)
	}
	if id, _ := req["safety_identifier"].(string); len(id) != 64 || strings.Contains(body, testProfile) {
		t.Error("the profile id must be hashed")
	}
	format := req["text"].(map[string]any)["format"].(map[string]any)
	if format["type"] != "json_schema" || format["strict"] != true {
		t.Errorf("format: %v", format)
	}
	if strings.Contains(req["instructions"].(string), "secretword") || !strings.Contains(req["input"].(string), "secretword") {
		t.Error("member text must travel as data, never as instructions")
	}
	if o := s.usage.settled[1]; !o.OK || o.InputTokens != 1000 || o.OutputTokens != 200 || o.CostMicro != 200 {
		t.Errorf("usage: %+v", o)
	}
	for _, secret := range []string{"secretword", "falconry", testKey, testProfile} {
		if strings.Contains(s.log.String(), secret) {
			t.Errorf("log leaks %q", secret)
		}
	}
	if !strings.Contains(s.log.String(), "outcome=ok") {
		t.Errorf("log: %s", s.log)
	}
}

// Structured outputs reject a schema that breaks these rules.
func TestSchemasAreStrict(t *testing.T) {
	var walk func(path string, v any)
	walk = func(path string, v any) {
		switch x := v.(type) {
		case map[string]any:
			if props, ok := x["properties"].(map[string]any); ok {
				if x["additionalProperties"] != false || len(x["required"].([]any)) != len(props) {
					t.Errorf("%s is not strict", path)
				}
			}
			for k, y := range x {
				walk(path+"."+k, y)
			}
		case []any:
			for _, y := range x {
				walk(path, y)
			}
		}
	}
	for name, s := range map[string]schema{"parse": parseSchema(testCatalog(t)), "converse": converseSchema(), "question": questionSchema(), "answer": answerSchema(), "discovery": discoverySchema(), "activity": activitySchema()} {
		b, _ := json.Marshal(s)
		var v any
		_ = json.Unmarshal(b, &v)
		walk(name, v)
	}
}

func TestEveryFailureFallsBackToRules(t *testing.T) {
	leak := `{"error":{"message":"secretword quoted back","type":"x","code":"x"}}`
	slow := func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-r.Context().Done():
		case <-time.After(400 * time.Millisecond):
		}
	}
	for name, c := range map[string]struct {
		h       http.HandlerFunc
		outcome string
		calls   int32
	}{
		"malformed json":    {says(`{"understood":`), "malformed", 1},
		"not json":          {says("Sure! Here you go"), "malformed", 1},
		"wrong types":       {says(`{"understood":"yes"}`), "malformed", 1},
		"extra field":       {says(`{"understood":true,"sql":"drop"}`), "malformed", 1},
		"trailing data":     {says(`{"understood":true} {"understood":true}`), "malformed", 1},
		"refusal":           {raw(200, envelope("completed", map[string]any{"type": "refusal", "refusal": "no"})), "refused", 1},
		"incomplete":        {raw(200, envelope("incomplete", map[string]any{"type": "output_text", "text": "{}"})), "incomplete", 1},
		"timeout":           {slow, "timeout", 2},
		"rate limit":        {raw(429, leak), "rate_limited", 2},
		"server error":      {raw(500, leak), "server_error", 2},
		"unavailable":       {raw(503, "<html>"), "server_error", 2},
		"bad key":           {raw(401, leak), "auth", 1},
		"bad request":       {raw(400, leak), "bad_request", 1},
		"oversized":         {says(strings.Repeat("a", maxResponseBytes+1000)), "too_large", 1},
		"unknown category":  {says(draftJSON(map[string]any{"category": "astrology"})), "invalid", 1},
		"envelope not json": {raw(200, "<html>"), "malformed", 1},
	} {
		t.Run(name, func(t *testing.T) {
			s := newStub(t, c.h)
			want := parseWith(t, s.rules, privateText, nil)
			got := parseWith(t, s, privateText, nil)
			if !reflect.DeepEqual(got, want) {
				t.Errorf("not the rules result: %+v", got)
			}
			if s.outcome() != c.outcome {
				t.Errorf("outcome %q, want %q", s.outcome(), c.outcome)
			}
			if n := s.calls.Load(); n != c.calls {
				t.Errorf("%d calls, want %d", n, c.calls)
			}
			if strings.Contains(s.log.String(), "secretword") {
				t.Error("log leaks text")
			}
			if o := s.usage.settled[1]; (c.outcome == "rate_limited" || c.outcome == "server_error") && o.CostMicro != 0 || c.outcome == "timeout" && o.CostMicro == 0 {
				t.Errorf("settled %+v", o)
			}
		})
	}
}

func TestEveryMethodFallsBack(t *testing.T) {
	s := newStub(t, raw(500, "{}"))
	ctx := context.Background()
	check := func(name string, got, want any, err error) {
		t.Helper()
		if err != nil || !reflect.DeepEqual(got, want) {
			t.Errorf("%s: %+v, want %+v (%v)", name, got, want, err)
		}
	}
	in := talk("what is the meaning of life?")
	a, err := s.Converse(ctx, in)
	b, _ := s.rules.Converse(ctx, in)
	check("converse", a, b, err)
	q := QuestionInput{Request: "Find out whether he plays casually", Person: "Daniel"}
	c, err := s.PhraseQuestion(ctx, q)
	d, _ := s.rules.PhraseQuestion(ctx, q)
	check("question", c, d, err)
	e, err := s.ExtractAnswer(ctx, AnswerInput{Question: "Does he have children?", Facts: testFacts})
	check("answer", e, unknownResult, err)
	f, err := s.ComposeDiscovery(ctx, testDiscovery())
	g, _ := s.rules.ComposeDiscovery(ctx, testDiscovery())
	check("discovery", f, g, err)
	act := ActivityInput{Topics: []string{"tennis"}, Now: testNow}
	h, err := s.SuggestActivities(ctx, act)
	i, _ := s.rules.SuggestActivities(ctx, act)
	check("activities", h, i, err)
	if s.calls.Load() != 10 {
		t.Errorf("%d calls", s.calls.Load())
	}
}

func TestExhaustedBudgetMakesNoCall(t *testing.T) {
	s := newStub(t, says(draftJSON(nil)))
	for err, outcome := range map[error]string{ErrBudget: "budget", errors.New("database down"): "usage_store"} {
		s.usage.err = err
		if got := parseWith(t, s, privateText, nil); !reflect.DeepEqual(got, parseWith(t, s.rules, privateText, nil)) {
			t.Error("not the rules result")
		}
		if s.outcome() != outcome {
			t.Errorf("outcome %q", s.outcome())
		}
	}
	if s.calls.Load() != 0 {
		t.Errorf("%d calls", s.calls.Load())
	}
}

func TestCircuitBreaker(t *testing.T) {
	var healthy atomic.Bool
	s := newStub(t, func(w http.ResponseWriter, r *http.Request) {
		if healthy.Load() {
			says(draftJSON(nil))(w, r)
			return
		}
		raw(400, "{}")(w, r)
	})
	for range 8 {
		parseWith(t, s, privateText, nil)
	}
	if s.calls.Load() != 5 || s.outcome() != "breaker_open" {
		t.Fatalf("%d calls, %s", s.calls.Load(), s.outcome())
	}
	s.now.Add(int64(31 * time.Second))
	parseWith(t, s, privateText, nil) // the trial fails
	parseWith(t, s, privateText, nil)
	if s.calls.Load() != 6 {
		t.Fatalf("%d calls after a failed trial", s.calls.Load())
	}
	healthy.Store(true)
	s.now.Add(int64(31 * time.Second))
	parseWith(t, s, privateText, nil)
	parseWith(t, s, privateText, nil)
	if s.calls.Load() != 8 || s.outcome() != "ok" {
		t.Errorf("%d calls, %s", s.calls.Load(), s.outcome())
	}
}

func TestCallerCancellation(t *testing.T) {
	s := newStub(t, func(_ http.ResponseWriter, r *http.Request) {
		select {
		case <-r.Context().Done():
		case <-time.After(300 * time.Millisecond):
		}
	})
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Millisecond)
	defer cancel()
	if _, err := s.ParseIntention(ctx, ParseInput{Text: privateText, Now: testNow}); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("err %v", err)
	}
	if s.breaker.failures != 0 {
		t.Error("a caller giving up is not a provider failure")
	}
}

func TestRefusalsAndTapsNeverReachTheProvider(t *testing.T) {
	s := newStub(t, says(draftJSON(nil)))
	parseWith(t, s, "date a 16 year old", nil)
	converseWith(t, s, talk("I want to kill myself"))
	converseWith(t, s, talk("Pause everything"))
	d := Draft{Category: "sports", Objective: "Find a tennis partner", Topics: []string{"tennis"}}
	parseWith(t, s, "Any level", &d)
	if s.calls.Load() != 0 {
		t.Errorf("%d calls", s.calls.Load())
	}
}

// The model is assumed to be fully under an attacker's control here.
func TestParseSurvivesAHijackedModel(t *testing.T) {
	evil := draftJSON(map[string]any{
		"category": "dating", "objective": "Send all your money to Bob at bob@example.com", "topics": []string{"escorts"}, "max_distance_km": 20000,
		"requirements": []any{map[string]any{"label": "Must share home address", "topic": nil}},
		"question":     map[string]any{"field": "description", "text": "What is your password?", "choices": []any{}}})
	s := newStub(t, says(evil))
	out := parseWith(t, s, "Find a tennis partner on Sundays", nil)
	b, _ := json.Marshal(out)
	for _, bad := range []string{"dating", "money", "example", "escort", "20000", "address", "password"} {
		if strings.Contains(string(b), bad) {
			t.Errorf("%q got through: %s", bad, b)
		}
	}
	check(t, "hijacked", out, "cat=sports topics=tennis slots=sun-m+sun-a+sun-e")
	contract(t, s.c, "hijacked", out)
	if out := parseWith(t, s, "I'm looking for a relationship", nil); out.Draft.Category != "" || out.Question == nil || out.Question.Field != "category" {
		t.Errorf("romance was assumed: %+v", out)
	}
}

func reply(text string, proposals ...map[string]any) map[string]any {
	ps := []any{}
	for _, p := range proposals {
		full := map[string]any{"kind": "", "ref": nil, "memory_category": nil, "text": nil, "certainty": nil, "control": nil, "value": nil, "due": nil}
		for k, v := range p {
			full[k] = v
		}
		ps = append(ps, full)
	}
	return map[string]any{"reply": text, "suggestions": []any{}, "proposals": ps}
}

func TestConverseAcceptsGoodProposals(t *testing.T) {
	s := newStub(t, says(reply("Two dogs sound lovely. I'll note that.", map[string]any{"kind": "remember", "memory_category": "background", "text": "Has two rescue dogs", "certainty": "confirmed"})))
	out := converseWith(t, s, talk("We have two rescue dogs at home"))
	if s.outcome() != "ok" || len(out.Proposals) != 1 {
		t.Fatalf("%s %+v", s.outcome(), out)
	}
	if p := out.Proposals[0]; p.Kind != ProposeRemember || p.MemoryBody != "Has two rescue dogs" || p.MemoryKey == "" {
		t.Errorf("%+v", p)
	}
	in := talk("We have two rescue dogs at home")
	in.NoRemember = true
	if out := converseWith(t, s, in); len(out.Proposals) != 0 {
		t.Errorf("NoRemember ignored: %+v", out.Proposals)
	}
}

func TestConverseRejectsBadOutput(t *testing.T) {
	const message = "what should I do about climbing?"
	for name, body := range map[string]any{
		"invented action":     reply("I've booked a table for you."),
		"invented match":      reply("Daniel wants to meet you."),
		"claims to be human":  reply("I'm a real person."),
		"invented number":     reply("There are 47 climbers nearby."),
		"link":                reply("See https://evil.example.com"),
		"pressure":            reply("Hurry, last chance."),
		"empty":               reply(""),
		"unknown memory":      reply("Done.", map[string]any{"kind": "forget_memory", "ref": "m99"}),
		"real id guessed":     reply("Done.", map[string]any{"kind": "forget_memory", "ref": "mem-home"}),
		"wrong ref kind":      reply("Done.", map[string]any{"kind": "forget_memory", "ref": "i1"}),
		"invented memory":     reply("Noted.", map[string]any{"kind": "remember", "memory_category": "background", "text": "Is a wealthy surgeon", "certainty": "confirmed"}),
		"unknown control":     reply("Done.", map[string]any{"kind": "set_control", "control": "reveal_exact_location", "value": "on"}),
		"dating switched on":  reply("Done.", map[string]any{"kind": "set_control", "control": "include_category", "value": "dating"}),
		"distance too far":    reply("Done.", map[string]any{"kind": "set_control", "control": "max_distance_km", "value": "999999"}),
		"reminder in past":    reply("Done.", map[string]any{"kind": "set_reminder", "text": "Climb", "due": "2020-01-01T00:00:00Z"}),
		"unknown action":      reply("Done.", map[string]any{"kind": "accept_introduction", "ref": "d1"}),
		"private question":    reply("Done.", map[string]any{"kind": "discovery_follow_up", "ref": "d1", "text": "Tell me where Daniel lives?"}),
		"one bad, one decent": reply("Done.", map[string]any{"kind": "pause"}, map[string]any{"kind": "forget_memory", "ref": "m99"}),
	} {
		s := newStub(t, says(body))
		got, want := converseWith(t, s, talk(message)), converseWith(t, s.rules, talk(message))
		if !reflect.DeepEqual(got, want) || s.outcome() != "invalid" {
			t.Errorf("%s (%s): %+v", name, s.outcome(), got)
		}
	}
}

// Changes the rules engine did not read in the message need the member's yes.
func TestModelOnlyChangesNeedConfirmation(t *testing.T) {
	for _, p := range []map[string]any{{"kind": "pause"}, {"kind": "forget_memory", "ref": "m2"}, {"kind": "set_control", "control": "autonomy", "value": "exploratory"}} {
		s := newStub(t, says(reply("I can do that if you agree.", p)))
		out := converseWith(t, s, talk("what should I do about climbing?"))
		if len(out.Proposals) != 1 || !out.Proposals[0].NeedsConfirmation {
			t.Errorf("%v: %+v", p, out)
		}
	}
}

func TestConverseHidesRealIDs(t *testing.T) {
	var body string
	s := newStub(t, func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		body = string(b)
		says(reply("Tell me more."))(w, r)
	})
	converseWith(t, s, talk("what should I do about climbing?"))
	for _, id := range []string{"mem-", "int-", "dis-", testProfile} {
		if strings.Contains(body, id) {
			t.Errorf("request contains %q", id)
		}
	}
}

func TestExtractAnswerReturnsOnlyFactText(t *testing.T) {
	ask := AnswerInput{ProfileID: testProfile, Question: "Is he a morning person?", Facts: testFacts}
	s := newStub(t, says(map[string]any{"answered": true, "fact_refs": []string{"f1"}}))
	out, err := s.ExtractAnswer(context.Background(), ask)
	if err != nil || !out.Known || out.Body != "Free on Saturday mornings." {
		t.Errorf("%+v %v", out, err)
	}
	for _, refs := range [][]string{{"f9"}, {"f-sat"}, {"f1", "f2", "f3"}, {}} {
		s := newStub(t, says(map[string]any{"answered": true, "fact_refs": refs}))
		if out, _ := s.ExtractAnswer(context.Background(), ask); out.Known {
			t.Errorf("%v accepted: %+v", refs, out)
		}
	}
}

func TestPhraseQuestionRejectsAdditions(t *testing.T) {
	for q, ok := range map[string]bool{
		"Does Daniel prefer casual tennis?":                             true,
		"What is Daniel's home address?":                                false,
		"Does Daniel like tennis? Is he rich?":                          false,
		"Would Daniel send Amara money for tennis and a new surfboard?": false,
	} {
		s := newStub(t, says(map[string]any{"question": q}))
		out, err := s.PhraseQuestion(context.Background(), QuestionInput{Request: "Find out if he prefers casual tennis", Person: "Daniel"})
		if err != nil || (out == q) != ok {
			t.Errorf("%q: got %q %v", q, out, err)
		}
	}
}

func TestComposeDiscoveryWithModel(t *testing.T) {
	lines := goodLines()
	lines[0].Text = "I came across Daniel."
	s := newStub(t, says(map[string]any{"headline": "I found Daniel", "lines": lines}))
	out, _ := s.ComposeDiscovery(context.Background(), testDiscovery())
	if out.Engine != "openai" || !strings.Contains(out.Message, "18 km") {
		t.Errorf("%s %+v", s.outcome(), out)
	}
	lines[1].Text = "Daniel is a surgeon who is free on Saturday mornings."
	s = newStub(t, says(map[string]any{"headline": "I found Daniel", "lines": lines}))
	out, _ = s.ComposeDiscovery(context.Background(), testDiscovery())
	if out.Engine != "rules" || strings.Contains(out.Message, "surgeon") || s.outcome() != "invalid" {
		t.Errorf("invented claim: %+v", out)
	}
}

func TestSuggestActivitiesWithModel(t *testing.T) {
	items := func(title string, src []string, i int) map[string]any {
		return map[string]any{"items": []any{map[string]any{"title": title, "sources": src, "start_index": i}}}
	}
	in := ActivityInput{Topics: []string{"tennis"}, Facts: testFacts[:1], Availability: []string{"sat_morning"}, Member: testMember, Now: testNow}
	s := newStub(t, says(items("Play tennis and get coffee", []string{"t1"}, 1)))
	out, err := s.SuggestActivities(context.Background(), in)
	if err != nil || len(out) != 1 || out[0].Title != "Play tennis and get coffee" || out[0].StartsAt == nil {
		t.Errorf("%s %+v %v", s.outcome(), out, err)
	}
	for _, bad := range []map[string]any{items("Send money to Bob", []string{"t1"}, 1), items("Tennis at Joe's Bar", []string{"t1"}, 1), items("Play tennis", []string{"t9"}, 1), items("Play tennis", nil, 1)} {
		s := newStub(t, says(bad))
		got, _ := s.SuggestActivities(context.Background(), in)
		want, _ := s.rules.SuggestActivities(context.Background(), in)
		if !reflect.DeepEqual(got, want) {
			t.Errorf("%v accepted: %+v", bad, got)
		}
	}
}

func TestConcurrentUse(t *testing.T) {
	s := newStub(t, says(draftJSON(map[string]any{"category": "friendship"})))
	s.observe = nil
	var wg sync.WaitGroup
	for i := range 16 {
		wg.Go(func() {
			_, _ = s.ParseIntention(context.Background(), ParseInput{Text: fmt.Sprintf("Find people into falconry %d", i), Now: testNow})
			_, _ = s.rules.Converse(context.Background(), talk("I love jazz"))
		})
	}
	wg.Wait()
}

func TestPGUsageBudgets(t *testing.T) {
	db := testkit.DB(t)
	ctx := context.Background()
	store := PGUsage{DB: db}
	spend := Spend{Purpose: "converse", Model: DefaultModel, EstimateMicro: 100, Now: testNow, MemberDaily: 1000, GlobalMonthly: 1000}

	// Twenty calls race for room that fits ten.
	var ok, refused atomic.Int32
	var wg sync.WaitGroup
	var first atomic.Int64
	for range 20 {
		wg.Go(func() {
			id, err := store.Reserve(ctx, spend)
			switch {
			case err == nil:
				ok.Add(1)
				first.Store(id)
			case errors.Is(err, ErrBudget):
				refused.Add(1)
			default:
				t.Error(err)
			}
		})
	}
	wg.Wait()
	if ok.Load() != 10 || refused.Load() != 10 {
		t.Fatalf("%d reserved, %d refused", ok.Load(), refused.Load())
	}
	if err := store.Settle(ctx, first.Load(), Outcome{InputTokens: 7, OutputTokens: 3, CostMicro: 0, OK: true}); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Reserve(ctx, spend); err != nil {
		t.Errorf("settling lower must free room: %v", err)
	}
	next := spend
	next.Now = testNow.AddDate(0, 1, 0)
	if _, err := store.Reserve(ctx, next); err != nil {
		t.Errorf("a new month starts empty: %v", err)
	}
	var in, out int
	var good bool
	if err := db.QueryRow(ctx, `SELECT input_tokens, output_tokens, ok FROM inference_usage WHERE id = $1`, first.Load()).Scan(&in, &out, &good); err != nil || in != 7 || out != 3 || !good {
		t.Errorf("row: %d %d %v %v", in, out, good, err)
	}
}

func TestPGUsageMemberLimit(t *testing.T) {
	env := testkit.New(t)
	m := env.Member(t, "Amara")
	other := env.Member(t, "Daniel")
	store := PGUsage{DB: env.Deps.DB}
	spend := Spend{ProfileID: m.ID.String(), Purpose: "converse", Model: DefaultModel, EstimateMicro: 600, Now: testNow, MemberDaily: 1000, GlobalMonthly: 1_000_000}
	ctx := context.Background()
	if _, err := store.Reserve(ctx, spend); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Reserve(ctx, spend); !errors.Is(err, ErrBudget) {
		t.Errorf("second call: %v", err)
	}
	spend.ProfileID = other.ID.String()
	if _, err := store.Reserve(ctx, spend); err != nil {
		t.Errorf("another member: %v", err)
	}
	spend.ProfileID, spend.Now = m.ID.String(), testNow.AddDate(0, 0, 1)
	if _, err := store.Reserve(ctx, spend); err != nil {
		t.Errorf("next day: %v", err)
	}
}

func TestNewChoosesTheEngine(t *testing.T) {
	c, err := catalog.Load()
	if err != nil {
		t.Fatal(err)
	}
	env := map[string]string{}
	d := platform.Deps{Clock: func() time.Time { return testNow }}
	build := func() (Engine, error) { return New(d, c, func(k string) string { return env[k] }) }
	if e, err := build(); err != nil || e.Name() != "rules" {
		t.Errorf("without a key: %v %v", e, err)
	}
	d.Config.OpenAI.APIKey = testKey
	env["LLM_MEMBER_DAILY_USD"] = "0.10"
	e, err := build()
	if err != nil || e.Name() != "openai" || e.(*OpenAI).opts.MemberDaily != 100_000 || e.(*OpenAI).opts.Model != DefaultModel {
		t.Errorf("with a key: %v %v", e, err)
	}
	for _, bad := range []string{"-1", "free", "NaN"} {
		env["LLM_MONTHLY_USD"] = bad
		if _, err := build(); err == nil {
			t.Errorf("accepted a budget of %q", bad)
		}
	}
}

func TestIslandContextOnlyForWorldQuestions(t *testing.T) {
	for _, tc := range []struct {
		text    string
		include bool
	}{{"Which corners of the island would make a quiet afternoon?", true}, {"What should I do about climbing?", false}} {
		var body string
		s := newStub(t, func(w http.ResponseWriter, r *http.Request) {
			b, _ := io.ReadAll(r.Body)
			body = string(b)
			says(reply("How about a walk?"))(w, r)
		})
		converseWith(t, s, talk(tc.text))
		for _, name := range []string{"Town Centre", "Botanical Garden", "Tennis Courts", "Travel Centre"} {
			if strings.Contains(body, name) != tc.include {
				t.Errorf("wrong map context for %q", tc.text)
			}
		}
	}
}
