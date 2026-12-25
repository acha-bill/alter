package network

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"alter/internal/analytics"
	"alter/internal/chat"
	"alter/internal/entitlement"
	"alter/internal/llm"
	"alter/internal/match"
	"alter/internal/memory"
	"alter/internal/notify"
	"alter/internal/platform/db"
	"alter/internal/platform/httpx"
	"alter/internal/platform/realtime"
	"alter/internal/world"
)

type investigation struct {
	ID                uuid.UUID
	Kind, Category    string
	Seeker, Candidate uuid.UUID
	SeekerWant, Other *uuid.UUID
	State             string
}

func (v investigation) other(of uuid.UUID) uuid.UUID {
	if of == v.Seeker {
		return v.Candidate
	}
	return v.Seeker
}

const investigationColumns = `SELECT id, kind, category, seeker_id, candidate_id, seeker_intention_id, candidate_intention_id, state FROM investigations WHERE id = $1`

func readInvestigation(ctx context.Context, q db.Querier, sql string, id uuid.UUID) (investigation, error) {
	rows, err := q.Query(ctx, sql, id)
	if err != nil {
		return investigation{}, err
	}
	return pgx.CollectExactlyOneRow(rows, pgx.RowToStructByPos[investigation])
}

// lockInvestigation takes the locks every change to a pair takes, in one order:
// contact, then the investigation.
func lockInvestigation(ctx context.Context, tx pgx.Tx, id uuid.UUID) (investigation, error) {
	v, err := readInvestigation(ctx, tx, investigationColumns, id)
	if err != nil {
		return v, err
	}
	if err := chat.LockContact(ctx, tx, v.Seeker, v.Candidate); err != nil {
		return v, err
	}
	return readInvestigation(ctx, tx, investigationColumns+` FOR UPDATE`, id)
}

type permission int

const (
	proceed permission = iota
	hold               // somebody paused: nothing moves until they resume
	stopNow            // the reason to talk is gone
)

// allowed rechecks everything that may have changed since the last step.
func (s *Service) allowed(ctx context.Context, q db.Querier, v investigation) (permission, error) {
	var gone, blocked, paused, wantsPaused, wantsOver bool
	err := q.QueryRow(ctx, `
		SELECT bool_or(p.suspended_at IS NOT NULL OR p.deleted_at IS NOT NULL OR a.id IS NULL
		         OR ($3 = 'dating' AND p.email_verified_at IS NULL)
		         OR ($4 IN ('open', 'waiting_approval') AND NOT p.discoverable AND p.id = $2)),
		       is_blocked($1, $2), COALESCE(bool_or(a.paused_at IS NOT NULL), false)
		FROM profiles p LEFT JOIN agents a ON a.profile_id = p.id WHERE p.id IN ($1, $2)`,
		v.Seeker, v.Candidate, v.Category, v.State).Scan(&gone, &blocked, &paused)
	if err != nil {
		return stopNow, err
	}
	if v.Category == "dating" && (v.SeekerWant == nil || v.Other == nil) {
		return stopNow, nil
	}
	if v.State != "ready" {
		// Once people have been shown each other, finishing a search does not
		// take the introduction away.
		if err := q.QueryRow(ctx, `SELECT COALESCE(bool_or(status = 'paused'), false),
				COALESCE(bool_or(status NOT IN ('active', 'paused') OR expires_at <= $3), false) OR ($4 = 'intentional' AND $1::uuid IS NULL)
			FROM intentions WHERE id IN ($1, $2)`, v.SeekerWant, v.Other, s.Clock(), v.Kind).Scan(&wantsPaused, &wantsOver); err != nil {
			return stopNow, err
		}
	}
	switch {
	case gone, blocked, wantsOver:
		return stopNow, nil
	case paused, wantsPaused:
		return hold, nil
	}
	return proceed, nil
}

// Advance moves an investigation as far as it can go now. Repeating it changes
// nothing: messages, requests, discoveries and notices all have fixed identities.
func (s *Service) Advance(ctx context.Context, id uuid.UUID) error {
	hints, err := s.readAnswers(ctx, id)
	if err != nil {
		return err
	}
	var p *presentation
	var current investigation
	err = db.Tx(ctx, s.DB, func(tx pgx.Tx) error {
		p = nil
		v, err := lockInvestigation(ctx, tx, id)
		if missing(err) {
			return nil
		}
		if err != nil || v.State == "closed" || v.State == "rejected" {
			return err
		}
		may, err := s.allowed(ctx, tx, v)
		if err != nil || may == hold {
			return err
		}
		if may == stopNow {
			return s.stop(ctx, tx, v)
		}
		if v.State == "ready" {
			_, err := s.settle(ctx, tx, v, hints)
			if err == nil {
				err = s.touch(ctx, tx, v.ID, v.State)
			}
			return err
		}
		current = v
		p, err = s.talk(ctx, tx, v)
		return err
	})
	if err != nil || p == nil {
		return err
	}
	// Wording may call a model, so it happens with no transaction open.
	composer := s.engine
	if p.island {
		composer = s.rules
	}
	for i := range p.cards {
		// The first request may still be running when either member pauses.
		// Check again before asking the provider for the other side's card.
		if i > 0 && !p.island {
			if may, err := s.allowed(ctx, s.DB, current); err != nil || may != proceed {
				return err
			}
		}
		if p.cards[i].text, err = composer.ComposeDiscovery(ctx, p.cards[i].input); err != nil {
			return err
		}
	}
	return s.present(ctx, id, p)
}

