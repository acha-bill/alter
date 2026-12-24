package intention

import (
	"context"
	"net/http"
	"strings"
	"unicode/utf8"

	"alter/internal/llm"
	"alter/internal/platform/auth"
	"alter/internal/platform/httpx"
)

// Use the same path for onboarding and later edits. No persisted profile,
// answer key or other intention is needed to suggest a question.
func (s *Service) suggestQuestions(ctx context.Context, r *http.Request) (any, error) {
	in, err := httpx.Decode[struct {
		Category  string `json:"category"`
		Objective string `json:"objective"`
	}](r)
	if err != nil {
		return nil, err
	}
	in.Objective = strings.TrimSpace(in.Objective)
	if _, ok := s.cat.Category(in.Category); !ok || in.Objective == "" || utf8.RuneCountInString(in.Objective) > 200 {
		return nil, httpx.Invalid("Choose a category and describe your goal in up to 200 characters.")
	}
	if !llm.SafeQuestion(in.Objective) || llm.RomanceWithMinors(in.Category == "dating", in.Objective) {
		return nil, httpx.Invalid("Use a goal without contact details or unsafe requests.")
	}
	items := llm.MatchIdeas(ctx, s.engine, auth.Profile(ctx).ID.String(), in.Category, in.Objective)
	return map[string]any{"items": items}, ctx.Err()
}
