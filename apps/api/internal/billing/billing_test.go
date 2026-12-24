package billing_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"alter/internal/analytics"
	"alter/internal/billing"
	"alter/internal/billing/stripetest"
	"alter/internal/entitlement"
	"alter/internal/notify"
	"alter/internal/platform/config"
	"alter/internal/platform/db"
	"alter/internal/platform/testkit"
)

var (
	ctx  = context.Background()
	stub = stripetest.New()
)

// All tests share one stand-in for Stripe, except those that change how it behaves.
func TestMain(m *testing.M) {
	server := httptest.NewServer(stub)
	os.Setenv("STRIPE_API_BASE", server.URL)
	code := m.Run()
	server.Close()
	os.Exit(code)
}

type world struct {
	*testkit.Env
	billing *billing.Service
	plans   *entitlement.Service
}

func setup(t *testing.T, enabled bool) world {
	e := testkit.New(t)
	if enabled {
		e.Deps.Config.Stripe = config.Stripe{SecretKey: stripetest.SecretKey, WebhookSecret: stripetest.WebhookSecret, PriceID: stripetest.PriceID}
	}
	plans := entitlement.New(e.Deps)
	b := billing.New(e.Deps, plans, analytics.New(e.Deps), notify.New(e.Deps))
	e.Use(b)
	return world{e, b, plans}
}

type redirect struct{ URL string }