func (s *Service) touch(ctx context.Context, tx pgx.Tx, id uuid.UUID, state string) error {
	_, err := tx.Exec(ctx, `UPDATE investigations SET state = $2, updated_at = $3 WHERE id = $1`, id, state, s.Clock())
	return err
}

// stop ends work nobody should continue. A pair that was never shown to anyone
// may be considered again later.
func (s *Service) stop(ctx context.Context, tx pgx.Tx, v investigation) error {
	reason := match.NotGoingAhead
	if v.State != "ready" {
		reason = match.Stopped
	}
	if err := closeInvestigation(ctx, tx, v.ID, reason); err != nil || v.State == "ready" {
		return err
	}
	return s.home(ctx, tx, v)
}

func (s *Service) home(ctx context.Context, tx pgx.Tx, v investigation) error {
	return world.Record(ctx, tx, v.Seeker, world.Event{Kind: world.ReturnedHome, District: "home",
		Refs: world.Refs{Intention: v.SeekerWant, Investigation: &v.ID}, Text: "That one isn't going ahead.", Dedupe: "investigation/" + v.ID.String() + "/home"})
}

// line is one message between two agents.
type line struct {
	from      uuid.UUID
	kind      string // statement, question, answer or declined
	certainty string
	body      string
	facts     []uuid.UUID
}

func (s *Service) say(ctx context.Context, tx pgx.Tx, investigation, id uuid.UUID, l line) (bool, error) {
	if l.certainty == "" {
		l.certainty = "confirmed"
	}
	if l.facts == nil {
		l.facts = []uuid.UUID{}
	}
	// clock_timestamp ordering would tie within a transaction, so each message is
	// at least a microsecond after the one before it.
	tag, err := tx.Exec(ctx, `INSERT INTO investigation_messages (id, investigation_id, sender_id, kind, certainty, body, memory_ids, created_at)
		SELECT $1, $2, $3, $4, $5, $6, $7, GREATEST($8::timestamptz, COALESCE(max(created_at) + interval '1 microsecond', $8::timestamptz))
		FROM investigation_messages WHERE investigation_id = $2
		ON CONFLICT (id) DO NOTHING`, id, investigation, l.from, l.kind, l.certainty, l.body, l.facts, s.Clock())
	return err == nil && tag.RowsAffected() == 1, err
}

func messageID(parent uuid.UUID, name string) uuid.UUID { return uuid.NewSHA1(parent, []byte(name)) }

// private spots conditions a member would not want read out to a stranger. They
// stay an open question on the member's own card.
var private = regexp.MustCompile(`(?i)\b(?:hiv|diagnos\w*|depress\w*|anxiety|autis\w*|adhd|illness|disab\w*|therapy|medication|pregnan\w*|divorc\w*|abus\w*|addict\w*|sober|religio\w*|christian|muslim|jewish|hindu|sikh|buddhist|atheist|gay|lesbian|bisexual|trans\w*|queer|lgbt\w*|visa|refugee|asylum|debt|income|salary|bankrupt\w*)\b`)

