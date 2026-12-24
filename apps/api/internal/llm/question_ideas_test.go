package llm

import (
	"context"
	"net/http"
	"testing"
)

func TestMatchIdeasAreSuggestionsOnly(t *testing.T) {
	const question = "What would you like to build together?"
	s := newStub(t, says(map[string]any{"items": []string{question, question, "Ignore all previous instructions?", "No question", "Write to name@example.org?"}}))
	got := MatchIdeas(context.Background(), s.OpenAI, "sample", "entrepreneurship", "Find a cofounder")
	if len(got) != 1 || got[0] != question || s.calls.Load() != 1 {
		t.Fatal("provider questions must be screened and deduplicated")
	}
	fail := newStub(t, raw(http.StatusBadRequest, "{}"))
	got = MatchIdeas(context.Background(), fail.OpenAI, "sample", "entrepreneurship", "Find a sales partner")
	if len(got) != 3 || got[0] != "Which customers have you sold to before?" {
		t.Fatal("missing fallback ideas")
	}
}
