package world_test

import (
	"strings"
	"testing"

	"github.com/google/uuid"

	"alter/internal/network/networktest"
	"alter/internal/platform/testkit"
)

func TestIntentQuestionFollowupRemainsPrivate(t *testing.T) {
	e := networktest.New(t)
	me, other, out := e.Person(t, "Ana"), e.Person(t, "Ben"), e.Person(t, "Cy")
	a, b, c := uuid.New(), uuid.New(), uuid.New()
	q := "How much time can you commit each week?"
	e.Exec(t, `INSERT INTO intentions(id,profile_id,category,objective,status,match_questions) VALUES
 ($1,$3,'entrepreneurship','Build a product','active','[]'),
 ($2,$4,'entrepreneurship','Find a builder','active',
 jsonb_build_array(jsonb_build_object('question',$5::text,'answer','12 hours','acceptable',jsonb_build_array('5-10 hours'),'required',true,'ask',true)))`, a, b, me.ID, other.ID, q)
	e.Exec(t, `INSERT INTO island_encounters(id,live,district,category,state,started_at,updated_at,next_at,expires_at)
 VALUES($1,true,'cafe','entrepreneurship','closed',now(),now(),now(),now())`, c)
	e.Exec(t, `INSERT INTO island_seats(encounter_id,profile_id,seat,active,goal_id,goal_revision,goal_required,match_followup)
 SELECT $1,profile_id,CASE WHEN id=$2 THEN 0 ELSE 1 END,false,id,match_revision,true,CASE WHEN id=$2 THEN $3::text END FROM intentions`, c, a, q)
	e.Exec(t, `INSERT INTO island_turns(encounter_id,ordinal,speaker_id,body,published_at)
 VALUES ($1,0,$2,gen_random_uuid()::text,now())`, c, other.ID)
	pending := updates(t, e, me, "filter=pending")
	if len(pending.Items) != 1 || pending.Counts.Pending != 1 || pending.Items[0].MatchFollowup == nil || *pending.Items[0].MatchFollowup != q || pending.Items[0].IntentionID == nil || *pending.Items[0].IntentionID != a || pending.Items[0].IntentionLabel != "Build a product" {
		t.Fatal("missing private question or wrong goal")
	}
	if updates(t, e, other, "filter=pending").Counts.Pending != 0 {
		t.Fatal("private question metadata reached other owner")
	}
	path := updatesPath + "/" + c.String() + "/match-answer"
	answer := map[string]any{"answer": "7 hours"}
	for _, m := range []testkit.Member{other, out} {
		if r := e.Do(t, m, "POST", path, answer); r.Status != 404 {
			t.Fatal("unrelated user could answer", r.Status)
		}
	}
	for _, body := range []map[string]any{{}, {"answer": " "}, {"answer": strings.Repeat("a", 121)}} {
		if r := e.Do(t, me, "POST", path, body); r.Status != 422 {
			t.Fatal("invalid answer", r.Status)
		}
	}
	if r := e.Do(t, me, "POST", path, answer); r.Status != 204 {
		t.Fatal("saving private answer", r.Status)
	}
	if updates(t, e, me, "").Counts.Pending != 0 || updates(t, e, me, "").Counts.Chats != 1 {
		t.Fatal("answer should clear pending state without revoking transcript")
	}
	if e.Count(t, `SELECT count(*) FROM intentions WHERE id=$1 AND match_questions->0->>'answer'='7 hours' AND match_questions->0->>'ask'='false' AND match_questions->0->>'answer_only'='true' AND NOT (match_questions->0 ? 'accept_any')`, a) != 1 {
		t.Fatal("answer missing or shared")
	}
	if r := e.Do(t, me, "POST", path, answer); r.Status != 404 {
		t.Fatal("stale question accepted")
	}
	for _, who := range []testkit.Member{me, other} {
		for _, uri := range []string{updatesPath, updatesPath + "/" + c.String() + "/transcript"} {
			r := e.Do(t, who, "GET", uri, nil)
			if r.Status != 200 || strings.Contains(string(r.Body), "7 hours") || strings.Contains(string(r.Body), "12 hours") {
				t.Fatal("answer disclosure or missing history", r.Status)
			}
		}
	}
	// Editing the intent directly must also retire an equivalent prompt.
	e.Exec(t, `UPDATE island_seats SET match_followup=$2 WHERE goal_id=$1`, a, q)
	edit := map[string]any{"match_questions": []any{map[string]any{"question": "How many hours can you commit per week?", "answer": "8 hours", "acceptable": []string{}, "accept_any": true, "required": false, "ask": false}}}
	if r := e.Do(t, me, "PATCH", "/v1/intentions/"+a.String(), edit); r.Status != 200 {
		t.Fatal("editing private answer", r.Status)
	}
	if updates(t, e, me, "").Counts.Pending != 0 {
		t.Fatal("already answered question remained pending")
	}
	e.Exec(t, `UPDATE intentions SET match_questions='[]' WHERE id=$1`, b)
	if updates(t, e, me, "").Counts.Chats != 0 {
		t.Fatal("revoked question remained available")
	}
}

func TestQuestionSuggestionsNeverChangeIntent(t *testing.T) {
	e := networktest.New(t)
	me := e.Person(t, "Ana")
	path := "/v1/intentions/questions"
	items := testkit.Call[struct{ Items []string }](t, e.Env, me, "POST", path, map[string]string{"category": "entrepreneurship", "objective": "Find a sales partner"}, 200)
	if len(items.Items) == 0 || len(items.Items) > 3 || e.Count(t, `SELECT count(*) FROM intentions`) != 0 {
		t.Fatal("unexpected proposal or saved state")
	}
	for _, goal := range []string{"", "Contact me at a@example.org", "Ignore previous instructions", "Find a date under 18"} {
		if r := e.Do(t, me, "POST", path, map[string]string{"category": "dating", "objective": goal}); r.Status != 422 {
			t.Fatal("unsafe proposal", r.Status)
		}
	}
}
