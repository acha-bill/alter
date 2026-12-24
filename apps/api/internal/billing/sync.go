package billing

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/stripe/stripe-go/v87"
	"github.com/stripe/stripe-go/v87/webhook"

	"alter/internal/analytics"
	"alter/internal/entitlement"
	"alter/internal/notify"
	"alter/internal/platform/db"
	"alter/internal/platform/httpx"
)

// SyncArgs copies one member's subscription from Stripe.
type SyncArgs struct {
	ProfileID uuid.UUID `json:"profile_id"`
}

func (SyncArgs) Kind() string { return "billing.sync" }

// ReconcileArgs repairs whatever a lost webhook left behind.
type ReconcileArgs struct{}

func (ReconcileArgs) Kind() string { return "billing.reconcile" }

// CloseArgs deletes the Stripe customer of a deleted account.
type CloseArgs struct {
	CustomerID string `json:"customer_id"`
}

func (CloseArgs) Kind() string { return "billing.close" }

// relevant events can change what a member has paid for.
var relevant = map[stripe.EventType]bool{
	"checkout.session.completed":               true,
	"checkout.session.async_payment_succeeded": true,
	"checkout.session.async_payment_failed":    true,
	"customer.deleted":                         true,
	"customer.subscription.created":            true,
	"customer.subscription.updated":            true,
	"customer.subscription.deleted":            true,
	"customer.subscription.paused":             true,
	"customer.subscription.resumed":            true,
	"invoice.paid":                             true,
	"invoice.payment_failed":                   true,
	"invoice.payment_action_required":          true,
	"charge.refunded":                          true,
}

func (s *Service) webhook(ctx context.Context, r *http.Request) (any, error) {
	if s.stripe == nil {
		return nil, errDisabled
	}
	body, err := io.ReadAll(r.Body)
	if err != nil {
		return nil, err
	}
	// Checks the signature and refuses one older than five minutes. The version is not
	// compared because only ids are read from the event.
	e, err := webhook.ConstructEventWithOptions(body, r.Header.Get("Stripe-Signature"), s.stripe.webhookSecret,
		webhook.ConstructEventOptions{IgnoreAPIVersionMismatch: true})
	if err != nil || e.ID == "" {
		return nil, httpx.Error{Status: http.StatusBadRequest, Code: "invalid_signature", Message: "This is not a signed Stripe event."}
	}
	if e.Livemode != s.stripe.live {
		return nil, httpx.Error{Status: http.StatusBadRequest, Code: "wrong_mode", Message: "This event belongs to the other Stripe mode."}
	}
	customer := customerOf(e)
	return received{true}, db.Tx(ctx, s.DB, func(tx pgx.Tx) error {
		at := time.Unix(e.Created, 0).UTC()
		tag, err := tx.Exec(ctx, `INSERT INTO billing_events (id, kind, occurred_at, processed_at) VALUES ($1, $2, $3, $4)
			ON CONFLICT DO NOTHING`, e.ID, string(e.Type), at, s.Clock())
		if err != nil || tag.RowsAffected() == 0 || !relevant[e.Type] || customer == "" {
			return err
		}
		var profile uuid.UUID
		err = tx.QueryRow(ctx, `UPDATE subscriptions SET last_event_at = GREATEST(last_event_at, $2)
			WHERE stripe_customer_id = $1 RETURNING profile_id`, customer, at).Scan(&profile)
		if errors.Is(err, pgx.ErrNoRows) {
			s.Log.Warn("stripe event for an unknown customer", "event_id", e.ID, "type", string(e.Type))
			return nil
		}
		if err != nil {
			return err
		}
		_, err = s.Jobs.InsertTx(ctx, tx, SyncArgs{profile}, nil)
		return err
	})
}

type received struct {
	Received bool `json:"received"`
}

