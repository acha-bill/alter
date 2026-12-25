package network_test

import (
	"slices"
	"testing"
	"time"

	"alter/internal/match"
	"alter/internal/memory"
	"alter/internal/network"
	"alter/internal/network/networktest"
	"alter/internal/platform/testkit"
)

func waiting(t *testing.T, e *networktest.Env, who testkit.Member) []memory.Request {
	t.Helper()
	items := testkit.Call[struct{ Items []memory.Request }](t, e.Env, who, "GET", "/v1/disclosure/requests", nil, 200).Items
	return slices.DeleteFunc(items, func(r memory.Request) bool { return r.State != "pending" })
}

func reply(t *testing.T, e *networktest.Env, who testkit.Member, r memory.Request, answer string) {
	t.Helper()
	body := map[string]any{"decision": "deny"}
	if answer != "" {
		body = map[string]any{"decision": "approve", "answer": answer}
	}
	testkit.Call[any](t, e.Env, who, "POST", "/v1/disclosure/requests/"+r.ID.String(), body, 200)
	e.WorkJobs(t)
}

func question(text, want string, must bool) match.Question {
	q := match.Question{Question: text, Answer: "PRIVATE_OWN", Acceptable: []string{want}, Required: must, Ask: true}
	if want == "" {
		q.Acceptable, q.AcceptAny = []string{}, true
	}
	return q
}

// Whether an answer must fit never decides whether the question is asked.
func TestEveryQuestionIsAskedBeforeAnIntroduction(t *testing.T) {
	const must, prefer, neutral = "Are you religious?", "What pace do you like?", "Where do you usually play?"
	ask := func(t *testing.T) (*networktest.Env, testkit.Member, testkit.Member, map[string]memory.Request) {
		e := networktest.New(t)
		ana, ben, want := pair(t, e)
		e.Want(t, ben, want)
		want.MatchQuestions = []match.Question{question(must, "Somewhat", true), question(prefer, "Casual", false), question(neutral, "", false)}
		e.Explore(t, e.Want(t, ana, want))
		asked := map[string]memory.Request{}
		for _, r := range waiting(t, e, ben) {
			if r.Kind != "match" || r.Recipient.FirstName != "Ana" || r.Fact != nil {
				t.Fatalf("not a private match question from Ana: %+v", r)
			}
			asked[r.Question] = r
		}
		if len(asked) != 3 || asked[must].Question == "" || asked[prefer].Question == "" || asked[neutral].Question == "" {
			t.Fatalf("asked %d of 3 questions", len(asked))
		}
		if len(waiting(t, e, ana)) != 0 || e.Count(t, `SELECT count(*) FROM discoveries`) != 0 {
			t.Fatal("asked the member their own question or did not wait for answers")
		}
		if e.Count(t, `SELECT count(*) FROM notifications WHERE profile_id=$1`, ben.ID) != 1 {
			t.Fatal("several questions should send one notice")
		}
		return e, ana, ben, asked
	}
	t.Run("answers that fit", func(t *testing.T) {
		t.Parallel()
		e, ana, ben, asked := ask(t)
		reply(t, e, ben, asked[must], "Somewhat")
		if len(e.Cards(t, ana, "new")) != 0 {
			t.Fatal("did not wait for the other answers")
		}
		reply(t, e, ben, asked[prefer], "Casual")
		reply(t, e, ben, asked[neutral], "") // a skip
		if len(e.Cards(t, ana, "new")) != 1 || len(e.Cards(t, ben, "incoming")) != 1 {
			t.Fatal("a fitting pair was not introduced")
		}
		for _, sql := range []string{`SELECT count(*) FROM discoveries d WHERE to_jsonb(d)::text ~* $1`, `SELECT count(*) FROM investigation_messages WHERE body ~* $1`,
			`SELECT count(*) FROM investigations WHERE checks::text ~* $1`, `SELECT count(*) FROM notifications WHERE title||body ~* $1`} {
			if e.Count(t, sql, `religious|somewhat|casual|PRIVATE_OWN`) != 0 {
				t.Fatal("a private question or answer reached the other side")
			}
		}
	})
	t.Run("a must-fit answer that does not", func(t *testing.T) {
		t.Parallel()
		e, _, ben, asked := ask(t)
		reply(t, e, ben, asked[must], "Not at all")
		if e.Count(t, `SELECT count(*) FROM investigations WHERE state='rejected'`) != 1 || e.Count(t, `SELECT count(*) FROM discoveries`) != 0 || len(waiting(t, e, ben)) != 0 {
			t.Fatal("introduced someone who does not fit, or kept asking them")
		}
	})
	t.Run("a must-fit question skipped", func(t *testing.T) {
		t.Parallel()
		e, _, ben, asked := ask(t)
		reply(t, e, ben, asked[must], "")
		if e.Count(t, `SELECT count(*) FROM discoveries`) != 0 || len(waiting(t, e, ben)) != 0 {
			t.Fatal("a skipped must-fit question led to an introduction or more questions")
		}
	})
	t.Run("another answer that does not fit", func(t *testing.T) {
		t.Parallel()
		e, ana, ben, asked := ask(t)
		reply(t, e, ben, asked[must], "Somewhat")
		reply(t, e, ben, asked[neutral], "In the park")
		reply(t, e, ben, asked[prefer], "Competitive")
		if len(e.Cards(t, ana, "new")) != 1 {
			t.Fatal("a preference was treated as a requirement")
		}
	})
	t.Run("no answer", func(t *testing.T) {
		t.Parallel()
		e, ana, ben, asked := ask(t)
		e.Clock.Advance(25 * time.Hour)
		runBackground(t, e, network.SweepArgs{})
		if e.Count(t, `SELECT count(*) FROM discoveries`) != 0 {
			t.Fatal("introduced without the must-fit answer")
		}
		reply(t, e, ben, asked[must], "Somewhat")
		if len(e.Cards(t, ana, "new")) != 1 || len(waiting(t, e, ben)) != 0 {
			t.Fatal("answers that need not fit held the introduction for more than a day")
		}
	})
}

