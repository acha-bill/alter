package goallink_test

import (
	"slices"
	"strings"
	"testing"
	"time"

	"alter/internal/goallink"
	"alter/internal/intention"
	"alter/internal/match"
	"alter/internal/memory"
	"alter/internal/network"
	"alter/internal/network/networktest"
	"alter/internal/platform/testkit"
)

type body = map[string]any

func goal(t *testing.T, e *networktest.Env, m testkit.Member, start bool, in body) intention.Intention {
	t.Helper()
	i := testkit.Call[intention.Intention](t, e.Env, m, "POST", "/v1/intentions", in, 201)
	if start {
		i = testkit.Call[intention.Intention](t, e.Env, m, "POST", "/v1/intentions/"+i.ID.String()+"/activate", nil, 200)
		e.WorkJobs(t) // so that only the link brings the next person to it
	}
	return i
}

func share(t *testing.T, e *networktest.Env, m testkit.Member, i intention.Intention) string {
	t.Helper()
	s := testkit.Call[goallink.Sharing](t, e.Env, m, "PUT", "/v1/intentions/"+i.ID.String()+"/link", body{}, 200)
	if s.Link == nil || s.Link.Text != s.Text {
		t.Fatalf("no link: %+v", s)
	}
	return s.Link.Code
}

func accept(t *testing.T, e *networktest.Env, m testkit.Member, code string) *goallink.Invite {
	t.Helper()
	got := testkit.Call[goallink.Saved](t, e.Env, m, "PUT", "/v1/me/invite", body{"code": code}, 200)
	if got.Invite == nil || got.You == nil || got.You.Relation != "new" {
		t.Fatalf("not saved: %+v", got)
	}
	return got.Invite
}

func relation(t *testing.T, e *networktest.Env, m testkit.Member, code string) string {
	t.Helper()
	return testkit.Call[goallink.You](t, e.Env, m, "GET", "/v1/links/"+code+"/you", nil, 200).Relation
}

func send(t *testing.T, e *networktest.Env, m testkit.Member, i intention.Intention, status int, pause ...intention.Intention) testkit.Response {
	t.Helper()
	ids := []string{}
	for _, p := range pause {
		ids = append(ids, p.ID.String())
	}
	r := e.Do(t, m, "POST", "/v1/me/invite/send", body{"intention_id": i.ID, "pause": ids})
	if r.Status != status {
		t.Fatalf("send: status %d, want %d: %s", r.Status, status, r.Body)
	}
	if status == 200 {
		e.WorkJobs(t)
	}
	return r
}

func sweep(t *testing.T, e *networktest.Env) {
	t.Helper()
	if _, err := e.Deps.Jobs.Insert(t.Context(), network.SweepArgs{}, nil); err != nil {
		t.Fatal(err)
	}
	e.WorkJobs(t)
}

func from(d goallink.Draft) body {
	return body{"category": d.Category, "objective": d.Objective, "topics": d.Topics, "remote_ok": d.RemoteOK, "preferences": d.Preferences}
}

var squash = body{"category": "sports", "objective": "Find a squash partner", "topics": []string{"squash"}, "description": "SECRET_DETAILS",
	"preferences":     []match.Term{{Label: "SECRET_PREFERENCE"}},
	"match_questions": []match.Question{{Question: "How competitive are you?", Answer: "Very", Acceptable: []string{"Very"}, Required: true, Ask: true}}}

