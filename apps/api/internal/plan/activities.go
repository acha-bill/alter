package plan

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/riverqueue/river"

	"alter/internal/analytics"
	"alter/internal/catalog"
	"alter/internal/chat"
	"alter/internal/memory"
	"alter/internal/notify"
	"alter/internal/platform/auth"
	"alter/internal/platform/db"
	"alter/internal/platform/httpx"
)

const checkInAfter = 3 * time.Hour // after an activity starts

// Response is one person's answer to a plan.
type Response struct {
	ProfileID uuid.UUID `json:"profile_id"`
	Response  string    `json:"response"`
}

// Activity is the contract's Activity. Feedback is the caller's own.
type Activity struct {
	ID             uuid.UUID  `json:"id"`
	ConversationID uuid.UUID  `json:"conversation_id"`
	Title          string     `json:"title"`
	Place          string     `json:"place"`
	StartsAt       time.Time  `json:"starts_at"`
	State          string     `json:"state"`
	ProposedBy     uuid.UUID  `json:"proposed_by"`
	Responses      []Response `json:"responses"`
	MyFeedback     *string    `json:"my_feedback"`
}

var notFound = httpx.NotFound("We could not find that plan.")

// load reads plans of a conversation the caller belongs to, latest first.
func load(ctx context.Context, q db.Querier, me uuid.UUID, conversation, only *uuid.UUID, limit int) ([]Activity, error) {
	rows, err := q.Query(ctx, `
		SELECT a.id, a.conversation_id, a.title, a.place, a.starts_at, a.state, a.proposed_by,
		  COALESCE((SELECT jsonb_agg(jsonb_build_object('profile_id', r.profile_id, 'response', r.response) ORDER BY r.profile_id)
			FROM activity_responses r JOIN conversation_members m ON m.conversation_id = a.conversation_id AND m.profile_id = r.profile_id AND m.left_at IS NULL
			WHERE r.activity_id = a.id), '[]'),
		  (SELECT feedback FROM activity_responses WHERE activity_id = a.id AND profile_id = $1)
		FROM activities a JOIN conversation_members me ON me.conversation_id = a.conversation_id AND me.profile_id = $1 AND me.left_at IS NULL
		WHERE ($2::uuid IS NULL OR a.conversation_id = $2) AND ($3::uuid IS NULL OR a.id = $3)
		  AND (a.created_at >= me.joined_at OR a.state IN ('proposed', 'confirmed'))
		ORDER BY a.starts_at DESC, a.id LIMIT $4`, me, conversation, only, limit)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[Activity])
}

// Latest returns the caller's most recent plan in a conversation, or nil.
func Latest(ctx context.Context, q db.Querier, me, conversation uuid.UUID) (*Activity, error) {
	list, err := load(ctx, q, me, &conversation, nil, 1)
	if err != nil || len(list) == 0 {
		return nil, err
	}
	return &list[0], nil
}

func one(ctx context.Context, q db.Querier, me, id uuid.UUID) (Activity, error) {
	list, err := load(ctx, q, me, nil, &id, 1)
	if err == nil && len(list) == 0 {
		err = notFound
	}
	if err != nil {
		return Activity{}, err
	}
	return list[0], nil
}

func (s *Service) list(ctx context.Context, r *http.Request) (any, error) {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		return nil, err
	}
	me := auth.Profile(ctx).ID
	if err := member(ctx, s.DB, id, me); err != nil {
		return nil, err
	}
	items, err := load(ctx, s.DB, me, &id, nil, 100)
	return map[string]any{"items": items}, err
}

