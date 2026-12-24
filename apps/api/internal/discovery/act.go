package discovery

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/riverqueue/river"

	"alter/internal/analytics"
	"alter/internal/entitlement"
	"alter/internal/memory"
	"alter/internal/notify"
	"alter/internal/platform/auth"
	"alter/internal/platform/db"
	"alter/internal/platform/httpx"
	"alter/internal/platform/realtime"
	"alter/internal/profile"
	"alter/internal/world"
)

// undoFor is how long a pass can be taken back before it takes effect.
const undoFor = 10 * time.Minute

var closed = httpx.Conflict("introduction_closed", "This introduction isn't going ahead.")

// SettleArgs makes a pass final.
type SettleArgs struct {
	DiscoveryID uuid.UUID `json:"discovery_id"`
}

func (SettleArgs) Kind() string { return "discovery.settle_pass" }

func (s *Service) opened(ctx context.Context, tx pgx.Tx, me, id uuid.UUID) error {
	var origin string
	err := tx.QueryRow(ctx, `UPDATE discoveries d SET status = 'seen', updated_at = $3 FROM investigations v
		WHERE d.id = $1 AND d.profile_id = $2 AND d.status = 'new' AND v.id = d.investigation_id RETURNING v.kind`, id, me, s.Clock()).Scan(&origin)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	return s.stats.Track(ctx, tx, me, analytics.DiscoveryOpened, map[string]any{"origin": origin})
}

func (s *Service) act(ctx context.Context, r *http.Request) (any, error) {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		return nil, err
	}
	me, action := auth.Profile(ctx).ID, r.PathValue("action")
	do, ok := map[string]func(context.Context, pgx.Tx, row, bool) error{
		"save": s.save, "unsave": s.unsave, "pass": s.pass, "undo_pass": s.undoPass, "accept": s.accept, "withdraw": s.withdraw,
	}[action]
	if !ok {
		return nil, httpx.NotFound("There is no such action.")
	}
	err = db.Tx(ctx, s.DB, func(tx pgx.Tx) error {
		x, err := s.load(ctx, tx, me, id, false)
		if err != nil {
			return err
		}
		if _, err := s.people.Person(ctx, tx, me, x.other); err != nil {
			if errors.Is(err, profile.ErrNoPerson) {
				return notFound
			}
			return err
		}
		// Everyone deciding about this pair takes turns from here on.
		open, err := s.net.LockPair(ctx, tx, x.investigation)
		if err != nil {
			return err
		}
		if x, err = s.load(ctx, tx, me, id, true); err != nil {
			return err
		}
		return do(ctx, tx, x, open)
	})
	if err != nil {
		return nil, err
	}
	return s.view(ctx, me, id)
}

func (s *Service) set(ctx context.Context, tx pgx.Tx, x row, status string) error {
	if _, err := tx.Exec(ctx, `UPDATE discoveries SET status = $2, updated_at = $3 WHERE id = $1`, x.ID, status, s.Clock()); err != nil {
		return err
	}
	return s.Realtime.Publish(ctx, tx, x.owner, realtime.DiscoveryUpdated, realtime.Payload{"id": x.ID})
}

func (s *Service) decide(ctx context.Context, tx pgx.Tx, x row, decision string) error {
	_, err := tx.Exec(ctx, `UPDATE introductions SET a_decision = CASE WHEN a_id = $2 THEN $3 ELSE a_decision END,
		b_decision = CASE WHEN b_id = $2 THEN $3 ELSE b_decision END, updated_at = $4 WHERE investigation_id = $1`,
		x.investigation, x.owner, decision, s.Clock())
	return err
}

func (s *Service) track(ctx context.Context, tx pgx.Tx, x row, name string) error {
	return s.stats.Track(ctx, tx, x.owner, name, map[string]any{"origin": x.Kind})
}

func (s *Service) save(ctx context.Context, tx pgx.Tx, x row, open bool) error {
	switch {
	case x.Status == "saved":
		return nil
	case !open || x.Status == "closed":
		return closed
	case x.Status != "new" && x.Status != "seen" && x.Status != "investigating":
		return httpx.Conflict("already_decided", "You already decided about this introduction.")
	}
	if err := s.track(ctx, tx, x, analytics.DiscoverySaved); err != nil {
		return err
	}
	return s.set(ctx, tx, x, "saved")
}

func (s *Service) unsave(ctx context.Context, tx pgx.Tx, x row, _ bool) error {
	if x.Status != "saved" {
		return nil
	}
	return s.set(ctx, tx, x, "seen")
}

