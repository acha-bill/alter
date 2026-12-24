// Package notify owns the inbox, notification preferences, Web Push and email.
package notify

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/riverqueue/river"

	"alter/internal/platform"
	"alter/internal/platform/httpx"
	"alter/internal/platform/jobs"
	"alter/internal/platform/realtime"
)

// Kinds from the Notification schema in contracts/openapi.yaml.
const (
	Message       = "message"
	Discovery     = "discovery"
	Introduction  = "introduction"
	Investigation = "investigation"
	Clarification = "clarification"
	Group         = "group"
	Activity      = "activity"
	FollowUp      = "follow_up"
	Intention     = "intention"
	Summary       = "summary"
	Billing       = "billing"
	Safety        = "safety"
)

var kinds = map[string]bool{Message: true, Discovery: true, Introduction: true, Investigation: true, Clarification: true, Group: true,
	Activity: true, FollowUp: true, Intention: true, Summary: true, Billing: true, Safety: true}

// Notice is one thing worth telling a member.
type Notice struct {
	Kind  string // one of the constants above
	Title string // a short plain sentence
	Body  string
	// Link is the path that opens the subject, such as "/discoveries/<id>",
	// "/chats/<id>" or "/groups/<id>". It must be exact: a pending email is
	// dropped when the discovery closes, the chat ends or either person blocks
	// the other, and Link is how that is found out.
	Link string
	// DedupeKey names the event, such as "discovery/<id>/ready". A member hears
	// about one key once, however often a job runs. When the text names another
	// member, include their profile id so a block can remove it.
	DedupeKey string
	// Requested marks something the member asked for, such as a reminder. It
	// reaches the inbox even when its kind is muted.
	Requested bool
}

type Service struct {
	platform.Deps
	Mailer Mailer // chosen from the configuration; tests replace it
	// QueueWebPush lets an insert-only service schedule delivery without holding worker keys.
	QueueWebPush  bool
	PushTransport http.RoundTripper // tests replace the network, retaining encryption and redirect policy
}

func New(d platform.Deps) *Service {
	return &Service{Deps: d, Mailer: NewMailer(d.Config.Email), PushTransport: pushTransport}
}

func (s *Service) Routes(r httpx.Router) {
	r.Handle("GET /v1/notifications", httpx.Handle(s.list))
	r.Handle("POST /v1/notifications/read", httpx.Handle(s.read))
	r.Handle("GET /v1/notifications/preferences", httpx.Handle(s.preferences))
	r.Handle("PUT /v1/notifications/preferences", httpx.Handle(s.savePreferences))
	r.Handle("GET /v1/notifications/push", httpx.Handle(s.pushConfig))
	r.Handle("PUT /v1/notifications/push", httpx.Handle(s.subscribe))
	r.Handle("DELETE /v1/notifications/push", httpx.Handle(s.unsubscribeDevice))
	r.Public("POST /v1/unsubscribe/{token}", httpx.Handle(s.unsubscribe))
}

func (s *Service) Workers(w *river.Workers) {
	river.AddWorker(w, river.WorkFunc(s.welcome))
	river.AddWorker(w, river.WorkFunc(s.push))
	river.AddWorker(w, river.WorkFunc(s.email))
	river.AddWorker(w, river.WorkFunc(s.digest))
	river.AddWorker(w, river.WorkFunc(s.weekly))
}

func (s *Service) Schedules() []*river.PeriodicJob {
	return []*river.PeriodicJob{jobs.Every(time.Hour, weeklyArgs{})}
}

