# Platform packages

Everything a domain package needs. Conventions live in [architecture.md](../../../../docs/architecture.md); paths, fields and error codes live in [openapi.yaml](../../../../contracts/openapi.yaml).

## Add a domain package

1. Create `internal/<domain>/`. You own its SQL.
2. Add one import and one line to `Modules` in [`internal/app/modules.go`](../app/modules.go). It is the only shared file you edit.
3. Test it with `testkit`.

This is a complete package:

```go
package reminders

import (
	"context"
	"net/http"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/riverqueue/river"

	"alter/internal/platform"
	"alter/internal/platform/auth"
	"alter/internal/platform/db"
	"alter/internal/platform/httpx"
	"alter/internal/platform/jobs"
	"alter/internal/platform/realtime"
)

type Service struct{ platform.Deps }

func New(d platform.Deps) *Service { return &Service{d} }

func (s *Service) Routes(r httpx.Router) {
	r.Handle("GET /v1/reminders", httpx.Handle(s.list))
	r.Handle("POST /v1/reminders", httpx.Handle(s.create))
	r.Handle("DELETE /v1/reminders/{id}", httpx.Handle(s.remove))
}

type Reminder struct {
	ID    uuid.UUID `json:"id"`
	Body  string    `json:"body"`
	DueAt time.Time `json:"due_at"`
}

func (s *Service) create(ctx context.Context, r *http.Request) (any, error) {
	me := auth.Profile(ctx) // the only source of the caller's id
	in, err := httpx.Decode[struct {
		Body  string    `json:"body"`
		DueAt time.Time `json:"due_at"`
	}](r)
	if err != nil {
		return nil, err
	}
	if in.Body == "" || !in.DueAt.After(s.Clock()) {
		return nil, httpx.Invalid("Write a reminder and choose a time in the future.")
	}
	out := Reminder{Body: in.Body, DueAt: in.DueAt}
	// The row, the job and the event commit together or not at all.
	err = db.Tx(ctx, s.DB, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, `INSERT INTO reminders (profile_id, body, due_at)
			VALUES ($1, $2, $3) RETURNING id`, me.ID, in.Body, in.DueAt).Scan(&out.ID); err != nil {
			return err
		}
		if _, err := s.Jobs.InsertTx(ctx, tx, SendArgs{out.ID}, &river.InsertOpts{ScheduledAt: in.DueAt}); err != nil {
			return err
		}
		return s.Realtime.Publish(ctx, tx, me.ID, realtime.NotificationCreated, realtime.Payload{"id": out.ID})
	})
	if err != nil {
		return nil, err
	}
	return httpx.Created(out), nil
}

func (s *Service) remove(ctx context.Context, r *http.Request) (any, error) {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		return nil, err
	}
	tag, err := s.DB.Exec(ctx, `DELETE FROM reminders WHERE id = $1 AND profile_id = $2`, id, auth.Profile(ctx).ID)
	if err == nil && tag.RowsAffected() == 0 {
		err = httpx.NotFound("We could not find that reminder.") // also when it is someone else's
	}
	return nil, err // nil, nil answers 204
}

type cursor struct {
	DueAt time.Time
	ID    uuid.UUID
}

func (s *Service) list(ctx context.Context, r *http.Request) (any, error) {
	var after cursor
	limit, more, err := httpx.Page(r, &after)
	if err != nil {
		return nil, err
	}
	rows, err := s.DB.Query(ctx, `SELECT id, body, due_at FROM reminders
		WHERE profile_id = $1 AND (NOT $2 OR (due_at, id) > ($3, $4))
		ORDER BY due_at, id LIMIT $5`, auth.Profile(ctx).ID, more, after.DueAt, after.ID, limit+1)
	if err != nil {
		return nil, err
	}
	items, err := pgx.CollectRows(rows, pgx.RowToStructByPos[Reminder])
	if err != nil {
		return nil, err
	}
	return httpx.Paginate(items, limit, func(x Reminder) any { return cursor{x.DueAt, x.ID} }), nil
}

// Job arguments are stored and visible to operators: ids only, never content.
type SendArgs struct {
	ReminderID uuid.UUID `json:"reminder_id"`
}

func (SendArgs) Kind() string { return "reminders.send" }

// Optional. Jobs can run twice, so check the current state before acting.
func (s *Service) Workers(w *river.Workers) {
	river.AddWorker(w, river.WorkFunc(func(ctx context.Context, job *river.Job[SendArgs]) error {
		_, err := s.DB.Exec(ctx, `UPDATE reminders SET sent_at = $2 WHERE id = $1 AND sent_at IS NULL`,
			job.Args.ReminderID, s.Clock())
		return err
	}))
}

// Optional: recurring jobs. Each kind also needs a worker.
func (s *Service) Schedules() []*river.PeriodicJob {
	return []*river.PeriodicJob{jobs.Every(time.Hour, SweepArgs{})}
}

// Optional: synthetic data for `alter seed`. It must be safe to repeat.
func (s *Service) Seed(ctx context.Context) error { return nil }
```