func (s *Service) pass(ctx context.Context, tx pgx.Tx, x row, open bool) error {
	switch {
	case x.Status == "passed":
		return nil
	case x.Status == "connected":
		return httpx.Conflict("already_connected", "You are already connected. You can end contact from the chat.")
	case x.MyDecision == "accepted":
		return httpx.Conflict("already_accepted", "You already said yes. Withdraw that first.")
	case !open || x.Status == "closed":
		return closed
	}
	if err := s.decide(ctx, tx, x, "declined"); err != nil {
		return err
	}
	if err := s.track(ctx, tx, x, analytics.DiscoveryPassed); err != nil {
		return err
	}
	if _, err := s.Jobs.InsertTx(ctx, tx, SettleArgs{x.ID}, &river.InsertOpts{ScheduledAt: s.Clock().Add(undoFor)}); err != nil {
		return err
	}
	return s.set(ctx, tx, x, "passed")
}

func (s *Service) undoPass(ctx context.Context, tx pgx.Tx, x row, open bool) error {
	if x.Status != "passed" {
		return httpx.Conflict("not_passed", "You haven't passed on this introduction.")
	}
	if !open || x.MyDecision != "declined" {
		return httpx.Conflict("too_late", "It is too late to undo this pass.")
	}
	if err := s.decide(ctx, tx, x, "pending"); err != nil {
		return err
	}
	return s.set(ctx, tx, x, "seen")
}

// settle ends an introduction whose pass was not taken back.
func (s *Service) settle(ctx context.Context, in SettleArgs) error {
	return db.Tx(ctx, s.DB, func(tx pgx.Tx) error {
		var me, investigation uuid.UUID
		err := tx.QueryRow(ctx, `SELECT profile_id, investigation_id FROM discoveries WHERE id = $1`, in.DiscoveryID).Scan(&me, &investigation)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		if _, err := s.net.LockPair(ctx, tx, investigation); err != nil {
			return err
		}
		x, err := s.load(ctx, tx, me, in.DiscoveryID, true)
		if err != nil {
			return err
		}
		if x.Status != "passed" || x.state != "ready" {
			return nil // undone, or already over
		}
		// A pass taken back and repeated starts its own ten minutes.
		var at time.Time
		if err := tx.QueryRow(ctx, `SELECT updated_at FROM discoveries WHERE id = $1`, x.ID).Scan(&at); err != nil {
			return err
		}
		if s.Clock().Before(at.Add(undoFor)) {
			return nil
		}
		return s.end(ctx, tx, x)
	})
}

// end closes the introduction for both. Someone who was waiting for an answer
// hears the same sentence whatever the reason was.
func (s *Service) end(ctx context.Context, tx pgx.Tx, x row) error {
	var other uuid.UUID
	var waiting bool
	if err := tx.QueryRow(ctx, `SELECT d.id, d.status = 'accepted' FROM discoveries d WHERE d.investigation_id = $1 AND d.profile_id = $2`,
		x.investigation, x.other).Scan(&other, &waiting); err != nil {
		return err
	}
	if err := s.net.Close(ctx, tx, x.investigation); err != nil || !waiting {
		return err
	}
	if err := world.Record(ctx, tx, x.other, world.Event{Kind: world.ReturnedHome, District: "home", Refs: world.Refs{Discovery: &other},
		Text: "That introduction isn't going ahead.", Dedupe: "discovery/" + other.String() + "/closed"}); err != nil {
		return err
	}
	return s.notes.Send(ctx, tx, x.other, notify.Notice{Kind: notify.Introduction, Title: "An introduction isn't going ahead",
		Body: "There is nothing you need to do. Your agent keeps looking.", Link: "/discoveries/" + other.String(),
		DedupeKey: "discovery/" + other.String() + "/closed"})
}

func (s *Service) withdraw(ctx context.Context, tx pgx.Tx, x row, _ bool) error {
	switch {
	case x.Status == "connected":
		return httpx.Conflict("already_connected", "You both said yes, so the chat is open. You can end contact from the chat.")
	case x.MyDecision == "withdrawn":
		return nil
	case x.MyDecision != "accepted":
		return httpx.Conflict("not_accepted", "You haven't said yes to this introduction.")
	}
	if err := s.decide(ctx, tx, x, "withdrawn"); err != nil {
		return err
	}
	return s.end(ctx, tx, x)
}