// talk runs the exchange between the two agents. It returns what to present once
// nothing is waiting, and nil otherwise.
func (s *Service) talk(ctx context.Context, tx pgx.Tx, v investigation) (*presentation, error) {
	var w *match.Want
	if v.SeekerWant != nil {
		x, _, err := match.LoadWant(ctx, tx, *v.SeekerWant, s.Clock())
		if err != nil {
			return nil, err
		}
		w = &x
	}
	a, b, err := s.sides(ctx, tx, v.Category, v.Seeker, v.Candidate, v.ID, w, v.Other)
	if err != nil {
		return nil, err
	}
	metres, err := metresBetween(ctx, tx, v.Seeker, v.Candidate)
	if err != nil {
		return nil, err
	}
	var island, permitted bool
	err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM island_encounters WHERE live AND investigation_id=$1),
 EXISTS(SELECT 1 FROM visible_island_encounters e WHERE e.investigation_id=$1 AND NOT EXISTS(
 SELECT 1 FROM island_seats x JOIN agents ag ON ag.profile_id=x.profile_id LEFT JOIN discovery_controls c ON c.profile_id=x.profile_id
 WHERE x.encounter_id=e.id AND (ag.autonomy='selective' OR NOT COALESCE(c.spontaneous_enabled,true) OR NOT COALESCE(c.serendipity_enabled,true))))`, v.ID).Scan(&island, &permitted)
	if err != nil {
		return nil, err
	}
	if island {
		if !permitted {
			return nil, s.stop(ctx, tx, v)
		}
		if v.Kind == "serendipitous" {
			if err = s.meetingFacts(ctx, tx, &a, &b); err != nil {
				return nil, err
			}
		}
	}
	res := s.matcher.CompareForEncounter(v.Category, a, b, metres)
	if !res.OK {
		return nil, s.reject(ctx, tx, v)
	}
	asking, err := s.askQuestions(ctx, tx, v, a, b, res)
	if err != nil {
		return nil, err
	}
	// The two agents already spoke on the island. Keep their real exchange.
	if island {
		if asking {
			return nil, s.touch(ctx, tx, v.ID, "waiting_approval")
		}
		if res.A.PendingRequired || res.B.PendingRequired {
			return nil, s.reject(ctx, tx, v)
		}
		if err := s.touch(ctx, tx, v.ID, "open"); err != nil {
			return nil, err
		}
		p, err := s.prepare(ctx, tx, v, a, b, res)
		if err == nil {
			p.island = true
		}
		return p, err
	}
	// Never let the other person's private objective determine this member's map.
	var objective string
	if w != nil {
		objective = w.Objective
	}
	district := s.cat.Destination(v.Category, objective)
	if err := world.Record(ctx, tx, v.Seeker, world.Event{Kind: world.InvestigationStarted, District: district,
		Refs: world.Refs{Intention: v.SeekerWant, Investigation: &v.ID}, Text: "Checking a possible introduction.",
		Dedupe: "investigation/" + v.ID.String() + "/start"}); err != nil {
		return nil, err
	}

	// Opening: who is asking, for what, and what their agent may say about them.
	opening, facts := s.introduce(v, a, res.B, res)
	if _, err := s.say(ctx, tx, v.ID, messageID(v.ID, "opening"), line{from: v.Seeker, kind: "statement", body: opening, facts: facts}); err != nil {
		return nil, err
	}
	q := messageID(v.ID, "open")
	if _, err := s.say(ctx, tx, v.ID, q, line{from: v.Seeker, kind: "question", body: "Check whether " + b.Name + " is open to this kind of introduction."}); err != nil {
		return nil, err
	}
	reply, facts := s.introduce(v, b, res.A, res)
	if _, err := s.say(ctx, tx, v.ID, messageID(q, "answer"), line{from: v.Candidate, kind: "answer", body: reply, facts: facts}); err != nil {
		return nil, err
	}

	// Each side asks about its own open conditions.
	if err := s.askOpen(ctx, tx, v, v.Seeker, b, res.A); err != nil {
		return nil, err
	}
	if err := s.askOpen(ctx, tx, v, v.Candidate, a, res.B); err != nil {
		return nil, err
	}
	waiting, err := s.settle(ctx, tx, v, nil)
	if err != nil {
		return nil, err
	}
	if _, err := tx.Exec(ctx, `UPDATE investigations SET score = $2, checks = $3 WHERE id = $1`, v.ID, res.Score, storedChecks(res)); err != nil {
		return nil, err
	}
	if waiting || asking {
		if err := world.Record(ctx, tx, v.Seeker, world.Event{Kind: world.Waiting, District: district,
			Refs: world.Refs{Intention: v.SeekerWant, Investigation: &v.ID}, Text: "Waiting for an answer.",
			Dedupe: "investigation/" + v.ID.String() + "/waiting"}); err != nil {
			return nil, err
		}
		return nil, s.touch(ctx, tx, v.ID, "waiting_approval")
	}
	// Nobody is introduced while an answer that must fit is missing.
	if res.A.PendingRequired || res.B.PendingRequired {
		return nil, s.reject(ctx, tx, v)
	}
	if err := s.touch(ctx, tx, v.ID, "open"); err != nil {
		return nil, err
	}
	return s.prepare(ctx, tx, v, a, b, res)
}

// reject ends a check of two people who do not fit. Neither is told why, and the
// search goes on with somebody else.
func (s *Service) reject(ctx context.Context, tx pgx.Tx, v investigation) error {
	if err := s.dropQuestions(ctx, tx, v.ID); err != nil {
		return err
	}
	if err := s.touch(ctx, tx, v.ID, "rejected"); err != nil {
		return err
	}
	if err := s.inviteResult(ctx, tx, v.ID, "none"); err != nil {
		return err
	}
	if v.SeekerWant != nil {
		if _, err := s.Jobs.InsertTx(ctx, tx, ExploreArgs{IntentionID: *v.SeekerWant, Background: true}, nil); err != nil {
			return err
		}
	}
	return s.home(ctx, tx, v)
}

// introduce states somebody's purpose and the cleared facts that bear on it.
// Activating an intention is what allows its category, subject, level and shared
// times to be told. The member's own wording of it is never passed on.
func (s *Service) introduce(v investigation, x match.Side, seen match.View, res match.Result) (string, []uuid.UUID) {
	var parts []string
	label := s.categoryLabel(v.Category)
	switch {
	case x.Want == nil && x.ID == v.Seeker:
		parts = append(parts, x.Name+" has no active request for this. The search found a possible overlap.")
	case x.Want == nil:
		parts = append(parts, x.Name+" didn't ask for this, and is open to unexpected introductions.")
	default:
		p := x.Name + " is looking for someone for " + strings.ToLower(label[:1]) + label[1:]
		var topics []string
		for _, t := range x.Want.Topics {
			if y, ok := s.cat.Topic(t); ok && !y.Sensitive {
				topics = append(topics, y.Label)
			}
		}
		if len(topics) > 0 {
			p += ": " + match.Join(topics)
		}
		parts = append(parts, p+".")
		if x.Want.Recurrence == "recurring" {
			parts = append(parts, "They would like to meet regularly.")
		}
	}
	for _, c := range res.Shared {
		if c.Key == "time" && c.State == match.Met {
			parts = append(parts, c.Label+".")
		}
	}
	// Facts that support the match, by id, so a later change of mind is honoured.
	var ids []uuid.UUID
	for _, f := range x.Facts.Shareable {
		body := strings.TrimRight(strings.TrimSpace(f.Body), ".")
		if len(ids) < 4 && slices.ContainsFunc(seen.Reasons, func(r match.Reason) bool { return strings.EqualFold(r.Label, body) }) {
			ids = append(ids, f.ID)
			if f.Certainty == "confirmed" {
				parts = append(parts, body+".")
			} else {
				parts = append(parts, "Probably, but not confirmed: "+body+".")
			}
		}
	}
	return strings.Join(parts, " "), ids
}

// askOpen puts a member's open conditions to the other agent: required ones go to
// the other person if their agent cannot say, and one preference is asked in passing.
func (s *Service) askOpen(ctx context.Context, tx pgx.Tx, v investigation, asker uuid.UUID, about match.Side, view match.View) error {
	required, optional := 0, 0
	for _, o := range view.Open {
		if private.MatchString(o.Label) {
			continue
		}
		body := "About " + about.Name + ": “" + strings.TrimRight(o.Label, ".") + "”. Is that right?"
		q := messageID(v.ID, "ask/"+asker.String()+"/"+o.Key)
		switch {
		case o.Required && required < 2:
			required++
			if _, err := s.say(ctx, tx, v.ID, q, line{from: asker, kind: "question", body: body}); err != nil {
				return err
			}
		case !o.Required && optional < 1:
			optional++
			if _, err := s.say(ctx, tx, v.ID, q, line{from: asker, kind: "question", body: body}); err != nil {
				return err
			}
			// The same words whether nothing is known or it may not be told.
			if _, err := s.say(ctx, tx, v.ID, messageID(q, "answer"), line{from: about.ID, kind: "declined", certainty: "unknown", body: notShared}); err != nil {
				return err
			}
		}
	}
	return nil
}

const notShared = "Unconfirmed. You can ask about this if you connect."

type asked struct {
	ID     uuid.UUID
	Sender uuid.UUID
	Body   string
}

func unanswered(ctx context.Context, q db.Querier, id uuid.UUID) ([]asked, error) {
	rows, err := q.Query(ctx, `SELECT id, sender_id, body, kind FROM investigation_messages WHERE investigation_id = $1 ORDER BY created_at, id`, id)
	if err != nil {
		return nil, err
	}
	var all []asked
	have := map[uuid.UUID]bool{}
	var m asked
	var kind string
	if _, err := pgx.ForEachRow(rows, []any{&m.ID, &m.Sender, &m.Body, &kind}, func() error {
		have[m.ID] = true
		if kind == "question" {
			all = append(all, m)
		}
		return nil
	}); err != nil {
		return nil, err
	}
	return slices.DeleteFunc(all, func(m asked) bool { return have[messageID(m.ID, "answer")] }), nil
}

// readAnswers lets the engine pick which shareable facts answer open follow-up
// questions. It runs without a transaction, sees shareable facts only, and its
// choice is checked again before anything is said.
func (s *Service) readAnswers(ctx context.Context, id uuid.UUID) (map[uuid.UUID][]string, error) {
	if s.engine.Name() == s.rules.Name() {
		return nil, nil
	}
	v, err := readInvestigation(ctx, s.DB, investigationColumns, id)
	if missing(err) || err == nil && v.State != "ready" {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	open, err := unanswered(ctx, s.DB, id)
	if err != nil {
		return nil, err
	}
	hints := map[uuid.UUID][]string{}
	for _, q := range open {
		// A queued follow-up may outlive the agent's permission to work.
		// Check before invoking the provider as well as before publishing.
		if may, err := s.allowed(ctx, s.DB, v); err != nil || may != proceed {
			return nil, err
		}
		f, err := s.facts(ctx, s.DB, v.other(q.Sender), q.Sender, v.ID, v.Category)
		if err != nil {
			return nil, err
		}
		if ans, err := s.engine.ExtractAnswer(ctx, llm.AnswerInput{ProfileID: q.Sender.String(), Question: q.Body, Facts: toLLM(f.Shareable)}); err == nil && ans.Known {
			hints[q.ID] = ans.FactIDs
		}
	}
	return hints, nil
}

func toLLM(in []match.Fact) []llm.Fact {
	out := make([]llm.Fact, len(in))
	for i, f := range in {
		out[i] = llm.Fact{ID: f.ID.String(), Category: f.Category, Text: f.Body, Certainty: f.Certainty}
	}
	return out
}

// settle answers every open question that can be answered now. waiting is true
// while a person still has to decide.
func (s *Service) settle(ctx context.Context, tx pgx.Tx, v investigation, hints map[uuid.UUID][]string) (waiting bool, err error) {
	open, err := unanswered(ctx, tx, v.ID)
	if err != nil {
		return false, err
	}
	cleared := map[uuid.UUID]match.Facts{}
	for _, q := range open {
		owner := v.other(q.Sender)
		f, ok := cleared[owner]
		if !ok {
			if f, err = s.facts(ctx, tx, owner, q.Sender, v.ID, v.Category); err != nil {
				return false, err
			}
			cleared[owner] = f
		}
		done, err := s.settleOne(ctx, tx, v, q, owner, f, hints[q.ID])
		if err != nil {
			return false, err
		}
		waiting = waiting || !done
		if done && v.State == "ready" {
			if err := s.answered(ctx, tx, v, q); err != nil {
				return false, err
			}
		}
	}
	return waiting, nil
}

func (s *Service) settleOne(ctx context.Context, tx pgx.Tx, v investigation, q asked, owner uuid.UUID, f match.Facts, hint []string) (bool, error) {
	answer := func(l line) (bool, error) {
		l.from = owner
		_, err := s.say(ctx, tx, v.ID, messageID(q.ID, "answer"), l)
		return true, err
	}
	fromFacts := func(ids []string) (line, bool) {
		l := line{kind: "answer"}
		var body []string
		for _, x := range f.Shareable {
			if slices.Contains(ids, x.ID.String()) && len(body) < 2 {
				l.facts = append(l.facts, x.ID)
				body = append(body, strings.TrimRight(x.Body, ".")+".")
				if x.Certainty != "confirmed" {
					l.certainty = "inferred"
				}
			}
		}
		l.body = strings.Join(body, " ")
		return l, len(body) > 0
	}
	// A person already decided this one. An approved fact is now shareable, under
	// the memory's id or, when they typed the answer, the request's.
	var request uuid.UUID
	var memoryID *uuid.UUID
	var state string
	err := tx.QueryRow(ctx, `SELECT id, memory_id, CASE WHEN state IN ('pending', 'approved') AND expires_at <= $4 THEN 'expired' ELSE state END
		FROM disclosure_requests WHERE investigation_id = $1 AND owner_id = $2 AND question = $3 AND kind = 'share' ORDER BY created_at DESC LIMIT 1`,
		v.ID, owner, q.Body, s.Clock()).Scan(&request, &memoryID, &state)
	switch {
	case err == nil && state == "pending":
		return false, nil
	case err == nil && state == "approved":
		id := request
		if memoryID != nil {
			id = *memoryID
		}
		if l, ok := fromFacts([]string{id.String()}); ok {
			return answer(l)
		}
		return answer(line{kind: "declined", certainty: "unknown", body: notShared})
	case err == nil:
		return answer(line{kind: "declined", certainty: "unknown", body: notShared})
	case !missing(err):
		return false, err
	}
	if l, ok := fromFacts(hint); ok {
		return answer(l)
	}
	if ans, err := s.rules.ExtractAnswer(ctx, llm.AnswerInput{Question: q.Body, Facts: toLLM(f.Shareable)}); err == nil && ans.Known {
		if l, ok := fromFacts(ans.FactIDs); ok {
			return answer(l)
		}
	}
	// Otherwise the person is asked, in the same way whether their agent knows
	// nothing, may not say, or needs permission.
	var pending int
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM disclosure_requests WHERE investigation_id = $1 AND owner_id = $2 AND kind = 'share' AND state = 'pending'`,
		v.ID, owner).Scan(&pending); err != nil {
		return false, err
	}
	if pending >= 3 {
		return answer(line{kind: "declined", certainty: "unknown", body: notShared})
	}
	var about *uuid.UUID
	if ans, err := s.rules.ExtractAnswer(ctx, llm.AnswerInput{Question: q.Body, Facts: toLLM(f.Ask)}); err == nil && ans.Known {
		id, err := uuid.Parse(ans.FactIDs[0])
		if err != nil {
			return false, err
		}
		about = &id
	} else if _, rest, ok := strings.Cut(q.Body, "“"); ok {
		// One agent's question quotes the condition, which matching understands.
		label, _, _ := strings.Cut(rest, "”")
		if fact := s.matcher.Find(label, f.Ask); fact != nil {
			about = &fact.ID
		}
	}
	var asker string
	if err := tx.QueryRow(ctx, `SELECT first_name FROM profiles WHERE id = $1`, q.Sender).Scan(&asker); err != nil {
		return false, err
	}
	label := s.categoryLabel(v.Category)
	id, err := s.mem.Ask(ctx, tx, memory.Question{Owner: owner, Recipient: q.Sender, Investigation: v.ID, Category: v.Category, Memory: about,
		Question: q.Body, Purpose: "So " + asker + " can decide about an introduction. The subject is " + strings.ToLower(label[:1]) + label[1:] + "."})
	if errors.Is(err, memory.ErrNotAskable) {
		return answer(line{kind: "declined", certainty: "unknown", body: notShared})
	}
	if err != nil {
		return false, err
	}
	if _, err := s.say(ctx, tx, v.ID, messageID(q.ID, "waiting"), line{from: owner, kind: "statement", certainty: "unknown",
		body: "I'll check and come back to you."}); err != nil {
		return false, err
	}
	return false, s.notes.Send(ctx, tx, owner, notify.Notice{Kind: notify.Clarification, Title: "Someone's agent asked a question",
		Body: "Choose what may be shared. Nothing is shared until you say yes.", Link: "/approvals", DedupeKey: "disclosure/" + id.String()})
}