Its test:

```go
func TestReminder(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	e.Use(reminders.New(e.Deps)) // plus any other package it calls
	maya, noah := e.Member(t, "Maya"), e.Member(t, "Noah")
	socket := e.Connect(t, maya) // optional: a real WebSocket

	got := testkit.Call[reminders.Reminder](t, e, maya, "POST", "/v1/reminders",
		map[string]any{"body": "Call Sam", "due_at": e.Clock.Now().Add(time.Hour)}, 201)
	if ev := socket.Next(t); ev.Type != "notification.created" {
		t.Fatal(ev)
	}
	if res := e.Do(t, noah, "DELETE", "/v1/reminders/"+got.ID.String(), nil); res.Status != 404 {
		t.Fatal(res.Status)
	}
	e.Clock.Advance(2 * time.Hour)
	e.WorkJobs(t) // runs everything now due and fails the test on a job error
}
```

Run `docker compose up -d --wait db` once, then `go test ./...` in `apps/api`. Set `TEST_DATABASE_URL` to use another server; its role must be allowed to create databases and extensions.

## Reference

| Need | Use |
|---|---|
| Signed-in route | `r.Handle(pattern, httpx.Handle(fn))` |
| Route the contract marks public | `r.Public(...)`. `auth.Profile` panics there |
| Moderator route | `r.Handle(p, auth.Moderator(httpx.Handle(fn)))`. Others get 404 |
| Tighter limit on one route | `httpx.Limit(httpx.Rate{Count: 10, Per: time.Hour}, h)`, per member |
| Caller | `auth.Profile(ctx)`: `ID, Subject, Email, FirstName, Role, OnboardingStep, Timezone, Synthetic` |
| Success | return a value (200), `httpx.Created(v)`, `httpx.Accepted(v)`, or `nil` (204) |
| Failure | `httpx.NotFound`, `httpx.Invalid` (422), `httpx.Conflict(code, msg)` or `httpx.Error{Status, Code, Message}` |
| Any other error | becomes a 500; the cause is logged, never shown |
| Transaction | `db.Tx(ctx, s.DB, func(tx pgx.Tx) error {...})`. Accept `db.Querier` in shared helpers |
| Job | `s.Jobs.InsertTx(ctx, tx, args, opts)`. Fails if no module registered a worker for the kind |
| Tell a member's open screens | `s.Realtime.Publish(ctx, tx, profileID, realtime.WorldEvent, realtime.Payload{"seq": n})` |
| End a member's connections | `s.Realtime.Disconnect(ctx, tx, profileID)` when suspending or deleting |
| Upload | `s.Files.NewUpload(ctx, me.ID, storage.Photo, contentType, size)`, then `Confirm(ctx, me.ID, storage.Photo, key)` |
| Download link | check permission, then `s.Files.URL(ctx, key)` on every response. Never store the link |
| Erase files | `s.Files.Delete(ctx, key)`, `s.Files.DeleteOwner(ctx, profileID)` |
| Settings | `s.Config`: `.AgentEngine()`, `.BillingEnabled()`, `.OpenAI`, `.Stripe`, `.Email`, `.Auth`, `.SeedAutopilot` |
| Time | `s.Clock()`. Pass it into SQL too; `now()` ignores the test clock |

## Rules that are easy to miss

- **Another package's data.** Declare a small interface in your package and receive it in `New(d, dep)`. Build the shared service above the `return` in `Modules`.
- **Realtime carries ids and sequence numbers only.** Clients read the content over REST, and reload everything after a reconnect. A new event type must be added to the contract first; `Publish` refuses unknown ones and payloads near PostgreSQL's 8000-byte limit.
- **Suspended and deleted members never reach a handler.** A job still has to check, because it runs later.
- **Deleting an account.** Insert into `account_deletions` before removing the profile. That record stops an unexpired token from creating the profile again.
- **Requests are logged by route pattern**, with no URL, query, headers or body. Do not log content yourself, and do not put it in an error string.
- **Request bodies** are limited to 1 MiB and unknown JSON fields are refused.
- **Migrations** belong to the orchestrator. An applied file cannot change: `alter migrate` stops and says so.
- **Email in a token counts as verified** because Supabase only signs in confirmed addresses. Email confirmation must stay on.

## Layout

`config` environment and its checks · `db` pool, transactions, migrations · `httpx` handlers, router, limits, logs · `auth` tokens to profiles · `realtime` WebSocket hub over `LISTEN/NOTIFY` · `storage` private files · `jobs` River · `testkit` tests. `internal/app` composes them and `cmd/alter` runs them.
