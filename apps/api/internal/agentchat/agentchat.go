// Package agentchat is the private conversation between a member and their own
// agent. The language engine proposes; this package decides what is allowed,
// performs it, and says plainly when it did not happen. A search never starts from
// a message: it takes a tap on the draft.
package agentchat

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"alter/internal/analytics"
	"alter/internal/entitlement"
	"alter/internal/intention"
	"alter/internal/llm"
	"alter/internal/memory"
	"alter/internal/plan"
	"alter/internal/platform"
	"alter/internal/platform/auth"
	"alter/internal/platform/db"
	"alter/internal/platform/httpx"
	"alter/internal/platform/realtime"
	"alter/internal/profile"
)

// What this package needs from others.
type (
	Memories interface {
		Remember(ctx context.Context, tx pgx.Tx, profile uuid.UUID, f memory.NewFact) (uuid.UUID, error)
		Forget(ctx context.Context, tx pgx.Tx, profile uuid.UUID, key string) error
	}
	Intentions interface {
		All(ctx context.Context, q db.Querier, me uuid.UUID) ([]intention.Intention, error)
		Draft(ctx context.Context, tx pgx.Tx, me uuid.UUID, id *uuid.UUID, d llm.Draft) (intention.Intention, error)
		Change(ctx context.Context, tx pgx.Tx, me, id uuid.UUID, action string) (intention.Intention, error)
		Controls(ctx context.Context, q db.Querier, me uuid.UUID) (intention.Controls, error)
		SetControls(ctx context.Context, tx pgx.Tx, me uuid.UUID, c intention.Controls) (intention.Controls, error)
	}
	Discoveries interface {
		Question(ctx context.Context, tx pgx.Tx, me, id uuid.UUID, text string) error
	}
	Reminders interface {
		Remind(ctx context.Context, tx pgx.Tx, profile uuid.UUID, connection *uuid.UUID, body string, due time.Time) (plan.Reminder, error)
	}
	Plans interface {
		Consume(ctx context.Context, tx pgx.Tx, profile uuid.UUID, kind, ref string) error
		Allowance(ctx context.Context, q db.Querier, profile uuid.UUID, kind string) (entitlement.Allowance, error)
	}
	Tracker interface {
		Track(ctx context.Context, tx pgx.Tx, profile uuid.UUID, name string, props map[string]any) error
	}
	World interface {
		Whereabouts(ctx context.Context) (string, error)
		MeetingRecaps(ctx context.Context, q db.Querier, times []time.Time) ([]string, error)
		ConversationForRecap(ctx context.Context, q db.Querier, name string, today bool, at time.Time) (uuid.UUID, bool, error)
		ConversationRecaps(ctx context.Context, q db.Querier, ids []uuid.UUID, times []time.Time) ([]string, error)
	}
)

type Service struct {
	platform.Deps
	engine llm.Engine
	mem    Memories
	wants  Intentions
	found  Discoveries
	remind Reminders
	plans  Plans
	stats  Tracker
	world  World
}

func New(d platform.Deps, engine llm.Engine, mem Memories, wants Intentions, found Discoveries, remind Reminders, plans Plans, stats Tracker, world World) *Service {
	return &Service{d, engine, mem, wants, found, remind, plans, stats, world}
}

func (s *Service) Routes(r httpx.Router) {
	r.Handle("GET /v1/agent/messages", httpx.Handle(s.list))
	r.Handle("POST /v1/agent/messages", httpx.Limit(httpx.Rate{Count: 20, Per: time.Minute}, httpx.Handle(profile.Named(s.send))))
	r.Handle("DELETE /v1/agent/messages", httpx.Handle(s.clear))
}

// Card is something the message is about, shown inline.
type Card struct {
	Type string    `json:"type"`
	ID   uuid.UUID `json:"id"`
}