func TestALinkSaysOnlyWhatItsGoalSays(t *testing.T) {
	t.Parallel()
	e := networktest.New(t)
	ana, ben := e.Person(t, "Ana"), e.Person(t, "Ben")
	i := goal(t, e, ana, true, squash)
	path := "/v1/intentions/" + i.ID.String() + "/link"
	before := testkit.Call[goallink.Sharing](t, e.Env, ana, "GET", path, nil, 200)
	if before.Link != nil || before.Text != "is looking for a squash partner" || !slices.Equal(before.Subjects, []string{"Squash"}) {
		t.Fatalf("%+v", before)
	}
	// Nobody can give the page other words than the goal's.
	if r := e.Do(t, ana, "PUT", path, body{"text": "a tennis partner"}); r.Status != 400 {
		t.Error("took words for the link:", r.Status)
	}
	if r := e.Do(t, ben, "PUT", path, body{}); r.Status != 404 {
		t.Error("shared somebody else's goal:", r.Status)
	}
	code := share(t, e, ana, i)
	if again := share(t, e, ana, i); again != code {
		t.Error("a second tap changed the link")
	}
	r := e.Do(t, testkit.Member{}, "GET", "/v1/links/"+code, nil)
	page := string(r.Body)
	if r.Status != 200 || !strings.Contains(page, `"text":"is looking for a squash partner"`) || !strings.Contains(page, `"first_name":"Ana"`) {
		t.Fatalf("%d %s", r.Status, page)
	}
	invite := e.Do(t, ben, "PUT", "/v1/me/invite", body{"code": code})
	for _, secret := range []string{"SECRET", "competitive", "Very", ana.ID.String(), i.ID.String(), ana.Email} {
		if strings.Contains(page, secret) || strings.Contains(string(invite.Body), secret) {
			t.Errorf("told a visitor %q", secret)
		}
	}
	// A code that never was and one that was turned off are the same to everybody.
	testkit.Call[goallink.Sharing](t, e.Env, ana, "DELETE", path, nil, 200)
	off, never := e.Do(t, testkit.Member{}, "GET", "/v1/links/"+code, nil), e.Do(t, testkit.Member{}, "GET", "/v1/links/aaaaaaaaaaaaaaaa", nil)
	if off.Status != 404 || string(off.Body) != string(never.Body) {
		t.Errorf("%s\n%s", off.Body, never.Body)
	}
	if share(t, e, ana, i) == code {
		t.Error("a link that was turned off came back")
	}
}

// The page follows the goal, so it can never say something else.
func TestChangingAGoalChangesItsPage(t *testing.T) {
	t.Parallel()
	e := networktest.New(t)
	ana := e.Person(t, "Ana")
	i := goal(t, e, ana, true, squash)
	goalPath := "/v1/intentions/" + i.ID.String()
	change := func(objective string, status int) {
		t.Helper()
		if r := e.Do(t, ana, "PATCH", goalPath, body{"objective": objective}); r.Status != status {
			t.Errorf("%q: %d %s", objective, r.Status, r.Body)
		}
	}
	says := func(code string) string {
		t.Helper()
		return testkit.Call[goallink.Page](t, e.Env, testkit.Member{}, "GET", "/v1/links/"+code, nil, 200).Text
	}
	unsafe := []string{"Find a squash partner, call 416 555 0199 22", "Find a squash partner, see example.com/ana", "Find a squash partner who will lend me money", "Find someone to date"}
	for _, bad := range unsafe {
		e.Exec(t, `UPDATE intentions SET objective = $2 WHERE id = $1`, i.ID, bad)
		if r := e.Do(t, ana, "PUT", goalPath+"/link", body{}); r.Status != 422 {
			t.Errorf("shared %q: %d", bad, r.Status)
		}
	}
	change("Play squash with someone relaxed", 200)
	code := share(t, e, ana, i)
	if got := says(code); got != "wants to play squash with someone relaxed" {
		t.Error(got)
	}
	for _, bad := range unsafe {
		change(bad, 422)
	}
	long := "Find a squash partner " + strings.Repeat("a", 178)
	change(long, 200)
	if got := says(code); !strings.HasSuffix(got, strings.Repeat("a", 178)) {
		t.Error("cut a long goal:", got)
	}
	change("Find a patient squash partner", 200)
	if got := says(code); got != "is looking for a patient squash partner" {
		t.Error(got)
	}
	// Before links followed their goals, owners approved other words. Those stay until
	// the owner saves the goal, because nobody told them the goal itself would show.
	e.Exec(t, `UPDATE goal_links SET text = 'someone to play with'`)
	testkit.Call[any](t, e.Env, ana, "PATCH", goalPath, body{"level": "beginner"}, 200)
	if got := says(code); got != "is looking for someone to play with" {
		t.Error("showed a goal its owner had kept private:", got)
	}
	change("Find a patient squash partner", 200)
	if got := says(code); got != "is looking for a patient squash partner" {
		t.Error(got)
	}
	// Contact details in a goal nobody else reads are the member's own business.
	testkit.Call[any](t, e.Env, ana, "DELETE", goalPath+"/link", nil, 200)
	change("Find a squash partner, see example.com/ana", 200)
}

