package world_test

import (
	"testing"
	"time"

	"github.com/google/uuid"

	"alter/internal/network/networktest"
	"alter/internal/platform/testkit"
)

type liveSnapshot struct {
	Activity struct {
		EncounterID            *uuid.UUID `json:"encounter_id"`
		Companions             []struct{ Name string }
		Partner                *struct{ Name string }
		State, District, Phase string
		Speaker                *int
		Meetings               int
		Line                   *string
	}
}

func TestIslandChatPerspectives(t *testing.T) {
	e := networktest.New(t)
	ana, ben, cy, bystander := e.Person(t, "Ana"), e.Person(t, "Ben"), e.Person(t, "Cy"), e.Person(t, "Dee")
	members := []testkit.Member{ana, ben, cy}
	previous, id, group := uuid.New(), uuid.New(), uuid.New()
	at := func(m testkit.Member) liveSnapshot {
		return testkit.Call[liveSnapshot](t, e.Env, m, "GET", "/v1/world", nil, 200)
	}
	e.Exec(t, "UPDATE profiles SET synthetic = true WHERE id = $1", ben.ID)
	e.Exec(t, `INSERT INTO island_encounters (live, id, district, category, state, started_at, updated_at, next_at, expires_at)
		VALUES (true,$1,'market','community','closed',now() - interval '1 day',now(),now(),now()),
		       (true,$3,'picnic','community','closed',now() - interval '2 days',now(),now(),now()),
		       (true,$2,'cinema','community','talking',now(),now(),now(),now() + interval '1 hour')`, previous, id, group)
	e.Exec(t, `INSERT INTO island_seats (encounter_id,profile_id,seat,active)
		VALUES ($6,$3,0,false), ($6,$4,1,false), ($6,$5,2,false),
		       ($1,$3,0,false), ($1,$4,1,false), ($2,$3,0,true), ($2,$4,1,true), ($2,$5,2,true)`, previous, id, ana.ID, ben.ID, cy.ID, group)
	e.Exec(t, `INSERT INTO island_turns (encounter_id,ordinal,speaker_id,body,published_at)
		VALUES ($1,0,$2,gen_random_uuid()::text,now() - interval '2 days'),
		       ($3,0,$4,gen_random_uuid()::text,now() - interval '1 day')`, group, cy.ID, previous, ana.ID)
	if got := history(t, e, ana); len(got) != 2 || got[0].ID != previous || got[0].Meetings != 2 || at(ana).Activity.EncounterID != nil {
		t.Fatal("unpublished preparation appeared as a meeting")
	}
	for ordinal, phase := range []string{"greeting", "talking", "goodbye"} {
		e.Exec(t, `INSERT INTO island_turns(encounter_id,ordinal,speaker_id,body,published_at)
 VALUES($1,$2,$3,gen_random_uuid()::text,now())`, id, ordinal, members[(ordinal+1)%3].ID)
		if phase == "goodbye" {
			e.Exec(t, "UPDATE island_encounters SET ending=true WHERE id=$1", id)
		}
		for i, member := range members {
			items := history(t, e, member)
			if len(items) < 1 || items[0].ID != id || items[0].Status != "talking" || items[0].Exchange == nil || len(items[0].Exchange) != 0 ||
				!items[0].Spontaneous || len(items[0].Participants) != 2 || items[0].DiscoveryID != nil || items[0].Checks == nil {
				t.Fatal("expected conversation status without live turns")
			}
			c, live := items[0], at(member).Activity
			speaker := [][]int{{1, 0, 2}, {2, 2, 0}, {0, 1, 1}}[ordinal][i]
			if live.EncounterID == nil || *live.EncounterID != id || live.State != "investigating" || live.District != "theatre" || c.District != "theatre" ||
				c.Ending != (phase == "goodbye") || live.Phase != phase || live.Partner == nil || live.Partner.Name != c.Partner.Name || len(live.Companions) != 2 ||
				live.Companions[0].Name != c.Partner.Name || live.Speaker == nil || *live.Speaker != speaker || live.Line != nil {
				t.Fatal("map exposed live speech or disagreed with conversation status")
			}
			if (i == 0 && !c.Partner.TestMember) || live.Meetings != c.Meetings || c.Meetings != 2 ||
				c.PreviousDistrict == nil || *c.PreviousDistrict != "park" {
				t.Fatal("a reunion can recall only meetings shared by the entire group")
			}
		}
	}
	if len(history(t, e, bystander)) != 0 || at(bystander).Activity.EncounterID != nil {
		t.Fatal("a bystander saw the chat")
	}
	e.Exec(t, "UPDATE agents SET paused_at=now() WHERE profile_id = $1", cy.ID)
	if at(ana).Activity.EncounterID != nil || len(history(t, e, ana)) != 2 {
		t.Fatal("a paused companion remained in the live chat")
	}
	e.Exec(t, "UPDATE island_encounters SET state='closed' WHERE id=$1", id)
	e.Exec(t, "UPDATE island_seats SET active=false WHERE encounter_id=$1", id)
	if items := history(t, e, ana); len(items) != 3 || items[0].Status != "closed" || at(ana).Activity.EncounterID != nil {
		t.Fatal("closed chat should remain in history only")
	}
	for _, member := range members {
		items := history(t, e, member)
		if len(items) == 0 || items[0].ID != id || items[0].Exchange == nil || len(items[0].Exchange) != 0 {
			t.Fatal("completed chat must retain status without dialogue")
		}
	}
	if len(history(t, e, bystander)) != 0 {
		t.Fatal("a bystander saw the completed exchange")
	}
	e.Exec(t, "INSERT INTO blocks (blocker_id,blocked_id) VALUES ($1,$2)", ben.ID, cy.ID)
	if items := history(t, e, ana); len(items) != 1 || items[0].ID != previous || items[0].Meetings != 1 || items[0].PreviousDistrict != nil {
		t.Fatal("a block between companions must hide the whole group exchange")
	}
}

