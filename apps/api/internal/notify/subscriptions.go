package notify

import (
	"context"
	"crypto/ecdh"
	"encoding/base64"
	"net/http"
	"net/url"
	"strings"

	webpush "github.com/SherClockHolmes/webpush-go"
	"github.com/jackc/pgx/v5"

	"alter/internal/platform/auth"
	"alter/internal/platform/db"
	"alter/internal/platform/httpx"
)

const maxPushDevices = 10

func (s *Service) pushConfig(context.Context, *http.Request) (any, error) {
	w := s.Config.WebPush
	if !w.Enabled() {
		return map[string]any{"enabled": false, "public_key": ""}, nil
	}
	return map[string]any{"enabled": true, "public_key": w.PublicKey}, nil
}

// The browser supplies this URL. Only accept HTTPS on known push services.
// Compare Host (including port) so an alternative port never passes.
func validEndpoint(raw string) bool {
	if len(raw) > 2048 || !strings.HasPrefix(raw, "https://") || strings.ContainsAny(raw, "#\\ \t\r\n") {
		return false
	}
	u, err := url.Parse(raw)
	if err != nil || u.User != nil || len(u.Path) <= 1 || u.Host != u.Hostname() {
		return false
	}
	switch u.Host {
	case "fcm.googleapis.com", "updates.push.services.mozilla.com", "web.push.apple.com":
		return true
	}
	// Windows Push Notification Services assigns regional hosts.
	if label, ok := strings.CutSuffix(u.Host, ".notify.windows.com"); ok && label != "" {
		for _, c := range label {
			if !(c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '-') {
				return false
			}
		}
		return true
	}
	return false
}

func validKeys(keys webpush.Keys) bool {
	if len(keys.P256dh) != 87 || len(keys.Auth) != 22 {
		return false
	}
	secret, err := base64.RawURLEncoding.Strict().DecodeString(keys.Auth)
	if err != nil || len(secret) != 16 {
		return false
	}
	point, err := base64.RawURLEncoding.Strict().DecodeString(keys.P256dh)
	if err != nil {
		return false
	}
	_, err = ecdh.P256().NewPublicKey(point)
	return err == nil
}

func (s *Service) subscribe(ctx context.Context, r *http.Request) (any, error) {
	if !s.Config.WebPush.Enabled() {
		return nil, httpx.Conflict("push_disabled", "Device notifications are unavailable. Check your inbox in Say Hi For Me.")
	}
	sub, err := httpx.Decode[webpush.Subscription](r)
	if err != nil {
		return nil, err
	}
	if !validEndpoint(sub.Endpoint) || !validKeys(sub.Keys) {
		return nil, httpx.Invalid("This browser subscription is invalid. Turn on notifications again.")
	}
	profile := auth.Profile(ctx).ID
	return nil, db.Tx(ctx, s.DB, func(tx pgx.Tx) error {
		// Serialize registrations per member so a burst cannot bypass the device limit.
		if _, err := tx.Exec(ctx, `SELECT id FROM profiles WHERE id = $1 FOR UPDATE`, profile); err != nil {
			return err
		}
		// A shared browser may change accounts. An endpoint alone is insufficient
		// to take it over. The browser must also present the existing device keys.
		tag, err := tx.Exec(ctx, `INSERT INTO push_subscriptions (endpoint, profile_id, p256dh, auth)
			VALUES ($1, $2, $3, $4) ON CONFLICT (endpoint) DO UPDATE
			SET profile_id = EXCLUDED.profile_id, p256dh = EXCLUDED.p256dh, auth = EXCLUDED.auth, updated_at = now()
			WHERE push_subscriptions.profile_id = EXCLUDED.profile_id OR
			(push_subscriptions.p256dh = EXCLUDED.p256dh AND push_subscriptions.auth = EXCLUDED.auth)`,
			sub.Endpoint, profile, sub.Keys.P256dh, sub.Keys.Auth)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return httpx.Invalid("This subscription has changed. Reset browser notifications and try again.")
		}
		_, err = tx.Exec(ctx, `DELETE FROM push_subscriptions WHERE profile_id = $1 AND endpoint IN
			(SELECT endpoint FROM push_subscriptions WHERE profile_id = $1 ORDER BY updated_at DESC, endpoint OFFSET $2)`,
			profile, maxPushDevices)
		return err
	})
}

func (s *Service) unsubscribeDevice(ctx context.Context, r *http.Request) (any, error) {
	// Distinguish a missing endpoint from a supplied but empty one. Treating an
	// invalid exception as absent would remove the current device too.
	in, err := httpx.Decode[map[string]string](r)
	if err != nil {
		return nil, err
	}
	for key := range in {
		if key != "scope" && key != "endpoint" {
			return nil, httpx.Invalid("Choose which devices to remove.")
		}
	}
	scope, scoped := in["scope"]
	endpoint, specified := in["endpoint"]
	if specified && !validEndpoint(endpoint) {
		return nil, httpx.Invalid("This subscription address is invalid. Reset notifications in your browser.")
	}
	profile := auth.Profile(ctx).ID
	switch {
	case !scoped && specified:
		_, err = s.DB.Exec(ctx, `DELETE FROM push_subscriptions WHERE profile_id = $1 AND endpoint = $2`, profile, endpoint)
	case scope == "others" && specified:
		_, err = s.DB.Exec(ctx, `DELETE FROM push_subscriptions WHERE profile_id = $1 AND endpoint <> $2`, profile, endpoint)
	case (scope == "all" || scope == "others") && !specified:
		_, err = s.DB.Exec(ctx, `DELETE FROM push_subscriptions WHERE profile_id = $1`, profile)
	default:
		return nil, httpx.Invalid("Choose this device, other devices or all devices.")
	}
	return nil, err
}