func TestAPausedOrFinishedGoalPausesOrEndsItsLink(t *testing.T) {
	t.Parallel()
	e := networktest.New(t)
	ana := e.Person(t, "Ana")
	i := goal(t, e, ana, false, squash)
	if r := e.Do(t, ana, "PUT", "/v1/intentions/"+i.ID.String()+"/link", body{}); r.ErrorCode() != "not_active" {
		t.Fatal("shared a draft:", r.Status)
	}
	act := func(action string) {
		testkit.Call[any](t, e.Env, ana, "POST", "/v1/intentions/"+i.ID.String()+"/"+action, nil, 200)
	}
	act("activate")
	code := share(t, e, ana, i)
	state := func(want string) {
		t.Helper()
		p := testkit.Call[goallink.Page](t, e.Env, testkit.Member{}, "GET", "/v1/links/"+code, nil, 200)
		if p.State != want || (p.Text != "") != (want == "open") {
			t.Errorf("%+v, want %s", p, want)
		}
	}
	state("open")
	act("pause")
	state("paused")
	act("resume")
	state("open")
	e.Exec(t, `UPDATE agents SET paused_at = now() WHERE profile_id = $1`, ana.ID)
	state("paused")
	e.Exec(t, `UPDATE agents SET paused_at = NULL WHERE profile_id = $1`, ana.ID)
	e.Exec(t, `UPDATE profiles SET discoverable = false WHERE id = $1`, ana.ID)
	state("paused")
	e.Exec(t, `UPDATE profiles SET discoverable = true WHERE id = $1`, ana.ID)
	act("complete")
	state("ended")
	e.Exec(t, `UPDATE profiles SET suspended_at = now() WHERE id = $1`, ana.ID)
	if r := e.Do(t, testkit.Member{}, "GET", "/v1/links/"+code, nil); r.Status != 404 {
		t.Error("a suspended member's link still works")
	}
}

func TestADatingLinkNeedsAClearYes(t *testing.T) {
	t.Parallel()
	e := networktest.New(t)
	ana := e.Person(t, "Ana")
	e.Exec(t, `UPDATE profiles SET email_verified_at = now(), dating_opt_in_at = now() WHERE id = $1`, ana.ID)
	i := goal(t, e, ana, true, body{"category": "dating", "objective": "Find someone to date"})
	path := "/v1/intentions/" + i.ID.String() + "/link"
	if r := e.Do(t, ana, "PUT", path, body{}); r.ErrorCode() != "confirm_dating" {
		t.Fatal(r.Status, r.ErrorCode())
	}
	if s := testkit.Call[goallink.Sharing](t, e.Env, ana, "PUT", path, body{"confirm_dating": true}, 200); s.Link == nil || !s.Dating {
		t.Fatalf("%+v", s)
	}
}

