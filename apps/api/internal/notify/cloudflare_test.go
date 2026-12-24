package notify

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"

	"alter/internal/platform/config"
)

type cloudflareTransport func(*http.Request) (*http.Response, error)

func (f cloudflareTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestCloudflareEmail(t *testing.T) {
	t.Parallel()
	cfg := config.Email{CloudflareAccountID: "account", CloudflareAPIToken: "test-token",
		From: "Say Hi For Me <hello@example.test>"}
	m := Email{To: "maya@example.test", Subject: "Your update", HTML: "<p>private</p>", Text: "private",
		UnsubscribeURL: "https://example.test/v1/unsubscribe/test"}
	const accepted = `{"success":true,"result":{"message_id":"abc","queued":["maya@example.test"]}}`
	for _, tc := range []struct {
		name          string
		code          int
		body          string
		ok, permanent bool
	}{
		{"queued", 200, accepted, true, false},
		{"delivered", 200, strings.Replace(accepted, "queued", "delivered", 1), true, false},
		{"bounced", 200, strings.Replace(accepted, "queued", "permanent_bounces", 1), false, true},
		{"suppressed", 200, strings.Replace(accepted, "queued", "suppressed_recipients", 1), false, true},
		{"other address", 200, strings.Replace(accepted, "maya", "alex", 1), false, true},
		{"missing ID", 200, strings.Replace(accepted, "abc", "", 1), false, true},
		{"no confirmation", 200, `{"success":false,"errors":[{"message":"private"}]}`, false, true},
		{"truncated", 200, `{"success":true`, false, true},
		{"invalid", 400, "private", false, true},
		{"not entitled", 403, "private", false, true},
		{"redirect", 307, "", false, true},
		{"not ready", 409, "", false, false},
		{"throttled", 429, "", false, false},
		{"unavailable", 503, "", false, false},
		{"transport failure", 0, "", false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := NewMailer(cfg).(*cloudflareMailer)
			calls := 0
			c.client.Transport = cloudflareTransport(func(r *http.Request) (*http.Response, error) {
				calls++
				if r.Method != http.MethodPost || r.URL.String() != "https://api.cloudflare.com/client/v4/accounts/account/email/sending/send" ||
					r.Header.Get("Content-Type") != "application/json" || r.Header.Get("Authorization") != "Bearer "+cfg.CloudflareAPIToken {
					t.Fatal("unexpected Cloudflare request")
				}
				var got struct {
					From                    struct{ Address, Name string }
					To, Subject, Text, HTML string
					Headers                 map[string]string
				}
				if json.NewDecoder(r.Body).Decode(&got) != nil || got.From.Address != "hello@example.test" ||
					got.From.Name != "Say Hi For Me" || got.To != m.To || got.Subject != m.Subject || got.HTML != m.HTML ||
					got.Text != m.Text || got.Headers["List-Unsubscribe"] != "<"+m.UnsubscribeURL+">" ||
					got.Headers["List-Unsubscribe-Post"] != "List-Unsubscribe=One-Click" {
					t.Fatal("invalid Cloudflare message")
				}
				if tc.code == 0 {
					return nil, errors.New("private " + m.To + cfg.CloudflareAPIToken)
				}
				return &http.Response{StatusCode: tc.code, Header: http.Header{"Location": {"https://other.example.test"}},
					Body: io.NopCloser(strings.NewReader(tc.body))}, nil
			})
			id, err := c.Send(context.Background(), m)
			var permanent Permanent
			if calls != 1 || (err == nil) != tc.ok || (id == "abc") != tc.ok || errors.As(err, &permanent) != tc.permanent {
				t.Fatal("incorrect delivery result or retry classification")
			}
			if err != nil && (strings.Contains(err.Error(), m.To) || strings.Contains(err.Error(), "private") ||
				strings.Contains(err.Error(), cfg.CloudflareAPIToken)) {
				t.Fatal("provider failure exposed private information")
			}
		})
	}
}