func (s *Service) accept(ctx context.Context, tx pgx.Tx, x row, open bool) error {
	switch {
	case x.Status == "connected", x.Status == "accepted" && open:
		return nil
	case x.Status == "passed" && x.MyDecision == "declined" && open:
		return httpx.Conflict("already_passed", "You passed on this. Undo the pass first.")
	case !open || x.Status == "closed" || x.Status == "passed":
		return closed
	}
	if err := s.decide(ctx, tx, x, "accepted"); err != nil {
		return err
	}
	if err := s.track(ctx, tx, x, analytics.DiscoveryAccepted); err != nil {
		return err
	}
	var both bool
	var theirs uuid.UUID
	var theirStatus string
	if err := tx.QueryRow(ctx, `SELECT n.a_decision = 'accepted' AND n.b_decision = 'accepted', d.id, d.status
		FROM introductions n JOIN discoveries d ON d.investigation_id = n.investigation_id AND d.profile_id = $2 WHERE n.investigation_id = $1`,
		x.investigation, x.other).Scan(&both, &theirs, &theirStatus); err != nil {
		return err
	}
	if !both {
		if err := s.set(ctx, tx, x, "accepted"); err != nil || theirStatus == "passed" {
			return err
		}
		// Neutral on purpose: it asks for an answer and does not say who gave one.
		return s.notes.Send(ctx, tx, x.other, notify.Notice{Kind: notify.Introduction, Title: "An introduction is waiting for your answer",
			Body: "Read why your agent suggested it, then accept or pass.", Link: "/discoveries/" + theirs.String(),
			DedupeKey: "discovery/" + theirs.String() + "/answer"})
	}
	return s.connect(ctx, tx, x, theirs)
}

// connect runs once: both yeses are recorded under the pair's lock.
func (s *Service) connect(ctx context.Context, tx pgx.Tx, x row, theirs uuid.UUID) error {
	a, b := x.owner, x.other
	if slices.Compare(b[:], a[:]) < 0 {
		a, b = b, a
	}
	summary, now := contextLine(s.cat, x), s.Clock()
	var connection uuid.UUID
	if err := tx.QueryRow(ctx, `INSERT INTO connections (a_id, b_id, investigation_id, category, summary, created_at) VALUES ($1, $2, $3, $4, $5, $6)
		ON CONFLICT (a_id, b_id) DO UPDATE SET investigation_id = EXCLUDED.investigation_id, category = EXCLUDED.category,
			summary = EXCLUDED.summary, created_at = EXCLUDED.created_at, ended_at = NULL RETURNING id`,
		a, b, x.investigation, x.category, summary, now).Scan(&connection); err != nil {
		return err
	}
	chat, err := s.chats.OpenDirect(ctx, tx, connection, a, b, summary)
	if err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `UPDATE introductions SET connection_id = $2, updated_at = $3 WHERE investigation_id = $1`, x.investigation, connection, now); err != nil {
		return err
	}
	theirsRow := x
	theirsRow.ID, theirsRow.owner, theirsRow.other = theirs, x.other, x.owner
	for _, y := range []row{x, theirsRow} {
		if err := s.set(ctx, tx, y, "connected"); err != nil {
			return err
		}
		if err := s.stats.Track(ctx, tx, y.owner, analytics.ConnectionMade, nil); err != nil {
			return err
		}
		if err := world.Record(ctx, tx, y.owner, world.Event{Kind: world.IntroductionAccepted, District: s.district(x.category),
			Refs: world.Refs{Discovery: &y.ID, Investigation: &x.investigation}, Text: "You both said yes. Your chat is open.",
			Dedupe: "discovery/" + y.ID.String() + "/connected"}); err != nil {
			return err
		}
		if err := s.notes.Send(ctx, tx, y.owner, notify.Notice{Kind: notify.Introduction, Title: "You both said yes",
			Body: "Your chat is open. Say hello when you're ready.", Link: "/chats/" + chat.String(),
			DedupeKey: "connection/" + x.investigation.String()}); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) district(category string) string {
	if c, ok := s.cat.Category(category); ok {
		return c.DistrictID
	}
	return "home"
}

// Follow-up questions one member may ask about one person.
const maxQuestions = 10

func followUpID(discovery uuid.UUID, text string) uuid.UUID {
	return uuid.NewSHA1(discovery, []byte("question/"+strings.ToLower(text)))
}