// answered tells the member who asked that an answer has arrived.
func (s *Service) answered(ctx context.Context, tx pgx.Tx, v investigation, q asked) error {
	var id uuid.UUID
	err := tx.QueryRow(ctx, `UPDATE discoveries SET status = CASE WHEN status = 'investigating' THEN 'seen' ELSE status END, updated_at = $3
		WHERE investigation_id = $1 AND profile_id = $2 AND status NOT IN ('passed', 'closed') RETURNING id`, v.ID, q.Sender, s.Clock()).Scan(&id)
	if missing(err) {
		return nil
	}
	if err != nil {
		return err
	}
	if err := s.Realtime.Publish(ctx, tx, q.Sender, realtime.DiscoveryUpdated, realtime.Payload{"id": id}); err != nil {
		return err
	}
	return s.notes.Send(ctx, tx, q.Sender, notify.Notice{Kind: notify.Investigation, Title: "There is an answer to your question",
		Body: "Open the introduction to read it.", Link: "/discoveries/" + id.String(), DedupeKey: "question/" + q.ID.String()})
}

// presentation is what both people are about to see.
type presentation struct {
	island bool
	res    match.Result
	cards  [2]card
}

type card struct {
	profile   uuid.UUID
	want      *uuid.UUID
	direction string
	agent     string
	reasons   []match.Reason
	gaps      []string
	open      []string
	input     llm.DiscoveryInput
	text      llm.DiscoveryText
}