// The whole way: a visitor takes the same goal, both agents ask their owner's questions
// and both people get an introduction.
func TestAVisitorsAgentTalksToTheOwners(t *testing.T) {
	t.Parallel()
	e := networktest.New(t)
	ana, ben := e.Person(t, "Ana"), e.Person(t, "Ben")
	shared := goal(t, e, ana, true, squash)
	code := share(t, e, ana, shared)
	in := accept(t, e, ben, code)
	if in.Matching != nil || len(in.Running) != 0 || in.Draft.Objective != "Find a squash partner" || !slices.Equal(in.Draft.Topics, []string{"squash"}) {
		t.Fatalf("%+v", in)
	}
	mine := goal(t, e, ben, false, from(in.Draft))
	send(t, e, ben, mine, 200)
	if got := relation(t, e, ben, code); got != "talking" {
		t.Fatal(got)
	}
	one := func(m testkit.Member, i intention.Intention) intention.Intention {
		return testkit.Call[intention.Intention](t, e.Env, m, "GET", "/v1/intentions/"+i.ID.String(), nil, 200)
	}
	if got := one(ben, mine); got.Status != "active" || got.Invite == nil || got.Invite.State != "talking" || got.Invite.FirstName != "Ana" {
		t.Fatalf("%+v", got.Invite)
	}
	// Ana's own question reaches Ben from her agent, never during his setup.
	asked := testkit.Call[struct{ Items []memory.Request }](t, e.Env, ben, "GET", "/v1/disclosure/requests", nil, 200).Items
	if len(asked) != 1 || asked[0].Question != "How competitive are you?" {
		t.Fatalf("%+v", asked)
	}
	testkit.Call[any](t, e.Env, ben, "POST", "/v1/disclosure/requests/"+asked[0].ID.String(), body{"decision": "approve", "answer": "Very"}, 200)
	e.WorkJobs(t)
	theirs, hers := e.Cards(t, ben, "new"), e.Cards(t, ana, "incoming")
	if len(theirs) != 1 || len(hers) != 1 || !hers[0].ViaLink || theirs[0].ViaLink {
		t.Fatalf("%+v\n%+v", theirs, hers)
	}
	if got := one(ben, mine); got.Invite.State != "introduced" || got.Invite.Discovery == nil || *got.Invite.Discovery != theirs[0].ID {
		t.Fatalf("%+v", got.Invite)
	}
	if got := relation(t, e, ben, code); got != "introduced" {
		t.Error(got)
	}
	if got := relation(t, e, ana, code); got != "owner" {
		t.Error(got)
	}
	send(t, e, ben, mine, 200) // a second tap changes nothing
	if n := e.Count(t, `SELECT count(*) FROM investigations`); n != 1 {
		t.Error("investigations:", n)
	}
	if s := testkit.Call[goallink.Sharing](t, e.Env, ana, "GET", "/v1/intentions/"+shared.ID.String()+"/link", nil, 200); s.Link.Came != 1 || s.Link.Introduced != 1 {
		t.Errorf("%+v", s.Link)
	}
}

// The visitor hears that nothing came of it in the same words whatever the reason, and
// the owner hears nothing.
func TestNoFitIsNeutral(t *testing.T) {
	t.Parallel()
	var said []string
	for name, change := range map[string]func(*networktest.Env, testkit.Member, testkit.Member){
		"far away": func(e *networktest.Env, _, ben testkit.Member) { e.Move(t, ben, 400) },
		"blocked": func(e *networktest.Env, ana, ben testkit.Member) {
			e.Exec(t, `INSERT INTO blocks VALUES ($1, $2)`, ana.ID, ben.ID)
		},
	} {
		e := networktest.New(t)
		ana, ben := e.Person(t, "Ana"), e.Person(t, "Ben")
		i := goal(t, e, ana, true, squash)
		code := share(t, e, ana, i)
		in := accept(t, e, ben, code)
		change(e, ana, ben)
		mine := goal(t, e, ben, false, from(in.Draft))
		send(t, e, ben, mine, 200)
		if got := relation(t, e, ben, code); got != "none" {
			t.Errorf("%s: %s", name, got)
		}
		var title, words string
		if err := e.Deps.DB.QueryRow(t.Context(), `SELECT title, body FROM notifications WHERE profile_id = $1`, ben.ID).Scan(&title, &words); err != nil {
			t.Fatal(name, err)
		}
		said = append(said, title+words)
		if n := e.Count(t, `SELECT count(*) FROM notifications WHERE profile_id = $1`, ana.ID); n != 0 {
			t.Error("the owner was told")
		}
		s := testkit.Call[goallink.Sharing](t, e.Env, ana, "GET", "/v1/intentions/"+i.ID.String()+"/link", nil, 200)
		if s.Link.Came != 1 || s.Link.Introduced != 0 {
			t.Errorf("%+v", s.Link)
		}
		if got := testkit.Call[goallink.Saved](t, e.Env, ben, "PUT", "/v1/me/invite", body{"code": code}, 200); got.Invite != nil || got.You.Relation != "none" {
			t.Errorf("asked again at once: %+v", got)
		}
		e.Exec(t, `UPDATE goal_invites SET updated_at = updated_at - interval '31 days'`)
		if got := relation(t, e, ben, code); got != "new" {
			t.Errorf("%s after a month: %s", name, got)
		}
	}
	if said[0] != said[1] {
		t.Errorf("the words give the reason away: %q", said)
	}
}

