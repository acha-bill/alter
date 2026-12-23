package plan_test

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"alter/internal/group"
	"alter/internal/notify"
	"alter/internal/peopletest"
	"alter/internal/plan"
	"alter/internal/platform/testkit"
)

func inbox(t *testing.T, e *peopletest.Env, m testkit.Member) []notify.Item {
	t.Helper()
	return testkit.Call[struct{ Items []notify.Item }](t, e.Env, m, "GET", "/v1/notifications", nil, 200).Items
}

func titled(list []notify.Item, part string) int {
	n := 0
	for _, i := range list {
		if strings.Contains(i.Title, part) {
			n++
		}
	}
	return n
}

func TestActivityFromProposalToPrivateReview(t *testing.T) {
	t.Parallel()
	e := peopletest.New(t)
	maya, noah, eve := e.MemberWithAgent(t, "Maya", "Milo"), e.MemberWithAgent(t, "Noah", "Luna"), e.Member(t, "Eve")
	_, id := e.Introduce(t, maya, noah, "sports")
	path := "/v1/conversations/" + id.String() + "/activities"
	when := e.Clock.Now().Add(72 * time.Hour)
	if res := e.Do(t, maya, "POST", path, map[string]any{"title": "Tennis", "starts_at": e.Clock.Now().Add(-time.Hour)}); res.Status != 422 {
		t.Fatal(res.Status)
	}
	a := testkit.Call[plan.Activity](t, e.Env, maya, "POST", path, map[string]any{"title": "Tennis", "place": "High Park", "starts_at": when}, 201)
	one := "/v1/activities/" + a.ID.String()
	if a.State != "proposed" || len(a.Responses) != 1 {
		t.Fatalf("%+v", a)
	}
	for name, tc := range map[string]struct {
		who    testkit.Member
		body   map[string]any
		status int
	}{
		"outsider":           {eve, map[string]any{"response": "yes"}, 404},
		"not the proposer":   {noah, map[string]any{"cancel": true}, 409},
		"too early":          {maya, map[string]any{"feedback": "great"}, 409},
		"two things at once": {noah, map[string]any{"response": "yes", "cancel": true}, 422},
		"nothing":            {noah, map[string]any{}, 422},
	} {
		if res := e.Do(t, tc.who, "POST", one, tc.body); res.Status != tc.status {
			t.Errorf("%s: %d %s", name, res.Status, res.Body)
		}
	}
	if a = testkit.Call[plan.Activity](t, e.Env, noah, "POST", one, map[string]any{"response": "yes"}, 200); a.State != "confirmed" {
		t.Fatal(a.State)
	}
	e.Clock.Advance(50 * time.Hour)
	e.WorkJobs(t)
	e.Exec(t, `UPDATE river_job SET state = 'available', attempt = 0, finalized_at = NULL WHERE kind = 'plan.upcoming'`)
	e.WorkJobs(t) // replayed
	for _, m := range []testkit.Member{maya, noah} {
		if n := titled(inbox(t, e, m), "Coming up"); n != 1 {
			t.Errorf("%d reminders of the plan", n)
		}
	}
	e.Clock.Advance(26 * time.Hour)
	e.WorkJobs(t)
	list := inbox(t, e, maya)
	if titled(list, "Milo: how did it go?") != 1 || !strings.Contains(list[0].Body, "Noah") || !strings.Contains(list[0].Body, "Tennis") {
		t.Fatalf("%+v", list)
	}
	if a = testkit.Call[plan.Activity](t, e.Env, maya, "POST", one, map[string]any{"feedback": "not_for_me"}, 200); a.State != "done" || *a.MyFeedback != "not_for_me" {
		t.Fatalf("%+v", a)
	}
	theirs := testkit.Call[struct{ Items []plan.Activity }](t, e.Env, noah, "GET", path, nil, 200).Items
	if theirs[0].MyFeedback != nil {
		t.Fatal("Noah can see Maya's review")
	}
	var body, visibility string
	if err := e.Deps.DB.QueryRow(context.Background(), `SELECT body, visibility::text FROM memories WHERE profile_id = $1`, maya.ID).Scan(&body, &visibility); err != nil || visibility != "private" || !strings.Contains(body, "not for me") {
		t.Fatalf("%q %q %v", body, visibility, err)
	}
	testkit.Call[plan.Activity](t, e.Env, maya, "POST", one, map[string]any{"feedback": "did_not_happen"}, 200)
	if n := e.Count(t, `SELECT count(*) FROM memories`); n != 0 {
		t.Fatal("a plan that did not happen is remembered")
	}
}

