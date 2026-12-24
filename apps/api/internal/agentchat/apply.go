package agentchat

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"alter/internal/intention"
	"alter/internal/llm"
	"alter/internal/memory"
	"alter/internal/platform/httpx"
	"alter/internal/platform/realtime"
	"alter/internal/profile"
	"alter/internal/world"
)

// apply carries out one reply's proposals.
type apply struct {
	*Service
	tx      pgx.Tx
	me      uuid.UUID
	message uuid.UUID
	keep    bool
	input   llm.ConverseInput
	draft   *openDraft

	reply string
	chips []llm.Choice
	card  stored
}

// perform does one thing, or replaces the reply with why it was not done. An
// error is returned only when something broke.
func (a *apply) perform(ctx context.Context, p llm.Proposal) error {
	if p.NeedsConfirmation && p.Kind != llm.ProposeDraftIntention && p.Kind != llm.ProposeProgress {
		a.confirm(p)
		return nil
	}
	sub, err := a.tx.Begin(ctx) // a refused step leaves nothing behind
	if err != nil {
		return err
	}
	outer := a.tx
	a.tx = sub
	err = a.do(ctx, p)
	a.tx = outer
	if err == nil {
		return sub.Commit(ctx)
	}
	if e := sub.Rollback(ctx); e != nil {
		return e
	}
	var plain httpx.Error
	if !errors.As(err, &plain) {
		return err
	}
	a.reply, a.chips, a.card = notDone(p.Kind, plain), nil, stored{}
	return nil
}

// notDone explains a refused step. A validation error is written for a form, so
// its words never reach the conversation.
func notDone(kind llm.ProposalKind, e httpx.Error) string {
	if e.Code != httpx.Invalid("").Code {
		return "I couldn't do that. " + e.Message
	}
	switch kind {
	case llm.ProposeDraftIntention:
		return "I couldn't turn that into a draft, so nothing has changed. Tell me in one sentence who you'd like to meet or what you'd like to do together."
	case llm.ProposeRemember, llm.ProposeCorrectMemory:
		return "I couldn't write that down, so my notebook hasn't changed. Tell me again in one short sentence, without addresses, links or contact details."
	case llm.ProposeReminder:
		return "I couldn't set that reminder. Tell me what it's about and a time within the next two years, such as “Remind me to call Sam tomorrow at 5pm”."
	case llm.ProposeDiscoveryInquiry:
		return "I couldn't ask that. Try one short question, without addresses, links or contact details."
	case llm.ProposeSetControl:
		return "I couldn't change that from here, so your settings are the same as before. You can change it yourself in Settings."
	}
	return "I couldn't do that, so nothing has changed. Try saying it another way."
}

var notYours = httpx.NotFound("I can't find what you mean. Open it and ask me from there.")

func (a *apply) do(ctx context.Context, p llm.Proposal) error {
	switch p.Kind {
	case llm.ProposeDraftIntention:
		return a.drafted(ctx, p.Intention)
	case llm.ProposeRemember:
		return a.remember(ctx, p.MemoryCategory, p.MemoryKey, p)
	case llm.ProposeCorrectMemory, llm.ProposeForgetMemory:
		id, err := uuid.Parse(p.MemoryID)
		if err != nil {
			return notYours
		}
		var key, category string
		err = a.tx.QueryRow(ctx, `SELECT key, category FROM memories WHERE id = $1 AND profile_id = $2`, id, a.me).Scan(&key, &category)
		if errors.Is(err, pgx.ErrNoRows) {
			return notYours
		}
		if err != nil {
			return err
		}
		if p.Kind == llm.ProposeForgetMemory {
			return a.mem.Forget(ctx, a.tx, a.me, key)
		}
		// A change of mind can invalidate an earlier interest, including
		// an interest the member previously shared.
		if p.MemoryCategory == "preferences" && category == "interests" {
			category = "preferences"
		}
		return a.remember(ctx, category, key, p)
	case llm.ProposeSetControl:
		return a.control(ctx, p.Control, p.Value)
	case llm.ProposePause, llm.ProposeResume:
		return a.pause(ctx, p)
	case llm.ProposeReminder:
		r, err := a.Service.remind.Remind(ctx, a.tx, a.me, a.connection(ctx), p.ReminderBody, p.DueAt)
		if err == nil {
			a.card = stored{Type: "reminder", ID: &r.ID}
		}
		return err
	case llm.ProposeProgress:
		if len(a.input.Intentions) == 1 {
			id, err := uuid.Parse(a.input.Intentions[0].ID)
			if err != nil {
				return err
			}
			a.card = stored{Type: "intention", ID: &id}
		}
		return nil
	case llm.ProposeDiscoveryInquiry:
		id, err := uuid.Parse(p.DiscoveryID)
		if err != nil {
			return notYours
		}
		a.card = stored{Type: "discovery", ID: &id}
		return a.found.Question(ctx, a.tx, a.me, id, p.Question)
	}
	return nil
}

