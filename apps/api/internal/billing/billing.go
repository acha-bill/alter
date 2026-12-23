// Package billing sells the one Premium plan through Stripe Checkout and the
// Customer Portal.
//
// Stripe is the only source of truth. A webhook is a hint that something changed: it
// is verified, recorded once and answered, and then a job reads the customer's
// subscriptions from Stripe and stores what it finds. Replayed, late and reordered
// events therefore all end in the same state. Nothing in an event's body can grant
// a plan, and neither can anything a browser sends.
//
// A refund on its own does not end Premium. Cancel the subscription in Stripe as well
// when it should end.
package billing

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/riverqueue/river"

	"alter/internal/entitlement"
	"alter/internal/notify"
	"alter/internal/platform"
	"alter/internal/platform/auth"
	"alter/internal/platform/config"
	"alter/internal/platform/db"
	"alter/internal/platform/httpx"
	"alter/internal/platform/jobs"
	"alter/internal/platform/realtime"
)

// The price members see. Checkout refuses a Stripe price that differs from it.
const (
	priceCents = 999
	currency   = "cad"

	// graceDays is how long Premium continues after a renewal payment fails, while
	// Stripe retries the card.
	graceDays = 7
)

// Plans is the part of entitlement that billing uses.
type Plans interface {
	Plan(ctx context.Context, q db.Querier, profile uuid.UUID) (string, error)
	PlanAt(ctx context.Context, q db.Querier, profile uuid.UUID, at time.Time) (string, error)
	Allowance(ctx context.Context, q db.Querier, profile uuid.UUID, kind string) (entitlement.Allowance, error)
	Enforce(ctx context.Context, tx pgx.Tx, profile uuid.UUID) ([]uuid.UUID, error)
	Overfull(ctx context.Context, limit int) ([]uuid.UUID, error)
}

type Tracker interface {
	Track(ctx context.Context, tx pgx.Tx, profile uuid.UUID, name string, props map[string]any) error
}

type Notifier interface {
	Send(ctx context.Context, tx pgx.Tx, profile uuid.UUID, n notify.Notice) error
}

type Service struct {
	platform.Deps
	plans  Plans
	events Tracker
	notify Notifier
	stripe *gateway // nil when Stripe is not configured
}

// New connects to Stripe when a key is set. STRIPE_API_BASE points a development or
// test process at a stand-in server; any other environment refuses it.
func New(d platform.Deps, plans Plans, events Tracker, notices Notifier) *Service {
	s := &Service{Deps: d, plans: plans, events: events, notify: notices}
	base := strings.TrimSpace(os.Getenv("STRIPE_API_BASE"))
	if base != "" {
		if d.Config.Env != config.Development && d.Config.Env != config.Test {
			panic(errors.New("STRIPE_API_BASE is only allowed in development and test"))
		}
		if u, err := url.Parse(base); err != nil || u.Host == "" {
			panic(errors.New("STRIPE_API_BASE must be an http or https URL"))
		}
	}
	if d.Config.BillingEnabled() {
		s.stripe = newGateway(d.Config.Stripe, base)
	}
	return s
}

func (s *Service) Routes(r httpx.Router) {
	few := httpx.Rate{Count: 20, Per: time.Hour}
	r.Handle("GET /v1/billing", httpx.Handle(s.show))
	r.Handle("POST /v1/billing/checkout", httpx.Limit(few, httpx.Handle(s.checkout)))
	r.Handle("POST /v1/billing/portal", httpx.Limit(few, httpx.Handle(s.portal)))
	r.Public("POST /v1/billing/webhook", httpx.Handle(s.webhook))
}

func (s *Service) Workers(w *river.Workers) {
	river.AddWorker(w, river.WorkFunc(func(ctx context.Context, job *river.Job[SyncArgs]) error {
		return s.sync(ctx, job.Args.ProfileID)
	}))
	river.AddWorker(w, river.WorkFunc(func(ctx context.Context, _ *river.Job[ReconcileArgs]) error {
		return s.reconcile(ctx)
	}))
	river.AddWorker(w, river.WorkFunc(func(ctx context.Context, job *river.Job[CloseArgs]) error {
		if s.stripe == nil {
			return errDisabled
		}
		return s.stripe.deleteCustomer(ctx, job.Args.CustomerID)
	}))
}

func (s *Service) Schedules() []*river.PeriodicJob {
	return []*river.PeriodicJob{jobs.Every(time.Hour, ReconcileArgs{})}
}

