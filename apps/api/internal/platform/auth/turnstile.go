package auth

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/google/uuid"

	"alter/internal/platform/httpx"
)

const siteverifyURL = "https://challenges.cloudflare.com/turnstile/v0/siteverify"

var (
	errVerificationRequired = httpx.Error{Status: http.StatusForbidden, Code: "verification_required", Message: "Complete the security check to continue."}
	errVerificationFailed   = httpx.Error{Status: http.StatusForbidden, Code: "verification_failed", Message: "The security check didn’t pass. Try again."}
)

func sessionID(c claims) (uuid.UUID, error) {
	id, err := uuid.Parse(c.SessionID)
	if err != nil || id == uuid.Nil || len(c.SessionID) != 36 {
		return uuid.Nil, ErrUnauthenticated
	}
	return id, nil
}

// SessionVerifier checks a signed Supabase session without calling Authenticate,
// which can create a new member. The session ID stays stable across JWT refreshes.
func (s *Service) SessionVerifier(transport http.RoundTripper) http.Handler {
	client := &http.Client{
		Timeout: 8 * time.Second, Transport: transport,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	return httpx.Handle(func(ctx context.Context, r *http.Request) (any, error) {
		c, err := s.verify(bearer(r))
		if err != nil {
			return nil, err
		}
		if s.cfg.TurnstileSecret == "" {
			return nil, nil
		}
		id, err := sessionID(c)
		if err != nil {
			return nil, err
		}
		in, err := httpx.Decode[struct {
			Token string `json:"token"`
		}](r)
		if err != nil {
			return nil, err
		}
		if len(in.Token) > 2048 || strings.TrimSpace(in.Token) == "" || !s.checkProof(ctx, client, in.Token) {
			return nil, errVerificationFailed
		}
		_, err = s.pool.Exec(ctx, `INSERT INTO verified_sessions (session_id) VALUES ($1) ON CONFLICT DO NOTHING`, id)
		return nil, err
	})
}

func (s *Service) checkProof(ctx context.Context, client *http.Client, token string) bool {
	form := url.Values{"secret": {s.cfg.TurnstileSecret}, "response": {token}}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, siteverifyURL, strings.NewReader(form.Encode()))
	if err != nil {
		return false
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	res, err := client.Do(req)
	if err != nil {
		return false
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return false
	}
	var proof struct {
		Success  bool   `json:"success"`
		Hostname string `json:"hostname"`
		Action   string `json:"action"`
	}
	const maxResponse = 32 << 10
	body, err := io.ReadAll(io.LimitReader(res.Body, maxResponse+1))
	return err == nil && len(body) <= maxResponse && json.Unmarshal(body, &proof) == nil &&
		proof.Success && proof.Action == "google_login" && s.cfg.TurnstileHost != "" && proof.Hostname == s.cfg.TurnstileHost
}