func member(ctx context.Context, q db.Querier, conversation, me uuid.UUID) error {
	var ok bool
	err := q.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM conversation_members WHERE conversation_id = $1 AND profile_id = $2 AND left_at IS NULL)`, conversation, me).Scan(&ok)
	if err == nil && !ok {
		err = httpx.NotFound("We could not find that conversation.")
	}
	return err
}

func (s *Service) propose(ctx context.Context, r *http.Request) (any, error) {
	me := auth.Profile(ctx)
	conversation, err := httpx.PathID(r, "id")
	if err != nil {
		return nil, err
	}
	in, err := httpx.Decode[struct {
		Title    string    `json:"title"`
		Place    string    `json:"place"`
		StartsAt time.Time `json:"starts_at"`
	}](r)
	if err != nil {
		return nil, err
	}
	in.Title, in.Place = strings.TrimSpace(in.Title), strings.TrimSpace(in.Place)
	now := s.Clock()
	switch {
	case in.Title == "" || utf8.RuneCountInString(in.Title) > 100 || strings.ContainsRune(in.Title, 0):
		return nil, httpx.Invalid("Say what you want to do in up to 100 characters.")
	case utf8.RuneCountInString(in.Place) > 200 || strings.ContainsRune(in.Place, 0):
		return nil, httpx.Invalid("Keep the place under 200 characters.")
	case !in.StartsAt.After(now):
		return nil, httpx.Invalid("Choose a time in the future.")
	case in.StartsAt.After(now.AddDate(1, 0, 0)):
		return nil, httpx.Invalid("Choose a time within the next year.")
	}
	var out Activity
	err = db.Tx(ctx, s.DB, func(tx pgx.Tx) error {
		kind, err := s.chat.Lock(ctx, tx, conversation, me.ID)
		if err != nil {
			return err
		}
		var id uuid.UUID
		if err := tx.QueryRow(ctx, `INSERT INTO activities (conversation_id, proposed_by, title, place, starts_at, created_at)
			VALUES ($1, $2, $3, $4, $5, $6) RETURNING id`, conversation, me.ID, in.Title, in.Place, in.StartsAt, now).Scan(&id); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO activity_responses (activity_id, profile_id, response) VALUES ($1, $2, 'yes')`, id, me.ID); err != nil {
			return err
		}
		others, err := chat.Members(ctx, tx, conversation)
		if err != nil {
			return err
		}
		for _, who := range others {
			if who == me.ID {
				continue
			}
			if err := s.notices.Send(ctx, tx, who, notify.Notice{Kind: notify.Activity, Title: me.FirstName + " suggested “" + in.Title + "”",
				Body: "Open the chat to see when and where, and say yes, no or maybe.", Link: "/chats/" + conversation.String(),
				DedupeKey: key(id, "proposed/"+me.ID.String())}); err != nil {
				return err
			}
		}
		for _, before := range []time.Duration{24 * time.Hour, 2 * time.Hour} {
			if at := in.StartsAt.Add(-before); at.After(now) {
				if _, err := s.Jobs.InsertTx(ctx, tx, upcomingArgs{id}, &river.InsertOpts{ScheduledAt: at}); err != nil {
					return err
				}
				break
			}
		}
		if _, err := s.Jobs.InsertTx(ctx, tx, afterArgs{id}, &river.InsertOpts{ScheduledAt: in.StartsAt.Add(checkInAfter)}); err != nil {
			return err
		}
		if err := s.events.Track(ctx, tx, me.ID, analytics.ActivityProposed, map[string]any{"chat": kind}); err != nil {
			return err
		}
		if err := s.chat.Updated(ctx, tx, conversation); err != nil {
			return err
		}
		out, err = one(ctx, tx, me.ID, id)
		return err
	})
	if err != nil {
		return nil, err
	}
	return httpx.Created(out), nil
}

func key(id uuid.UUID, event string) string { return "activity/" + id.String() + "/" + event }

type answer struct {
	Response *string `json:"response"`
	Feedback *string `json:"feedback"`
	Cancel   bool    `json:"cancel"`
}

func (s *Service) respond(ctx context.Context, r *http.Request) (any, error) {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		return nil, err
	}
	in, err := httpx.Decode[answer](r)
	if err != nil {
		return nil, err
	}
	return s.Respond(ctx, auth.Profile(ctx).ID, id, in.Response, in.Feedback, in.Cancel)
}

