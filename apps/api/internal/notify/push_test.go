package notify_test

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"io"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	webpush "github.com/SherClockHolmes/webpush-go"
	"github.com/jackc/pgx/v5"

	"alter/internal/peopletest"
	"alter/internal/platform/config"
	"alter/internal/platform/testkit"
)

const pushPath = "/v1/notifications/push"

type pushNetwork func(*http.Request) (*http.Response, error)

func (f pushNetwork) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func keys(t *testing.T) config.WebPush {
	t.Helper()
	private, public, err := webpush.GenerateVAPIDKeys()
	if err != nil {
		t.Fatal(err)
	}
	return config.WebPush{PublicKey: public, PrivateKey: private, Subject: "https://sayhiforme.com"}
}

func device(t *testing.T, path string) webpush.Subscription {
	t.Helper()
	auth := make([]byte, 16)
	rand.Read(auth)
	return webpush.Subscription{Endpoint: "https://fcm.googleapis.com/" + path,
		Keys: webpush.Keys{P256dh: keys(t).PublicKey, Auth: base64.RawURLEncoding.EncodeToString(auth)}}
}

func TestPushRegistration(t *testing.T) {
	t.Parallel()
	e := peopletest.New(t)
	a, b := e.Member(t, "Maya"), e.Member(t, "Noah")
	sub := device(t, "a")
	if e.DoToken(t, "", "GET", pushPath, nil).Status != 401 {
		t.Fatal("unauthenticated access")
	}
	got := testkit.Call[map[string]any](t, e.Env, a, "GET", pushPath, nil, 200)
	if got["enabled"] != false || got["public_key"] != "" || e.Do(t, a, "PUT", pushPath, sub).Status != 409 {
		t.Fatal("disabled push was available")
	}
	e.Notify.Config.WebPush = keys(t)
	got = testkit.Call[map[string]any](t, e.Env, a, "GET", pushPath, nil, 200)
	if got["enabled"] != true || got["public_key"] != e.Notify.Config.WebPush.PublicKey || len(got) != 2 {
		t.Fatal("push config must expose only enabled and public_key")
	}
	for _, endpoint := range []string{
		"https://127.0.0.1/private", "http://fcm.googleapis.com/x", "https://fcm.googleapis.com.evil.test/x",
		"https://fcm.googleapis.com@evil.test/x", "https://evil.test@fcm.googleapis.com/x", "https://fcm.googleapis.com:8080/x",
		"https://fcm.googleapis.com/x#fragment", "https://a.notify.windows.com.evil.test/x", strings.Repeat("a", 2050),
	} {
		bad := sub
		bad.Endpoint = endpoint
		if e.Do(t, a, "PUT", pushPath, bad).Status != 422 {
			t.Fatal("unsafe endpoint accepted")
		}
	}
	bad := sub
	bad.Keys.P256dh = base64.RawURLEncoding.EncodeToString(make([]byte, 65))
	if e.Do(t, a, "PUT", pushPath, bad).Status != 422 {
		t.Fatal("off-curve key accepted")
	}
	bad = sub
	bad.Keys.Auth = "short"
	if e.Do(t, a, "PUT", pushPath, bad).Status != 422 {
		t.Fatal("short auth secret accepted")
	}
	for range 2 {
		if e.Do(t, a, "PUT", pushPath, sub).Status != 204 {
			t.Fatal("registration failed")
		}
	}
	remove := map[string]string{"endpoint": sub.Endpoint}
	if e.Do(t, b, "PUT", pushPath, device(t, "a")).Status != 422 ||
		e.Do(t, b, "DELETE", pushPath, remove).Status != 204 ||
		e.Count(t, "SELECT count(*) FROM push_subscriptions WHERE profile_id = $1", a.ID) != 1 {
		t.Fatal("another member could change a subscription")
	}
	if e.Do(t, a, "DELETE", pushPath, remove).Status != 204 || e.Count(t, "SELECT count(*) FROM push_subscriptions") != 0 {
		t.Fatal("device did not unsubscribe")
	}
}