func TestOneGoalAtATimeOnTheFreePlan(t *testing.T) {
	t.Parallel()
	e := networktest.New(t)
	ana, ben := e.Person(t, "Ana"), e.Person(t, "Ben")
	code := share(t, e, ana, goal(t, e, ana, true, body{"category": "sports", "objective": "Find a squash partner", "topics": []string{"squash"}}))
	other := goal(t, e, ben, true, body{"category": "learning", "objective": "Practise Spanish", "topics": []string{"spanish"}})
	in := accept(t, e, ben, code)
	if in.Matching != nil || len(in.Running) != 1 || in.Running[0].ID != other.ID {
		t.Fatalf("%+v", in)
	}
	mine := goal(t, e, ben, false, from(in.Draft))
	if r := send(t, e, ben, mine, 402); r.ErrorCode() != "limit_reached" {
		t.Fatal(r.ErrorCode())
	}
	if e.Count(t, `SELECT count(*) FROM goal_invites WHERE state = 'saved'`) != 1 || e.Count(t, `SELECT count(*) FROM intentions WHERE id = $1 AND status = 'active'`, other.ID) != 1 {
		t.Fatal("a refused step changed something")
	}
	send(t, e, ben, mine, 200, other)
	if e.Count(t, `SELECT count(*) FROM intentions WHERE id = $1 AND status = 'paused'`, other.ID) != 1 ||
		e.Count(t, `SELECT count(*) FROM intentions WHERE id = $1 AND status = 'active'`, mine.ID) != 1 {
		t.Error("did not swap the goals")
	}
	if len(e.Cards(t, ben, "new")) != 1 || len(e.Cards(t, ana, "incoming")) != 1 {
		t.Error("not introduced")
	}
}

func TestAnActiveGoalThatMatchesIsUsedAsItIs(t *testing.T) {
	t.Parallel()
	e := networktest.New(t)
	ana, ben, cleo := e.Person(t, "Ana"), e.Person(t, "Ben"), e.Person(t, "Cleo")
	want := body{"category": "sports", "objective": "Find a squash partner", "topics": []string{"squash"}}
	e.Move(t, ana, 60) // out of reach of an ordinary search, until Ben looks farther
	code := share(t, e, ana, goal(t, e, ana, true, want))
	mine := goal(t, e, ben, true, want)
	in := accept(t, e, ben, code)
	if in.Matching == nil || in.Matching.ID != mine.ID {
		t.Fatalf("%+v", in)
	}
	send(t, e, ben, mine, 200)
	if got := relation(t, e, ben, code); got != "none" {
		t.Error("ignored how far either of them is willing to go:", got)
	}
	tennis := goal(t, e, cleo, false, body{"category": "dating", "objective": "Find someone to date"})
	accept(t, e, cleo, code)
	if r := send(t, e, cleo, tennis, 409); r.ErrorCode() != "different_goal" {
		t.Error(r.ErrorCode())
	}
	testkit.Call[any](t, e.Env, cleo, "DELETE", "/v1/me/invite", nil, 200)
	if e.Count(t, `SELECT count(*) FROM goal_invites WHERE profile_id = $1`, cleo.ID) != 0 {
		t.Error("the invitation was kept")
	}
}