// Respond answers, reviews or cancels a plan for one member. Exactly one of the
// three must be given.
func (s *Service) Respond(ctx context.Context, me, id uuid.UUID, response, feedback *string, cancel bool) (Activity, error) {
	var out Activity
	given := 0
	for _, set := range []bool{response != nil, feedback != nil, cancel} {
		if set {
			given++
		}
	}
	if given != 1 {
		return out, httpx.Invalid("Send an answer, a review or a cancellation, one at a time.")
	}
	if response != nil && *response != "yes" && *response != "no" && *response != "maybe" {
		return out, httpx.Invalid("Answer yes, no or maybe.")
	}
	err := db.Tx(ctx, s.DB, func(tx pgx.Tx) error {
		var conversation uuid.UUID
		err := tx.QueryRow(ctx, `SELECT conversation_id FROM activities WHERE id = $1`, id).Scan(&conversation)
		if errors.Is(err, pgx.ErrNoRows) {
			return notFound
		}
		if err != nil {
			return err
		}
		kind, err := s.chat.Lock(ctx, tx, conversation, me)
		// A past activity can still be reviewed privately after contact ended.
		if err != nil && !(feedback != nil && errors.Is(err, chat.ErrClosed)) {
			var e httpx.Error
			if errors.As(err, &e) && e.Status == http.StatusNotFound {
				return notFound
			}
			return err
		}
		a, err := one(ctx, tx, me, id)
		if err != nil {
			return err
		}
		switch {
		case cancel:
			err = s.cancel(ctx, tx, a, me)
		case feedback != nil:
			err = s.review(ctx, tx, a, me, *feedback)
		default:
			err = s.answer(ctx, tx, a, me, *response, kind)
		}
		if err != nil {
			return err
		}
		out, err = one(ctx, tx, me, id)
		return err
	})
	return out, err
}

func (s *Service) answer(ctx context.Context, tx pgx.Tx, a Activity, me uuid.UUID, response, kind string) error {
	if a.State == "cancelled" || a.State == "done" || !a.StartsAt.After(s.Clock()) {
		return httpx.Conflict("activity_closed", "This plan is over, so answers can no longer change.")
	}
	if _, err := tx.Exec(ctx, `INSERT INTO activity_responses (activity_id, profile_id, response) VALUES ($1, $2, $3)
		ON CONFLICT (activity_id, profile_id) DO UPDATE SET response = EXCLUDED.response`, a.ID, me, response); err != nil {
		return err
	}
	// Two people both say yes. In a group, more than half do.
	var yes, all int
	if err := tx.QueryRow(ctx, `SELECT count(*) FILTER (WHERE r.response = 'yes'), count(*) FROM conversation_members m
		LEFT JOIN activity_responses r ON r.activity_id = $1 AND r.profile_id = m.profile_id
		WHERE m.conversation_id = $2 AND m.left_at IS NULL`, a.ID, a.ConversationID).Scan(&yes, &all); err != nil {
		return err
	}
	state := "proposed"
	if kind == "direct" && yes == 2 || kind == "group" && yes*2 > all && yes >= 2 {
		state = "confirmed"
	}
	if _, err := tx.Exec(ctx, `UPDATE activities SET state = $2 WHERE id = $1`, a.ID, state); err != nil {
		return err
	}
	if state == "confirmed" && a.State != state && a.ProposedBy != me {
		if err := s.notices.Send(ctx, tx, a.ProposedBy, notify.Notice{Kind: notify.Activity, Title: "“" + a.Title + "” is on",
			Body: "Enough people said yes. The details are in your chat.", Link: "/chats/" + a.ConversationID.String(), DedupeKey: key(a.ID, "confirmed")}); err != nil {
			return err
		}
	}
	if err := s.events.Track(ctx, tx, me, analytics.ActivityAnswered, map[string]any{"response": response}); err != nil {
		return err
	}
	return s.chat.Updated(ctx, tx, a.ConversationID)
}

