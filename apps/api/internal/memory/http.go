package memory

import (
	"context"
	"errors"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"alter/internal/platform/auth"
	"alter/internal/platform/db"
	"alter/internal/platform/httpx"
)

// maxMemories keeps one member's notebook readable and every disclosure check fast.
const maxMemories = 500

var (
	errNoMemory   = httpx.NotFound("We could not find that memory.")
	errBody       = httpx.Invalid("Write a memory of up to 500 characters.")
	errVisibility = httpx.Invalid("Choose private, matching, ask, shareable or restricted.")
	errCategory   = httpx.Invalid("Choose one of the listed memory categories.")
)

// Memory is the contract's Memory.
type Memory struct {
	ID          uuid.UUID `json:"id"`
	Category    string    `json:"category"`
	Key         string    `json:"key"`
	Body        string    `json:"body"`
	Visibility  string    `json:"visibility"`
	Certainty   string    `json:"certainty"`
	Source      string    `json:"source"`
	SourceText  string    `json:"source_text"`
	NeedsReview bool      `json:"needs_review"`
	UpdatedAt   time.Time `json:"updated_at"`
}

func (s *Service) load(ctx context.Context, q db.Querier, me auth.Caller, id *uuid.UUID) ([]Memory, error) {
	rows, err := q.Query(ctx, `SELECT id, category, key, body, visibility, certainty, source,
			COALESCE(review_after <= $2, false), updated_at, created_at
		FROM memories WHERE profile_id = $1 AND ($3::uuid IS NULL OR id = $3)
		ORDER BY category, created_at, id`, me.ID, s.Clock(), id)
	if err != nil {
		return nil, err
	}
	loc, err := time.LoadLocation(me.Timezone)
	if err != nil {
		loc = time.UTC
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (Memory, error) {
		var m Memory
		var created time.Time
		err := row.Scan(&m.ID, &m.Category, &m.Key, &m.Body, &m.Visibility, &m.Certainty, &m.Source, &m.NeedsReview, &m.UpdatedAt, &created)
		m.SourceText = origin(m, created.In(loc), s.Clock().In(loc))
		return m, err
	})
}

func (s *Service) one(ctx context.Context, q db.Querier, me auth.Caller, id uuid.UUID) (Memory, error) {
	found, err := s.load(ctx, q, me, &id)
	if err == nil && len(found) == 0 {
		err = errNoMemory
	}
	if err != nil {
		return Memory{}, err
	}
	return found[0], nil
}

// origin says in plain words where a memory came from.
func origin(m Memory, at, now time.Time) string {
	layout := "2 January"
	if at.Year() != now.Year() {
		layout = "2 January 2006"
	}
	text := map[string]string{
		FromOnboarding: "You told your agent this while setting up",
		FromChat:       "You said this in chat",
		FromIntention:  "You said this in an intention",
		FromFeedback:   "You said this in feedback",
		FromManual:     "You added this",
	}[m.Source]
	if m.Certainty == Inferred {
		text = map[string]string{
			FromOnboarding: "Your agent worked this out from your answers while setting up",
			FromChat:       "Your agent worked this out from your chat",
			FromIntention:  "Your agent worked this out from an intention",
			FromFeedback:   "Your agent worked this out from your feedback",
			FromManual:     "Your agent worked this out",
		}[m.Source]
	}
	return text + " on " + at.Format(layout)
}

func (s *Service) list(ctx context.Context, _ *http.Request) (any, error) {
	items, err := s.load(ctx, s.DB, auth.Profile(ctx), nil)
	if err != nil {
		return nil, err
	}
	if items == nil {
		items = []Memory{}
	}
	return map[string]any{"items": items}, nil
}

func cleanBody(body string) (string, error) {
	body = strings.TrimSpace(body)
	if n := utf8.RuneCountInString(body); n == 0 || n > maxBody {
		return "", errBody
	}
	return body, nil
}

// Earlier onboarding clients prefix every custom answer with "Enjoys".
var onboardingDislike = regexp.MustCompile(`(?i)^(?:enjoys )?i (?:really )?(?:(?:don['’]?t|do not) (?:really )?(?:like|enjoy)|hate|dislike|can['’]?t stand) (.+)$`)