// customer opens checkout and returns the Stripe customer it created.
func (w world) customer(t *testing.T, m testkit.Member) (id string) {
	t.Helper()
	testkit.Call[redirect](t, w.Env, m, "POST", "/v1/billing/checkout", nil, 200)
	if err := w.Deps.DB.QueryRow(ctx, `SELECT stripe_customer_id FROM subscriptions WHERE profile_id = $1`, m.ID).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

func (w world) post(t *testing.T, body, signature string) testkit.Response {
	t.Helper()
	r := httptest.NewRequest("POST", "/v1/billing/webhook", strings.NewReader(body))
	r.Header.Set("Stripe-Signature", signature)
	rec := httptest.NewRecorder()
	w.Router().(http.Handler).ServeHTTP(rec, r)
	return testkit.Response{Status: rec.Code, Header: rec.Header(), Body: rec.Body.Bytes()}
}

func (w world) event(t *testing.T, id, kind, customer string, created time.Time) {
	t.Helper()
	body, sig := stripetest.Event(id, kind, customer, created, time.Now(), stripetest.WebhookSecret)
	if res := w.post(t, body, sig); res.Status != 200 {
		t.Fatalf("webhook: %d %s", res.Status, res.Body)
	}
}

func (w world) plan(t *testing.T, m testkit.Member, want string) billing.View {
	t.Helper()
	v := testkit.Call[billing.View](t, w.Env, m, "GET", "/v1/billing", nil, 200)
	if v.Plan != want {
		t.Fatalf("plan is %s, want %s (%s)", v.Plan, want, v.Status)
	}
	return v
}

func (w world) count(t *testing.T, sql string, args ...any) (n int) {
	t.Helper()
	if err := w.Deps.DB.QueryRow(ctx, sql, args...).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestWithoutStripe(t *testing.T) {
	t.Parallel()
	w := setup(t, false)
	maya := w.Member(t, "Maya")
	v := w.plan(t, maya, "free")
	if v.Enabled || v.Price.Amount != 999 || v.Price.Currency != "CAD" || *v.Usage.Intentions.Limit != 1 || *v.Usage.Messages.Limit != 100 {
		t.Fatalf("%+v", v)
	}
	for _, path := range []string{"checkout", "portal"} {
		if res := w.Do(t, maya, "POST", "/v1/billing/"+path, nil); res.Status != 503 || res.ErrorCode() != "billing_disabled" {
			t.Error(path, res.Status, string(res.Body))
		}
	}
	if res := w.post(t, "{}", ""); res.Status != 503 {
		t.Error(res.Status)
	}
	if res := w.DoToken(t, "", "GET", "/v1/billing", nil); res.Status != 401 {
		t.Error(res.Status)
	}
}

func TestCheckoutUsesOnlyTheServersPrice(t *testing.T) {
	t.Parallel()
	w := setup(t, true)
	maya := w.Member(t, "Maya")
	first := testkit.Call[redirect](t, w.Env, maya, "POST", "/v1/billing/checkout",
		map[string]any{"price_id": "price_cheap", "amount": 1, "currency": "usd", "customer": "cus_other", "quantity": 0}, 200)
	cus := w.customer(t, maya)
	stub.Lock()
	var form map[string][]string
	n := 0
	for _, r := range stub.Requests {
		if r.Method == "POST" && r.Path == "/v1/checkout/sessions" && r.Form.Get("customer") == cus {
			form, n = r.Form, n+1
		}
	}
	stub.Unlock()
	if n != 1 {
		t.Fatalf("%d sessions: an open one should be reused", n)
	}
	for key, want := range map[string]string{"line_items[0][price]": stripetest.PriceID, "line_items[0][quantity]": "1",
		"mode": "subscription", "client_reference_id": maya.ID.String(), "adaptive_pricing[enabled]": "false"} {
		if len(form[key]) != 1 || form[key][0] != want {
			t.Errorf("%s = %v", key, form[key])
		}
	}
	for key := range form {
		if strings.Contains(key, "trial") || strings.Contains(key, "price_data") {
			t.Error("unexpected", key)
		}
	}
	if again := testkit.Call[redirect](t, w.Env, maya, "POST", "/v1/billing/checkout", nil, 200); again != first {
		t.Error("a second tab got another session")
	}
	w.plan(t, maya, "free") // opening checkout grants nothing
}

func TestWrongConfiguredPriceSellsNothing(t *testing.T) {
	own := stripetest.New()
	own.Amount = 100
	server := httptest.NewServer(own)
	defer server.Close()
	t.Setenv("STRIPE_API_BASE", server.URL)
	w := setup(t, true)
	maya := w.Member(t, "Maya")
	if res := w.Do(t, maya, "POST", "/v1/billing/checkout", nil); res.Status != 502 || res.ErrorCode() != "billing_unavailable" {
		t.Fatal(res.Status, string(res.Body))
	}
	if own.Count("POST", "/v1/checkout/sessions") != 0 {
		t.Fatal("a session was created")
	}
}

func TestWebhookRejectsForgeries(t *testing.T) {
	t.Parallel()
	w := setup(t, true)
	maya := w.Member(t, "Maya")
	cus := w.customer(t, maya)
	now := time.Now()
	good, sig := stripetest.Event("evt_forged", "customer.subscription.updated", cus, now, now, stripetest.WebhookSecret)
	_, wrong := stripetest.Event("evt_forged", "customer.subscription.updated", cus, now, now, "whsec_other")
	_, old := stripetest.Event("evt_forged", "customer.subscription.updated", cus, now, now.Add(-6*time.Minute), stripetest.WebhookSecret)
	live := strings.Replace(good, `"livemode":false`, `"livemode":true`, 1)
	for name, c := range map[string][2]string{
		"no signature": {good, ""}, "wrong secret": {good, wrong}, "old timestamp": {good, old},
		"changed body": {strings.Replace(good, "active", "Active", 1), sig}, "live event": {live, sign(live, now)},
	} {
		if res := w.post(t, c[0], c[1]); res.Status != 400 {
			t.Errorf("%s: %d", name, res.Status)
		}
	}
	if n := w.count(t, `SELECT count(*) FROM billing_events`); n != 0 {
		t.Fatal("a forged event was stored")
	}
	if res := w.post(t, good, sig); res.Status != 200 {
		t.Fatal(res.Status)
	}
}

func sign(body string, at time.Time) string {
	return stripetest.Sign(body, at, stripetest.WebhookSecret)
}

func TestReplayedAndReorderedEvents(t *testing.T) {
	t.Parallel()
	w := setup(t, true)
	maya, noah := w.Member(t, "Maya"), w.Member(t, "Noah")
	cus := w.customer(t, maya)
	w.customer(t, noah)
	now := w.Clock.Now()
	stub.Set(cus, "active", now, now.AddDate(0, 1, 0), nil)

	for range 3 {
		w.event(t, "evt_a_"+cus, "customer.subscription.created", cus, now)
	}
	if n := w.count(t, `SELECT count(*) FROM river_job WHERE kind = 'billing.sync'`); n != 1 {
		t.Fatalf("%d syncs for one event", n)
	}
	w.WorkJobs(t)
	v := w.plan(t, maya, "premium")
	if v.RenewsAt == nil || v.CancelsAtPeriodEnd || v.Usage.Discoveries.Limit != nil || *v.Usage.Intentions.Limit != 10 {
		t.Fatalf("%+v", v)
	}
	w.plan(t, noah, "free")
	if res := w.Do(t, maya, "POST", "/v1/billing/checkout", nil); res.Status != 409 {
		t.Error("bought twice:", res.Status)
	}

	// The subscription ends. An older "updated: active" arrives after "deleted".
	stub.Set(cus, "canceled", now, now.AddDate(0, 1, 0), nil)
	w.event(t, "evt_c_"+cus, "customer.subscription.deleted", cus, now.Add(2*time.Hour))
	w.event(t, "evt_b_"+cus, "customer.subscription.updated", cus, now.Add(time.Hour))
	w.WorkJobs(t)
	w.plan(t, maya, "free")
	var last time.Time
	w.Deps.DB.QueryRow(ctx, `SELECT last_event_at FROM subscriptions WHERE profile_id = $1`, maya.ID).Scan(&last)
	if last.Unix() != now.Add(2*time.Hour).Unix() {
		t.Error("last_event_at moved backwards")
	}
	for name, want := range map[string]int{"premium_started": 1, "premium_ended": 1, "checkout_started": 2} {
		if n := w.count(t, `SELECT count(*) FROM analytics_events WHERE name = $1`, name); n != want {
			t.Errorf("%s recorded %d times", name, n)
		}
	}

	// Someone who is not our customer, and an event type we do not use.
	w.event(t, "evt_u_"+cus, "customer.subscription.created", "cus_unknown", now)
	w.event(t, "evt_x_"+cus, "product.updated", cus, now)
	if n := w.count(t, `SELECT count(*) FROM river_job WHERE kind = 'billing.sync' AND state = 'available'`); n != 0 {
		t.Error("an irrelevant event caused work")
	}
}

func TestOtherProductsGrantNothing(t *testing.T) {
	t.Parallel()
	w := setup(t, true)
	maya := w.Member(t, "Maya")
	cus := w.customer(t, maya)
	now := w.Clock.Now()
	stub.Set(cus, "active", now, now.AddDate(0, 1, 0), func(o stripetest.Object) {
		o["items"].(stripetest.Object)["data"].([]stripetest.Object)[0]["price"].(stripetest.Object)["product"] = "prod_cheap"
	})
	w.event(t, "evt_"+cus, "customer.subscription.created", cus, now)
	w.WorkJobs(t)
	w.plan(t, maya, "free")
}

func TestPortalOpensOnlyYourOwnAccount(t *testing.T) {
	t.Parallel()
	w := setup(t, true)
	maya, noah := w.Member(t, "Maya"), w.Member(t, "Noah")
	cus := w.customer(t, maya)
	if res := w.Do(t, noah, "POST", "/v1/billing/portal", map[string]string{"customer": cus}); res.Status != 409 || strings.Contains(string(res.Body), cus) {
		t.Fatal(res.Status, string(res.Body))
	}
	noahs := w.customer(t, noah)
	got := testkit.Call[redirect](t, w.Env, noah, "POST", "/v1/billing/portal", map[string]string{"customer": cus}, 200)
	if !strings.HasSuffix(got.URL, noahs) || noahs == cus {
		t.Fatal(got.URL)
	}
}

func TestDowngradeKeepsEverything(t *testing.T) {
	t.Parallel()
	w := setup(t, true)
	maya, noah := w.MemberWithAgent(t, "Maya", "Fern"), w.Member(t, "Noah")
	cus := w.customer(t, maya)
	now := w.Clock.Now()
	stub.Set(cus, "active", now, now.AddDate(0, 1, 0), nil)
	w.event(t, "evt_1_"+cus, "invoice.paid", cus, now)
	w.WorkJobs(t)

	ids := make([]uuid.UUID, 4)
	for i := range ids {
		ids[i] = uuid.New()
		w.Exec(t, `INSERT INTO intentions (id, profile_id, category, objective, status, updated_at, activated_at)
			VALUES ($1, $2, 'sports', 'Play', 'active', $3, $4)`,
			ids[i], maya.ID, now.Add(-4*time.Hour), now.Add(time.Duration(i-3)*time.Hour))
	}
	a, b := maya.ID, noah.ID
	if a.String() > b.String() {
		a, b = b, a
	}
	w.Exec(t, `UPDATE agents SET accent = 'gold', home_theme = 'library'`)
	w.Exec(t, `INSERT INTO connections (a_id, b_id, category) VALUES ($1, $2, 'sports')`, a, b)
	w.Exec(t, `INSERT INTO conversations (kind, connection_id) SELECT 'direct', id FROM connections`)
	w.Exec(t, `INSERT INTO conversation_members (conversation_id, profile_id) SELECT c.id, p.id FROM conversations c, profiles p`)
	w.Exec(t, `INSERT INTO messages (conversation_id, sender_id, client_id, body) SELECT id, $1, gen_random_uuid(), 'hi' FROM conversations`, maya.ID)
	w.Exec(t, `INSERT INTO memories (profile_id, category, key, body, source) VALUES ($1, 'interests', 'k', 'Tennis', 'manual')`, maya.ID)

	// Cancelling at the end of the period changes nothing yet. Newer accounts use cancel_at.
	stub.Set(cus, "active", now, now.AddDate(0, 1, 0), func(o stripetest.Object) { o["cancel_at"] = now.AddDate(0, 1, 0).Unix() })
	w.event(t, "evt_2_"+cus, "customer.subscription.updated", cus, now)
	w.WorkJobs(t)
	if v := w.plan(t, maya, "premium"); !v.CancelsAtPeriodEnd || v.RenewsAt == nil {
		t.Fatalf("%+v", v)
	}
	if n := w.count(t, `SELECT count(*) FROM intentions WHERE status = 'active'`); n != 4 {
		t.Fatal(n)
	}

	stub.Set(cus, "canceled", now, now.AddDate(0, 1, 0), nil)
	w.event(t, "evt_3_"+cus, "customer.subscription.deleted", cus, now)
	w.WorkJobs(t)
	w.plan(t, maya, "free")
	if n := w.count(t, `SELECT count(*) FROM intentions WHERE status = 'active' AND id = $1`, ids[3]); n != 1 {
		t.Error("the most recently activated intention was not kept")
	}
	if n := w.count(t, `SELECT count(*) FROM intentions WHERE status = 'paused' AND status_reason <> ''`); n != 3 {
		t.Error("paused:", n)
	}
	if n := w.count(t, `SELECT count(*) FROM agents, connections c, conversation_members m, messages, memories
		WHERE accent = 'gold' AND home_theme = 'library' AND c.ended_at IS NULL AND m.left_at IS NULL`); n != 2 {
		t.Error("something else changed:", n)
	}
	var title, body string
	if err := w.Deps.DB.QueryRow(ctx, `SELECT title, body FROM notifications WHERE title = 'Premium has ended'`).Scan(&title, &body); err != nil || !strings.Contains(body, "paused 3") || !strings.Contains(body, "most recently updated or activated") {
		t.Error(err, body)
	}
	// The member swaps: pause the one that stayed, start another.
	w.Exec(t, `UPDATE intentions SET status = 'paused' WHERE id = $1`, ids[3])
	if err := db.Tx(ctx, w.Deps.DB, func(tx pgx.Tx) error {
		return w.plans.Consume(ctx, tx, maya.ID, entitlement.Intention, ids[0].String())
	}); err != nil {
		t.Error(err)
	}
}

func TestFailedPaymentHasAGracePeriod(t *testing.T) {
	t.Parallel()
	w := setup(t, true)
	maya := w.Member(t, "Maya")
	cus := w.customer(t, maya)
	now := w.Clock.Now()
	stub.Set(cus, "active", now, now.AddDate(0, 1, 0), nil)
	w.event(t, "evt_1_"+cus, "invoice.paid", cus, now)
	w.WorkJobs(t)
	stub.Set(cus, "past_due", now, now.AddDate(0, 1, 0), nil)
	w.event(t, "evt_2_"+cus, "invoice.payment_failed", cus, now)
	w.event(t, "evt_3_"+cus, "customer.subscription.updated", cus, now)
	w.WorkJobs(t)
	if v := w.plan(t, maya, "premium"); v.Status != "past_due" || v.RenewsAt != nil {
		t.Fatalf("%+v", v)
	}
	if n := w.count(t, `SELECT count(*) FROM notifications WHERE title LIKE '%did not go through'`); n != 1 {
		t.Fatal(n, "payment notices")
	}
	w.Clock.Advance(7*24*time.Hour + time.Minute)
	w.plan(t, maya, "free")
	for range 2 { // no event arrives when grace runs out: the hourly job notices, once
		if _, err := w.Deps.Jobs.Insert(ctx, billing.ReconcileArgs{}, nil); err != nil {
			t.Fatal(err)
		}
		w.WorkJobs(t)
	}
	if n := w.count(t, `SELECT count(*) FROM notifications WHERE title = 'Premium has ended'`); n != 1 {
		t.Fatal(n, "end notices")
	}
	if n := w.count(t, `SELECT count(*) FROM analytics_events WHERE name = 'premium_ended'`); n != 1 {
		t.Fatal(n, "end events")
	}
	// The card works again.
	later := w.Clock.Now()
	stub.Set(cus, "active", now, later.AddDate(0, 1, 0), nil)
	w.event(t, "evt_4_"+cus, "invoice.paid", cus, later)
	w.WorkJobs(t)
	w.plan(t, maya, "premium")
}

func TestReconcileRepairsLostWebhooks(t *testing.T) {
	t.Parallel()
	w := setup(t, true)
	maya := w.Member(t, "Maya")
	cus := w.customer(t, maya)
	now := w.Clock.Now()
	run := func() {
		t.Helper()
		if _, err := w.Deps.Jobs.Insert(ctx, billing.ReconcileArgs{}, nil); err != nil {
			t.Fatal(err)
		}
		w.WorkJobs(t)
	}
	stub.Set(cus, "active", now, now.AddDate(0, 1, 0), nil)
	run()
	w.plan(t, maya, "premium")
	stub.Set(cus, "canceled", now, now.AddDate(0, 1, 0), nil)
	w.Clock.Advance(7 * time.Hour)
	run()
	w.plan(t, maya, "free")

	// The customer was removed in Stripe: checkout makes a new one.
	stub.Lock()
	stub.Customers[cus] = false
	stub.Unlock()
	if fresh := w.customer(t, maya); fresh == cus {
		t.Error("the deleted customer was reused")
	}
}

func TestStripeOutageIsRetried(t *testing.T) {
	own := stripetest.New()
	server := httptest.NewServer(own)
	defer server.Close()
	t.Setenv("STRIPE_API_BASE", server.URL)
	w := setup(t, true)
	maya := w.Member(t, "Maya")
	cus := w.customer(t, maya)
	now := w.Clock.Now()
	own.Set(cus, "active", now, now.AddDate(0, 1, 0), nil)
	down := func(v bool) { own.Lock(); own.Down = v; own.Unlock() }
	down(true)
	w.event(t, "evt_1", "invoice.paid", cus, now)
	if failures := w.TryJobs(t); len(failures) != 1 {
		t.Fatal(failures)
	}
	if res := w.Do(t, maya, "POST", "/v1/billing/portal", nil); res.Status != 502 {
		t.Error(res.Status)
	}
	w.plan(t, maya, "free")
	down(false)
	w.WorkJobs(t)
	w.plan(t, maya, "premium")
}

func TestClosingAnAccountEndsBilling(t *testing.T) {
	t.Parallel()
	w := setup(t, true)
	maya, noah := w.Member(t, "Maya"), w.Member(t, "Noah")
	cus := w.customer(t, maya)
	for _, m := range []testkit.Member{maya, noah} { // Noah never paid
		if err := db.Tx(ctx, w.Deps.DB, func(tx pgx.Tx) error {
			if err := w.billing.CloseAccount(ctx, tx, m.ID); err != nil {
				return err
			}
			_, err := tx.Exec(ctx, `DELETE FROM profiles WHERE id = $1`, m.ID)
			return err
		}); err != nil {
			t.Fatal(err)
		}
	}
	w.WorkJobs(t)
	stub.Lock()
	defer stub.Unlock()
	if alive := stub.Customers[cus]; alive {
		t.Fatal("the customer still exists")
	}
}

func TestLocalSwitch(t *testing.T) {
	t.Parallel()
	w := setup(t, false)
	maya := w.Member(t, "Maya")
	for _, c := range []struct {
		on   bool
		want string
	}{{true, "premium"}, {true, "premium"}, {false, "free"}} {
		if err := w.billing.SetPremium(ctx, strings.ToUpper(maya.Email), c.on); err != nil {
			t.Fatal(err)
		}
		w.plan(t, maya, c.want)
	}
	if err := w.billing.SetPremium(ctx, "nobody@example.test", true); err == nil {
		t.Error("unknown member accepted")
	}
	w.Exec(t, `UPDATE subscriptions SET stripe_subscription_id = 'sub_real', status = 'active'`)
	if err := w.billing.SetPremium(ctx, maya.Email, false); err == nil {
		t.Error("a real subscription was changed")
	}
}

func TestLocalSwitchIsRefusedInProduction(t *testing.T) {
	t.Setenv("STRIPE_API_BASE", "")
	e := testkit.New(t)
	maya := e.Member(t, "Maya")
	for _, env := range []string{config.Staging, config.Production} {
		e.Deps.Config.Env = env
		s := billing.New(e.Deps, entitlement.New(e.Deps), analytics.New(e.Deps), notify.New(e.Deps))
		if err := s.SetPremium(ctx, maya.Email, true); err == nil {
			t.Error("allowed in", env)
		}
	}
	var n int
	e.Deps.DB.QueryRow(ctx, `SELECT count(*) FROM subscriptions`).Scan(&n)
	if n != 0 {
		t.Error("a plan was written")
	}
	t.Setenv("STRIPE_API_BASE", "http://127.0.0.1:1")
	defer func() {
		if recover() == nil {
			t.Error("a stand-in for Stripe was accepted in production")
		}
	}()
	billing.New(e.Deps, entitlement.New(e.Deps), nil, nil)
}

func TestViewMatchesTheContract(t *testing.T) {
	t.Parallel()
	w := setup(t, false)
	res := w.Do(t, w.Member(t, "Maya"), "GET", "/v1/billing", nil)
	var v map[string]any
	json.Unmarshal(res.Body, &v)
	for _, key := range []string{"plan", "enabled", "status", "price", "renews_at", "cancels_at_period_end", "usage"} {
		if _, ok := v[key]; !ok {
			t.Error("missing", key)
		}
	}
}