// Message is the contract's AgentMessage.
type Message struct {
	ID          uuid.UUID    `json:"id"`
	Role        string       `json:"role"`
	Body        string       `json:"body"`
	Remember    bool         `json:"remember"`
	Suggestions []llm.Choice `json:"suggestions"`
	Card        *Card        `json:"card"`
	CreatedAt   time.Time    `json:"created_at"`

	notebook bool
	draft    *llm.Draft
	recap    bool
	excerpt  *uuid.UUID
}

// stored is the card column. A draft too thin to be an intention yet waits here
// for the next answer and never reaches the client.
type stored struct {
	Notebook bool       `json:"notebook,omitempty"`
	Recap    bool       `json:"recap,omitempty"`
	Excerpt  *uuid.UUID `json:"excerpt,omitempty"`
	Type     string     `json:"type,omitempty"`
	ID       *uuid.UUID `json:"id,omitempty"`
	Draft    *llm.Draft `json:"draft,omitempty"`
}

const columns = `SELECT id, role, body, remember, suggestions, card, created_at FROM agent_messages `

func scan(row pgx.CollectableRow) (Message, error) {
	var m Message
	var chips, card []byte
	if err := row.Scan(&m.ID, &m.Role, &m.Body, &m.Remember, &chips, &card, &m.CreatedAt); err != nil {
		return m, err
	}
	if err := json.Unmarshal(chips, &m.Suggestions); err != nil {
		return m, err
	}
	if m.Suggestions == nil {
		m.Suggestions = []llm.Choice{}
	}
	if card == nil {
		return m, nil
	}
	var c stored
	if err := json.Unmarshal(card, &c); err != nil {
		return m, err
	}
	m.draft, m.recap, m.excerpt = c.Draft, c.Recap, c.Excerpt
	m.notebook = c.Notebook || c.Type == "memory"
	if c.Type != "" && c.ID != nil {
		m.Card = &Card{c.Type, *c.ID}
	}
	return m, nil
}

// Resolve visible meetings on read so a block also removes the name from
// previous replies. The private transcript stores only the generic fallback.
func (s *Service) resolveRecaps(ctx context.Context, q db.Querier, messages []Message) error {
	var times, excerptTimes []time.Time
	var ids []uuid.UUID
	for _, m := range messages {
		if m.excerpt != nil {
			ids = append(ids, *m.excerpt)
			excerptTimes = append(excerptTimes, m.CreatedAt)
		}
		if m.recap {
			times = append(times, m.CreatedAt)
		}
	}
	if len(ids) > 0 {
		excerpts, err := s.world.ConversationRecaps(ctx, q, ids, excerptTimes)
		if err != nil {
			return err
		}
		for i := range messages {
			if messages[i].excerpt != nil {
				messages[i].Body, excerpts = excerpts[0], excerpts[1:]
			}
		}
	}
	if len(times) == 0 {
		return nil
	}
	replies, err := s.world.MeetingRecaps(ctx, q, times)
	if err != nil {
		return err
	}
	for i := range messages {
		if messages[i].recap {
			messages[i].Body, replies = replies[0], replies[1:]
		}
	}
	return nil
}

type cursor struct {
	At time.Time
	ID uuid.UUID
}

func (s *Service) list(ctx context.Context, r *http.Request) (any, error) {
	me := auth.Profile(ctx).ID
	var after cursor
	limit, more, err := httpx.Page(r, &after)
	if err != nil {
		return nil, err
	}
	rows, err := s.DB.Query(ctx, columns+`WHERE profile_id = $1 AND (NOT $2 OR (created_at, id) < ($3, $4))
		ORDER BY created_at DESC, id DESC LIMIT $5`, me, more, after.At, after.ID, limit+1)
	if err != nil {
		return nil, err
	}
	all, err := pgx.CollectRows(rows, scan)
	if err != nil {
		return nil, err
	}
	if err := s.resolveRecaps(ctx, s.DB, all); err != nil {
		return nil, err
	}
	usage, err := s.plans.Allowance(ctx, s.DB, me, entitlement.AgentMessage)
	return struct {
		httpx.List[Message]
		Usage entitlement.Allowance `json:"usage"`
	}{httpx.Paginate(all, limit, func(m Message) any { return cursor{m.CreatedAt, m.ID} }), usage}, err
}