func TestQuestionsThatNeedNotFitStopWaitingAfterADay(t *testing.T) {
	e := networktest.New(t)
	ana, ben, want := pair(t, e)
	e.Want(t, ben, want)
	want.MatchQuestions = []match.Question{question("What pace do you like?", "Casual", false)}
	e.Explore(t, e.Want(t, ana, want))
	runBackground(t, e, network.SweepArgs{})
	if len(waiting(t, e, ben)) != 1 || len(e.Cards(t, ana, "new")) != 0 {
		t.Fatal("did not wait for the answer")
	}
	e.Clock.Advance(25 * time.Hour)
	runBackground(t, e, network.SweepArgs{})
	if len(e.Cards(t, ana, "new")) != 1 || len(waiting(t, e, ben)) != 0 {
		t.Fatal("no introduction after a day, or a question left behind that no longer matters")
	}
}

// Both goals ask, and someone without a goal of their own can answer too.
func TestQuestionsGoBothWaysAndNeedNoGoal(t *testing.T) {
	t.Run("both ways", func(t *testing.T) {
		t.Parallel()
		e := networktest.New(t)
		ana, ben, want := pair(t, e)
		theirs := want
		theirs.MatchQuestions = []match.Question{question("Do you smoke?", "No", true)}
		e.Want(t, ben, theirs)
		want.MatchQuestions = []match.Question{question("Do you drive?", "Yes", true)}
		e.Explore(t, e.Want(t, ana, want))
		a, b := waiting(t, e, ana), waiting(t, e, ben)
		if len(a) != 1 || a[0].Question != "Do you smoke?" || len(b) != 1 || b[0].Question != "Do you drive?" {
			t.Fatal("both members' questions should be asked")
		}
		reply(t, e, ana, a[0], "No")
		reply(t, e, ben, b[0], "Yes")
		if len(e.Cards(t, ana, "new")) != 1 {
			t.Fatal("not introduced")
		}
	})
	t.Run("without a goal", func(t *testing.T) {
		t.Parallel()
		e := networktest.New(t)
		ana, ben, want := pair(t, e)
		want.MatchQuestions = []match.Question{question("Do you drive?", "Yes", true)}
		e.Explore(t, e.Want(t, ana, want))
		asked := waiting(t, e, ben)
		if len(asked) != 1 {
			t.Fatal("not asked")
		}
		reply(t, e, ben, asked[0], "Yes")
		if len(e.Cards(t, ana, "new")) != 1 {
			t.Fatal("not introduced")
		}
	})
}