// Send adds a notice to a member's inbox and queues their preferred delivery.
// It is safe to repeat and does nothing for a muted kind or an inactive account.
func (s *Service) Send(ctx context.Context, tx pgx.Tx, profile uuid.UUID, n Notice) error {
	n.Title, n.Body = strings.TrimSpace(n.Title), strings.TrimSpace(n.Body)
	switch {
	case !kinds[n.Kind]:
		return fmt.Errorf("notify: unknown kind %q", n.Kind)
	case n.DedupeKey == "":
		return errors.New("notify: a dedupe key is required")
	case n.Title == "" || utf8.RuneCountInString(n.Title) > 200 || utf8.RuneCountInString(n.Body) > 1000:
		return errors.New("notify: title or body has the wrong length")
	case !strings.HasPrefix(n.Link, "/") || strings.HasPrefix(n.Link, "//"):
		return errors.New("notify: link must be a path in the app")
	}
	now := s.Clock()
	var id uuid.UUID
	err := tx.QueryRow(ctx, `
		INSERT INTO notifications (profile_id, kind, title, body, link, dedupe_key, created_at)
		SELECT p.id, $2, $3, $4, $5, $6, $7
		FROM profiles p LEFT JOIN notification_preferences np ON np.profile_id = p.id
		WHERE p.id = $1 AND p.deleted_at IS NULL AND p.suspended_at IS NULL
		  AND ($8 OR $2 = 'safety' OR NOT $2 = ANY (COALESCE(np.muted_kinds, '{}')))
		ON CONFLICT (profile_id, dedupe_key) DO NOTHING RETURNING id`,
		profile, n.Kind, n.Title, n.Body, n.Link, n.DedupeKey, now, n.Requested).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	if err := s.queueDelivery(ctx, tx, profile, id, n.Kind, now); err != nil {
		return err
	}
	return s.Realtime.Publish(ctx, tx, profile, realtime.NotificationCreated, realtime.Payload{"id": id})
}

// Withdraw takes back what was said about something that no longer holds, such as
// a cancelled plan: everything whose dedupe key starts with prefix is marked read
// and its unsent emails are dropped.
func (s *Service) Withdraw(ctx context.Context, tx pgx.Tx, prefix string) error {
	if prefix == "" {
		return errors.New("notify: a prefix is required")
	}
	_, err := tx.Exec(ctx, `WITH gone AS (
			UPDATE notifications SET read_at = COALESCE(read_at, $2) WHERE starts_with(dedupe_key, $1) RETURNING id)
		UPDATE email_deliveries SET state = 'suppressed', updated_at = $2
		WHERE state = 'queued' AND notification_id IN (SELECT id FROM gone)`, prefix, s.Clock())
	return err
}

// Clear marks a member's own notices read once they have dealt with the subject,
// and drops the unsent emails about it.
func (s *Service) Clear(ctx context.Context, tx pgx.Tx, profile uuid.UUID, prefix string) error {
	return s.settled(ctx, tx, profile, `UPDATE notifications SET read_at = $3
		WHERE profile_id = $1 AND starts_with(dedupe_key, $2) AND read_at IS NULL`, prefix, s.Clock())
}

// Forget deletes a member's own notices, with their unsent emails, about something
// they no longer have access to.
func (s *Service) Forget(ctx context.Context, tx pgx.Tx, profile uuid.UUID, prefix string) error {
	return s.settled(ctx, tx, profile, `DELETE FROM notifications WHERE profile_id = $1 AND starts_with(dedupe_key, $2)`, prefix)
}

func (s *Service) settled(ctx context.Context, tx pgx.Tx, profile uuid.UUID, sql, prefix string, args ...any) error {
	if prefix == "" {
		return errors.New("notify: a prefix is required")
	}
	tag, err := tx.Exec(ctx, sql, append([]any{profile, prefix}, args...)...)
	if err != nil || tag.RowsAffected() == 0 {
		return err
	}
	return s.Realtime.Publish(ctx, tx, profile, realtime.MeUpdated, nil)
}

// ForgetBetween removes from both inboxes, and from unsent email, everything the
// two members were told about each other. Call it when one blocks the other.
func (s *Service) ForgetBetween(ctx context.Context, tx pgx.Tx, a, b uuid.UUID) error {
	_, err := tx.Exec(ctx, `
		DELETE FROM notifications n USING (VALUES ($1::uuid, $2::uuid), ($2::uuid, $1::uuid)) pair (me, other)
		WHERE n.profile_id = pair.me AND n.kind <> 'safety' AND (
			strpos(n.dedupe_key, pair.other::text) > 0
			OR split_part(n.link, '/', 2) = 'discoveries' AND EXISTS (SELECT 1 FROM discoveries d
				WHERE d.id = `+linkID+` AND d.other_id = pair.other)
			OR split_part(n.link, '/', 2) = 'chats' AND EXISTS (SELECT 1 FROM conversations c JOIN connections k ON k.id = c.connection_id
				WHERE c.id = `+linkID+` AND pair.other IN (k.a_id, k.b_id)))`, a, b)
	return err
}

// linkID reads the id out of a link such as /chats/<id>. Null when it has none.
const linkID = `substring(n.link from '^/[a-z]+/([0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12})')::uuid`