// clear erases the conversation. Memories and intentions have their own screens.
func (s *Service) clear(ctx context.Context, _ *http.Request) (any, error) {
	_, err := s.DB.Exec(ctx, `DELETE FROM agent_messages WHERE profile_id = $1`, auth.Profile(ctx).ID)
	return nil, err
}

type sent struct {
	Message Message               `json:"message"`
	Reply   Message               `json:"reply"`
	Usage   entitlement.Allowance `json:"usage"`
}

type request struct {
	ClientID uuid.UUID `json:"client_id"`
	Body     string    `json:"body"`
	Remember *bool     `json:"remember"`
	About    *struct {
		Kind string    `json:"kind"`
		ID   uuid.UUID `json:"id"`
	} `json:"about"`
}

// offRecord finds the same wish typed instead of tapped.
var offRecord = regexp.MustCompile(`(?i)\b(?:don['’]?t|do not) (?:remember|save|store|keep|write down) (?:this|that|it|any of (?:this|that))\b|\boff the record\b|\bjust between us\b`)

// Answer only standalone check-ins. "What are you doing with my data?" and
// requests to find someone should still go through the normal conversation.
var checkIn = regexp.MustCompile(`(?i)^(?:hey[ ,]+)?(?:where (?:on the (?:island|map) )?are you(?: and what are you doing)?|what are you (?:doing|up to))(?: on the (?:island|map))?(?: (?:right )?now| at the moment)?$`)

var meetingQuestion = regexp.MustCompile(`(?i)^(?:hey[ ,]+)?(?:who(?: did you| have you|['’]ve you) (?:meet|met|talk(?:ed)? to|chat(?:ted)? with|run into)|(?:did you|have you) (?:meet|met|talk(?:ed)? to|chat(?:ted)? with|run into) anyone(?: new)?)(?: on the island)?(?: today| so far today)?$`)

// Use exact, parameterized agent names. A name is never a SQL pattern
// or a prompt. A request outside these forms belongs to normal chat.
var conversationQuestion = regexp.MustCompile(`(?i)^(?:hey[ ,]+)?what (?:did you|have you|were you)(?: and (.{1,24}?))? (?:talk(?:ed|ing)? about|chat(?:ted|ting)? about|discuss(?:ed|ing)?)(?: with (.{1,24}?))?(?: (today|so far today))?$`)

