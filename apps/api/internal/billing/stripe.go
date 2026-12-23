package billing

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/stripe/stripe-go/v87"

	"alter/internal/platform/config"
)

// gateway is every call this product makes to Stripe.
type gateway struct {
	api           *stripe.Client
	webhookSecret string
	priceID       string
	live          bool

	mu      sync.Mutex
	product string // the configured price's product, once the price has been checked
}

func newGateway(c config.Stripe, base string) *gateway {
	backend := &stripe.BackendConfig{
		HTTPClient:        &http.Client{Timeout: 15 * time.Second},
		MaxNetworkRetries: stripe.Int64(2),
		EnableTelemetry:   stripe.Bool(false),
		// Stripe's own log lines can repeat request values. We log codes instead.
		LeveledLogger: &stripe.LeveledLogger{Level: stripe.LevelNull},
	}
	if base != "" {
		backend.URL = stripe.String(strings.TrimRight(base, "/"))
	}
	return &gateway{
		api:           stripe.NewClient(c.SecretKey, stripe.WithBackends(stripe.NewBackendsWithConfig(backend))),
		webhookSecret: c.WebhookSecret, priceID: c.PriceID,
		live: strings.HasPrefix(c.SecretKey, "sk_live_") || strings.HasPrefix(c.SecretKey, "rk_live_"),
	}
}

var errLiveSubscription = errors.New("billing: the customer already has a subscription")

// checkPrice confirms once per process that the configured price is the one members
// are shown, and returns its product.
func (g *gateway) checkPrice(ctx context.Context) (string, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.product != "" {
		return g.product, nil
	}
	p, err := g.api.V1Prices.Retrieve(ctx, g.priceID, nil)
	if err != nil {
		return "", err
	}
	if p.UnitAmount != priceCents || p.Currency != currency || p.Recurring == nil || p.Product == nil ||
		p.Recurring.Interval != stripe.PriceRecurringIntervalMonth || p.Recurring.IntervalCount != 1 {
		return "", errors.New("billing: STRIPE_PRICE_ID is not 9.99 CAD a month")
	}
	g.product = p.Product.ID
	return g.product, nil
}

// createCustomer is safe to repeat. replaces is the customer Stripe lost, if any.
func (g *gateway) createCustomer(ctx context.Context, profile uuid.UUID, email, replaces string) (string, error) {
	p := &stripe.CustomerCreateParams{Email: stripe.String(email), Metadata: map[string]string{"profile_id": profile.String()}}
	p.SetIdempotencyKey("alter-customer-" + profile.String() + "-" + replaces)
	c, err := g.api.V1Customers.Create(ctx, p)
	if err != nil {
		return "", err
	}
	return c.ID, nil
}

func (g *gateway) deleteCustomer(ctx context.Context, id string) error {
	_, err := g.api.V1Customers.Delete(ctx, id, nil)
	if missingCustomer(err) {
		return nil
	}
	return safe(err)
}

// checkout returns the address of a payment page for one month of Premium, reusing an
// open one so that two tabs cannot lead to two subscriptions.
func (g *gateway) checkout(ctx context.Context, profile uuid.UUID, customer, site string, now time.Time) (string, error) {
	if _, err := g.checkPrice(ctx); err != nil {
		return "", err
	}
	subs, err := g.subscriptions(ctx, customer)
	if err != nil {
		return "", err
	}
	if slices.ContainsFunc(subs, func(s *stripe.Subscription) bool { return !ended(s.Status) }) {
		return "", errLiveSubscription
	}
	for open, err := range g.api.V1CheckoutSessions.List(ctx, &stripe.CheckoutSessionListParams{
		Customer: stripe.String(customer), Status: stripe.String("open")}).All(ctx) {
		if err != nil {
			return "", err
		}
		if open.URL != "" && open.Metadata["price_id"] == g.priceID && open.ExpiresAt > now.Add(10*time.Minute).Unix() {
			return open.URL, nil
		}
	}

	// Requests in the same ten minutes share an idempotency key, so every parameter
	// must be the same for all of them, including the expiry.
	window := now.Truncate(10 * time.Minute)
	p := &stripe.CheckoutSessionCreateParams{
		Mode:              stripe.String("subscription"),
		Customer:          stripe.String(customer),
		ClientReferenceID: stripe.String(profile.String()),
		LineItems:         []*stripe.CheckoutSessionCreateLineItemParams{{Price: stripe.String(g.priceID), Quantity: stripe.Int64(1)}},
		AdaptivePricing:   &stripe.CheckoutSessionCreateAdaptivePricingParams{Enabled: stripe.Bool(false)},
		Metadata:          map[string]string{"price_id": g.priceID},
		SuccessURL:        stripe.String(site + "/billing?checkout=success"),
		CancelURL:         stripe.String(site + "/billing?checkout=cancelled"),
		ExpiresAt:         stripe.Int64(window.Add(70 * time.Minute).Unix()),
	}
	p.SetIdempotencyKey(strings.Join([]string{"alter-checkout", profile.String(), customer, g.priceID,
		strconv.Itoa(len(subs)), strconv.FormatInt(window.Unix(), 10)}, "-"))
	session, err := g.api.V1CheckoutSessions.Create(ctx, p)
	if err != nil {
		return "", err
	}
	return session.URL, nil
}

