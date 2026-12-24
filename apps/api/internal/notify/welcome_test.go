package notify_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"alter/internal/notify"
	"alter/internal/peopletest"
	"alter/internal/platform/db"
	"alter/internal/platform/testkit"
)

func queueWelcome(t *testing.T, e *peopletest.Env, m testkit.Member) {
	t.Helper()
	e.Tx(t, func(tx pgx.Tx) error { return e.Notify.QueueWelcome(context.Background(), tx, m.ID) })
}

func TestWelcomeOnceAfterCommit(t *testing.T) {
	t.Parallel()
	e, m, attempts := pushEnv(t, "ok")
	ctx := context.Background()
	rollback := errors.New("onboarding rolled back")
	err := db.Tx(ctx, e.Deps.DB, func(tx pgx.Tx) error {
		if err := e.Notify.QueueWelcome(ctx, tx, m.ID); err != nil {
			return err
		}
		return rollback
	})
	if !errors.Is(err, rollback) || e.Count(t, "SELECT count(*) FROM river_job WHERE kind = 'notify.welcome'") != 0 {
		t.Fatal("a welcome job survived a failed onboarding transaction")
	}
	queueWelcome(t, e, m)
	queueWelcome(t, e, m)
	e.WorkJobs(t)
	queueWelcome(t, e, m)
	e.WorkJobs(t)
	got := e.Mail.Take()
	if len(got) != 1 || got[0].To != m.Email || got[0].Key != "welcome/"+m.ID.String() ||
		got[0].HTML == "" || got[0].Text == "" || !strings.Contains(got[0].UnsubscribeURL, "/v1/unsubscribe/") {
		t.Fatal("expected one welcome email with both formats and an unsubscribe link")
	}
	if attempts.Load() != 0 || e.Count(t, "SELECT count(*) FROM notifications") != 0 {
		t.Fatal("the welcome email generated a separate alert")
	}
}

func TestWelcomeRespectsEmailEligibility(t *testing.T) {
	t.Parallel()
	e := peopletest.New(t)
	m := e.Member(t, "Maya")
	e.Notify.Config.Email.Disabled = true
	queueWelcome(t, e, m)
	e.Notify.Config.Email.Disabled = false
	save(t, e, m, map[string]any{"email_enabled": false})
	queueWelcome(t, e, m)
	if e.Count(t, "SELECT count(*) FROM river_job WHERE kind = 'notify.welcome'") != 0 {
		t.Fatal("queued a welcome when email was off")
	}
	save(t, e, m, nil)
	queueWelcome(t, e, m)
	save(t, e, m, map[string]any{"email_enabled": false})
	for _, change := range []string{"synthetic = true", "email_verified_at = NULL", "suspended_at = now()", "deleted_at = now()"} {
		other := e.Member(t, "Noah")
		queueWelcome(t, e, other)
		e.Exec(t, "UPDATE profiles SET "+change+" WHERE id = $1", other.ID)
	}
	e.WorkJobs(t)
	if len(e.Mail.Take()) != 0 {
		t.Fatal("a welcome email went to an ineligible account")
	}
	queueWelcome(t, e, e.Member(t, "Ines"))
	e.Notify.Config.Email.Disabled = true
	e.WorkJobs(t)
	if len(e.Mail.Take()) != 0 {
		t.Fatal("a pending welcome reached a disabled provider")
	}
}

func TestWelcomeQuietHoursAndExpiry(t *testing.T) {
	t.Parallel()
	e := peopletest.New(t)
	m := e.Member(t, "Maya")
	e.Exec(t, "UPDATE profiles SET timezone = 'UTC' WHERE id = $1", m.ID)
	queueWelcome(t, e, m)
	now := e.Clock.Now().UTC()
	save(t, e, m, map[string]any{"quiet_start": now.Add(-time.Hour).Format("15:04"), "quiet_end": now.Add(time.Hour).Format("15:04")})
	e.WorkJobs(t)
	if len(e.Mail.Take()) != 0 {
		t.Fatal("a welcome email went out during quiet hours")
	}
	e.Clock.Advance(65 * time.Minute)
	e.WorkJobs(t)
	if len(e.Mail.Take()) != 1 {
		t.Fatal("expected the welcome email after quiet hours")
	}
	queueWelcome(t, e, e.Member(t, "Noah"))
	e.Clock.Advance(4 * 24 * time.Hour)
	e.WorkJobs(t)
	if len(e.Mail.Take()) != 0 {
		t.Fatal("expired welcome email was sent")
	}
}

func TestWelcomeRetries(t *testing.T) {
	t.Parallel()
	e := peopletest.New(t)
	m := e.Member(t, "Maya")
	queueWelcome(t, e, m)
	e.Mail.Fail = errors.New("private provider detail")
	if f := e.TryJobs(t); len(f) != 1 || strings.Contains(f[0], "private provider detail") {
		t.Fatal("transient errors must be retryable without exposing provider details")
	}
	e.Mail.Fail = nil
	e.WorkJobs(t)
	if got := e.Mail.Take(); len(got) != 1 || got[0].Key != "welcome/"+m.ID.String() {
		t.Fatal("expected a successful retry with the same welcome key")
	}
	e.Mail.Fail = notify.Permanent{Err: errors.New("refused")}
	queueWelcome(t, e, e.Member(t, "Noah"))
	e.WorkJobs(t)
	if e.Count(t, "SELECT count(*) FROM river_job WHERE kind = 'notify.welcome' AND state = 'completed' AND max_attempts = 5") != 2 {
		t.Fatal("welcome attempts must be bounded and permanent failures must not retry")
	}
}