func (s *Service) send(ctx context.Context, r *http.Request) (any, error) {
	in, err := httpx.Decode[request](r)
	if err != nil {
		return nil, err
	}
	in.Body = strings.TrimSpace(in.Body)
	if n := utf8.RuneCountInString(in.Body); n == 0 || n > llm.MaxText {
		return nil, httpx.Invalid("Write a message of up to 2,000 characters.")
	}
	if in.ClientID == uuid.Nil {
		return nil, httpx.Invalid("client_id is required, so a retry is not sent twice.")
	}
	if in.About != nil && !slices.Contains([]string{"discovery", "connection", "intention"}, in.About.Kind) {
		return nil, httpx.Invalid("about.kind must be discovery, connection or intention.")
	}
	me := auth.Profile(ctx).ID
	if out, found, err := s.earlier(ctx, s.DB, me, in.ClientID); err != nil || found {
		return out, err
	}
	// Refuse before any words are written, and undo the count until the reply exists.
	errUndo := errors.New("undo")
	if err := db.Tx(ctx, s.DB, func(tx pgx.Tx) error {
		if err := s.plans.Consume(ctx, tx, me, entitlement.AgentMessage, in.ClientID.String()); err != nil {
			return err
		}
		return errUndo
	}); !errors.Is(err, errUndo) {
		return nil, err
	}

	keep := (in.Remember == nil || *in.Remember) && !offRecord.MatchString(in.Body)
	var input llm.ConverseInput
	var draft *openDraft
	var res llm.ConverseResult
	question := strings.Trim(offRecord.ReplaceAllString(in.Body, ""), " \n\t.,?!")
	question = strings.Join(strings.Fields(question), " ")
	recap := meetingQuestion.MatchString(question)
	excerpt := conversationQuestion.FindStringSubmatch(question)
	switch {
	case excerpt != nil:
		keep = false
		res.Reply = "I don’t have a conversation I can share for that."
	case recap:
		keep = false
		res.Reply = "You can see my island chats in Discoveries."
	case checkIn.MatchString(question):
		// The place changes as the agent walks. Keep this exchange in the
		// private transcript but out of later model context and memory.
		keep = false
		res.Reply, err = s.world.Whereabouts(ctx)
	default:
		input, draft, err = s.context(ctx, me, in, keep)
		if err != nil {
			return nil, err
		}
		res, err = s.engine.Converse(ctx, input)
	}
	if errors.Is(err, llm.ErrInput) {
		return nil, httpx.Invalid("Write a message in words.")
	}
	if err != nil {
		return nil, err
	}

	var out sent
	err = db.Tx(ctx, s.DB, func(tx pgx.Tx) error {
		now := s.Clock()
		human := uuid.New()
		tag, err := tx.Exec(ctx, `INSERT INTO agent_messages (id, profile_id, role, body, client_id, remember, created_at)
			VALUES ($1, $2, 'human', $3, $4, $5, $6) ON CONFLICT (profile_id, client_id) DO NOTHING`, human, me, in.Body, in.ClientID, keep, now)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			out, _, err = s.earlier(ctx, tx, me, in.ClientID) // the same message arrived twice
			return err
		}
		if err := s.plans.Consume(ctx, tx, me, entitlement.AgentMessage, in.ClientID.String()); err != nil {
			return err
		}
		a := &apply{Service: s, tx: tx, me: me, message: human, keep: keep, input: input, draft: draft,
			reply: res.Reply, chips: res.Suggestions}
		for _, p := range res.Proposals {
			if err := a.perform(ctx, p); err != nil {
				return err
			}
		}
		if a.chips == nil {
			a.chips = []llm.Choice{}
		}
		var about *uuid.UUID
		if a.card.Type == "intention_draft" || a.card.Type == "intention" {
			about = a.card.ID
		}
		var card *stored
		if excerpt != nil {
			name := strings.TrimSpace(excerpt[1] + excerpt[2])
			conversation, ambiguous, err := s.world.ConversationForRecap(ctx, tx, name, excerpt[3] != "", now)
			if err != nil {
				return err
			}
			if ambiguous {
				a.reply = "I’ve met more than one agent with that name. You can pick the conversation in Discoveries under Agent chats."
			} else if conversation != uuid.Nil {
				a.card.Excerpt = &conversation
				a.reply = "You can read this conversation in Discoveries under Agent chats."
			}
		} else if recap {
			a.card.Recap = true
		}
		// Notebook exchanges must not outlive access to the facts they
		// contain in the model's recent-message window. The private
		// transcript itself is still available to the member.
		a.card.Notebook = llm.NotebookQuestion(in.Body) || slices.ContainsFunc(res.Proposals, func(p llm.Proposal) bool {
			return p.Kind == llm.ProposeRemember || p.Kind == llm.ProposeCorrectMemory || p.Kind == llm.ProposeForgetMemory
		})
		if a.card != (stored{}) {
			card = &a.card
		}
		id := uuid.NewSHA1(human, []byte("reply"))
		if _, err := tx.Exec(ctx, `INSERT INTO agent_messages (id, profile_id, role, body, remember, intention_id, suggestions, card, created_at)
			VALUES ($1, $2, 'agent', $3, $4, $5, $6, $7, $8)`, id, me, a.reply, keep, about, a.chips, card, now.Add(time.Microsecond)); err != nil {
			return err
		}
		if err := s.stats.Track(ctx, tx, me, analytics.AgentMessageSent, nil); err != nil {
			return err
		}
		if err := s.Realtime.Publish(ctx, tx, me, realtime.AgentMessage, realtime.Payload{"id": id}); err != nil {
			return err
		}
		out, _, err = s.earlier(ctx, tx, me, in.ClientID)
		return err
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// earlier returns the pair a client id already produced.
func (s *Service) earlier(ctx context.Context, q db.Querier, me, client uuid.UUID) (sent, bool, error) {
	var out sent
	one := func(where string, arg uuid.UUID) (Message, error) {
		rows, err := q.Query(ctx, columns+`WHERE profile_id = $1 AND `+where, me, arg)
		if err != nil {
			return Message{}, err
		}
		return pgx.CollectExactlyOneRow(rows, scan)
	}
	var err error
	if out.Message, err = one(`client_id = $2`, client); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return out, false, nil
		}
		return out, false, err
	}
	if out.Reply, err = one(`id = $2`, uuid.NewSHA1(out.Message.ID, []byte("reply"))); err != nil {
		return out, false, err
	}
	if out.Reply.recap || out.Reply.excerpt != nil {
		reply := []Message{out.Reply}
		if err := s.resolveRecaps(ctx, q, reply); err != nil {
			return out, false, err
		}
		out.Reply = reply[0]
	}
	out.Usage, err = s.plans.Allowance(ctx, q, me, entitlement.AgentMessage)
	return out, true, err
}