func (s *Service) add(ctx context.Context, r *http.Request) (any, error) {
	in, err := httpx.Decode[struct {
		Category   string  `json:"category"`
		Body       string  `json:"body"`
		Visibility *string `json:"visibility"`
	}](r)
	if err != nil {
		return nil, err
	}
	if in.Body, err = cleanBody(in.Body); err != nil {
		return nil, err
	}
	if _, ok := kinds[in.Category]; !ok {
		return nil, errCategory
	}
	if in.Visibility != nil && !slices.Contains(levels, *in.Visibility) {
		return nil, errVisibility
	}
	me := auth.Profile(ctx)
	fact := NewFact{Category: in.Category, Body: in.Body, Source: FromManual}
	if me.OnboardingStep != "done" {
		fact.Source = FromOnboarding
		if in.Category == "interests" || in.Category == "availability" {
			fact.Visibility = Shareable
		}
		if in.Category == "interests" {
			if parts := onboardingDislike.FindStringSubmatch(strings.TrimSpace(in.Body)); parts != nil {
				fact.Category, fact.Visibility = "preferences", Private
				fact.Body = "Doesn't like " + strings.TrimRight(parts[1], ".!")
				in.Visibility = nil
			} else {
				fact.Key = interestKey(in.Body)
			}
		}
	}
	var out Memory
	err = db.Tx(ctx, s.DB, func(tx pgx.Tx) error {
		if err := lockNotebook(ctx, tx, me.ID); err != nil {
			return err
		}
		if err := hasRoom(ctx, tx, me.ID); err != nil {
			return err
		}
		id, err := s.Remember(ctx, tx, me.ID, fact)
		if err != nil {
			return err
		}
		if in.Visibility != nil {
			if err := s.setVisibility(ctx, tx, id, *in.Visibility); err != nil {
				return err
			}
		}
		out, err = s.one(ctx, tx, me, id)
		return err
	})
	if err != nil {
		return nil, err
	}
	return httpx.Created(out), nil
}

// setVisibility records the member's own choice. Earlier requests about the
// memory were answered under other terms, so they end.
func (s *Service) setVisibility(ctx context.Context, tx pgx.Tx, id uuid.UUID, visibility string) error {
	tag, err := tx.Exec(ctx, `UPDATE memories SET visibility = $2, updated_at = $3
		WHERE id = $1 AND visibility <> $2::visibility`, id, visibility, s.Clock())
	if err != nil || tag.RowsAffected() == 0 {
		return err
	}
	return s.withdraw(ctx, tx, id, "pending", "approved")
}

