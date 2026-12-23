package testkit_test

import (
	"context"
	"errors"
	"net/http"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/riverqueue/river"

	"alter/internal/platform"
	"alter/internal/platform/auth"
	"alter/internal/platform/db"
	"alter/internal/platform/httpx"
	"alter/internal/platform/testkit"
)

// greetings is the smallest complete domain package.
type greetings struct {
	platform.Deps
	fail bool
	done []string
}

type greetArgs struct {
	Name string `json:"name"`
}

func (greetArgs) Kind() string { return "greetings.greet" }

func (g *greetings) Routes(r httpx.Router) {
	r.Handle("POST /v1/greetings", httpx.Handle(g.create))
}

func (g *greetings) Workers(w *river.Workers) {
	river.AddWorker(w, river.WorkFunc(func(_ context.Context, job *river.Job[greetArgs]) error {
		if g.fail {
			return errors.New("not yet")
		}
		g.done = append(g.done, job.Args.Name)
		return nil
	}))
}

func (g *greetings) create(ctx context.Context, r *http.Request) (any, error) {
	in, err := httpx.Decode[struct {
		At *time.Time `json:"at"`
	}](r)
	if err != nil {
		return nil, err
	}
	me := auth.Profile(ctx)
	return httpx.Accepted(nil), db.Tx(ctx, g.DB, func(tx pgx.Tx) error {
		opts := &river.InsertOpts{}
		if in.At != nil {
			opts.ScheduledAt = *in.At
		}
		_, err := g.Jobs.InsertTx(ctx, tx, greetArgs{me.FirstName}, opts)
		return err
	})
}

func TestModuleEndToEnd(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	g := &greetings{Deps: e.Deps}
	e.Use(g)
	m := e.MemberWithAgent(t, "Maya", "Pip")

	testkit.Call[any](t, e, m, "POST", "/v1/greetings", `{}`, 202)
	e.WorkJobs(t)
	if len(g.done) != 1 || g.done[0] != "Maya" {
		t.Fatalf("done %v", g.done)
	}

	testkit.Call[any](t, e, m, "POST", "/v1/greetings", map[string]any{"at": e.Clock.Now().Add(24 * time.Hour)}, 202)
	e.WorkJobs(t)
	if len(g.done) != 1 {
		t.Fatal("a scheduled job ran early")
	}
	e.Clock.Advance(25 * time.Hour)
	e.WorkJobs(t)
	if len(g.done) != 2 {
		t.Fatal("a due job did not run")
	}

	g.fail = true
	testkit.Call[any](t, e, m, "POST", "/v1/greetings", `{}`, 202)
	if failures := e.TryJobs(t); len(failures) != 1 {
		t.Fatalf("failures %v", failures)
	}
	g.fail = false
	e.WorkJobs(t)
	if len(g.done) != 3 {
		t.Fatal("the job was not retried")
	}
}
