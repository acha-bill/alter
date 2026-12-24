package network_test

import (
	"context"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5"

	"alter/internal/discovery"
	"alter/internal/match"
	"alter/internal/network/networktest"
	"alter/internal/platform/testkit"
)

// pair is two people who suit each other for tennis.
func pair(t *testing.T, e *networktest.Env) (ana, ben testkit.Member, want match.Want) {
	ana, ben = e.Person(t, "Ana"), e.Person(t, "Ben")
	want = match.Want{Category: "sports", Objective: "Find a beginner tennis partner", Topics: []string{"tennis"}, Level: "beginner",
		Availability: []string{"sat_morning"}}
	e.Fact(t, ben, "shareable", "interest.tennis", "Beginner tennis player")
	return ana, ben, want
}

func TestTennisEndToEnd(t *testing.T) {
	e := networktest.New(t)
	ana, ben, want := pair(t, e)
	e.Want(t, ben, want)
	id := e.Want(t, ana, want)
	e.Explore(t, id)

	mine, theirs := e.Cards(t, ana, "new"), e.Cards(t, ben, "incoming")
	if len(mine) != 1 || len(theirs) != 1 {
		t.Fatalf("cards: %d and %d", len(mine), len(theirs))
	}
	d := testkit.Call[discovery.Discovery](t, e.Env, ana, "GET", "/v1/discoveries/"+mine[0].ID.String(), nil, 200)
	t.Logf("%s\n%s\nreasons %v\nopen %v\nchecks %v", d.Headline, d.Message, d.Reasons, d.OpenQuestions, d.Checks)
	if d.Exchange == nil || len(d.Exchange) != 0 || len(d.FollowUps) != 0 {
		t.Fatal("automatic investigation exposed dialogue")
	}
	if d.Status != "seen" || d.MyDecision != "pending" || d.Conversation != nil {
		t.Fatalf("unexpected card: %+v", d)
	}
	d = testkit.Call[discovery.Discovery](t, e.Env, ana, "POST", "/v1/discoveries/"+mine[0].ID.String()+"/accept", nil, 200)
	if d.Status != "accepted" || d.Conversation != nil || e.Count(t, `SELECT count(*) FROM connections`) != 0 {
		t.Fatal("one yes must open nothing")
	}
	d = testkit.Call[discovery.Discovery](t, e.Env, ben, "POST", "/v1/discoveries/"+theirs[0].ID.String()+"/accept", nil, 200)
	if d.Status != "connected" || d.Conversation == nil {
		t.Fatalf("two yeses must open a chat: %+v", d)
	}
}

// Two people who start at the same moment find each other once, without one
// search having to be repeated.
func TestSearchingForEachOtherAtOnce(t *testing.T) {
	for range 8 {
		e := networktest.New(t)
		ana, ben, want := pair(t, e)
		a, b := e.Want(t, ana, want), e.Want(t, ben, want)
		e.Tx(t, func(tx pgx.Tx) error {
			return errors.Join(e.Network.Explore(context.Background(), tx, a), e.Network.Explore(context.Background(), tx, b))
		})
		e.WorkJobs(t)
		if n := e.Count(t, `SELECT count(*) FROM discoveries`); n != 2 {
			t.Errorf("%d cards", n)
		}
		if n := e.Count(t, `SELECT count(*) FROM river_job WHERE cardinality(errors) > 0`); n != 0 {
			t.Errorf("%d jobs had to be repeated", n)
		}
	}
}
