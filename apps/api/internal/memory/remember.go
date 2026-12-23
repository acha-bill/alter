package memory

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"alter/internal/catalog"
	"alter/internal/platform/httpx"
	"alter/internal/platform/realtime"
)

// Where a memory came from.
const (
	FromOnboarding = "onboarding"
	FromChat       = "chat"
	FromIntention  = "intention"
	FromFeedback   = "feedback"
	FromManual     = "manual"
)

const (
	Confirmed = "confirmed" // the member said it
	Inferred  = "inferred"  // the agent worked it out
)

const maxBody = 500

// NewFact is something to remember about a member.
type NewFact struct {
	Category string // a MemoryCategory of the contract
	// Key is a stable slug such as "interest.tennis". The same key replaces the
	// earlier fact. When empty it is derived from the words.
	Key        string
	Body       string
	Visibility string // empty picks the category's default, Private or Matching
	Certainty  string // empty means Confirmed
	Source     string
	SourceRef  *uuid.UUID
	// Set only when the member explicitly replaces an edited description
	// with a fresh result or restores the original wording.
	ReplaceEdit bool
}

// kind is how a memory category behaves by default.
type kind struct {
	visibility string
	review     time.Duration // ask again after this long; zero means never
}

const day = 24 * time.Hour

var kinds = map[string]kind{
	"identity":      {Private, 0},
	"background":    {Matching, 0},
	"interests":     {Matching, 365 * day},
	"personality":   {Matching, 0},
	"objectives":    {Matching, 120 * day},
	"availability":  {Matching, 90 * day},
	"relationships": {Private, 180 * day},
	"experiences":   {Private, 0},
	"preferences":   {Matching, 180 * day},
	"boundaries":    {Private, 0},
	"feedback":      {Private, 0},
}

var levels = []string{Private, Matching, AskFirst, Shareable, Restricted}

// Remember stores a fact and returns its id. A repeated key updates the words and
// keeps the privacy level the member chose. Something the agent inferred never
// replaces something the member confirmed.
func (s *Service) Remember(ctx context.Context, tx pgx.Tx, profile uuid.UUID, f NewFact) (uuid.UUID, error) {
	k, ok := kinds[f.Category]
	if !ok {
		return uuid.Nil, fmt.Errorf("memory: unknown category %q", f.Category)
	}
	f.Body = strings.TrimSpace(f.Body)
	if n := utf8.RuneCountInString(f.Body); n == 0 || n > maxBody {
		return uuid.Nil, errors.New("memory: a fact needs 1 to 500 characters")
	}
	if f.Certainty == "" {
		f.Certainty = Confirmed
	}
	if f.Key == "" {
		f.Key = keyFor(f.Category, f.Body)
	}
	if f.Visibility == "" {
		f.Visibility = k.visibility
	}
	if !slices.Contains(levels, f.Visibility) {
		return uuid.Nil, fmt.Errorf("memory: unknown visibility %q", f.Visibility)
	}
	// Faith, sexuality and disability are only ever shared by the member's own choice.
	if f.Source != FromManual && f.Visibility == Shareable && sensitive(f.Body) {
		f.Visibility = AskFirst
	}

	// What a member says in chat counts towards the limit, as in the notebook. The
	// few facts that forms and feedback write are kept, so that those never fail.
	limited := f.Source == FromChat
	if limited {
		if err := lockNotebook(ctx, tx, profile); err != nil {
			return uuid.Nil, err
		}
	}
	if err := lockWaiting(ctx, tx, profile, uuid.Nil, f.Key); err != nil {
		return uuid.Nil, err
	}
	var id uuid.UUID
	var body, certainty string
	err := tx.QueryRow(ctx, `SELECT id, body, certainty FROM memories WHERE profile_id = $1 AND key = $2 FOR UPDATE`,
		profile, f.Key).Scan(&id, &body, &certainty)
	if err == nil {
		if certainty == Confirmed && f.Certainty == Inferred && !f.ReplaceEdit {
			return id, nil
		}
		return id, s.rewrite(ctx, tx, id, f, k, body != f.Body)
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return uuid.Nil, err
	}
	if limited {
		if err := hasRoom(ctx, tx, profile); err != nil {
			return uuid.Nil, err
		}
	}
	err = tx.QueryRow(ctx, `
		INSERT INTO memories AS m (profile_id, category, key, body, visibility, certainty, source, source_ref, review_after, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $10)
		ON CONFLICT (profile_id, key) DO UPDATE SET body = EXCLUDED.body, certainty = EXCLUDED.certainty, updated_at = EXCLUDED.updated_at
			WHERE NOT (m.certainty = 'confirmed' AND EXCLUDED.certainty = 'inferred')
		RETURNING id`,
		profile, f.Category, f.Key, f.Body, f.Visibility, f.Certainty, f.Source, f.SourceRef, s.reviewAt(k), s.Clock()).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) { // someone confirmed the same key a moment ago
		err = tx.QueryRow(ctx, `SELECT id FROM memories WHERE profile_id = $1 AND key = $2`, profile, f.Key).Scan(&id)
	}
	return id, err
}