var errDisabled = httpx.Error{Status: http.StatusServiceUnavailable, Code: "billing_disabled",
	Message: "Premium cannot be bought here yet. Everything on the Free plan keeps working."}

type price struct {
	Amount   int    `json:"amount"`
	Currency string `json:"currency"`
	Interval string `json:"interval"`
}

type usage struct {
	Intentions     entitlement.Allowance `json:"intentions"`
	Discoveries    entitlement.Allowance `json:"discoveries"`
	Messages       entitlement.Allowance `json:"messages"`
	Investigations entitlement.Allowance `json:"investigations"`
}

// View is the contract's Billing.
type View struct {
	Plan               string     `json:"plan"`
	Enabled            bool       `json:"enabled"`
	Status             string     `json:"status"`
	Price              price      `json:"price"`
	RenewsAt           *time.Time `json:"renews_at"` // the end date when cancels_at_period_end is true
	CancelsAtPeriodEnd bool       `json:"cancels_at_period_end"`
	Usage              usage      `json:"usage"`
}

func (s *Service) show(ctx context.Context, _ *http.Request) (any, error) {
	me := auth.Profile(ctx).ID
	v := View{Enabled: s.stripe != nil, Status: "none", Price: price{priceCents, strings.ToUpper(currency), "month"}}
	err := s.DB.QueryRow(ctx, `SELECT status, cancel_at_period_end,
			CASE WHEN status IN ('active', 'trialing') THEN current_period_end END
		FROM subscriptions WHERE profile_id = $1`, me).Scan(&v.Status, &v.CancelsAtPeriodEnd, &v.RenewsAt)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return nil, err
	}
	if v.Plan, err = s.plans.Plan(ctx, s.DB, me); err != nil {
		return nil, err
	}
	for kind, to := range map[string]*entitlement.Allowance{
		entitlement.Intention:          &v.Usage.Intentions,
		entitlement.ProactiveDiscovery: &v.Usage.Discoveries,
		entitlement.AgentMessage:       &v.Usage.Messages,
		entitlement.Investigation:      &v.Usage.Investigations,
	} {
		if *to, err = s.plans.Allowance(ctx, s.DB, me, kind); err != nil {
			return nil, err
		}
	}
	return v, nil
}

type redirect struct {
	URL string `json:"url"`
}

// checkout takes nothing from the request: the price, the quantity and the customer
// all come from the server.
func (s *Service) checkout(ctx context.Context, _ *http.Request) (any, error) {
	if s.stripe == nil {
		return nil, errDisabled
	}
	me := auth.Profile(ctx)
	plan, err := s.plans.Plan(ctx, s.DB, me.ID)
	if err != nil {
		return nil, err
	}
	if plan == entitlement.Premium {
		return nil, errAlreadyPremium
	}
	link, err := s.withCustomer(ctx, me, func(customer string) (string, error) {
		return s.stripe.checkout(ctx, me.ID, customer, s.Config.PublicURL, s.Clock())
	})
	if errors.Is(err, errLiveSubscription) {
		// Stripe already has one that we have not heard about, or its payment is late.
		if err := s.enqueueSync(ctx, me.ID); err != nil {
			return nil, err
		}
		return nil, errAlreadyPremium
	}
	if err != nil {
		return nil, s.unavailable(err)
	}
	err = db.Tx(ctx, s.DB, func(tx pgx.Tx) error { return s.events.Track(ctx, tx, me.ID, "checkout_started", nil) })
	return redirect{link}, err
}

var errAlreadyPremium = httpx.Conflict("already_subscribed", "You already have a Premium subscription. Open Manage subscription to change it.")

// portal opens Stripe's page for the caller's own customer record.
func (s *Service) portal(ctx context.Context, _ *http.Request) (any, error) {
	if s.stripe == nil {
		return nil, errDisabled
	}
	var customer string
	err := s.DB.QueryRow(ctx, `SELECT COALESCE(stripe_customer_id, '') FROM subscriptions WHERE profile_id = $1`,
		auth.Profile(ctx).ID).Scan(&customer)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return nil, err
	}
	if customer == "" {
		return nil, errNothingToManage
	}
	link, err := s.stripe.portal(ctx, customer, s.Config.PublicURL)
	if missingCustomer(err) {
		return nil, errNothingToManage
	}
	if err != nil {
		return nil, s.unavailable(err)
	}
	return redirect{link}, nil
}

var errNothingToManage = httpx.Conflict("no_subscription", "You have no subscription to manage. You are on the Free plan.")