// Ordinary searches leave someone with five waiting introductions alone. People who
// came through their link are who they asked for.
func TestAPopularLinkDropsNobody(t *testing.T) {
	t.Parallel()
	e := networktest.New(t)
	ana := e.Person(t, "Ana")
	want := body{"category": "sports", "objective": "Find a squash partner", "topics": []string{"squash"}}
	code := share(t, e, ana, goal(t, e, ana, true, want))
	const many = 7
	for n := range many {
		m := e.Person(t, "Guest"+string(rune('A'+n)))
		e.Exec(t, `UPDATE profiles SET discoverable = false WHERE id = $1`, m.ID) // so that only the link brings them together
		in := accept(t, e, m, code)
		send(t, e, m, goal(t, e, m, false, from(in.Draft)), 200)
	}
	if got := e.Count(t, `SELECT count(*) FROM discoveries WHERE profile_id = $1 AND direction = 'incoming'`, ana.ID); got != many {
		t.Errorf("%d of %d were introduced", got, many)
	}
}

// Whatever stops the check for a while, the two agents talk when it is over.
func TestTheCheckWaitsForAPause(t *testing.T) {
	t.Parallel()
	e := networktest.New(t)
	ana, ben := e.Person(t, "Ana"), e.Person(t, "Ben")
	want := body{"category": "sports", "objective": "Find a squash partner", "topics": []string{"squash"}}
	hers := goal(t, e, ana, true, want)
	code := share(t, e, ana, hers)
	in := accept(t, e, ben, code)
	act := func(action string) {
		testkit.Call[any](t, e.Env, ana, "POST", "/v1/intentions/"+hers.ID.String()+"/"+action, nil, 200)
	}
	act("pause")
	e.WorkJobs(t)
	send(t, e, ben, goal(t, e, ben, false, from(in.Draft)), 200)
	if got := relation(t, e, ben, code); got != "talking" {
		t.Fatal(got)
	}
	act("resume")
	e.Clock.Advance(2 * time.Minute)
	sweep(t, e)
	if got := relation(t, e, ben, code); got != "introduced" {
		t.Error("the agents never talked:", got)
	}
}

func TestEndingTheGoalEndsTheWait(t *testing.T) {
	t.Parallel()
	e := networktest.New(t)
	ana, ben := e.Person(t, "Ana"), e.Person(t, "Ben")
	hers := goal(t, e, ana, true, squash)
	code := share(t, e, ana, hers)
	in := accept(t, e, ben, code)
	mine := goal(t, e, ben, false, from(in.Draft))
	send(t, e, ben, mine, 200) // waits for Ben's answer
	testkit.Call[any](t, e.Env, ana, "POST", "/v1/intentions/"+hers.ID.String()+"/complete", nil, 200)
	e.Clock.Advance(2 * time.Minute)
	sweep(t, e)
	got := testkit.Call[intention.Intention](t, e.Env, ben, "GET", "/v1/intentions/"+mine.ID.String(), nil, 200)
	if got.Status != "active" || got.Invite == nil || got.Invite.State != "none" {
		t.Errorf("%s %+v", got.Status, got.Invite)
	}
	// Someone still in setup is told that it ended, and can start their own goal.
	cleo := e.Person(t, "Cleo")
	e.Exec(t, `INSERT INTO goal_invites (link_id, profile_id) SELECT id, $1 FROM goal_links`, cleo.ID)
	if in := testkit.Call[goallink.Saved](t, e.Env, cleo, "GET", "/v1/me/invite", nil, 200).Invite; in == nil || in.State != "ended" {
		t.Errorf("%+v", in)
	}
	if r := send(t, e, cleo, goal(t, e, cleo, false, squash), 409); r.ErrorCode() != "link_ended" {
		t.Error(r.ErrorCode())
	}
}