const (
	windowSize = 12 // earlier messages the agent reads
	relevant   = 12 // memories sent to a model
	draftLife  = time.Hour
)

// openDraft is the unfinished request the conversation is about.
type openDraft struct {
	id *uuid.UUID // nil while it is too thin to be stored as an intention
}

// context gathers what the agent may read to answer: only this member's own
// data, without restricted memories or anything said off the record.
func (s *Service) context(ctx context.Context, me uuid.UUID, in request, keep bool) (llm.ConverseInput, *openDraft, error) {
	out := llm.ConverseInput{ProfileID: me.String(), Message: in.Body, NoRemember: !keep, Now: s.Clock()}
	fail := func(err error) (llm.ConverseInput, *openDraft, error) { return out, nil, err }
	err := s.DB.QueryRow(ctx, `SELECT name, personality_id, paused_at IS NOT NULL FROM agents WHERE profile_id = $1`, me).
		Scan(&out.Persona.AgentName, &out.Persona.PersonalityID, &out.Paused)
	if errors.Is(err, pgx.ErrNoRows) {
		return fail(httpx.Conflict("agent_required", "Create your agent first."))
	}
	if err != nil {
		return fail(err)
	}
	if out.Member, err = intention.Context(ctx, s.DB, me); err != nil {
		return fail(err)
	}
	if in.About != nil {
		out.About = &llm.Reference{Kind: in.About.Kind, ID: in.About.ID.String()}
	}

	rows, err := s.DB.Query(ctx, columns+`WHERE profile_id = $1 ORDER BY created_at DESC, id DESC LIMIT $2`, me, windowSize)
	if err != nil {
		return fail(err)
	}
	window, err := pgx.CollectRows(rows, scan)
	if err != nil {
		return fail(err)
	}
	// Never interpret "yes" or "no" against a stale question across an
	// off-record turn or a superseded memory. Read those facts exclusively
	// from the current notebook below.
	for i, m := range window {
		if !m.Remember || m.notebook {
			window = window[:i]
			break
		}
	}
	for _, m := range slices.Backward(window) {
		out.Window = append(out.Window, llm.Turn{Role: m.Role, Body: m.Body})
	}

	rows, err = s.DB.Query(ctx, `SELECT id::text, category, body, certainty FROM memories WHERE profile_id = $1 AND visibility <> 'restricted'
		AND category <> 'feedback' ORDER BY updated_at DESC, id LIMIT 500`, me)
	if err != nil {
		return fail(err)
	}
	if out.Memories, err = pgx.CollectRows(rows, pgx.RowToStructByPos[llm.Memory]); err != nil {
		return fail(err)
	}
	if s.engine.Name() != "rules" && !llm.NotebookQuestion(in.Body) {
		out.Memories = mostRelevant(out.Memories, llm.MemoryQuery(out)) // the rest stays here
	}

	wants, err := s.wants.All(ctx, s.DB, me)
	if err != nil {
		return fail(err)
	}
	var draft *openDraft
	open := func(i intention.Intention) {
		prior := i.Prior()
		out.OpenDraft, draft = &prior, &openDraft{&i.ID}
	}
	for _, i := range wants {
		if i.Status == "draft" {
			if in.About != nil && in.About.Kind == "intention" && in.About.ID == i.ID {
				open(i)
			}
			continue
		}
		if i.Status == "cancelled" || i.Status == "expired" || i.Status == "completed" {
			continue
		}
		out.Intentions = append(out.Intentions, llm.IntentionSummary{ID: i.ID.String(), Category: i.Category, Objective: i.Objective, Status: i.Status,
			Considered: i.Progress.Considered, Investigating: i.Progress.Investigating, Discoveries: i.Progress.Discoveries, Note: i.Progress.Note})
	}
	// Otherwise the draft the agent last asked about, if it is still open. Any number
	// of notes or reminders in between does not close it.
	if draft == nil {
		rows, err := s.DB.Query(ctx, columns+`WHERE profile_id = $1 AND remember AND role = 'agent' AND created_at > $2
			AND (card ? 'draft' OR card->>'type' = 'intention_draft') ORDER BY created_at DESC, id DESC LIMIT 1`, me, s.Clock().Add(-draftLife))
		if err != nil {
			return fail(err)
		}
		last, err := pgx.CollectExactlyOneRow(rows, scan)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return fail(err)
		}
		if last.draft != nil {
			out.OpenDraft, draft = last.draft, &openDraft{}
		} else if last.Card != nil {
			for _, x := range wants {
				if x.ID == last.Card.ID && x.Status == "draft" {
					open(x)
				}
			}
		}
	}

	rows, err = s.DB.Query(ctx, `SELECT d.id::text, p.first_name, v.category, d.status FROM discoveries d
		JOIN profiles p ON p.id = d.other_id JOIN investigations v ON v.id = d.investigation_id
		WHERE d.profile_id = $1 AND d.status NOT IN ('passed', 'closed') AND p.deleted_at IS NULL AND p.suspended_at IS NULL AND NOT is_blocked($1, p.id)
		ORDER BY d.created_at DESC, d.id LIMIT 30`, me)
	if err != nil {
		return fail(err)
	}
	out.Discoveries, err = pgx.CollectRows(rows, pgx.RowToStructByPos[llm.DiscoverySummary])
	return out, draft, err
}

