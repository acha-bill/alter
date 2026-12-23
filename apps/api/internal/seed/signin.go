package seed

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
)

// localPassword opens the few test members a person can sign in as. It is public,
// so it is only ever set on an auth server that runs on this machine.
const localPassword = "try-alter-locally"

// localAuth reports whether base is the auth server of the local stack. A
// development setup may point at a hosted project, which must never get an
// account whose password is in the source code.
func localAuth(base string) bool {
	u, err := url.Parse(base)
	if err != nil {
		return false
	}
	switch u.Hostname() {
	case "localhost", "127.0.0.1", "::1", "auth":
		return true
	}
	return false
}

// createSignIns runs in the worker, because the auth server starts after `alter
// migrate`. It repeats until every sign-in exists.
func (s *Service) createSignIns(ctx context.Context) error {
	if s.signIns || !s.on() || !localAuth(s.Config.Auth.AdminURL) {
		return nil
	}
	for _, p := range people {
		if p.login == "" {
			continue
		}
		// One that was deleted in the app stays deleted.
		var exists bool
		if err := s.DB.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM profiles WHERE auth_subject = $1 AND synthetic AND deleted_at IS NULL)`, p.subject()).Scan(&exists); err != nil {
			return err
		}
		if !exists {
			continue
		}
		body, _ := json.Marshal(map[string]any{"id": p.subject(), "email": p.login, "password": localPassword, "email_confirm": true})
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.Config.Auth.AdminURL+"/admin/users", bytes.NewReader(body))
		if err != nil {
			return err
		}
		req.Header.Set("Authorization", "Bearer "+s.Config.Auth.ServiceRoleKey)
		req.Header.Set("Content-Type", "application/json")
		res, err := s.http.Do(req)
		if err != nil {
			return errors.New("create test sign-in: the auth service did not answer")
		}
		io.Copy(io.Discard, io.LimitReader(res.Body, 64<<10))
		res.Body.Close()
		// 422 means the address is registered already.
		if res.StatusCode/100 != 2 && res.StatusCode != http.StatusUnprocessableEntity {
			return fmt.Errorf("create test sign-in: the auth service answered %d", res.StatusCode)
		}
	}
	s.signIns = true
	return nil
}