// A goal for two different people is answered from the other side.
func TestTheOtherSideOfAGoal(t *testing.T) {
	t.Parallel()
	for name, x := range map[string]struct {
		goal  body
		reply string
	}{
		"needs a mentor": {body{"category": "mentorship", "objective": "Find a mentor for my startup", "topics": []string{"small_business"}}, "Be a mentor"},
		"is a mentor":    {body{"category": "mentorship", "objective": "Be a mentor", "topics": []string{"small_business"}}, "Find a mentor"},
		"a co-founder":   {body{"category": "entrepreneurship", "objective": "Find a technical co-founder"}, "Be a technical co-founder"},
		"teaches":        {body{"category": "learning", "objective": "Teach someone guitar", "topics": []string{"guitar"}}, "Learn guitar"},
	} {
		e := networktest.New(t)
		ana, ben := e.Person(t, "Ana"), e.Person(t, "Ben")
		code := share(t, e, ana, goal(t, e, ana, true, x.goal))
		in := accept(t, e, ben, code)
		if !strings.HasPrefix(in.Draft.Objective, x.reply) {
			t.Errorf("%s: %q", name, in.Draft.Objective)
		}
		send(t, e, ben, goal(t, e, ben, false, from(in.Draft)), 200)
		if got := relation(t, e, ben, code); got != "introduced" {
			t.Errorf("%s: %s", name, got)
		}
	}
}

// Both searches can find the pair in the same moment. The invitation still counts.
func TestBothSearchesAtOnce(t *testing.T) {
	t.Parallel()
	e := networktest.New(t)
	ana, ben := e.Person(t, "Ana"), e.Person(t, "Ben")
	want := body{"category": "sports", "objective": "Find a squash partner", "topics": []string{"squash"}}
	hers := goal(t, e, ana, true, want)
	in := accept(t, e, ben, share(t, e, ana, hers))
	mine := goal(t, e, ben, false, from(in.Draft))
	for range 3 {
		if _, err := e.Deps.Jobs.Insert(t.Context(), network.ExploreArgs{IntentionID: hers.ID}, nil); err != nil {
			t.Fatal(err)
		}
	}
	send(t, e, ben, mine, 200)
	if n := e.Count(t, `SELECT count(*) FROM goal_invites WHERE state = 'introduced' AND investigation_id IS NOT NULL`); n != 1 {
		t.Error("the invitation did not notice the introduction")
	}
	if e.Count(t, `SELECT count(*) FROM discoveries`) != 2 {
		t.Error("introduced more or less than once")
	}
}

// A draft made for an invitation keeps it, so it can be sent after a break.
func TestTheDraftKeepsItsInvitation(t *testing.T) {
	t.Parallel()
	e := networktest.New(t)
	ana, ben := e.Person(t, "Ana"), e.Person(t, "Ben")
	want := body{"category": "sports", "objective": "Find a squash partner", "topics": []string{"squash"}}
	hers := goal(t, e, ana, true, want)
	code := share(t, e, ana, hers)
	in := accept(t, e, ben, code)
	draft := goal(t, e, ben, false, from(in.Draft))
	if res := e.Do(t, ana, "PATCH", "/v1/me/invite", body{"intention_id": hers.ID}); res.ErrorCode() != "no_invite" {
		t.Error("kept a draft for no invitation", res.ErrorCode())
	}
	if res := e.Do(t, ben, "PATCH", "/v1/me/invite", body{"intention_id": hers.ID}); res.Status != 404 {
		t.Error("took another member's goal", res.Status)
	}
	saved := testkit.Call[goallink.Saved](t, e.Env, ben, "PATCH", "/v1/me/invite", body{"intention_id": draft.ID}, 200)
	if saved.Invite == nil || saved.Invite.Intention == nil || *saved.Invite.Intention != draft.ID {
		t.Fatal("the draft was not kept")
	}
	state := func() string {
		i := testkit.Call[intention.Intention](t, e.Env, ben, "GET", "/v1/intentions/"+draft.ID.String(), nil, 200)
		if i.Invite == nil {
			return ""
		}
		return i.Invite.State
	}
	if state() != "saved" {
		t.Error("the draft does not show its invitation:", state())
	}
	// Opening the link again does not start over.
	if again := accept(t, e, ben, code); again.Intention == nil || *again.Intention != draft.ID {
		t.Error("the draft was forgotten")
	}
	testkit.Call[goallink.Sharing](t, e.Env, ana, "DELETE", "/v1/intentions/"+hers.ID.String()+"/link", nil, 200)
	if state() != "" {
		t.Error("the draft still offers a link that is off")
	}
}