func TestCancelledAndUnansweredPlans(t *testing.T) {
	t.Parallel()
	e := peopletest.New(t)
	maya, noah := e.MemberWithAgent(t, "Maya", "Milo"), e.MemberWithAgent(t, "Noah", "Luna")
	_, id := e.Introduce(t, maya, noah, "sports")
	path := "/v1/conversations/" + id.String() + "/activities"
	in := map[string]any{"title": "Tennis", "starts_at": e.Clock.Now().Add(72 * time.Hour)}
	a := testkit.Call[plan.Activity](t, e.Env, maya, "POST", path, in, 201)
	testkit.Call[any](t, e.Env, noah, "POST", "/v1/activities/"+a.ID.String(), map[string]any{"response": "yes"}, 200)
	testkit.Call[any](t, e.Env, maya, "POST", "/v1/activities/"+a.ID.String(), map[string]any{"cancel": true}, 200)
	in["title"] = "Squash"
	testkit.Call[any](t, e.Env, maya, "POST", path, in, 201) // nobody answers
	e.Clock.Advance(80 * time.Hour)
	e.WorkJobs(t)
	list := inbox(t, e, noah)
	if titled(list, "cancelled") != 1 || titled(list, "Coming up") != 0 || titled(list, "how did it go") != 0 {
		t.Fatalf("%+v", list)
	}
	if n := e.Count(t, `SELECT count(*) FROM activities WHERE state = 'cancelled'`); n != 2 {
		t.Fatalf("%d", n)
	}
}

func TestGroupPlanNeedsMoreThanHalf(t *testing.T) {
	t.Parallel()
	e := peopletest.New(t)
	people := []testkit.Member{e.Member(t, "A"), e.Member(t, "B"), e.Member(t, "C"), e.Member(t, "D")}
	var links []uuid.UUID
	for _, p := range people[1:] {
		c, _ := e.Introduce(t, people[0], p, "sports")
		links = append(links, c)
	}
	g := testkit.Call[group.Group](t, e.Env, people[0], "POST", "/v1/groups", map[string]any{"name": "Hikers", "purpose": "Hike", "category": "sports", "target_size": 4, "invite_connection_ids": links}, 201)
	for _, p := range people[1:] {
		g = testkit.Call[group.Group](t, e.Env, p, "POST", "/v1/groups/"+g.ID.String()+"/join", nil, 200)
	}
	a := testkit.Call[plan.Activity](t, e.Env, people[0], "POST", "/v1/conversations/"+g.ConversationID.String()+"/activities", map[string]any{"title": "Hike", "starts_at": e.Clock.Now().Add(72 * time.Hour)}, 201)
	for i, want := range []string{"proposed", "confirmed"} {
		if a = testkit.Call[plan.Activity](t, e.Env, people[i+1], "POST", "/v1/activities/"+a.ID.String(), map[string]any{"response": "yes"}, 200); a.State != want {
			t.Fatalf("after %d yes: %s", i+2, a.State)
		}
	}
	if a = testkit.Call[plan.Activity](t, e.Env, people[2], "POST", "/v1/activities/"+a.ID.String(), map[string]any{"response": "no"}, 200); a.State != "proposed" {
		t.Fatal(a.State)
	}
}

func TestReminders(t *testing.T) {
	t.Parallel()
	e := peopletest.New(t)
	maya, noah, eve := e.MemberWithAgent(t, "Maya", "Milo"), e.Member(t, "Noah"), e.Member(t, "Eve")
	c, _ := e.Introduce(t, maya, noah, "sports")
	in := map[string]any{"connection_id": c, "body": "Ask about the court", "due_at": e.Clock.Now().Add(time.Hour)}
	if res := e.Do(t, eve, "POST", "/v1/reminders", in); res.Status != 404 {
		t.Fatal(res.Status)
	}
	r := testkit.Call[plan.Reminder](t, e.Env, maya, "POST", "/v1/reminders", in, 201)
	if res := e.Do(t, noah, "DELETE", "/v1/reminders/"+r.ID.String(), nil); res.Status != 404 {
		t.Fatal(res.Status)
	}
	gone := testkit.Call[plan.Reminder](t, e.Env, maya, "POST", "/v1/reminders", in, 201)
	if res := e.Do(t, maya, "DELETE", "/v1/reminders/"+gone.ID.String(), nil); res.Status != 204 {
		t.Fatal(res.Status)
	}
	// She asked for it, so a muted kind does not swallow it.
	testkit.Call[any](t, e.Env, maya, "PUT", "/v1/notifications/preferences", map[string]any{"email_enabled": false, "email_mode": "summary", "muted_kinds": []string{"follow_up"}, "quiet_start": nil, "quiet_end": nil, "hide_content": true}, 200)
	e.Clock.Advance(2 * time.Hour)
	e.WorkJobs(t)
	if list := inbox(t, e, maya); len(list) != 1 || list[0].Title != "Milo: your reminder" || list[0].Body != "Ask about the court" {
		t.Fatalf("%+v", list)
	}
	if len(inbox(t, e, noah)) != 0 {
		t.Fatal("Noah heard about Maya's reminder")
	}
	if list := testkit.Call[struct{ Items []plan.Reminder }](t, e.Env, maya, "GET", "/v1/reminders", nil, 200).Items; len(list) != 1 || !list[0].Sent {
		t.Fatalf("%+v", list)
	}
}