func (s *Service) cancel(ctx context.Context, tx pgx.Tx, a Activity, me uuid.UUID) error {
	switch {
	case a.ProposedBy != me:
		return httpx.Conflict("not_proposer", "Only the person who suggested this plan can cancel it. You can answer no instead.")
	case a.State == "cancelled":
		return nil
	case a.State == "done" || !a.StartsAt.After(s.Clock()):
		return httpx.Conflict("activity_closed", "This plan has already started, so it can no longer be cancelled.")
	}
	if _, err := tx.Exec(ctx, `UPDATE activities SET state = 'cancelled' WHERE id = $1`, a.ID); err != nil {
		return err
	}
	if err := s.notices.Withdraw(ctx, tx, key(a.ID, "")); err != nil {
		return err
	}
	for _, r := range a.Responses {
		if r.ProfileID == me || r.Response == "no" {
			continue
		}
		if err := s.notices.Send(ctx, tx, r.ProfileID, notify.Notice{Kind: notify.Activity, Title: "“" + a.Title + "” was cancelled",
			Body: "You don't need to do anything.", Link: "/chats/" + a.ConversationID.String(), DedupeKey: "activity-cancelled/" + a.ID.String()}); err != nil {
			return err
		}
	}
	return s.chat.Updated(ctx, tx, a.ConversationID)
}

var reviews = map[string]string{"great": "It went well.", "okay": "It was okay.", "not_for_me": "It was not for me."}

// review keeps what the member thought in their own private memory. Nobody else
// sees it, not even that there is one.
func (s *Service) review(ctx context.Context, tx pgx.Tx, a Activity, me uuid.UUID, feedback string) error {
	words, happened := reviews[feedback]
	if !happened && feedback != "did_not_happen" {
		return httpx.Invalid("Choose great, okay, not for me or it did not happen.")
	}
	if a.State == "cancelled" || a.StartsAt.After(s.Clock()) {
		return httpx.Conflict("activity_not_over", "You can review a plan once it has taken place.")
	}
	tag, err := tx.Exec(ctx, `UPDATE activity_responses SET feedback = $3 WHERE activity_id = $1 AND profile_id = $2 AND response <> 'no'`, a.ID, me, feedback)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return httpx.Conflict("not_taking_part", "Only people who took part can review this plan.")
	}
	fact := "feedback.activity." + a.ID.String()
	if happened {
		with, err := s.company(ctx, tx, a.ConversationID, me)
		if err != nil {
			return err
		}
		if _, err := s.memories.Remember(ctx, tx, me, memory.NewFact{Category: "feedback", Key: fact,
			Body: "“" + a.Title + "” with " + with + ". " + words, Visibility: memory.Private,
			Certainty: memory.Confirmed, Source: memory.FromFeedback, SourceRef: &a.ID}); err != nil {
			return err
		}
	} else if err := s.memories.Forget(ctx, tx, me, fact); err != nil {
		return err
	}
	if err := s.notices.Withdraw(ctx, tx, key(a.ID, "checkin/"+me.String())); err != nil {
		return err
	}
	return s.events.Track(ctx, tx, me, analytics.ActivityReviewed, map[string]any{"feedback": feedback})
}

// company is the other person's name, or the name of the group.
func (s *Service) company(ctx context.Context, q db.Querier, conversation, me uuid.UUID) (string, error) {
	var name string
	err := q.QueryRow(ctx, `SELECT COALESCE(g.name, (SELECT p.first_name FROM connections k
			JOIN profiles p ON p.id = CASE WHEN k.a_id = $2 THEN k.b_id ELSE k.a_id END WHERE k.id = c.connection_id), 'someone')
		FROM conversations c LEFT JOIN groups g ON g.id = c.group_id WHERE c.id = $1`, conversation, me).Scan(&name)
	return name, err
}

type upcomingArgs struct {
	ActivityID uuid.UUID `json:"activity_id"`
}

func (upcomingArgs) Kind() string { return "plan.upcoming" }

type afterArgs struct {
	ActivityID uuid.UUID `json:"activity_id"`
}

func (afterArgs) Kind() string { return "plan.after" }