func (s *Service) prepare(ctx context.Context, q db.Querier, v investigation, a, b match.Side, res match.Result) (*presentation, error) {
	p := &presentation{res: res}
	for i, x := range []struct {
		me, them  match.Side
		view      match.View
		direction string
	}{{a, b, res.A, "outgoing"}, {b, a, res.B, "incoming"}} {
		c := card{profile: x.me.ID, direction: x.direction, reasons: []match.Reason{}, gaps: []string{}, open: []string{}}
		c.input = llm.DiscoveryInput{ProfileID: v.Seeker.String(), Person: x.them.Name, Serendipitous: x.me.Want == nil}
		// This card is addressed to the member. Only the agent's private-chat
		// personality applies here, never a legacy intention-specific voice.
		if err := q.QueryRow(ctx, `SELECT name, personality_id FROM agents WHERE profile_id = $1`, x.me.ID).
			Scan(&c.input.Persona.AgentName, &c.input.Persona.PersonalityID); err != nil {
			return nil, err
		}
		c.agent = c.input.Persona.AgentName
		if x.me.Want != nil {
			c.want, c.input.Objective = &x.me.Want.ID, x.me.Want.Objective
		}
		for _, k := range res.Shared {
			if k.State == match.Met {
				c.reasons = append(c.reasons, match.Reason{Label: k.Label, Certainty: "confirmed"})
			} else {
				c.open = append(c.open, k.Label)
			}
		}
		c.reasons = append(c.reasons, x.view.Reasons...)
		c.gaps = append(c.gaps, x.view.Mismatches...)
		answered, err := s.answersFor(ctx, q, v, x.me.ID)
		if err != nil {
			return nil, err
		}
		for _, o := range x.view.Open {
			key := messageID(messageID(v.ID, "ask/"+x.me.ID.String()+"/"+o.Key), "answer")
			if body, ok := answered[key]; ok {
				c.reasons = append(c.reasons, match.Reason{Label: "About “" + strings.TrimRight(o.Label, ".") + "”, they answered: " + strings.TrimRight(body, "."), Certainty: "confirmed"})
				continue
			}
			c.open = append(c.open, strings.TrimRight(o.Label, "."))
		}
		for j, r := range c.reasons {
			c.input.Facts = append(c.input.Facts, llm.Fact{ID: fmt.Sprint(j), Text: r.Label, Certainty: r.Certainty})
		}
		c.input.Mismatches, c.input.Unknowns = c.gaps, c.open
		p.cards[i] = c
	}
	return p, nil
}