func TestFollowUpIsRareAndStops(t *testing.T) {
	t.Parallel()
	e := peopletest.New(t)
	maya, noah, ines := e.MemberWithAgent(t, "Maya", "Milo"), e.MemberWithAgent(t, "Noah", "Luna"), e.MemberWithAgent(t, "Ines", "Pip")
	e.Introduce(t, maya, noah, "sports")
	e.Introduce(t, ines, noah, "sports")
	e.Exec(t, `UPDATE agents SET paused_at = now() WHERE profile_id = $1`, ines.ID)
	count := func() int {
		maya.Token = e.Token(maya.Subject, maya.Email, nil) // months pass in this test
		return titled(inbox(t, e, maya), "an idea for you and Noah")
	}
	run := func(days int) {
		for range days {
			e.Clock.Advance(24 * time.Hour)
			e.RunJob(t, "plan.follow_up")
		}
	}
	run(29)
	if count() != 0 {
		t.Fatal("too soon")
	}
	run(28)
	if count() != 1 {
		t.Fatalf("%d in the first month", count())
	}
	for _, i := range inbox(t, e, maya) {
		for _, word := range []string{"weeks", "haven't", "miss", "forgot", "lonely"} {
			if strings.Contains(i.Body, word) {
				t.Errorf("guilt-tripping: %q", i.Body)
			}
		}
	}
	run(75)
	if count() != 2 {
		t.Fatalf("%d after four quiet months, want it to stop at 2", count())
	}
	if n := e.Count(t, `SELECT count(*) FROM notifications WHERE profile_id = $1`, ines.ID); n != 0 {
		t.Fatal("a paused agent spoke")
	}
}

func TestSuggestionsUseSharedFactsOnly(t *testing.T) {
	t.Parallel()
	e := peopletest.New(t)
	maya, noah := e.MemberWithAgent(t, "Maya", "Milo"), e.MemberWithAgent(t, "Noah", "Luna")
	_, id := e.Introduce(t, maya, noah, "sports")
	for _, m := range []struct {
		who              testkit.Member
		body, visibility string
	}{{maya, "Plays tennis", "shareable"}, {noah, "Plays tennis", "shareable"}, {noah, "Loves chess", "private"}, {maya, "Loves chess", "shareable"},
		{noah, "Enjoys hiking", "matching"}, {maya, "Enjoys hiking", "shareable"}, {noah, "Collects stamps", "shareable"}} {
		e.Exec(t, `INSERT INTO memories (profile_id, category, key, body, visibility, source) VALUES ($1, 'interests', $2::text, $2::text, $3::text::visibility, 'manual')`, m.who.ID, m.body, m.visibility)
	}
	testkit.Call[any](t, e.Env, maya, "POST", "/v1/conversations/"+id.String()+"/suggestions", nil, 200)
	in := e.Engine.Last
	if len(in.Facts) != 1 || in.Facts[0].Text != "Plays tennis" || len(in.Topics) != 1 || in.Topics[0] != "tennis" {
		t.Fatalf("facts %+v topics %v", in.Facts, in.Topics)
	}
}

func TestReminderLimitHoldsInParallel(t *testing.T) {
	t.Parallel()
	e := peopletest.New(t)
	maya := e.Member(t, "Maya")
	e.Exec(t, `INSERT INTO reminders (profile_id, body, due_at) SELECT $1, 'x', now() + interval '1 day' FROM generate_series(1, 99)`, maya.ID)
	var wg sync.WaitGroup
	for range 12 {
		wg.Go(func() {
			e.Do(t, maya, "POST", "/v1/reminders", map[string]any{"body": "x", "due_at": e.Clock.Now().Add(time.Hour)})
		})
	}
	wg.Wait()
	if n := e.Count(t, `SELECT count(*) FROM reminders`); n != 100 {
		t.Fatalf("%d reminders", n)
	}
}