func TestPushRemoteSignOut(t *testing.T) {
	t.Parallel()
	e, m, _ := pushEnv(t, "here", "other")
	other := e.Member(t, "Noah")
	here := device(t, "here").Endpoint
	if e.Do(t, other, "PUT", pushPath, device(t, "separate")).Status != 204 {
		t.Fatal("second member setup failed")
	}
	remove := func(body map[string]any, status int) {
		t.Helper()
		if got := e.Do(t, m, "DELETE", pushPath, body).Status; got != status {
			t.Fatalf("got status %d, want %d", got, status)
		}
		if e.Count(t, "SELECT count(*) FROM push_subscriptions WHERE profile_id = $1", other.ID) != 1 {
			t.Fatal("removed another member's device")
		}
	}
	for _, body := range []map[string]any{
		{}, {"scope": "unknown"}, {"scope": "", "endpoint": here}, {"scope": "all", "endpoint": here},
		{"scope": "others", "endpoint": ""}, {"scope": "others", "endpoint": nil},
		{"scope": "others", "endpoint": "invalid"}, {"scope": "others", "endpiont": here},
	} {
		remove(body, 422)
	}
	if e.Count(t, "SELECT count(*) FROM push_subscriptions WHERE profile_id = $1", m.ID) != 2 {
		t.Fatal("invalid request removed devices")
	}
	remove(map[string]any{"scope": "others", "endpoint": here}, 204)
	if e.Count(t, "SELECT count(*) FROM push_subscriptions WHERE profile_id = $1", m.ID) != 1 ||
		e.Count(t, "SELECT count(*) FROM push_subscriptions WHERE profile_id = $1 AND endpoint = $2", m.ID, here) != 1 {
		t.Fatal("signing out other devices should keep only the current subscription")
	}
	remove(map[string]any{"scope": "others"}, 204)
	if e.Count(t, "SELECT count(*) FROM push_subscriptions WHERE profile_id = $1", m.ID) != 0 {
		t.Fatal("unexpected devices retained without a current subscription")
	}
	if e.Do(t, m, "PUT", pushPath, device(t, "again")).Status != 204 {
		t.Fatal("re-registration failed")
	}
	remove(map[string]any{"scope": "all"}, 204)
	if e.Count(t, "SELECT count(*) FROM push_subscriptions WHERE profile_id = $1", m.ID) != 0 {
		t.Fatal("signing out everywhere left a subscription behind")
	}
}

func pushEnv(t *testing.T, paths ...string) (*peopletest.Env, testkit.Member, *atomic.Int32) {
	t.Helper()
	e := peopletest.New(t)
	m := e.Member(t, "Maya")
	e.Notify.Config.WebPush = keys(t)
	var attempts atomic.Int32
	e.Notify.PushTransport = pushNetwork(func(r *http.Request) (*http.Response, error) {
		attempts.Add(1)
		body, err := io.ReadAll(r.Body)
		if err != nil || r.Method != "POST" || r.Header.Get("Content-Encoding") != "aes128gcm" ||
			!strings.HasPrefix(r.Header.Get("Authorization"), "vapid ") || bytes.Contains(body, []byte("Milo")) {
			t.Error("expected encrypted VAPID push")
		}
		res := &http.Response{StatusCode: 201, Header: make(http.Header), Body: http.NoBody}
		switch r.URL.Path {
		case "/gone":
			res.StatusCode = 410
		case "/missing":
			res.StatusCode = 404
		case "/redirect":
			res.StatusCode = 307
			res.Header.Set("Location", "https://example.invalid/private")
		case "/unavailable":
			return nil, errors.New("simulated provider failure")
		case "/ok":
		default:
			t.Error("redirect followed")
		}
		return res, nil
	})
	for _, path := range paths {
		if e.Do(t, m, "PUT", pushPath, device(t, path)).Status != 204 {
			t.Fatal("device setup failed")
		}
	}
	return e, m, &attempts
}