// connection is the person a reminder is about, when the member was looking at one.
func (a *apply) connection(ctx context.Context) *uuid.UUID {
	if a.input.About == nil || a.input.About.Kind != "connection" {
		return nil
	}
	id, err := uuid.Parse(a.input.About.ID)
	if err != nil {
		return nil
	}
	return &id // Remind checks that it is theirs
}

func (a *apply) drafted(ctx context.Context, p *llm.ParseResult) error {
	if p == nil || p.Refusal != "" {
		return nil
	}
	d := p.Draft
	if d.Category == "" || d.Objective == "" {
		if a.keep {
			a.card = stored{Draft: &d}
		}
		return nil
	}
	var id *uuid.UUID
	if a.draft != nil {
		id = a.draft.id
	}
	i, err := a.wants.Draft(ctx, a.tx, a.me, id, d)
	if err == nil {
		a.card = stored{Type: "intention_draft", ID: &i.ID}
	}
	return err
}

func (a *apply) remember(ctx context.Context, category, key string, p llm.Proposal) error {
	if !a.keep {
		a.reply = "I won't add that to my notebook."
		return nil
	}
	f := memory.NewFact{Category: category, Key: key, Body: p.MemoryBody, Certainty: p.Certainty, Source: memory.FromChat, SourceRef: &a.message}
	if p.Sensitive || profile.TooPrecise(p.MemoryBody) || p.PrivatePreference {
		f.Visibility = memory.Private
	}
	id, err := a.mem.Remember(ctx, a.tx, a.me, f)
	if err == memory.ErrFull {
		return httpx.Conflict("too_many_memories", "My notebook is full. Remove a detail in Settings under What I share, then tell me again.")
	}
	if err != nil {
		return err
	}
	var visibility string
	if err := a.tx.QueryRow(ctx, `SELECT visibility::text FROM memories WHERE id = $1`, id).Scan(&visibility); err != nil {
		return err
	}
	// Say what will really happen with it.
	switch visibility {
	case memory.Matching:
		a.reply = strings.ReplaceAll(a.reply, llm.StaysPrivate, "I'll use it to find better matches, and I won't tell anyone.")
	case memory.AskFirst:
		a.reply = strings.ReplaceAll(a.reply, llm.StaysPrivate, "I'll ask you before I share it with anyone.")
	case memory.Shareable:
		a.reply = strings.ReplaceAll(a.reply, llm.StaysPrivate, "You chose to let me share this. You can change that in Settings under What I share.")
	}
	a.card = stored{Type: "memory", ID: &id}
	return nil
}

func (a *apply) pause(ctx context.Context, p llm.Proposal) error {
	action := intention.Pause
	if p.Kind == llm.ProposeResume {
		action = intention.Resume
	}
	if p.IntentionID != "" {
		id, err := uuid.Parse(p.IntentionID)
		if err != nil {
			return notYours
		}
		a.card = stored{Type: "intention", ID: &id}
		_, err = a.wants.Change(ctx, a.tx, a.me, id, action)
		return err
	}
	// The whole agent, as the pause button does.
	now := a.Clock()
	tag, err := a.tx.Exec(ctx, `UPDATE agents SET paused_at = CASE WHEN $2 THEN $3::timestamptz END, updated_at = $3
		WHERE profile_id = $1 AND (paused_at IS NOT NULL) <> $2`, a.me, action == intention.Pause, now)
	if err != nil || tag.RowsAffected() == 0 {
		return err
	}
	kind, text := world.Paused, "Resting. Nothing is being looked for."
	if action == intention.Resume {
		kind, text = world.Resumed, "Back to looking."
	}
	if err := world.Record(ctx, a.tx, a.me, world.Event{Kind: kind, District: "home", Text: text, Dedupe: fmt.Sprintf("%s/%d", kind, now.UnixMicro())}); err != nil {
		return err
	}
	return a.Realtime.Publish(ctx, a.tx, a.me, realtime.MeUpdated, nil)
}

