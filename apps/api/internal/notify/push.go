package notify

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/netip"
	"slices"
	"sync"
	"syscall"
	"time"

	webpush "github.com/SherClockHolmes/webpush-go"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/riverqueue/river"

	"alter/internal/platform/db"
)

type pushArgs struct {
	ID uuid.UUID `json:"id"`
}

func (pushArgs) Kind() string { return "notify.push" }

// Check the actual address selected by the dialer, after DNS resolution. Do
// not follow redirects, use a proxy or forward the provider's response body.
func publicPushAddress(_ context.Context, _, address string, _ syscall.RawConn) error {
	ap, err := netip.ParseAddrPort(address)
	ip := ap.Addr().Unmap()
	if err != nil || ap.Port() != 443 || !ip.IsGlobalUnicast() || ip.IsPrivate() ||
		netip.MustParsePrefix("100.64.0.0/10").Contains(ip) {
		return errors.New("invalid push service address")
	}
	return nil
}

var pushTransport = &http.Transport{
	DialContext:       (&net.Dialer{ControlContext: publicPushAddress}).DialContext,
	ForceAttemptHTTP2: true,
	IdleConnTimeout:   90 * time.Second,
}

func (s *Service) queueDelivery(ctx context.Context, tx pgx.Tx, profile, id uuid.UUID, kind string, now time.Time) error {
	if s.QueueWebPush || s.Config.WebPush.Enabled() {
		var tz string
		err := tx.QueryRow(ctx, `SELECT timezone FROM profiles WHERE id = $1 AND NOT synthetic
			AND EXISTS(SELECT 1 FROM push_subscriptions WHERE profile_id = $1)`, profile).Scan(&tz)
		if err == nil {
			p, err := loadPreferences(ctx, tx, profile)
			if err != nil {
				return err
			}
			_, err = s.Jobs.InsertTx(ctx, tx, pushArgs{id}, &river.InsertOpts{ScheduledAt: p.afterQuiet(now, zone(tz)), MaxAttempts: 5})
			return err
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
	}
	return s.queueEmail(ctx, tx, profile, id, kind, now)
}

// Claim the notification and decide on email in the same transaction. A
// snooze or worker error rolls the claim back. Redelivery of a completed job
// cannot send again or fall through to email.
func (s *Service) push(ctx context.Context, job *river.Job[pushArgs]) error {
	id := job.Args.ID
	return db.Tx(ctx, s.DB, func(tx pgx.Tx) error {
		now := s.Clock()
		var profile uuid.UUID
		var kind, tz string
		err := tx.QueryRow(ctx, `UPDATE notifications n SET push_handled_at = $2 FROM profiles p
			WHERE n.id = $1 AND n.profile_id = p.id AND n.read_at IS NULL AND n.push_handled_at IS NULL
			AND n.created_at >= $3 AND p.deleted_at IS NULL AND p.suspended_at IS NULL AND NOT p.synthetic
			RETURNING n.profile_id, n.kind, p.timezone`, id, now, now.Add(-emailMaxAge)).Scan(&profile, &kind, &tz)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		p, err := loadPreferences(ctx, tx, profile)
		if err != nil || slices.Contains(p.MutedKinds, kind) {
			return err
		}
		if at := p.afterQuiet(now, zone(tz)); at.After(now) {
			return river.JobSnooze(at.Sub(now))
		}
		if s.Config.WebPush.Enabled() {
			rows, err := tx.Query(ctx, `SELECT endpoint, p256dh, auth FROM push_subscriptions
				WHERE profile_id = $1 ORDER BY updated_at DESC LIMIT $2`, profile, maxPushDevices)
			if err != nil {
				return err
			}
			devices, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (webpush.Subscription, error) {
				var d webpush.Subscription
				err := row.Scan(&d.Endpoint, &d.Keys.P256dh, &d.Keys.Auth)
				return d, err
			})
			if err != nil {
				return err
			}
			delivered, err := s.sendPush(ctx, tx, profile, devices, job.Args)
			if err != nil || delivered {
				return err
			}
		}
		return s.queueEmail(ctx, tx, profile, id, kind, now)
	})
}

func (s *Service) sendPush(ctx context.Context, tx pgx.Tx, profile uuid.UUID, devices []webpush.Subscription, args pushArgs) (bool, error) {
	payload, err := json.Marshal(args) // only the notification ID, even for private messages
	if err != nil {
		return false, err
	}
	w := s.Config.WebPush
	client := &http.Client{Transport: s.PushTransport, Timeout: 6 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	options := webpush.Options{
		HTTPClient: client, Subscriber: w.Subject, VAPIDPublicKey: w.PublicKey, VAPIDPrivateKey: w.PrivateKey,
		Topic: base64.RawURLEncoding.EncodeToString(args.ID[:]), TTL: 3600,
	}
	// Bound the total wait to one request timeout even with multiple devices.
	status := make([]int, len(devices))
	var wg sync.WaitGroup
	for i, d := range devices {
		wg.Go(func() {
			if !validEndpoint(d.Endpoint) || !validKeys(d.Keys) {
				status[i] = http.StatusGone
				return
			}
			// webpush-go appends padding in place. Give each device its own buffer.
			res, err := webpush.SendNotificationWithContext(ctx, slices.Clone(payload), &d, &options)
			if err != nil {
				return // transport errors can contain a private endpoint
			}
			res.Body.Close()
			status[i] = res.StatusCode
		})
	}
	wg.Wait()
	if err := ctx.Err(); err != nil {
		return false, err
	}
	accepted := false
	for i, code := range status {
		if code >= 200 && code < 300 {
			accepted = true
		}
		if code == http.StatusGone || code == http.StatusNotFound {
			d := devices[i]
			if _, err := tx.Exec(ctx, `DELETE FROM push_subscriptions WHERE profile_id = $1 AND endpoint = $2
				AND auth = $3 AND p256dh = $4`, profile, d.Endpoint, d.Keys.Auth, d.Keys.P256dh); err != nil {
				return false, err
			}
		}
	}
	return accepted, nil
}