// ErrFull means the member has to delete a memory before adding one.
var ErrFull = httpx.Conflict("too_many_memories", "Your agent's notebook is full. Delete a memory you no longer need, then add this one.")

// lockNotebook makes the count of hasRoom exact when several memories are added at
// once. The count is a second statement, because one statement sees only what was
// there before it waited.
func lockNotebook(ctx context.Context, tx pgx.Tx, profile uuid.UUID) error {
	_, err := tx.Exec(ctx, `SELECT 1 FROM profiles WHERE id = $1 FOR NO KEY UPDATE`, profile)
	return err
}

func hasRoom(ctx context.Context, tx pgx.Tx, profile uuid.UUID) error {
	var n int
	err := tx.QueryRow(ctx, `SELECT count(*) FROM memories WHERE profile_id = $1`, profile).Scan(&n)
	if err == nil && n >= maxMemories {
		err = ErrFull
	}
	return err
}

func (s *Service) rewrite(ctx context.Context, tx pgx.Tx, id uuid.UUID, f NewFact, k kind, changed bool) error {
	if _, err := tx.Exec(ctx, `UPDATE memories SET category = $2, body = $3, certainty = $4, source = $5,
			source_ref = $6, review_after = $7, updated_at = $8 WHERE id = $1`,
		id, f.Category, f.Body, f.Certainty, f.Source, f.SourceRef, s.reviewAt(k), s.Clock()); err != nil {
		return err
	}
	if !changed {
		return nil
	}
	// Sharing was chosen for the old words. New ones from anywhere but the member's
	// own notebook start no more open than they would as a new memory.
	if f.Source != FromManual && (f.Visibility == Private || sensitive(f.Body)) {
		to := AskFirst
		if f.Visibility == Private {
			to = Private
		}
		if _, err := tx.Exec(ctx, `UPDATE memories SET visibility = $2::text::visibility
			WHERE id = $1 AND (visibility = 'shareable' OR visibility IN ('ask','matching') AND $2::text = 'private')`, id, to); err != nil {
			return err
		}
	}
	return s.withdraw(ctx, tx, id, "approved")
}

// Note keeps a detail the member set on their profile, or forgets it when body is
// empty. It is what profile.Service.Note calls.
func (s *Service) Note(ctx context.Context, tx pgx.Tx, profile uuid.UUID, category, key, body string) error {
	if body == "" {
		return s.Forget(ctx, tx, profile, key)
	}
	fact := NewFact{Category: category, Key: key, Body: body, Source: FromManual}
	if key == "identity.area" {
		// The choice survives clearing a place and choosing another later.
		if err := tx.QueryRow(ctx, `SELECT area_visibility FROM profiles WHERE id = $1`, profile).Scan(&fact.Visibility); err != nil {
			return err
		}
	}
	_, err := s.Remember(ctx, tx, profile, fact)
	return err
}

// Forget removes a fact by key. Forgetting nothing succeeds.
func (s *Service) Forget(ctx context.Context, tx pgx.Tx, profile uuid.UUID, key string) error {
	_, err := s.erase(ctx, tx, profile, uuid.Nil, key)
	return err
}