func (s *Service) update(ctx context.Context, r *http.Request) (any, error) {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		return nil, err
	}
	in, err := httpx.Decode[struct {
		Body       *string `json:"body"`
		Visibility *string `json:"visibility"`
		Confirm    bool    `json:"confirm"`
	}](r)
	if err != nil {
		return nil, err
	}
	if in.Body == nil && in.Visibility == nil && !in.Confirm {
		return nil, httpx.Invalid("Change the words or the privacy level, or confirm the memory.")
	}
	if in.Body != nil {
		if *in.Body, err = cleanBody(*in.Body); err != nil {
			return nil, err
		}
	}
	if in.Visibility != nil && !slices.Contains(levels, *in.Visibility) {
		return nil, errVisibility
	}
	me := auth.Profile(ctx)
	var out Memory
	err = db.Tx(ctx, s.DB, func(tx pgx.Tx) error {
		// Profile edits take this lock before changing the matching memory.
		if err := lockNotebook(ctx, tx, me.ID); err != nil {
			return err
		}
		if err := lockWaiting(ctx, tx, me.ID, id, ""); err != nil {
			return err
		}
		var category, body, key, source string
		err := tx.QueryRow(ctx, `SELECT category, body, key, source FROM memories WHERE id = $1 AND profile_id = $2 FOR UPDATE`, id, me.ID).Scan(&category, &body, &key, &source)
		if errors.Is(err, pgx.ErrNoRows) {
			return errNoMemory
		}
		if err != nil {
			return err
		}
		if in.Body != nil || in.Confirm { // the member vouches for the words
			words := body
			if in.Body != nil {
				words = *in.Body
			}
			if words != body && key == "identity.area" {
				return httpx.Invalid("Change your city in Settings so your profile and your agent use the same place.")
			}
			if words != body && source == FromOnboarding && category == "interests" {
				key = interestKey(words)
				var duplicate bool
				if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM memories WHERE profile_id=$1 AND key=$2 AND id<>$3)`,
					me.ID, key, id).Scan(&duplicate); err != nil {
					return err
				}
				if duplicate {
					return httpx.Invalid("You already have that interest. Choose a different one or remove this copy.")
				}
			}
			if _, err := tx.Exec(ctx, `UPDATE memories SET body = $2, certainty = 'confirmed', review_after = $3, updated_at = $4, key = $5
				WHERE id = $1`, id, words, s.reviewAt(kinds[category]), s.Clock(), key); err != nil {
				return err
			}
			if words != body {
				if err := s.withdraw(ctx, tx, id, "approved"); err != nil {
					return err
				}
			}
		}
		if in.Visibility != nil {
			if err := s.setVisibility(ctx, tx, id, *in.Visibility); err != nil {
				return err
			}
			if key == "identity.area" {
				if _, err := tx.Exec(ctx, `UPDATE profiles SET area_visibility = $2 WHERE id = $1`, me.ID, *in.Visibility); err != nil {
					return err
				}
			}
		}
		out, err = s.one(ctx, tx, me, id)
		return err
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

func (s *Service) remove(ctx context.Context, r *http.Request) (any, error) {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		return nil, err
	}
	return nil, db.Tx(ctx, s.DB, func(tx pgx.Tx) error {
		found, err := s.erase(ctx, tx, auth.Profile(ctx).ID, id, "")
		if err == nil && !found {
			err = errNoMemory
		}
		return err
	})
}

// Override changes how one kind of memory is treated for one kind of intention.
type Override struct {
	IntentionCategory string `json:"intention_category"`
	MemoryCategory    string `json:"memory_category"`
	Visibility        string `json:"visibility"`
}

type disclosure struct {
	Overrides []Override `json:"overrides"`
}

func (s *Service) disclosure(ctx context.Context, _ *http.Request) (any, error) {
	rows, err := s.DB.Query(ctx, `SELECT intention_category, memory_category, visibility::text FROM disclosure_overrides
		WHERE profile_id = $1 ORDER BY 1, 2`, auth.Profile(ctx).ID)
	if err != nil {
		return nil, err
	}
	list, err := pgx.CollectRows(rows, pgx.RowToStructByPos[Override])
	if err != nil {
		return nil, err
	}
	if list == nil {
		list = []Override{}
	}
	return disclosure{list}, nil
}

func (s *Service) saveDisclosure(ctx context.Context, r *http.Request) (any, error) {
	in, err := httpx.Decode[disclosure](r)
	if err != nil {
		return nil, err
	}
	c, err := content()
	if err != nil {
		return nil, err
	}
	seen := map[[2]string]bool{}
	for _, o := range in.Overrides {
		if _, ok := c.Category(o.IntentionCategory); !ok {
			return nil, httpx.Invalid("Choose one of the listed intention categories.")
		}
		if _, ok := kinds[o.MemoryCategory]; !ok {
			return nil, errCategory
		}
		if !slices.Contains(levels, o.Visibility) {
			return nil, errVisibility
		}
		key := [2]string{o.IntentionCategory, o.MemoryCategory}
		if seen[key] {
			return nil, httpx.Invalid("Choose one privacy level for each kind of memory.")
		}
		seen[key] = true
	}
	me := auth.Profile(ctx).ID
	err = db.Tx(ctx, s.DB, func(tx pgx.Tx) error {
		// Two saves at once take turns, so the result is one of them and never a mix.
		if _, err := tx.Exec(ctx, `SELECT 1 FROM profiles WHERE id = $1 FOR UPDATE`, me); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM disclosure_overrides WHERE profile_id = $1`, me); err != nil {
			return err
		}
		for _, o := range in.Overrides {
			if _, err := tx.Exec(ctx, `INSERT INTO disclosure_overrides VALUES ($1, $2, $3, $4)`,
				me, o.IntentionCategory, o.MemoryCategory, o.Visibility); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return s.disclosure(ctx, r)
}

type preview struct {
	Shared          []string `json:"shared"`
	UsedForMatching []string `json:"used_for_matching"`
	AskedFirst      []string `json:"asked_first"`
	Never           []string `json:"never"`
}

// preview sorts the caller's own memories with the same rule as Cleared.
func (s *Service) preview(ctx context.Context, r *http.Request) (any, error) {
	c, err := content()
	if err != nil {
		return nil, err
	}
	category := r.URL.Query().Get("category")
	if _, ok := c.Category(category); !ok {
		return nil, httpx.Invalid("Choose one of the listed intention categories.")
	}
	me := auth.Profile(ctx)
	overrides, err := overridesFor(ctx, s.DB, me.ID, category)
	if err != nil {
		return nil, err
	}
	items, err := s.load(ctx, s.DB, me, nil)
	if err != nil {
		return nil, err
	}
	out := preview{[]string{}, []string{}, []string{}, []string{}}
	for _, m := range items {
		list := &out.Never
		switch effective(m.Visibility, overrides[m.Category], m.Body) {
		case Shareable:
			list = &out.Shared
		case Matching:
			list = &out.UsedForMatching
		case AskFirst:
			list = &out.AskedFirst
		}
		*list = append(*list, m.Body)
	}
	return out, nil
}