// withCustomer runs fn with the member's Stripe customer, creating it when there is
// none and replacing it once when Stripe no longer has it.
func (s *Service) withCustomer(ctx context.Context, me auth.Caller, fn func(customer string) (string, error)) (string, error) {
	var customer string
	err := s.DB.QueryRow(ctx, `SELECT COALESCE(stripe_customer_id, '') FROM subscriptions WHERE profile_id = $1`, me.ID).Scan(&customer)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return "", err
	}
	if customer != "" {
		link, err := fn(customer)
		if !missingCustomer(err) {
			return link, err
		}
	}
	created, err := s.stripe.createCustomer(ctx, me.ID, me.Email, customer)
	if err != nil {
		return "", err
	}
	// Two requests at once get the same customer from Stripe's idempotency key.
	err = s.DB.QueryRow(ctx, `INSERT INTO subscriptions AS s (profile_id, stripe_customer_id, updated_at) VALUES ($1, $2, $3)
		ON CONFLICT (profile_id) DO UPDATE SET stripe_customer_id =
			CASE WHEN COALESCE(s.stripe_customer_id, '') = $4 THEN $2 ELSE s.stripe_customer_id END
		RETURNING stripe_customer_id`, me.ID, created, s.Clock(), customer).Scan(&created)
	if err != nil {
		return "", err
	}
	return fn(created)
}

// unavailable logs Stripe's error code, never its message, and tells the member that
// nothing was charged.
func (s *Service) unavailable(err error) error {
	s.Log.Error("stripe request failed", "cause", describe(err))
	return httpx.Error{Status: http.StatusBadGateway, Code: "billing_unavailable",
		Message: "The payment service did not answer. You have not been charged. Try again in a moment."}
}

// CloseAccount ends billing for an account that is being deleted. Call it in the
// deletion's transaction, before the profile row goes: the job keeps Stripe's customer
// id, deletes that customer and so cancels the subscription at once.
func (s *Service) CloseAccount(ctx context.Context, tx pgx.Tx, profile uuid.UUID) error {
	var customer string
	err := tx.QueryRow(ctx, `SELECT stripe_customer_id FROM subscriptions
		WHERE profile_id = $1 AND stripe_customer_id IS NOT NULL`, profile).Scan(&customer)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	_, err = s.Jobs.InsertTx(ctx, tx, CloseArgs{customer}, &river.InsertOpts{MaxAttempts: 25}) // about three weeks of retries
	return err
}

// SetPremium switches a member's plan without Stripe, for local testing. It refuses
// outside development and test, and refuses a member who has a real subscription.
func (s *Service) SetPremium(ctx context.Context, email string, on bool) error {
	if env := s.Config.Env; env != config.Development && env != config.Test {
		return errors.New("a plan can only be switched by hand when APP_ENV=development")
	}
	return db.Tx(ctx, s.DB, func(tx pgx.Tx) error {
		var id uuid.UUID
		err := tx.QueryRow(ctx, `SELECT id FROM profiles WHERE lower(email) = lower($1) AND deleted_at IS NULL
			ORDER BY created_at DESC LIMIT 1`, strings.TrimSpace(email)).Scan(&id)
		if errors.Is(err, pgx.ErrNoRows) {
			return errors.New("no member has that email address")
		}
		if err != nil {
			return err
		}
		before, err := s.lock(ctx, tx, id)
		if err != nil {
			return err
		}
		status := "none"
		if on {
			status = "active"
		}
		tag, err := tx.Exec(ctx, `INSERT INTO subscriptions AS s (profile_id, status, updated_at) VALUES ($1, $2, $3)
			ON CONFLICT (profile_id) DO UPDATE SET status = $2, current_period_end = NULL, cancel_at_period_end = false, updated_at = $3
			WHERE s.stripe_subscription_id IS NULL`, id, status, s.Clock())
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return errors.New("that member has a Stripe subscription: change it in Stripe")
		}
		return s.settle(ctx, tx, id, before)
	})
}

func (s *Service) enqueueSync(ctx context.Context, profile uuid.UUID) error {
	return db.Tx(ctx, s.DB, func(tx pgx.Tx) error {
		_, err := s.Jobs.InsertTx(ctx, tx, SyncArgs{profile}, nil)
		return err
	})
}

func (s *Service) announce(ctx context.Context, tx pgx.Tx, profile uuid.UUID) error {
	return s.Realtime.Publish(ctx, tx, profile, realtime.MeUpdated, nil)
}