// Question passes a member's question on. It is also what their agent calls when
// they ask in conversation. The words are sent as typed: nothing else is added.
func (s *Service) Question(ctx context.Context, tx pgx.Tx, me, id uuid.UUID, text string) error {
	text = strings.Join(strings.Fields(text), " ")
	if n := utf8.RuneCountInString(text); n < 3 || n > 300 {
		return httpx.Invalid("Write a question of 3 to 300 characters.")
	}
	if profile.TooPrecise(text) {
		return httpx.Invalid("Leave out addresses, links and contact details. You can share those yourself once you are chatting.")
	}
	x, err := s.load(ctx, tx, me, id, false)
	if err != nil {
		return err
	}
	if _, err := s.people.Person(ctx, tx, me, x.other); err != nil {
		if errors.Is(err, profile.ErrNoPerson) {
			return notFound
		}
		return err
	}
	open, err := s.net.LockPair(ctx, tx, x.investigation)
	if err != nil {
		return err
	}
	if x, err = s.load(ctx, tx, me, id, true); err != nil {
		return err
	}
	switch {
	case x.Status == "connected":
		return httpx.Conflict("already_connected", "You are connected now, so you can ask in the chat.")
	case !open || x.Status == "closed" || x.Status == "passed":
		return closed
	}
	question := followUpID(x.ID, text)
	var before bool
	var asked int
	if err := tx.QueryRow(ctx, `SELECT COALESCE(bool_or(id = $3), false), count(*) FILTER (WHERE kind = 'question' AND created_at > $4)
		FROM investigation_messages WHERE investigation_id = $1 AND sender_id = $2`, x.investigation, me, question, x.CreatedAt).Scan(&before, &asked); err != nil || before {
		return err // asking the same thing twice changes nothing
	}
	if asked >= maxQuestions {
		return httpx.Conflict("enough_questions", "You've asked a lot about this person already. You can decide now, or ask in the chat if you both say yes.")
	}
	if err := s.plans.Consume(ctx, tx, me, entitlement.Investigation, question.String()); err != nil {
		return err
	}
	if err := s.net.Ask(ctx, tx, me, x.investigation, question, text); err != nil {
		return err
	}
	if err := s.stats.Track(ctx, tx, me, analytics.FollowUpAsked, nil); err != nil {
		return err
	}
	if x.Status == "accepted" || x.Status == "saved" {
		return nil // still where they put it
	}
	return s.set(ctx, tx, x, "investigating")
}

func (s *Service) question(ctx context.Context, r *http.Request) (any, error) {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		return nil, err
	}
	in, err := httpx.Decode[struct {
		Question string `json:"question"`
	}](r)
	if err != nil {
		return nil, err
	}
	me := auth.Profile(ctx).ID
	if err := db.Tx(ctx, s.DB, func(tx pgx.Tx) error { return s.Question(ctx, tx, me, id, in.Question) }); err != nil {
		return nil, err
	}
	return s.view(ctx, me, id)
}

// feedbackWords is what the agent remembers. The member can read and delete it.
var feedbackWords = map[string]string{
	"too_far":               "Prefers people who are closer",
	"wrong_level":           "The suggested level was not right",
	"wrong_time":            "The suggested times did not suit",
	"not_my_kind_of_person": "One suggestion was not their kind of person",
	"wrong_topic":           "The suggested subject was not right",
	"already_know_them":     "One suggestion was someone they already know",
	"other":                 "One suggestion did not fit",
}

func (s *Service) feedback(ctx context.Context, r *http.Request) (any, error) {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		return nil, err
	}
	in, err := httpx.Decode[struct {
		Reasons []string `json:"reasons"`
		Note    string   `json:"note"`
	}](r)
	if err != nil {
		return nil, err
	}
	slices.Sort(in.Reasons)
	in.Reasons = slices.Compact(in.Reasons)
	note := strings.TrimSpace(in.Note)
	if len(in.Reasons) == 0 && note == "" {
		return nil, httpx.Invalid("Choose at least one reason.")
	}
	for _, x := range in.Reasons {
		if feedbackWords[x] == "" {
			return nil, httpx.Invalid("Choose reasons from the list.")
		}
	}
	if utf8.RuneCountInString(note) > 300 {
		return nil, httpx.Invalid("Keep the note under 300 characters.")
	}
	me := auth.Profile(ctx).ID
	return nil, db.Tx(ctx, s.DB, func(tx pgx.Tx) error {
		x, err := s.load(ctx, tx, me, id, false)
		if err != nil {
			return err
		}
		label := x.category
		if c, ok := s.cat.Category(x.category); ok {
			label = c.Label
		}
		remember := func(key, body string) error {
			_, err := s.mem.Remember(ctx, tx, me, memory.NewFact{Category: "feedback", Key: key, Body: body, Visibility: memory.Private,
				Source: memory.FromFeedback, SourceRef: &x.ID})
			return err
		}
		for _, reason := range in.Reasons {
			if err := remember("feedback."+x.category+"."+reason, label+": "+feedbackWords[reason]); err != nil {
				return err
			}
			if err := s.stats.Track(ctx, tx, me, analytics.FeedbackGiven, map[string]any{"reason": reason}); err != nil {
				return err
			}
		}
		if note != "" {
			return remember("feedback."+x.category+".note-"+x.ID.String()[:8], note)
		}
		return nil
	})
}