func (a *apply) control(ctx context.Context, name, value string) error {
	switch name {
	case llm.ControlAutonomy:
		if value != "selective" && value != "balanced" && value != "exploratory" {
			return httpx.Invalid("Choose selective, balanced or exploratory.")
		}
		return a.exec(ctx, `UPDATE agents SET autonomy = $2::text::autonomy, updated_at = $3 WHERE profile_id = $1`, value, a.Clock())
	case llm.ControlEmail:
		if value != "off" {
			return httpx.Invalid("You can turn emails on in Settings, under Notifications.")
		}
		return a.exec(ctx, `INSERT INTO notification_preferences (profile_id, email_enabled) VALUES ($1, false)
			ON CONFLICT (profile_id) DO UPDATE SET email_enabled = false`)
	case llm.ControlQuietHours:
		from, to, ok := strings.Cut(value, "-")
		_, err1 := time.Parse("15:04", from)
		_, err2 := time.Parse("15:04", to)
		if !ok || err1 != nil || err2 != nil || from == to {
			return httpx.Invalid("Say a start and an end, such as 22:00 to 08:00.")
		}
		return a.exec(ctx, `INSERT INTO notification_preferences (profile_id, quiet_start, quiet_end) VALUES ($1, $2::text::time, $3::text::time)
			ON CONFLICT (profile_id) DO UPDATE SET quiet_start = EXCLUDED.quiet_start, quiet_end = EXCLUDED.quiet_end`, from, to)
	}
	c, err := a.wants.Controls(ctx, a.tx, a.me)
	if err != nil {
		return err
	}
	drop := func(xs []string) []string {
		out := []string{}
		for _, x := range xs {
			if x != value {
				out = append(out, x)
			}
		}
		return out
	}
	switch name {
	case llm.ControlFrequency:
		c.Frequency = value
	case llm.ControlMaxDistance:
		if c.MaxDistanceKM, err = strconv.Atoi(value); err != nil {
			return httpx.Invalid("Choose a distance from 1 to 20,000 km.")
		}
	case llm.ControlExcludeTopic:
		c.ExcludedTopics = append(c.ExcludedTopics, value)
	case llm.ControlIncludeTopic:
		c.ExcludedTopics = drop(c.ExcludedTopics)
	case llm.ControlExcludeCategory:
		c.ExcludedCategories = append(c.ExcludedCategories, value)
	case llm.ControlIncludeCategory:
		c.ExcludedCategories = drop(c.ExcludedCategories)
	case llm.ControlSerendipity:
		c.SerendipityEnabled = value == "on"
	default:
		return httpx.Invalid("You can change that in Settings.")
	}
	_, err = a.wants.SetControls(ctx, a.tx, a.me, c)
	return err
}

func (a *apply) exec(ctx context.Context, sql string, args ...any) error {
	if _, err := a.tx.Exec(ctx, sql, append([]any{a.me}, args...)...); err != nil {
		return err
	}
	return a.Realtime.Publish(ctx, a.tx, a.me, realtime.MeUpdated, nil)
}

// confirm asks before doing something the member did not plainly say. The chip
// sends words that do say it plainly.
func (a *apply) confirm(p llm.Proposal) {
	var question, words string
	switch p.Kind {
	case llm.ProposeRemember:
		question, words = "Should I remember “"+p.MemoryBody+"”?", "Remember that "+p.MemoryBody
	case llm.ProposePause:
		question, words = "Should I pause?", "Pause"
	case llm.ProposeResume:
		question, words = "Should I start looking again?", "Resume"
	default:
		question = "I haven't changed anything. Tell me plainly what to change, or do it in Settings."
	}
	a.reply, a.card = question, stored{}
	a.chips = nil
	if words != "" {
		a.reply += " Nothing has changed yet."
		a.chips = []llm.Choice{{Label: "Yes", Value: words}, {Label: "No", Value: "No, leave it"}}
	}
}