// going reads a plan and who still takes part. The conversation is locked first,
// so a block or a departure is either fully seen or happens afterwards.
func (s *Service) going(ctx context.Context, tx pgx.Tx, id uuid.UUID) (a Activity, people []uuid.UUID, err error) {
	if _, err = tx.Exec(ctx, `SELECT 1 FROM conversations WHERE id = (SELECT conversation_id FROM activities WHERE id = $1) FOR UPDATE`, id); err != nil {
		return
	}
	err = tx.QueryRow(ctx, `SELECT id, conversation_id, title, starts_at, state FROM activities WHERE id = $1`, id).
		Scan(&a.ID, &a.ConversationID, &a.Title, &a.StartsAt, &a.State)
	if errors.Is(err, pgx.ErrNoRows) {
		return a, nil, nil
	}
	if err != nil {
		return
	}
	rows, err := tx.Query(ctx, `SELECT m.profile_id FROM activity_responses r JOIN conversation_members m
		ON m.conversation_id = $2 AND m.profile_id = r.profile_id AND m.left_at IS NULL
		WHERE r.activity_id = $1 AND r.response = 'yes' ORDER BY m.profile_id`, id, a.ConversationID)
	if err != nil {
		return
	}
	people, err = pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
	return
}

func (s *Service) upcoming(ctx context.Context, job *river.Job[upcomingArgs]) error {
	return db.Tx(ctx, s.DB, func(tx pgx.Tx) error {
		a, people, err := s.going(ctx, tx, job.Args.ActivityID)
		if err != nil || a.State != "confirmed" || !a.StartsAt.After(s.Clock()) {
			return err
		}
		for _, who := range people {
			var tz string
			if err := tx.QueryRow(ctx, `SELECT timezone FROM profiles WHERE id = $1`, who).Scan(&tz); err != nil {
				return err
			}
			loc, err := time.LoadLocation(tz)
			if err != nil {
				loc = time.UTC
			}
			if err := s.notices.Send(ctx, tx, who, notify.Notice{Kind: notify.Activity, Title: "Coming up: “" + a.Title + "”",
				Body: "It starts " + a.StartsAt.In(loc).Format("Monday 2 January at 15:04") + ". The details are in your chat.",
				Link: "/chats/" + a.ConversationID.String(), DedupeKey: key(a.ID, "upcoming")}); err != nil {
				return err
			}
		}
		return nil
	})
}

// after closes a plan once its time has passed. Each person who went is asked how
// it was, by their own agent and in its voice.
func (s *Service) after(ctx context.Context, job *river.Job[afterArgs]) error {
	return db.Tx(ctx, s.DB, func(tx pgx.Tx) error {
		a, people, err := s.going(ctx, tx, job.Args.ActivityID)
		if err != nil || a.StartsAt.After(s.Clock()) {
			return err
		}
		switch a.State {
		case "proposed": // never agreed, so it did not take place
			if _, err := tx.Exec(ctx, `UPDATE activities SET state = 'cancelled' WHERE id = $1`, a.ID); err != nil {
				return err
			}
			if err := s.notices.Withdraw(ctx, tx, key(a.ID, "")); err != nil {
				return err
			}
			return s.chat.Updated(ctx, tx, a.ConversationID)
		case "confirmed":
			if _, err := tx.Exec(ctx, `UPDATE activities SET state = 'done' WHERE id = $1`, a.ID); err != nil {
				return err
			}
		default:
			return nil
		}
		for _, who := range people {
			voice, err := loadAgent(ctx, tx, who)
			if err != nil {
				return err
			}
			with, err := s.company(ctx, tx, a.ConversationID, who)
			if err != nil {
				return err
			}
			body, err := s.catalog.Phrase(voice.Personality, catalog.CheckinAfterMeeting, catalog.Values{"person": with, "activity": a.Title})
			if err != nil {
				body = "How did “" + a.Title + "” with " + with + " go? Your answer stays between us."
			}
			if err := s.notices.Send(ctx, tx, who, notify.Notice{Kind: notify.FollowUp, Title: voice.Name + ": how did it go?",
				Body: body, Link: "/chats/" + a.ConversationID.String(), DedupeKey: key(a.ID, "checkin/"+who.String())}); err != nil {
				return err
			}
		}
		return s.chat.Updated(ctx, tx, a.ConversationID)
	})
}
