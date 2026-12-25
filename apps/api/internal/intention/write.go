package intention

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"alter/internal/analytics"
	"alter/internal/catalog"
	"alter/internal/entitlement"
	"alter/internal/llm"
	"alter/internal/match"
	"alter/internal/platform/auth"
	"alter/internal/platform/db"
	"alter/internal/platform/httpx"
	"alter/internal/platform/realtime"
	"alter/internal/profile"
	"alter/internal/world"
)

var refused = httpx.Invalid("Your agent can't help with that. Try describing something else you would like to do with people.")

// field tells an absent value from null.
type field[T any] struct {
	set   bool
	value *T
}

func (f *field[T]) UnmarshalJSON(b []byte) error {
	f.set = true
	if bytes.Equal(b, []byte("null")) {
		return nil
	}
	f.value = new(T)
	d := json.NewDecoder(bytes.NewReader(b))
	d.DisallowUnknownFields()
	return d.Decode(f.value)
}

// Distinguish an explicit false or empty list from a missing field.
type questionList []match.Question

func (qs *questionList) UnmarshalJSON(b []byte) error {
	var items []struct {
		Question   *string  `json:"question"`
		Answer     *string  `json:"answer"`
		Acceptable []string `json:"acceptable"`
		Required   *bool    `json:"required"`
		Ask        *bool    `json:"ask"`
		AcceptAny  bool     `json:"accept_any"`
		AnswerOnly bool     `json:"answer_only"`
	}
	d := json.NewDecoder(bytes.NewReader(b))
	d.DisallowUnknownFields()
	if err := d.Decode(&items); err != nil {
		return err
	}
	if items == nil {
		return errors.New("expected a list of questions")
	}
	*qs = make(questionList, len(items))
	for i, q := range items {
		if q.Question == nil || q.Answer == nil || q.Acceptable == nil || q.Required == nil || q.Ask == nil {
			return errors.New("incomplete matching question")
		}
		(*qs)[i] = match.Question{
			Question: *q.Question, Answer: *q.Answer, Acceptable: q.Acceptable,
			Required: *q.Required, Ask: *q.Ask, AcceptAny: q.AcceptAny, AnswerOnly: q.AnswerOnly,
		}
	}
	return nil
}

// input is the contract's IntentionInput. Only fields that are present change.
type input struct {
	PersonalityID  field[string]       `json:"personality_id"`
	MatchQuestions field[questionList] `json:"match_questions"`
	Category       field[string]       `json:"category"`
	Objective      field[string]       `json:"objective"`
	Description    field[string]       `json:"description"`
	Mode           field[string]       `json:"mode"`
	GroupSize      field[int]          `json:"group_size"`
	Topics         field[[]string]     `json:"topics"`
	Level          field[string]       `json:"level"`
	RemoteOK       field[bool]         `json:"remote_ok"`
	MaxDistanceKM  field[int]          `json:"max_distance_km"`
	Availability   field[[]string]     `json:"availability"`
	Requirements   field[[]match.Term] `json:"requirements"`
	Preferences    field[[]match.Term] `json:"preferences"`
	Exclusions     field[[]match.Term] `json:"exclusions"`
	LegacyPriority *int                `json:"priority"` // Older clients still send this. Never persist it.
	Recurrence     field[string]       `json:"recurrence"`
	Autonomy       field[string]       `json:"autonomy"`
	ExpiresAt      field[time.Time]    `json:"expires_at"`
}

// put applies a value that may not be null.
func put[T any](to *T, f field[T]) error {
	if !f.set {
		return nil
	}
	if f.value == nil {
		return httpx.Invalid("Leave a field out to keep it. Only some fields can be cleared.")
	}
	*to = *f.value
	return nil
}

func putNullable[T any](to **T, f field[T]) {
	if f.set {
		*to = f.value
	}
}