func (g *gateway) portal(ctx context.Context, customer, site string) (string, error) {
	session, err := g.api.V1BillingPortalSessions.Create(ctx, &stripe.BillingPortalSessionCreateParams{
		Customer: stripe.String(customer), ReturnURL: stripe.String(site + "/billing")})
	if err != nil {
		return "", err
	}
	return session.URL, nil
}

func (g *gateway) subscriptions(ctx context.Context, customer string) ([]*stripe.Subscription, error) {
	var out []*stripe.Subscription
	for sub, err := range g.api.V1Subscriptions.List(ctx, &stripe.SubscriptionListParams{
		Customer: stripe.String(customer), Status: stripe.String("all")}).All(ctx) {
		if err != nil {
			return nil, err
		}
		out = append(out, sub)
	}
	return out, nil
}

// snapshot is what the product needs to know about a customer's subscription.
type snapshot struct {
	ID       string
	Status   string
	End      *time.Time // end of the paid period, or of the grace period when past_due
	Cancels  bool
	Multiple bool // more than one is being charged
}

// current reads a customer's subscription from Stripe. A subscription to some other
// product grants nothing. A nil snapshot means there has never been one.
func (g *gateway) current(ctx context.Context, customer string) (*snapshot, error) {
	product, err := g.checkPrice(ctx)
	if err != nil {
		return nil, err
	}
	subs, err := g.subscriptions(ctx, customer)
	if err != nil {
		return nil, err
	}
	var best *stripe.Subscription
	var item *stripe.SubscriptionItem
	charging := 0
	for _, sub := range subs {
		if sub.Items == nil {
			continue
		}
		i := slices.IndexFunc(sub.Items.Data, func(it *stripe.SubscriptionItem) bool {
			return it.Price != nil && it.Price.Product != nil && it.Price.Product.ID == product
		})
		if i < 0 {
			continue
		}
		if rank(sub.Status) > 1 {
			charging++
		}
		if best == nil || rank(sub.Status) > rank(best.Status) ||
			(rank(sub.Status) == rank(best.Status) && sub.Created > best.Created) {
			best, item = sub, sub.Items.Data[i]
		}
	}
	if best == nil {
		return nil, nil
	}
	end := time.Unix(item.CurrentPeriodEnd, 0).UTC()
	if best.Status == stripe.SubscriptionStatusPastDue {
		// The unpaid period has already begun, so grace is counted from its start.
		end = time.Unix(item.CurrentPeriodStart, 0).UTC().AddDate(0, 0, graceDays)
	} else if best.CancelAt != 0 && best.CancelAt < item.CurrentPeriodEnd {
		end = time.Unix(best.CancelAt, 0).UTC()
	}
	return &snapshot{ID: best.ID, Status: string(best.Status), End: &end,
		// Newer Stripe accounts schedule a cancellation with cancel_at instead.
		Cancels: best.CancelAtPeriodEnd || best.CancelAt != 0, Multiple: charging > 1}, nil
}

func ended(s stripe.SubscriptionStatus) bool {
	return s == stripe.SubscriptionStatusCanceled || s == stripe.SubscriptionStatusIncompleteExpired ||
		s == stripe.SubscriptionStatusIncomplete // its first payment never went through
}

func rank(s stripe.SubscriptionStatus) int {
	switch s {
	case stripe.SubscriptionStatusActive, stripe.SubscriptionStatusTrialing:
		return 3
	case stripe.SubscriptionStatusPastDue:
		return 2
	}
	return 1
}

func missingCustomer(err error) bool {
	var e *stripe.Error
	return errors.As(err, &e) && e.Code == stripe.ErrorCodeResourceMissing && (e.Param == "customer" || e.Param == "id")
}

// describe keeps what is useful for support and drops Stripe's message, which can
// repeat an email address.
func describe(err error) string {
	var e *stripe.Error
	if errors.As(err, &e) {
		return fmt.Sprintf("stripe type=%s code=%s status=%d request=%s", e.Type, e.Code, e.HTTPStatusCode, e.RequestID)
	}
	return err.Error()
}

// safe is describe for an error that River will store.
func safe(err error) error {
	if err == nil {
		return nil
	}
	return errors.New(describe(err))
}