// Rank by the number of overlapping words, using recency to break ties.
// Common sentence starters must not crowd out a short subject like "tea".
func mostRelevant(all []llm.Memory, text string) []llm.Memory {
	words := func(s string) map[string]bool {
		out := map[string]bool{}
		for _, w := range strings.FieldsFunc(strings.ToLower(s), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) }) {
			switch w {
			case "are", "and", "the", "has", "was", "this", "that", "you", "your", "like", "likes", "enjoy", "enjoys", "love", "loves", "doesn", "don", "not", "prefer", "prefers", "now", "about", "with", "what", "can", "how", "for", "actually":
				continue
			}
			if len(w) >= 3 {
				out[strings.TrimSuffix(w, "s")] = true
			}
		}
		return out
	}
	want := words(text)
	type hit struct {
		n    int
		fact llm.Memory
	}
	var matches []hit
	for _, m := range all {
		n := 0
		for w := range words(m.Body + " " + m.Category) {
			if want[w] {
				n++
			}
		}
		if n > 0 {
			matches = append(matches, hit{n, m})
		}
	}
	slices.SortStableFunc(matches, func(a, b hit) int { return b.n - a.n })
	var out []llm.Memory
	for _, m := range matches[:min(relevant, len(matches))] {
		out = append(out, m.fact)
	}
	return out
}