// An answer is used again for the same kind of goal until it is taken back. A skip
// only holds for the person who asked.
func TestAnswersAreKeptForOtherMatches(t *testing.T) {
	for _, c := range []struct {
		name, answer string
		revoke       bool
		asked        int
	}{{"answered", "Yes", false, 0}, {"skipped", "", false, 1}, {"taken back", "Yes", true, 1}} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			e := networktest.New(t)
			ana, ben, want := pair(t, e)
			want.MatchQuestions = []match.Question{question("Do you drive?", "Yes", false)}
			e.Explore(t, e.Want(t, ana, want))
			first := waiting(t, e, ben)[0]
			reply(t, e, ben, first, c.answer)
			if c.revoke {
				testkit.Call[any](t, e.Env, ben, "POST", "/v1/disclosure/requests/"+first.ID.String(), map[string]any{"decision": "revoke"}, 200)
			}
			cleo := e.Person(t, "Cleo")
			e.Explore(t, e.Want(t, cleo, want))
			if n := len(slices.DeleteFunc(waiting(t, e, ben), func(r memory.Request) bool { return r.Recipient.FirstName != "Cleo" })); n != c.asked {
				t.Fatalf("asked %d times for the second person, want %d", n, c.asked)
			}
		})
	}
}

func TestMatchAnswerRules(t *testing.T) {
	e := networktest.New(t)
	ana, ben, want := pair(t, e)
	want.MatchQuestions = []match.Question{question("Do you drive?", "Yes", true)}
	e.Explore(t, e.Want(t, ana, want))
	path := "/v1/disclosure/requests/" + waiting(t, e, ben)[0].ID.String()
	for name, body := range map[string]map[string]any{
		"no answer": {"decision": "approve"}, "blank": {"decision": "approve", "answer": " "},
		"contact": {"decision": "approve", "answer": "Text me on +44 7700 900123"},
	} {
		if r := e.Do(t, ben, "POST", path, body); r.Status != 422 {
			t.Errorf("%s: %d", name, r.Status)
		}
	}
	if r := e.Do(t, ana, "POST", path, map[string]any{"decision": "approve", "answer": "Yes"}); r.Status != 404 {
		t.Errorf("the person who asked could answer: %d", r.Status)
	}
}

// Waiting for a person's answer takes nobody off the map, and nobody is swamped.
func TestWaitingForAnswersKeepsTheIslandMoving(t *testing.T) {
	e := networktest.New(t)
	ana, ben, want := pair(t, e)
	want.MatchQuestions = []match.Question{question("Do you drive?", "Yes", true)}
	e.Explore(t, e.Want(t, ana, want))
	if len(waiting(t, e, ben)) != 1 {
		t.Fatal("not asked")
	}
	e.Clock.Advance(16 * time.Minute)
	e.Network.Island = fixedStop("market")
	checkIsland(t, e.Network.Meet(t.Context()))
	if e.Count(t, `SELECT count(*) FROM island_walks`) != 2 {
		t.Fatal("an agent waiting for an answer should still walk")
	}
	for _, name := range []string{"Cleo", "Dan", "Eve", "Finn", "Gail"} {
		e.Explore(t, e.Want(t, e.Person(t, name), want))
	}
	if n := len(waiting(t, e, ben)); n != 5 {
		t.Fatalf("questions from %d people are waiting, want 5 at most", n)
	}
}
