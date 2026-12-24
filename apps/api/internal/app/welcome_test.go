package app

import (
	"strings"
	"testing"

	"alter/internal/peopletest"
	"alter/internal/platform/testkit"
)

func TestWelcomeOnlyWhenSetupFirstFinishes(t *testing.T) {
	e := testkit.New(t)
	modules := Modules(e.Deps)
	box := peopletest.CaptureMail(t, modules)
	e.Use(modules...)
	m := e.MemberWithAgent(t, "Ana", "Pip")
	e.Exec(t, `UPDATE profiles SET onboarding_step = 'privacy' WHERE id = $1`, m.ID)
	finish := func(step string, skip bool) {
		t.Helper()
		testkit.Call[any](t, e, m, "POST", "/v1/me/onboarding", map[string]any{"step": step, "skip_intention": skip}, 200)
		e.WorkJobs(t)
	}
	finish("privacy", false)
	if len(box.Take()) != 0 {
		t.Fatal("sent an email before setup finished")
	}
	finish("intention", true)
	got := box.Take()
	if len(got) != 1 || got[0].To != m.Email || got[0].Subject != "Welcome to Say Hi For Me" ||
		!strings.Contains(got[0].HTML, "/world") || !strings.Contains(got[0].Text, "/world") {
		t.Fatal("expected one welcome with a link to the World in both versions")
	}
	finish("intention", true)
	if len(box.Take()) != 0 {
		t.Fatal("replaying setup sent another welcome")
	}
}
