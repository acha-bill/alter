package notify

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/mail"
	"net/url"
	"slices"
	"strings"
)

type cloudflareMailer struct {
	account, token, from string
	client               *http.Client
}

// Cloudflare assigns its own message ID. Unlike Resend, its send endpoint
// does not document an idempotency key. Never follow redirects or replay an
// ambiguous 2xx response automatically.
func (c *cloudflareMailer) Send(ctx context.Context, m Email) (string, error) {
	from, err := mail.ParseAddress(c.from)
	if err != nil {
		return "", Permanent{errors.New("EMAIL_FROM is not an address")}
	}
	to, err := mail.ParseAddress(m.To)
	if err != nil {
		return "", Permanent{errors.New("the recipient is not an address")}
	}
	var sender any = from.Address
	if from.Name != "" {
		sender = map[string]string{"address": from.Address, "name": from.Name}
	}
	body, err := json.Marshal(map[string]any{
		"from": sender,
		"to":   to.Address, "subject": oneLine(m.Subject),
		"text": m.Text, "html": m.HTML, "headers": m.headers(),
	})
	if err != nil {
		return "", Permanent{errors.New("could not encode the email")}
	}
	endpoint := "https://api.cloudflare.com/client/v4/accounts/" + url.PathEscape(c.account) + "/email/sending/send"
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return "", Permanent{errors.New("could not prepare Cloudflare email request")}
	}
	req.Header.Set("Authorization", "Bearer "+c.token)
	req.Header.Set("Content-Type", "application/json")
	res, err := c.client.Do(req)
	if err != nil {
		return "", errors.New("Cloudflare email service could not be reached")
	}
	defer res.Body.Close()
	switch {
	case res.StatusCode == http.StatusConflict, res.StatusCode == http.StatusTooManyRequests,
		res.StatusCode == http.StatusRequestTimeout, res.StatusCode >= 500:
		return "", fmt.Errorf("Cloudflare email service answered %d", res.StatusCode)
	case res.StatusCode < 200 || res.StatusCode >= 300:
		return "", Permanent{fmt.Errorf("Cloudflare email service refused with %d", res.StatusCode)}
	}

	var out struct {
		Success bool
		Errors  []json.RawMessage
		Result  struct {
			ID                string `json:"message_id"`
			Delivered, Queued []string
			Bounced           []string `json:"permanent_bounces"`
			Suppressed        []string `json:"suppressed_recipients"`
		}
	}
	data, err := io.ReadAll(io.LimitReader(res.Body, 64<<10))
	if err != nil || json.Unmarshal(data, &out) != nil || !out.Success || len(out.Errors) > 0 {
		return "", Permanent{errors.New("Cloudflare did not confirm email acceptance")}
	}
	if len(out.Result.Bounced) > 0 || len(out.Result.Suppressed) > 0 {
		return "", Permanent{errors.New("Cloudflare bounced or suppressed the email")}
	}
	matches := func(address string) bool { return strings.EqualFold(to.Address, address) }
	if strings.TrimSpace(out.Result.ID) == "" ||
		(!slices.ContainsFunc(out.Result.Delivered, matches) && !slices.ContainsFunc(out.Result.Queued, matches)) {
		return "", Permanent{errors.New("Cloudflare did not confirm the intended recipient")}
	}
	return out.Result.ID, nil
}