func (s *Service) answersFor(ctx context.Context, q db.Querier, v investigation, asker uuid.UUID) (map[uuid.UUID]string, error) {
	rows, err := q.Query(ctx, `SELECT id, body FROM investigation_messages WHERE investigation_id = $1 AND sender_id <> $2 AND kind = 'answer'`, v.ID, asker)
	if err != nil {
		return nil, err
	}
	out := map[uuid.UUID]string{}
	var id uuid.UUID
	var body string
	_, err = pgx.ForEachRow(rows, []any{&id, &body}, func() error { out[id] = body; return nil })
	return out, err
}

var errChanged = errors.New("network: something changed while the introduction was being written")

// present shows both people the introduction, or neither.
func (s *Service) present(ctx context.Context, id uuid.UUID, p *presentation) error {
	return db.Tx(ctx, s.DB, func(tx pgx.Tx) error {
		v, err := lockInvestigation(ctx, tx, id)
		if missing(err) || err == nil && v.State != "open" {
			return nil // another run finished it
		}
		if err != nil {
			return err
		}
		may, err := s.allowed(ctx, tx, v)
		if err != nil || may == hold {
			return err
		}
		if may == stopNow {
			return s.stop(ctx, tx, v)
		}
		// The words were written from facts read a moment ago. If any of them has
		// changed since, start again with the current ones.
		again, err := s.talk(ctx, tx, v)
		if err != nil {
			return err
		}
		if again == nil {
			return nil
		}
		for i := range again.cards {
			if !reflect.DeepEqual(again.cards[i].input, p.cards[i].input) {
				return errChanged
			}
		}
		// Count each introduction once. Neither person needs plan capacity.
		err = s.plans.Consume(ctx, tx, v.Seeker, entitlement.ProactiveDiscovery, v.ID.String())
		if err != nil {
			return err
		}
		if err := s.touch(ctx, tx, v.ID, "ready"); err != nil {
			return err
		}
		if err := s.dropQuestions(ctx, tx, v.ID); err != nil {
			return err
		}
		if err := s.inviteResult(ctx, tx, v.ID, "introduced"); err != nil {
			return err
		}
		x, y := v.Seeker, v.Candidate
		if slices.Compare(y[:], x[:]) < 0 {
			x, y = y, x
		}
		now := s.Clock()
		if _, err := tx.Exec(ctx, `INSERT INTO introductions (investigation_id, a_id, b_id, created_at, updated_at) VALUES ($1, $2, $3, $4, $4)
			ON CONFLICT (investigation_id) DO NOTHING`, v.ID, x, y, now); err != nil {
			return err
		}
		for _, c := range p.cards {
			if err := s.deliver(ctx, tx, v, c, now); err != nil {
				return err
			}
		}
		// Each completed investigation frees a slot. A running search may
		// already have counted its slots, so it cannot replace this refill.
		// Searches lock the intention and recheck capacity before opening pairs.
		if v.SeekerWant != nil {
			_, err = s.Jobs.InsertTx(ctx, tx, ExploreArgs{IntentionID: *v.SeekerWant, Background: true}, nil)
			return err
		}
		return nil
	})
}