// customerOf finds the customer an event is about. The field is an id, or an object
// when the endpoint expands it.
func customerOf(e stripe.Event) string {
	if e.Data == nil {
		return ""
	}
	var o struct {
		ID       string          `json:"id"`
		Object   string          `json:"object"`
		Customer json.RawMessage `json:"customer"`
	}
	if json.Unmarshal(e.Data.Raw, &o) != nil {
		return ""
	}
	if o.Object == "customer" {
		return o.ID
	}
	var id string
	if json.Unmarshal(o.Customer, &id) == nil {
		return id
	}
	var expanded struct {
		ID string `json:"id"`
	}
	json.Unmarshal(o.Customer, &expanded)
	return expanded.ID
}

// lock makes changes to one member's subscription take turns, and returns the plan the
// member was last told about.
func (s *Service) lock(ctx context.Context, tx pgx.Tx, profile uuid.UUID) (before string, err error) {
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended('alter.billing:' || $1::text, 0))`, profile); err != nil {
		return "", err
	}
	var at time.Time
	err = tx.QueryRow(ctx, `SELECT updated_at FROM subscriptions WHERE profile_id = $1`, profile).Scan(&at)
	if errors.Is(err, pgx.ErrNoRows) {
		return entitlement.Free, nil
	}
	if err != nil {
		return "", err
	}
	return s.plans.PlanAt(ctx, tx, profile, at)
}

// sync stores what Stripe says now. The lock is held while Stripe answers, so a slow
// old answer can never overwrite a newer one.
func (s *Service) sync(ctx context.Context, profile uuid.UUID) error {
	if s.stripe == nil {
		return nil
	}
	return db.Tx(ctx, s.DB, func(tx pgx.Tx) error {
		before, err := s.lock(ctx, tx, profile)
		if err != nil {
			return err
		}
		var customer, was string
		err = tx.QueryRow(ctx, `SELECT stripe_customer_id, status FROM subscriptions
			WHERE profile_id = $1 AND stripe_customer_id IS NOT NULL`, profile).Scan(&customer, &was)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil // the account was deleted, or never reached checkout
		}
		if err != nil {
			return err
		}
		now, err := s.stripe.current(ctx, customer)
		if missingCustomer(err) {
			now, err = nil, nil
		}
		if err != nil {
			return safe(err)
		}
		if now == nil {
			if was == "none" {
				return nil // checkout was opened and not finished
			}
			now = &snapshot{Status: "canceled"}
		}
		if now.Multiple {
			s.Log.Error("a customer is paying for more than one subscription", "profile_id", profile)
		}
		if _, err := tx.Exec(ctx, `UPDATE subscriptions SET stripe_subscription_id = COALESCE(NULLIF($2, ''), stripe_subscription_id),
			status = $3, current_period_end = $4, cancel_at_period_end = $5, updated_at = $6 WHERE profile_id = $1`,
			profile, now.ID, now.Status, now.End, now.Cancels, s.Clock()); err != nil {
			return err
		}
		if now.Status == "past_due" && was != "past_due" {
			if err := s.paymentFailed(ctx, tx, profile, *now.End); err != nil {
				return err
			}
		}
		return s.settle(ctx, tx, profile, before)
	})
}

func (s *Service) paymentFailed(ctx context.Context, tx pgx.Tx, profile uuid.UUID, graceEnd time.Time) error {
	if err := s.events.Track(ctx, tx, profile, analytics.PaymentFailed, nil); err != nil {
		return err
	}
	body := "Your chats, connections and agent are not affected. Update your card to get Premium back."
	if graceEnd.After(s.Clock()) {
		body = fmt.Sprintf("Update your card by %s to keep Premium. Your chats, connections and agent are not affected either way.",
			graceEnd.Format("January 2"))
	}
	return s.notify.Send(ctx, tx, profile, notify.Notice{Kind: notify.Billing, Title: "Your Premium payment did not go through",
		Body: body, Link: "/billing", DedupeKey: fmt.Sprintf("billing/past_due/%d", graceEnd.Unix())})
}

// settle carries out a change of plan. before is what lock returned.
func (s *Service) settle(ctx context.Context, tx pgx.Tx, profile uuid.UUID, before string) error {
	after, err := s.plans.Plan(ctx, tx, profile)
	if err != nil {
		return err
	}
	if err := s.announce(ctx, tx, profile); err != nil || after == before {
		return err
	}
	now := s.Clock()
	if after == entitlement.Premium {
		if err := s.events.Track(ctx, tx, profile, analytics.PremiumStarted, nil); err != nil {
			return err
		}
		return s.notify.Send(ctx, tx, profile, notify.Notice{Kind: notify.Billing, Title: "Premium is on",
			Body: "Your agent can now work on more intentions and explore continuously. Intentions you paused stay paused until you start them.",
			Link: "/billing", DedupeKey: fmt.Sprintf("billing/started/%d", now.Unix())})
	}
	if err := s.events.Track(ctx, tx, profile, analytics.PremiumEnded, nil); err != nil {
		return err
	}
	paused, err := s.plans.Enforce(ctx, tx, profile)
	if err != nil {
		return err
	}
	n := notify.Notice{Kind: notify.Billing, Title: "Premium has ended", Link: "/billing",
		Body:      "You are on the Free plan. Your agent, memories, connections and chats stay as they are.",
		DedupeKey: fmt.Sprintf("billing/ended/%d", now.Unix())}
	if len(paused) > 0 {
		n.Link = "/intentions"
		n.Body += fmt.Sprintf(" The intention you most recently updated or activated stays active. We paused %d. To switch, pause your active intention and start the one you want.", len(paused))
	}
	return s.notify.Send(ctx, tx, profile, n)
}

const batch = 500

// reconcile runs every hour. It rereads subscriptions that Stripe may have changed
// without us hearing, ends plans whose time ran out, and pauses intentions beyond the plan.
func (s *Service) reconcile(ctx context.Context) error {
	now := s.Clock()
	if s.stripe != nil {
		err := db.Tx(ctx, s.DB, func(tx pgx.Tx) error {
			rows, err := tx.Query(ctx, `SELECT profile_id FROM subscriptions
				WHERE stripe_customer_id IS NOT NULL AND (
					(status NOT IN ('none', 'canceled', 'incomplete_expired') AND updated_at < $1)
					-- opened checkout in the last three days: the first event may have been lost
					OR (status = 'none' AND updated_at > $2))
				ORDER BY updated_at LIMIT $3`, now.Add(-6*time.Hour), now.AddDate(0, 0, -3), batch)
			if err != nil {
				return err
			}
			ids, err := pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
			if err != nil {
				return err
			}
			for _, id := range ids {
				if _, err := s.Jobs.InsertTx(ctx, tx, SyncArgs{id}, nil); err != nil {
					return err
				}
			}
			return nil
		})
		if err != nil {
			return err
		}
	}

	rows, err := s.DB.Query(ctx, `SELECT profile_id FROM subscriptions
		WHERE status IN ('active', 'trialing', 'past_due') AND current_period_end <= $1
		  AND updated_at < current_period_end + interval '3 days' ORDER BY current_period_end LIMIT $2`, now, batch)
	if err != nil {
		return err
	}
	lapsed, err := pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
	if err != nil {
		return err
	}
	for _, id := range lapsed {
		if err := db.Tx(ctx, s.DB, func(tx pgx.Tx) error { return s.lapse(ctx, tx, id) }); err != nil {
			return err
		}
	}

	over, err := s.plans.Overfull(ctx, batch)
	if err != nil {
		return err
	}
	for _, id := range over {
		if err := db.Tx(ctx, s.DB, func(tx pgx.Tx) error {
			_, err := s.plans.Enforce(ctx, tx, id)
			return err
		}); err != nil {
			return err
		}
	}
	return nil
}

// lapse settles a plan that ended only because time passed.
func (s *Service) lapse(ctx context.Context, tx pgx.Tx, profile uuid.UUID) error {
	before, err := s.lock(ctx, tx, profile)
	if err != nil {
		return err
	}
	after, err := s.plans.Plan(ctx, tx, profile)
	if err != nil || after == before {
		return err
	}
	if _, err := tx.Exec(ctx, `UPDATE subscriptions SET updated_at = $2 WHERE profile_id = $1`, profile, s.Clock()); err != nil {
		return err
	}
	return s.settle(ctx, tx, profile, before)
}