func (in input) apply(i *Intention) error {
	// A draft can change category. Never silently move a private answer
	// key, public question permissions or a voice to the new purpose.
	if in.Category.value != nil && *in.Category.value != i.Category {
		i.PersonalityID = ""
		i.MatchQuestions = nil
	}
	if in.MatchQuestions.value != nil {
		if err := checkSelections(*in.MatchQuestions.value, i.MatchQuestions); err != nil {
			return err
		}
	}
	putNullable(&i.GroupSize, in.GroupSize)
	putNullable(&i.Level, in.Level)
	putNullable(&i.Autonomy, in.Autonomy)
	putNullable(&i.ExpiresAt, in.ExpiresAt)
	for _, err := range []error{put(&i.Category, in.Category), put(&i.Objective, in.Objective), put(&i.Description, in.Description),
		put(&i.PersonalityID, in.PersonalityID), put((*questionList)(&i.MatchQuestions), in.MatchQuestions),
		put(&i.Mode, in.Mode), put(&i.Topics, in.Topics), put(&i.RemoteOK, in.RemoteOK), put(&i.MaxDistanceKM, in.MaxDistanceKM),
		put(&i.Availability, in.Availability), put(&i.Requirements, in.Requirements), put(&i.Preferences, in.Preferences),
		put(&i.Exclusions, in.Exclusions), put(&i.Recurrence, in.Recurrence)} {
		if err != nil {
			return err
		}
	}
	return nil
}

// check normalises an intention and refuses what the contract does not allow.
func (s *Service) check(ctx context.Context, i *Intention) error {
	i.Objective, i.Description = strings.Join(strings.Fields(i.Objective), " "), strings.TrimSpace(i.Description)
	if _, ok := s.cat.Category(i.Category); !ok {
		return httpx.Invalid("Choose what kind of thing you are looking for.")
	}
	if i.PersonalityID == "" {
		i.PersonalityID = catalog.IntentPersonality(i.Category)
	}
	if _, ok := s.cat.Personality(i.PersonalityID); !ok {
		return httpx.Invalid("Choose a personality from the list.")
	}
	if i.MatchQuestions == nil {
		i.MatchQuestions = []match.Question{}
	}
	if err := checkQuestions(i.MatchQuestions); err != nil {
		return err
	}
	for _, q := range i.MatchQuestions {
		if q.Ask {
			if why := llm.QuestionProblem(q.Question, i.Category == "dating"); why != "" {
				return httpx.Invalid(why)
			}
		}
	}
	if n := utf8.RuneCountInString(i.Objective); n == 0 || n > 200 {
		return httpx.Invalid("Say what you are looking for in 1 to 200 characters.")
	}
	if utf8.RuneCountInString(i.Description) > 2000 {
		return httpx.Invalid("Keep the details under 2,000 characters.")
	}
	switch i.Mode {
	case "one_to_one":
		i.GroupSize = nil
	case "group":
		if i.GroupSize != nil && (*i.GroupSize < 3 || *i.GroupSize > 12) {
			return httpx.Invalid("A group has 3 to 12 people.")
		}
	default:
		return httpx.Invalid("Choose one person or a group.")
	}
	i.Topics = unique(i.Topics)
	if len(i.Topics) > 10 {
		return httpx.Invalid("Choose up to 10 topics.")
	}
	for _, t := range i.Topics {
		if _, ok := s.cat.Topic(t); !ok {
			return httpx.Invalid("Choose topics from the list.")
		}
	}
	if i.Level != nil && !slices.Contains([]string{"beginner", "intermediate", "advanced", "any"}, *i.Level) {
		return httpx.Invalid("Choose beginner, intermediate, advanced or any level.")
	}
	if i.MaxDistanceKM < 1 || i.MaxDistanceKM > 20000 {
		return httpx.Invalid("Choose a distance from 1 to 20,000 km.")
	}
	i.Availability = unique(i.Availability)
	for _, a := range i.Availability {
		if !match.ValidSlot(a) {
			return httpx.Invalid("Choose times from the list.")
		}
	}
	if i.Recurrence != "one_time" && i.Recurrence != "recurring" {
		return httpx.Invalid("Choose once or regularly.")
	}
	if i.Autonomy != nil && !slices.Contains([]string{"selective", "balanced", "exploratory"}, *i.Autonomy) {
		return httpx.Invalid("Choose selective, balanced or exploratory.")
	}
	words := []string{i.Objective}
	for _, q := range i.MatchQuestions {
		words = append(words, q.Question, q.Answer)
		words = append(words, q.Acceptable...)
	}
	for _, list := range []*[]match.Term{&i.Requirements, &i.Preferences, &i.Exclusions} {
		if len(*list) > 10 {
			return httpx.Invalid("Add up to 10 conditions of each kind.")
		}
		if *list == nil {
			*list = []match.Term{}
		}
		for n := range *list {
			t := &(*list)[n]
			t.Label = strings.Join(strings.Fields(t.Label), " ")
			if c := utf8.RuneCountInString(t.Label); c == 0 || c > 120 {
				return httpx.Invalid("Write each condition in 1 to 120 characters.")
			}
			// Another member may be asked about it in these words.
			if profile.TooPrecise(t.Label) {
				return httpx.Invalid("Leave addresses, links and contact details out of your conditions.")
			}
			if t.Topic != nil {
				if _, ok := s.cat.Topic(*t.Topic); !ok {
					return httpx.Invalid("Choose topics from the list.")
				}
			}
			words = append(words, t.Label)
		}
	}
	if llm.RomanceWithMinors(i.Category == "dating", strings.Join(words, ". ")+". "+i.Description) {
		return refused
	}
	// The same screen as in conversation, so a form is no way around it.
	for _, text := range append(chunks(strings.Join(words, ". ")), chunks(i.Description)...) {
		out, err := s.rules.ParseIntention(ctx, llm.ParseInput{Text: text, Now: s.Clock()})
		if err == nil && out.Refusal != "" {
			return refused
		}
	}
	return nil
}