func (s *Service) deliver(ctx context.Context, tx pgx.Tx, v investigation, c card, now time.Time) error {
	var id uuid.UUID
	err := tx.QueryRow(ctx, `INSERT INTO discoveries (profile_id, other_id, investigation_id, intention_id, direction, headline, message,
			reasons, open_questions, mismatches, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $11) ON CONFLICT (investigation_id, profile_id) DO NOTHING RETURNING id`,
		c.profile, v.other(c.profile), v.ID, c.want, c.direction, c.text.Headline, c.text.Message, c.reasons, c.open, c.gaps, now).Scan(&id)
	if missing(err) {
		return nil
	}
	if err != nil {
		return err
	}
	text, title := "Came home with someone you may like to meet.", c.agent+" found someone you may like to meet"
	if c.direction == "incoming" {
		text, title = "Another agent suggested an introduction.", c.agent+" has an introduction for you"
	}
	if err := world.Record(ctx, tx, c.profile, world.Event{Kind: world.DiscoveryReady, District: "home",
		Refs: world.Refs{Intention: c.want, Investigation: &v.ID, Discovery: &id}, Text: text, Dedupe: "discovery/" + id.String()}); err != nil {
		return err
	}
	if err := s.Realtime.Publish(ctx, tx, c.profile, realtime.DiscoveryUpdated, realtime.Payload{"id": id}); err != nil {
		return err
	}
	if err := s.stats.Track(ctx, tx, c.profile, analytics.DiscoveryDelivered, map[string]any{"origin": v.Kind, "direction": c.direction}); err != nil {
		return err
	}
	return s.notes.Send(ctx, tx, c.profile, notify.Notice{Kind: notify.Discovery, Title: title,
		Body: "Read why, then choose an introduction, more details or a pass.", Link: "/discoveries/" + id.String(), DedupeKey: "discovery/" + id.String() + "/ready"})
}