// erase deletes the memory with this id or key and reports whether there was one.
func (s *Service) erase(ctx context.Context, tx pgx.Tx, profile, id uuid.UUID, key string) (bool, error) {
	if err := lockWaiting(ctx, tx, profile, id, key); err != nil {
		return false, err
	}
	// This waits for a disclosure that is being recorded.
	err := tx.QueryRow(ctx, `SELECT id FROM memories WHERE profile_id = $1 AND (id = $2 OR key = $3) FOR UPDATE`,
		profile, id, key).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if err := s.withdraw(ctx, tx, id, "pending", "approved"); err != nil {
		return false, err
	}
	_, err = tx.Exec(ctx, `DELETE FROM memories WHERE id = $1`, id) // its requests go with it
	return true, err
}

// lockWaiting locks the investigations that wait on a memory. Every writer locks
// the investigation, then the memory, then the request, so none deadlocks.
func lockWaiting(ctx context.Context, tx pgx.Tx, profile, memory uuid.UUID, key string) error {
	_, err := tx.Exec(ctx, `SELECT 1 FROM investigations WHERE id IN (
			SELECT r.investigation_id FROM disclosure_requests r JOIN memories m ON m.id = r.memory_id
			WHERE m.profile_id = $1 AND (m.id = $2 OR m.key = $3) AND r.state IN ('pending', 'approved'))
		ORDER BY id FOR UPDATE`, profile, memory, key)
	return err
}

// withdraw cancels requests about a memory whose words or privacy changed: an
// approval covers the exact words the member saw.
func (s *Service) withdraw(ctx context.Context, tx pgx.Tx, memory uuid.UUID, states ...string) error {
	rows, err := tx.Query(ctx, `UPDATE disclosure_requests SET state = 'revoked', decided_at = $3
		WHERE memory_id = $1 AND state = ANY($2) RETURNING owner_id, investigation_id`, memory, states, s.Clock())
	if err != nil {
		return err
	}
	return s.ended(ctx, tx, rows)
}

// ended tells the owners' screens and the waiting investigations about requests
// that no longer wait. rows holds owner and investigation ids.
func (s *Service) ended(ctx context.Context, tx pgx.Tx, rows pgx.Rows) error {
	owners, investigations := map[uuid.UUID]bool{}, map[uuid.UUID]bool{}
	var owner, investigation uuid.UUID
	if _, err := pgx.ForEachRow(rows, []any{&owner, &investigation}, func() error {
		owners[owner], investigations[investigation] = true, true
		return nil
	}); err != nil {
		return err
	}
	for id := range owners {
		if err := s.Realtime.Publish(ctx, tx, id, realtime.MeUpdated, nil); err != nil {
			return err
		}
	}
	for id := range investigations {
		if err := s.decided(ctx, tx, id); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) reviewAt(k kind) *time.Time {
	if k.review == 0 {
		return nil
	}
	at := s.Clock().Add(k.review)
	return &at
}

// keyFor derives a readable, stable key. The hash keeps long or non-Latin texts apart.
func keyFor(category, body string) string {
	body = strings.ToLower(strings.Join(strings.Fields(body), " "))
	var slug strings.Builder
	for _, r := range body {
		if slug.Len() >= 32 {
			break
		}
		if r < utf8.RuneSelf && (unicode.IsLetter(r) || unicode.IsDigit(r)) {
			slug.WriteRune(r)
		} else if s := slug.String(); s != "" && !strings.HasSuffix(s, "_") {
			slug.WriteByte('_')
		}
	}
	sum := sha256.Sum256([]byte(body))
	return category + "." + strings.Trim(slug.String(), "_") + "-" + hex.EncodeToString(sum[:4])
}

var content = sync.OnceValues(catalog.Load)

// Candidate lookup indexes the second part of the key. Keep the original
// words distinct when one topic describes several different interests.
func interestKey(body string) string {
	fallback := keyFor("interests", body)
	c, err := content()
	if err != nil {
		return fallback
	}
	topics := c.MatchTopics(body)
	if len(topics) != 1 || topics[0].Sensitive {
		return fallback
	}
	return "interest." + topics[0].ID + "." + fallback
}

func sensitive(text string) bool {
	c, err := content()
	if err != nil {
		return true
	}
	return slices.ContainsFunc(c.MatchTopics(text), func(t catalog.Topic) bool { return t.Sensitive })
}