func TestIslandChatRevokedInterest(t *testing.T) {
	e := networktest.New(t)
	ana, ben := e.Person(t, "Ana"), e.Person(t, "Ben")
	a := e.Fact(t, ana, "shareable", "interest.books", "Books")
	b := e.Fact(t, ben, "shareable", "interest.books", "Books")
	id := uuid.New()
	e.Exec(t, `INSERT INTO island_encounters (live,id,district,category,state,started_at,updated_at,next_at,expires_at,topic)
		VALUES (true,$1,'library','community','talking',$2,$2,$2,$2::timestamptz+interval '1 hour','books')`, id, e.Clock.Now())
	e.Exec(t, `INSERT INTO island_seats (encounter_id,profile_id,seat,memory_id) VALUES ($1,$2,0,$4), ($1,$3,1,$5)`, id, ana.ID, ben.ID, a, b)
	e.Exec(t, `INSERT INTO island_turns (encounter_id,ordinal,speaker_id,body,published_at)
		VALUES ($1,0,$2,gen_random_uuid()::text,now()), ($1,1,$3,gen_random_uuid()::text,now())`, id, ana.ID, ben.ID)
	if len(history(t, e, ana)) != 1 {
		t.Fatal("missing permitted conversation")
	}
	e.Clock.Advance(time.Minute)
	e.Exec(t, `UPDATE memories SET visibility='restricted', updated_at=$2 WHERE id=$1`, b, e.Clock.Now())
	if len(history(t, e, ana)) != 0 || len(history(t, e, ben)) != 0 ||
		testkit.Call[liveSnapshot](t, e.Env, ana, "GET", "/v1/world", nil, 200).Activity.EncounterID != nil {
		t.Fatal("revoking one topic reference must hide every paraphrase on both sides")
	}
}

func TestIslandChatDiscoveryLinks(t *testing.T) {
	e := networktest.New(t)
	ana, ben := e.Person(t, "Ana"), e.Person(t, "Ben")
	id, v, card := uuid.New(), uuid.New(), uuid.New()
	e.Exec(t, `INSERT INTO investigations (id,kind,category,seeker_id,candidate_id,pair_key,state)
		VALUES ($1,'serendipitous','community',$2,$3,'pair','ready')`, v, ana.ID, ben.ID)
	e.Exec(t, `INSERT INTO discoveries (id,profile_id,other_id,investigation_id,direction,headline,message)
		VALUES ($1,$2,$3,$4,'outgoing','Test',gen_random_uuid()::text)`, card, ana.ID, ben.ID, v)
	home := testkit.Call[state](t, e.Env, ana, "GET", "/v1/world", nil, 200).Activity
	if !home.HasDiscovery || home.District == nil || *home.District != "home" || home.State != "home" || home.Text != "Anabot is at home with a discovery for you." {
		t.Fatal("a delivered discovery should show the agent at home")
	}
	e.Exec(t, `INSERT INTO island_encounters (live,id,district,category,state,started_at,updated_at,next_at,expires_at,investigation_id)
		VALUES (true,$1,'park','community','closed',now(),now(),now(),now(),$2)`, id, v)
	e.Exec(t, `INSERT INTO island_seats (encounter_id,profile_id,seat,active) VALUES ($1,$2,0,false), ($1,$3,1,false)`, id, ana.ID, ben.ID)
	e.Exec(t, `INSERT INTO island_turns (encounter_id,ordinal,speaker_id,body,published_at)
		VALUES ($1,0,$2,gen_random_uuid()::text,now()), ($1,1,$3,gen_random_uuid()::text,now())`, id, ana.ID, ben.ID)
	if got := history(t, e, ana); len(got) != 1 || got[0].ID != id || got[0].DiscoveryID == nil || *got[0].DiscoveryID != card || got[0].Status != "ready" {
		t.Fatal("the discovery should link to the original chat without a second empty exchange")
	}
	if got := history(t, e, ben); len(got) != 1 || got[0].DiscoveryID != nil || got[0].Status != "closed" {
		t.Fatal("the other agent saw a private discovery")
	}
	e.Exec(t, `INSERT INTO investigation_messages (investigation_id,sender_id,kind,body)
		VALUES ($1,$2,'statement',gen_random_uuid()::text)`, v, ana.ID)
	transcript(t, e, ana, v, 404) // An automated search has no island transcript.
	transcript(t, e, ana, id, 200)
	if got := history(t, e, ana); len(got) != 2 || got[0].ID != v || got[1].ID != id {
		t.Fatal("a follow-up should appear alongside the original chat, latest first")
	}
	e.Exec(t, "UPDATE discoveries SET status='passed' WHERE id=$1", card)
	if got := history(t, e, ana); len(got) != 1 || got[0].ID != id || got[0].DiscoveryID != nil || got[0].Status != "closed" {
		t.Fatal("a dismissed discovery was still linked")
	}
}