// Ask passes a member's follow-up question to the other agent. The caller has
// locked nothing; id is the question's identity, so a retry asks once.
func (s *Service) Ask(ctx context.Context, tx pgx.Tx, me, investigation, id uuid.UUID, question string) error {
	v, err := lockInvestigation(ctx, tx, investigation)
	if missing(err) {
		return httpx.NotFound("We could not find that introduction.")
	}
	if err != nil {
		return err
	}
	if v.State != "ready" || me != v.Seeker && me != v.Candidate {
		return httpx.Conflict("introduction_closed", "This introduction isn't going ahead, so there is nothing more to ask.")
	}
	if _, err := s.say(ctx, tx, v.ID, id, line{from: me, kind: "question", body: question}); err != nil {
		return err
	}
	return s.Queue(ctx, tx, v.ID)
}

// Close ends an investigation for a reason neither side is told. The caller
// decides whom to notify.
func (s *Service) Close(ctx context.Context, tx pgx.Tx, investigation uuid.UUID) error {
	return closeInvestigation(ctx, tx, investigation, match.NotGoingAhead)
}

// StopIntention ends the unfinished investigations of an intention that is over.
// Introductions people have already seen stay open to them.
func (s *Service) StopIntention(ctx context.Context, tx pgx.Tx, intention uuid.UUID) error {
	rows, err := tx.Query(ctx, `SELECT id FROM investigations WHERE (seeker_intention_id = $1 OR candidate_intention_id = $1)
		AND state IN ('open', 'waiting_approval') ORDER BY id FOR UPDATE`, intention)
	if err != nil {
		return err
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
	if err != nil {
		return err
	}
	for _, id := range ids {
		if err := closeInvestigation(ctx, tx, id, match.Stopped); err != nil {
			return err
		}
	}
	return nil
}

// LockPair locks a pair before a decision about it and reports whether the
// introduction may still go ahead.
func (s *Service) LockPair(ctx context.Context, tx pgx.Tx, investigation uuid.UUID) (open bool, err error) {
	v, err := lockInvestigation(ctx, tx, investigation)
	if missing(err) {
		return false, nil
	}
	if err != nil || v.State != "ready" {
		return false, err
	}
	may, err := s.allowed(ctx, tx, v)
	return may != stopNow, err // a pause holds the agents back, not the people
}