func TestPushFirst(t *testing.T) {
	t.Parallel()
	e, m, attempts := pushEnv(t, "ok", "gone", "unavailable")
	send(t, e, m, notice("one"))
	e.WorkJobs(t)
	e.Exec(t, `UPDATE river_job SET state = 'available', attempt = 0, finalized_at = NULL WHERE kind = 'notify.push'`)
	e.WorkJobs(t)
	if attempts.Load() != 3 || e.Count(t, "SELECT count(*) FROM push_subscriptions") != 2 ||
		e.Count(t, "SELECT count(*) FROM email_deliveries") != 0 || len(e.Mail.Take()) != 0 ||
		e.Count(t, "SELECT count(*) FROM notifications WHERE push_handled_at IS NOT NULL") != 1 {
		t.Fatal("successful push should suppress email and repeat jobs, and remove only the stale endpoint")
	}
}

func TestPushEmailFallback(t *testing.T) {
	t.Parallel()
	e, m, attempts := pushEnv(t, "missing", "redirect", "unavailable")
	send(t, e, m, notice("default"))
	e.WorkJobs(t)
	if attempts.Load() != 3 || len(e.Mail.Take()) != 1 || e.Count(t, "SELECT count(*) FROM push_subscriptions") != 2 {
		t.Fatal("failed push should fall back to one email by default without following redirects")
	}
	save(t, e, m, map[string]any{"email_enabled": false})
	send(t, e, m, notice("opted-out"))
	e.WorkJobs(t)
	if attempts.Load() != 5 || len(e.Mail.Take()) != 0 {
		t.Fatal("fallback ignored email opt-out")
	}
	save(t, e, m, map[string]any{"email_mode": "summary"})
	send(t, e, m, notice("digest"))
	e.WorkJobs(t)
	if len(e.Mail.Take()) != 0 || e.Count(t, "SELECT count(*) FROM river_job WHERE kind = 'notify.digest'") != 1 {
		t.Fatal("fallback ignored daily summary setting")
	}
}

func TestPushRechecksEligibility(t *testing.T) {
	t.Parallel()
	e, m, attempts := pushEnv(t, "ok")
	save(t, e, m, nil)
	send(t, e, m, notice("withdrawn"))
	e.Tx(t, func(tx pgx.Tx) error { return e.Notify.Withdraw(context.Background(), tx, "withdrawn") })
	send(t, e, m, notice("read"))
	e.Do(t, m, "POST", "/v1/notifications/read", map[string]any{"all": true})
	send(t, e, m, notice("muted"))
	save(t, e, m, map[string]any{"muted_kinds": []string{"discovery"}})
	e.WorkJobs(t)
	save(t, e, m, nil)
	send(t, e, m, notice("suspended"))
	e.Exec(t, "UPDATE profiles SET suspended_at = now() WHERE id = $1", m.ID)
	e.WorkJobs(t)
	if attempts.Load() != 0 || len(e.Mail.Take()) != 0 {
		t.Fatal("ineligible notification reached an external channel")
	}
}

func TestPushSnooze(t *testing.T) {
	t.Parallel()
	e, m, attempts := pushEnv(t, "ok")
	e.Exec(t, "UPDATE profiles SET timezone = 'UTC' WHERE id = $1", m.ID)
	send(t, e, m, notice("quiet"))
	now := e.Clock.Now()
	save(t, e, m, map[string]any{"email_enabled": false, "quiet_start": now.Add(-time.Hour).Format("15:04"), "quiet_end": now.Add(time.Hour).Format("15:04")})
	e.WorkJobs(t)
	if attempts.Load() != 0 || e.Count(t, "SELECT count(*) FROM notifications WHERE push_handled_at IS NOT NULL") != 0 {
		t.Fatal("snoozed notification was consumed")
	}
	e.Clock.Advance(65 * time.Minute)
	e.WorkJobs(t)
	if attempts.Load() != 1 {
		t.Fatal("push did not arrive after quiet hours")
	}
}