// checkSelections applies to user-authored criteria and draft activation.
// Separate it from general safety checks so unrelated edits and private
// answers can still be saved on an active search created under the old rules.
func checkSelections(qs, saved []match.Question) error {
	for j := range qs {
		q := &qs[j]
		if q.AnswerOnly {
			// Only the match-answer endpoint may introduce a private response.
			// An owner editing their intent can keep it unchanged or remove it.
			if q.AcceptAny || q.Required || q.Ask || len(q.Acceptable) != 0 || !slices.ContainsFunc(saved, func(old match.Question) bool {
				return old.AnswerOnly && old.Question == q.Question && old.Answer == q.Answer
			}) {
				return httpx.Invalid("Keep a private response unchanged or remove it and add your own question.")
			}
			continue
		}
		if !q.AnswerKnown() {
			return httpx.Invalid("Give your own answer to each matching question or remove the question.")
		}
		if q.AcceptAny {
			if q.Required || len(q.Acceptable) != 0 {
				return httpx.Invalid("Choose specific answers or accept any answer. A required question needs specific answers.")
			}
		} else if len(q.Acceptable) == 0 {
			return httpx.Invalid("Choose at least one answer you’d accept or select “Any answer is fine”.")
		}
	}
	return nil
}

func checkQuestions(qs []match.Question) error {
	if len(qs) > 8 {
		return httpx.Invalid("Use up to 8 matching questions for this goal.")
	}
	seen := make(map[string]bool)
	for i := range qs {
		q := &qs[i]
		q.Question = strings.Join(strings.Fields(q.Question), " ")
		q.Answer = strings.TrimSpace(q.Answer)
		if strings.Trim(q.Question, " .?!") == "" || utf8.RuneCountInString(q.Question) > 160 {
			return httpx.Invalid("Write each matching question in 1 to 160 characters.")
		}
		if seen[q.Key()] {
			return httpx.Invalid("Include each matching question only once.")
		}
		seen[q.Key()] = true
		if len(q.Acceptable) > 8 || q.Acceptable == nil || q.Required && len(q.Acceptable) == 0 {
			return httpx.Invalid("List up to 8 acceptable answers. Required questions need at least one.")
		}
		if strings.ContainsRune(q.Question, 0) || profile.TooPrecise(q.Question) || !llm.SafeQuestion(q.Question) {
			return httpx.Invalid("Use a question without contact details, addresses or instructions to the agent.")
		}
		valid := func(s string) bool {
			return utf8.RuneCountInString(s) <= 120 && !profile.TooPrecise(s) && !strings.ContainsRune(s, 0)
		}
		if !valid(q.Answer) {
			return httpx.Invalid("Use up to 120 characters for your answer and leave out contact details and addresses.")
		}
		for j, o := range q.Acceptable {
			o = strings.TrimSpace(o)
			if o == "" || !valid(o) {
				return httpx.Invalid("Use 1 to 120 characters per acceptable answer without contact details or addresses.")
			}
			q.Acceptable[j] = o
		}
		q.Acceptable = unique(q.Acceptable)
	}
	return nil
}

// chunks cuts text to what the engine reads at once, with an overlap.
func chunks(s string) (out []string) {
	r := []rune(s)
	for len(r) > 0 {
		n := min(len(r), llm.MaxParseText)
		if t := strings.TrimSpace(string(r[:n])); t != "" {
			out = append(out, t)
		}
		if n == len(r) {
			break
		}
		r = r[n-100:]
	}
	return out
}