func TestIslandChatOwnerQuestions(t *testing.T) {
	e := networktest.New(t)
	ana, ben := e.Person(t, "Ana"), e.Person(t, "Ben")
	id := uuid.New()
	e.Exec(t, `INSERT INTO island_encounters(live,id,district,category,state,started_at,updated_at,next_at,expires_at,interrupted)
 VALUES(true,$1,'market','community','talking',now(),now(),now(),now()+interval '1 hour',true)`, id)
	e.Exec(t, `INSERT INTO island_seats(encounter_id,profile_id,seat,owner_question) VALUES($1,$2,0,'question'),($1,$3,1,NULL)`, id, ana.ID, ben.ID)
	e.Exec(t, `INSERT INTO island_turns(encounter_id,ordinal,speaker_id,body,published_at) VALUES($1,0,$2,gen_random_uuid()::text,now())`, id, ana.ID)
	if got := history(t, e, ana); len(got) != 1 || got[0].OwnerQuestion != nil || got[0].Interrupted {
		t.Fatal("unfinished conversation exposed a decision")
	}
	e.Exec(t, "UPDATE island_encounters SET state='closed' WHERE id=$1", id)
	e.Exec(t, "UPDATE island_seats SET active=false WHERE encounter_id=$1", id)
	if got := history(t, e, ben); len(got) != 1 || got[0].OwnerQuestion != nil || got[0].OwnerAnswer != nil || !got[0].Interrupted {
		t.Fatal("another agent saw this member's question or missed an interruption")
	}
	goal := uuid.New()
	e.Exec(t, "INSERT INTO intentions(id,profile_id,category,objective,status) VALUES($1,$2,'community','test','paused')", goal, ana.ID)
	e.Exec(t, "UPDATE island_seats SET goal_required=true,goal_id=$2 WHERE profile_id=$1", ana.ID, goal)
	if got := history(t, e, ana); len(got) != 1 || got[0].OwnerQuestion != nil {
		t.Fatal("pending question about a paused goal")
	}
	e.Exec(t, "UPDATE intentions SET status='active' WHERE id=$1", goal)
	if got := history(t, e, ana); len(got) != 1 || got[0].OwnerQuestion == nil || *got[0].OwnerQuestion == "question" {
		t.Fatal("resumed goal did not provide a safe decision prompt")
	}
	e.Exec(t, "DELETE FROM intentions WHERE id=$1", goal)
	if got := history(t, e, ana); len(got) != 1 || got[0].OwnerQuestion != nil {
		t.Fatal("question outlived a deleted goal")
	}
	e.Exec(t, "UPDATE island_seats SET goal_required=false,owner_answer='dismiss' WHERE profile_id=$1", ana.ID)
	if got := history(t, e, ana); len(got) != 1 || got[0].OwnerQuestion == nil || got[0].OwnerAnswer == nil || *got[0].OwnerAnswer != "dismiss" {
		t.Fatal("owner did not see the private answer")
	}
	if got := history(t, e, ben); len(got) != 1 || got[0].OwnerAnswer != nil {
		t.Fatal("another agent saw the private answer")
	}
	e.Exec(t, "UPDATE island_seats SET owner_answer=NULL WHERE profile_id=$1", ana.ID)
	e.Exec(t, `WITH chats AS (
   INSERT INTO island_encounters(live,district,category,state,started_at,updated_at,next_at,expires_at)
   SELECT true,'pier','community','closed',now(),now(),now(),now() FROM generate_series(1,31) RETURNING id
 ), seats AS (
   INSERT INTO island_seats(encounter_id,profile_id,seat,active)
   SELECT id,$1::uuid,0,false FROM chats UNION ALL SELECT id,$2::uuid,1,false FROM chats RETURNING encounter_id,profile_id,seat
 )
 INSERT INTO island_turns(encounter_id,ordinal,speaker_id,body,published_at)
 SELECT encounter_id,0,profile_id,gen_random_uuid()::text,now() FROM seats WHERE seat=0`, ana.ID, ben.ID)
	if got := history(t, e, ana); len(got) != 30 || got[0].ID != id || got[0].OwnerQuestion == nil {
		t.Fatal("an outstanding question fell out of the history window")
	}
	if got := history(t, e, ben); len(got) != 30 || got[0].ID == id {
		t.Fatal("another member's pending question influenced my history")
	}
}
