// Package stripetest is a stand-in for the few Stripe endpoints that billing calls.
// Tests use it so that nothing ever reaches Stripe.
package stripetest

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"sync"
	"time"

	"github.com/stripe/stripe-go/v87/webhook"
)

const (
	SecretKey     = "sk_test_stub"
	WebhookSecret = "whsec_stub"
	PriceID       = "price_stub_premium"
	Product       = "prod_stub_premium"
)

type Object = map[string]any

// Server keeps its state in memory. Read or change the fields only through Lock.
type Server struct {
	sync.Mutex
	Down          bool          // answer every request with a 500
	Delay         time.Duration // before answering a list of subscriptions
	Amount        int
	Customers     map[string]bool // false once deleted
	Subscriptions map[string][]Object
	Sessions      []Object
	Requests      []Request

	replies map[string][]byte // by idempotency key
	next    int
}

type Request struct {
	Method, Path string
	Form         url.Values
}

func New() *Server {
	return &Server{Amount: 999, Customers: map[string]bool{}, Subscriptions: map[string][]Object{}, replies: map[string][]byte{}}
}

// Set replaces a customer's only subscription.
func (s *Server) Set(customer, status string, start, end time.Time, change func(Object)) {
	s.Lock()
	defer s.Unlock()
	sub := Object{"id": "sub_" + customer, "object": "subscription", "customer": customer, "status": status, "created": start.Unix(),
		"items": Object{"object": "list", "data": []Object{{"id": "si_" + customer, "object": "subscription_item",
			"current_period_start": start.Unix(), "current_period_end": end.Unix(),
			"price": Object{"id": PriceID, "object": "price", "product": Product}}}}}
	if change != nil {
		change(sub)
	}
	s.Subscriptions[customer] = []Object{sub}
}

// Count returns how many requests matched.
func (s *Server) Count(method, path string) int {
	s.Lock()
	defer s.Unlock()
	n := 0
	for _, r := range s.Requests {
		if r.Method == method && r.Path == path {
			n++
		}
	}
	return n
}

// Event builds a webhook body and the header that signs it at the given time.
func Event(id, kind, customer string, created, signed time.Time, secret string) (body, signature string) {
	raw, _ := json.Marshal(Object{"id": id, "object": "event", "type": kind, "created": created.Unix(), "livemode": false,
		"api_version": "2020-08-27", "data": Object{"object": Object{"id": "obj_" + id, "object": "subscription",
			"customer": customer, "status": "active", "metadata": Object{"profile_id": "never trusted"}}}})
	return string(raw), Sign(string(raw), signed, secret)
}

// Sign returns the Stripe-Signature header for a body.
func Sign(body string, at time.Time, secret string) string {
	return fmt.Sprintf("t=%d,v1=%x", at.Unix(), webhook.ComputeSignature(at, []byte(body), secret))
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	r.ParseForm()
	s.Lock()
	s.Requests = append(s.Requests, Request{r.Method, r.URL.Path, r.Form})
	delay := s.Delay
	s.Unlock()
	if delay > 0 && r.URL.Path == "/v1/subscriptions" {
		time.Sleep(delay)
	}
	s.Lock()
	defer s.Unlock()
	w.Header().Set("Content-Type", "application/json")
	if s.Down {
		w.Header().Set("Stripe-Should-Retry", "false")
		s.fail(w, 500, Object{"type": "api_error", "message": "stub is down"})
		return
	}
	if r.Header.Get("Authorization") != "Bearer "+SecretKey {
		s.fail(w, 401, Object{"type": "invalid_request_error"})
		return
	}
	key := r.Header.Get("Idempotency-Key")
	if saved, ok := s.replies[key]; ok && key != "" {
		w.Write(saved)
		return
	}
	customer := r.Form.Get("customer")
	if id := r.PathValue("id"); id != "" {
		customer = id
	}
	if customer != "" && !s.Customers[customer] {
		s.fail(w, 400, Object{"type": "invalid_request_error", "code": "resource_missing", "param": "customer"})
		return
	}
	s.next++
	var out any
	switch r.Method + " " + r.URL.Path {
	case "GET /v1/prices/" + PriceID:
		out = Object{"id": PriceID, "object": "price", "unit_amount": s.Amount, "currency": "cad", "product": Product,
			"recurring": Object{"interval": "month", "interval_count": 1}}
	case "POST /v1/customers":
		id := "cus_stub" + strconv.Itoa(s.next)
		s.Customers[id] = true
		out = Object{"id": id, "object": "customer"}
	case "GET /v1/subscriptions":
		out = list(s.Subscriptions[customer])
	case "GET /v1/checkout/sessions":
		out = list(slices.DeleteFunc(slices.Clone(s.Sessions), func(o Object) bool {
			return o["customer"] != customer || o["status"] != r.Form.Get("status")
		}))
	case "POST /v1/checkout/sessions":
		id := "cs_test_" + strconv.Itoa(s.next)
		expires, _ := strconv.ParseInt(r.Form.Get("expires_at"), 10, 64)
		session := Object{"id": id, "object": "checkout.session", "customer": customer, "status": "open", "expires_at": expires,
			"url": "https://checkout.stripe.test/" + id, "metadata": Object{"price_id": r.Form.Get("metadata[price_id]")}}
		s.Sessions = append(s.Sessions, session)
		out = session
	case "POST /v1/billing_portal/sessions":
		out = Object{"id": "bps_1", "object": "billing_portal.session", "url": "https://billing.stripe.test/" + customer}
	default:
		if id := r.URL.Path[len("/v1/"):]; r.Method == "DELETE" && len(id) > 10 && id[:10] == "customers/" {
			if !s.Customers[id[10:]] {
				s.fail(w, 404, Object{"type": "invalid_request_error", "code": "resource_missing", "param": "id"})
				return
			}
			s.Customers[id[10:]] = false
			out = Object{"id": id[10:], "object": "customer", "deleted": true}
			break
		}
		s.fail(w, 404, Object{"type": "invalid_request_error"})
		return
	}
	raw, _ := json.Marshal(out)
	if key != "" {
		s.replies[key] = raw
	}
	w.Write(raw)
}

func (s *Server) fail(w http.ResponseWriter, status int, e Object) {
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(Object{"error": e})
}

func list(data []Object) Object {
	if data == nil {
		data = []Object{}
	}
	return Object{"object": "list", "data": data, "has_more": false}
}