func unique(xs []string) []string {
	out := []string{}
	for _, x := range xs {
		if !slices.Contains(out, x) {
			out = append(out, x)
		}
	}
	return out
}

func (s *Service) create(ctx context.Context, r *http.Request) (any, error) {
	in, err := httpx.Decode[input](r)
	if err != nil {
		return nil, err
	}
	i := blank()
	if err := in.apply(&i); err != nil {
		return nil, err
	}
	me := auth.Profile(ctx).ID
	err = db.Tx(ctx, s.DB, func(tx pgx.Tx) error {
		i, err = s.insert(ctx, tx, me, i)
		return err
	})
	if err != nil {
		return nil, err
	}
	return httpx.Created(i), nil
}

func blank() Intention {
	return Intention{Mode: "one_to_one", Topics: []string{}, MaxDistanceKM: 25, Availability: []string{}, Recurrence: "one_time"}
}

// maxOpen keeps drafts and searches to a number a person can look through.
const maxOpen = 50

func (s *Service) insert(ctx context.Context, tx pgx.Tx, me uuid.UUID, i Intention) (Intention, error) {
	if err := s.check(ctx, &i); err != nil {
		return i, err
	}
	// The lock makes the count exact when several are created at once.
	if _, err := tx.Exec(ctx, `SELECT 1 FROM profiles WHERE id = $1 FOR NO KEY UPDATE`, me); err != nil {
		return i, err
	}
	var open int
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM intentions WHERE profile_id = $1 AND status NOT IN ('completed', 'cancelled', 'expired')`, me).Scan(&open); err != nil {
		return i, err
	}
	if open >= maxOpen {
		return i, httpx.Conflict("too_many_drafts", "You have a lot of unfinished goals. Cancel one you no longer need first.")
	}
	if i.ExpiresAt != nil && !i.ExpiresAt.After(s.Clock()) {
		return i, httpx.Invalid("Choose an end date in the future.")
	}
	i.ID = uuid.New()
	if _, err := tx.Exec(ctx, `INSERT INTO intentions (id, profile_id, created_at, updated_at, category, objective, description, mode, group_size, topics, level,
			remote_ok, max_distance_km, availability, requirements, preferences, exclusions, recurrence, autonomy, expires_at, personality_id, match_questions)
		VALUES ($1, $2, $3, $3, `+values+`)`, append([]any{i.ID, me, s.Clock()}, i.args()...)...); err != nil {
		return i, err
	}
	if err := s.stats.Track(ctx, tx, me, analytics.IntentionCreated, map[string]any{"mode": i.Mode}); err != nil {
		return i, err
	}
	if err := s.changed(ctx, tx, me, i.ID); err != nil {
		return i, err
	}
	return s.One(ctx, tx, me, i.ID)
}

const values = `$4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18::text::autonomy, $19, $20, $21`

func (i Intention) args() []any {
	return []any{i.Category, i.Objective, i.Description, i.Mode, i.GroupSize, i.Topics, i.Level, i.RemoteOK, i.MaxDistanceKM, i.Availability,
		i.Requirements, i.Preferences, i.Exclusions, i.Recurrence, i.Autonomy, i.ExpiresAt, i.PersonalityID, i.MatchQuestions}
}

// Draft stores what the agent understood as a draft. It never starts a search.
// When id is set, that draft is replaced as long as it is still a draft.
func (s *Service) Draft(ctx context.Context, tx pgx.Tx, me uuid.UUID, id *uuid.UUID, d llm.Draft) (Intention, error) {
	i := blank()
	if d.Mode != "" {
		i.Mode = d.Mode
	}
	if d.Recurrence != "" {
		i.Recurrence = d.Recurrence
	}
	if d.RemoteOK != nil {
		i.RemoteOK = *d.RemoteOK
	}
	if d.MaxDistanceKM != nil {
		i.MaxDistanceKM = *d.MaxDistanceKM
	}
	if d.Level != "" {
		i.Level = &d.Level
	}
	if d.Autonomy != "" {
		i.Autonomy = &d.Autonomy
	}
	i.Category, i.Objective, i.Description = d.Category, d.Objective, d.Description
	i.GroupSize, i.Topics, i.Availability, i.ExpiresAt = d.GroupSize, d.Topics, d.Availability, d.ExpiresAt
	i.Requirements, i.Preferences, i.Exclusions = terms(d.Requirements), terms(d.Preferences), terms(d.Exclusions)
	if id == nil {
		return s.insert(ctx, tx, me, i)
	}
	existing, err := s.lock(ctx, tx, me, *id)
	if err != nil {
		return i, err
	}
	if existing.Category == i.Category {
		i.PersonalityID, i.MatchQuestions = existing.PersonalityID, existing.MatchQuestions
	}
	if err := s.check(ctx, &i); err != nil {
		return i, err
	}
	return s.store(ctx, tx, me, *id, i, `AND status = 'draft'`)
}

func terms(in []llm.Term) []match.Term {
	out := []match.Term{}
	for _, t := range in {
		out = append(out, match.Term{Label: t.Label, Topic: t.Topic})
	}
	return out
}

// Prior turns a stored draft back into what the engine continues from.
func (i Intention) Prior() llm.Draft {
	conv := func(in []match.Term) []llm.Term {
		var out []llm.Term
		for _, t := range in {
			out = append(out, llm.Term{Label: t.Label, Topic: t.Topic})
		}
		return out
	}
	d := llm.Draft{Category: i.Category, Objective: i.Objective, Description: i.Description, Mode: i.Mode, GroupSize: i.GroupSize,
		MaxDistanceKM: &i.MaxDistanceKM, RemoteOK: &i.RemoteOK, Recurrence: i.Recurrence, ExpiresAt: i.ExpiresAt,
		Requirements: conv(i.Requirements), Preferences: conv(i.Preferences), Exclusions: conv(i.Exclusions)}
	if len(i.Topics) > 0 {
		d.Topics = i.Topics
	}
	if len(i.Availability) > 0 {
		d.Availability = i.Availability
	}
	if i.Level != nil {
		d.Level = *i.Level
	}
	if i.Autonomy != nil {
		d.Autonomy = *i.Autonomy
	}
	return d
}

func (s *Service) store(ctx context.Context, tx pgx.Tx, me, id uuid.UUID, i Intention, only string) (Intention, error) {
	tag, err := tx.Exec(ctx, `UPDATE intentions SET updated_at = $3, (category, objective, description, mode, group_size, topics, level, remote_ok,
			max_distance_km, availability, requirements, preferences, exclusions, recurrence, autonomy, expires_at, personality_id, match_questions) = (`+values+`)
		WHERE id = $1 AND profile_id = $2 `+only, append([]any{id, me, s.Clock()}, i.args()...)...)
	if err != nil {
		return i, err
	}
	if tag.RowsAffected() == 0 {
		return i, notFound
	}
	if err := resolveAnswered(ctx, tx, me, id, i.MatchQuestions); err != nil {
		return i, err
	}
	if err := s.changed(ctx, tx, me, id); err != nil {
		return i, err
	}
	return s.One(ctx, tx, me, id)
}

func (s *Service) changed(ctx context.Context, tx pgx.Tx, me, id uuid.UUID) error {
	return s.Realtime.Publish(ctx, tx, me, realtime.IntentionUpdated, realtime.Payload{"id": id})
}

func (s *Service) update(ctx context.Context, r *http.Request) (any, error) {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		return nil, err
	}
	in, err := httpx.Decode[input](r)
	if err != nil {
		return nil, err
	}
	me := auth.Profile(ctx).ID
	var out Intention
	err = db.Tx(ctx, s.DB, func(tx pgx.Tx) error {
		i, err := s.lock(ctx, tx, me, id)
		if err != nil {
			return err
		}
		if final(i.Status) {
			return httpx.Conflict("intention_ended", "This goal has ended. Create a new one instead.")
		}
		// A retired field alone must not restart a running search.
		in.LegacyPriority = nil
		if in == (input{}) {
			out = i
			return nil
		}
		before := i.Category
		if err := in.apply(&i); err != nil {
			return err
		}
		if in.ExpiresAt.value != nil && !in.ExpiresAt.value.After(s.Clock()) {
			return httpx.Invalid("Choose an end date in the future.")
		}
		if err := s.check(ctx, &i); err != nil {
			return err
		}
		if i.Status != "draft" {
			if i.Category != before {
				return httpx.Conflict("category_fixed", "The kind can't change once your agent has started. Create a new goal instead.")
			}
			if err := s.ready(ctx, tx, me, i); err != nil {
				return err
			}
		}
		// The page behind its link shows the same words.
		if i.Shared && in.Objective.set {
			if why := PublicProblem(i.Objective, i.Category); why != "" {
				return httpx.Invalid(why)
			}
			if _, err := tx.Exec(ctx, `UPDATE goal_links SET text = $2, updated_at = $3 WHERE intention_id = $1 AND off_at IS NULL`,
				id, i.Objective, s.Clock()); err != nil {
				return err
			}
		}
		if out, err = s.store(ctx, tx, me, id, i, ""); err != nil || i.Status != "active" {
			return err
		}
		// What was being checked may no longer be what they want.
		if err := s.net.StopIntention(ctx, tx, id); err != nil {
			return err
		}
		return s.net.Explore(ctx, tx, id)
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// PublicProblem says why a goal can't stand on a page that anyone with its link may open.
// It is empty for a goal that can be shared.
func PublicProblem(objective, category string) string {
	if profile.TooPrecise(objective) {
		return llm.PublicContact
	}
	return llm.GoalProblem(objective, category == "dating")
}

func (s *Service) lock(ctx context.Context, tx pgx.Tx, me, id uuid.UUID) (Intention, error) {
	if _, err := tx.Exec(ctx, `SELECT 1 FROM intentions WHERE id = $1 AND profile_id = $2 FOR NO KEY UPDATE`, id, me); err != nil {
		return Intention{}, err
	}
	return s.One(ctx, tx, me, id)
}

// Actions a member can take.
const (
	Activate = "activate"
	Pause    = "pause"
	Resume   = "resume"
	Complete = "complete"
	Cancel   = "cancel"
	expire   = "expire" // only when the end date passes
)

// transitions is every allowed change of status. Anything else is a conflict.
var transitions = map[string]map[string]string{
	"draft":       {Activate: "active", Cancel: "cancelled"},
	"active":      {Pause: "paused", Complete: "completed", Cancel: "cancelled", expire: "expired"},
	"paused":      {Resume: "active", Complete: "completed", Cancel: "cancelled", expire: "expired"},
	"needs_input": {Resume: "active", Pause: "paused", Complete: "completed", Cancel: "cancelled", expire: "expired"},
	"completed":   {},
	"cancelled":   {},
	"expired":     {},
}

func final(status string) bool { return len(transitions[status]) == 0 }

func (s *Service) act(ctx context.Context, r *http.Request) (any, error) {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		return nil, err
	}
	action := r.PathValue("action")
	if !slices.Contains([]string{Activate, Pause, Resume, Complete, Cancel}, action) {
		return nil, httpx.NotFound("There is no such action.")
	}
	var out Intention
	err = db.Tx(ctx, s.DB, func(tx pgx.Tx) error {
		out, err = s.Change(ctx, tx, auth.Profile(ctx).ID, id, action)
		return err
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// needsDetail lists categories where nobody could be suggested without a subject.
var needsDetail = map[string]bool{"sports": true, "learning": true, "travel": true, "shared_activities": true, "general": true}

// ready reports why an intention cannot be searched for, or nil.
func (s *Service) ready(ctx context.Context, q db.Querier, me uuid.UUID, i Intention) error {
	if needsDetail[i.Category] && len(i.Topics)+len(i.Requirements)+len(i.Preferences) == 0 && i.Description == "" {
		return httpx.Conflict("details_needed", "Add at least one topic or detail, so your agent knows who to look for.")
	}
	var verified, excluded bool
	if err := q.QueryRow(ctx, `SELECT p.email_verified_at IS NOT NULL,
			$2 = ANY (COALESCE(c.excluded_categories, '{}'))
		FROM profiles p LEFT JOIN discovery_controls c ON c.profile_id = p.id WHERE p.id = $1`, me, i.Category).Scan(&verified, &excluded); err != nil {
		return err
	}
	if i.Category == "dating" && !verified {
		return httpx.Error{Status: http.StatusForbidden, Code: "email_verification_required",
			Message: "Verify your email before you start this search."}
	}
	if excluded {
		return httpx.Conflict("category_excluded", "You told your agent to leave this kind out. Allow it in your discovery controls first.")
	}
	return nil
}

// Change moves an intention along and does everything that follows from it.
func (s *Service) Change(ctx context.Context, tx pgx.Tx, me, id uuid.UUID, action string) (Intention, error) {
	i, err := s.lock(ctx, tx, me, id)
	if err != nil {
		return i, err
	}
	to, ok := transitions[i.Status][action]
	if !ok {
		return i, httpx.Conflict("invalid_transition", conflictText(i.Status, action))
	}
	now := s.Clock()
	if action == Activate {
		if err := checkSelections(i.MatchQuestions, nil); err != nil {
			return i, err
		}
	}
	if to == "active" {
		if i.ExpiresAt != nil && !i.ExpiresAt.After(now) {
			return i, httpx.Conflict("end_date_passed", "The end date has passed. Choose a later one first.")
		}
		if err := s.ready(ctx, tx, me, i); err != nil {
			return i, err
		}
		// Counted while the member's other activations wait, so the last place
		// goes to one of them.
		if err := s.plans.Consume(ctx, tx, me, entitlement.Intention, id.String()); err != nil {
			return i, err
		}
	}
	if _, err := tx.Exec(ctx, `UPDATE intentions SET status = $2::text::intention_status, status_reason = NULL, updated_at = $3,
		activated_at = CASE WHEN $2 = 'active' THEN $3 ELSE activated_at END WHERE id = $1`, id, to, now); err != nil {
		return i, err
	}
	refs, dedupe := world.Refs{Intention: &id}, "intention/"+id.String()+"/"+to+"/"+now.Format(time.RFC3339Nano)
	district := "home"
	if to == "active" {
		district = s.cat.Destination(i.Category, i.Objective)
	}
	var event, stat string
	var text string
	switch action {
	case Activate:
		event, text, stat = world.IntentionActivated, "Started: “"+i.Objective+"”.", analytics.IntentionActivated
	case Resume:
		event, text = world.Resumed, "Looking again: “"+i.Objective+"”."
	case Pause:
		event, text, stat = world.Paused, "Paused: “"+i.Objective+"”.", analytics.IntentionPaused
	case Complete:
		event, text, stat = world.ReturnedHome, "Finished: “"+i.Objective+"”.", analytics.IntentionCompleted
	case Cancel:
		event, text = world.ReturnedHome, "Stopped looking: “"+i.Objective+"”."
	case expire:
		event, text = world.ReturnedHome, "Its time is up: “"+i.Objective+"”."
	}
	if i.Status != "draft" || to == "active" {
		if err := world.Record(ctx, tx, me, world.Event{Kind: event, District: district, Refs: refs, Text: text, Dedupe: dedupe}); err != nil {
			return i, err
		}
	}
	if stat != "" {
		var props map[string]any
		if action == Activate {
			props = map[string]any{"mode": i.Mode, "recurrence": i.Recurrence}
		}
		if err := s.stats.Track(ctx, tx, me, stat, props); err != nil {
			return i, err
		}
	}
	switch {
	case to == "active":
		err = s.net.Explore(ctx, tx, id)
	case final(to):
		err = s.net.StopIntention(ctx, tx, id)
	}
	if err != nil {
		return i, err
	}
	if err := s.changed(ctx, tx, me, id); err != nil {
		return i, err
	}
	return s.One(ctx, tx, me, id)
}

func conflictText(status, action string) string {
	switch {
	case final(status):
		return "This goal has ended. Create a new one instead."
	case status == "draft":
		return "This is still a draft. Start it first."
	case status == "active" && (action == Activate || action == Resume):
		return "Your agent is already looking for this."
	case action == Activate:
		return "This was started before. Resume it instead."
	}
	return "This goal is already paused."
}

func (s *Service) expire(ctx context.Context) error {
	rows, err := s.DB.Query(ctx, `SELECT id, profile_id FROM intentions WHERE status IN ('active', 'paused', 'needs_input') AND expires_at <= $1
		ORDER BY expires_at LIMIT 500`, s.Clock())
	if err != nil {
		return err
	}
	type due struct{ ID, Profile uuid.UUID }
	list, err := pgx.CollectRows(rows, pgx.RowToStructByPos[due])
	if err != nil {
		return err
	}
	for _, x := range list {
		if err := db.Tx(ctx, s.DB, func(tx pgx.Tx) error {
			i, err := s.lock(ctx, tx, x.Profile, x.ID)
			if err != nil || final(i.Status) || i.ExpiresAt == nil || i.ExpiresAt.After(s.Clock()) {
				return err // ended or extended a moment ago
			}
			_, err = s.Change(ctx, tx, x.Profile, x.ID, expire)
			return err
		}); err != nil {
			return err
		}
	}
	return nil
}
