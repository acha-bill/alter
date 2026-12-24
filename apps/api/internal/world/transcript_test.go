package world_test

import (
	"bytes"
	"encoding/json"
	"testing"
	"time"

	"github.com/google/uuid"

	"alter/internal/network/networktest"
	"alter/internal/platform/testkit"
	"alter/internal/world"
)

func transcript(t *testing.T, e *networktest.Env, m testkit.Member, id uuid.UUID, status int) []world.ConversationTurn {
	t.Helper()
	r := e.Do(t, m, "GET", "/v1/world/conversations/"+id.String()+"/transcript", nil)
	if r.Status != status || r.Header.Get("Cache-Control") != "no-store" {
		t.Fatalf("transcript status %d, want %d with no-store", r.Status, status)
	}
	if status != 200 {
		if status == 404 && r.ErrorCode() != "not_found" {
			t.Fatal("inaccessible conversation was distinguishable from a missing one")
		}
		return nil
	}
	var page struct{ Items []world.ConversationTurn }
	if err := json.Unmarshal(r.Body, &page); err != nil || len(page.Items) == 0 {
		t.Fatal("missing transcript items")
	}
	return page.Items
}

func TestIslandTranscriptOnlyAfterClosure(t *testing.T) {
	e := networktest.New(t)
	a, b, c, other := e.Person(t, "Ana"), e.Person(t, "Ben"), e.Person(t, "Cy"), e.Person(t, "Dee")
	members := []testkit.Member{a, b, c}
	id := uuid.New()
	fact := e.Fact(t, a, "shareable", "interest.tennis", "Tennis")
	e.Exec(t, `INSERT INTO island_encounters (live,id,district,category,state,started_at,updated_at,next_at,expires_at)
	 VALUES(true,$1,'market','community','talking',now(),now(),now(),now()+interval '1 hour')`, id)
	e.Exec(t, `INSERT INTO island_seats(encounter_id,profile_id,seat,interest_ids)
	 VALUES ($1,$2,0,ARRAY[$5::uuid]),($1,$3,1,'{}'),($1,$4,2,'{}')`, id, a.ID, b.ID, c.ID, fact)
	at := e.Clock.Now()
	bodies := []string{uuid.NewString() + "?", uuid.NewString(), uuid.NewString()}
	// The order is the published ordinal, even when timestamps tie.
	for _, i := range []int{2, 0, 1} {
		e.Exec(t, `INSERT INTO island_turns(encounter_id,ordinal,speaker_id,body,published_at) VALUES($1,$2,$3,$4,$5)`, id, i, members[i].ID, bodies[i], at)
	}
	transcript(t, e, a, id, 404)
	transcript(t, e, testkit.Member{}, id, 401)
	e.Exec(t, "UPDATE island_encounters SET state='closed',interrupted=true WHERE id=$1", id)
	e.Exec(t, "UPDATE island_seats SET active=false WHERE encounter_id=$1", id)
	transcript(t, e, other, id, 404)
	transcript(t, e, a, uuid.New(), 404)
	for i, m := range members {
		items := transcript(t, e, m, id, 200)
		if len(items) != 3 {
			t.Fatal("incomplete published group conversation")
		}
		for j, line := range items {
			from, kind := "theirs", "statement"
			if i == j {
				from = "mine"
			}
			if j == 0 {
				kind = "question"
			}
			if line.From != from || line.Kind != kind || line.Speaker != []string{"Anabot", "Benbot", "Cybot"}[j] || line.Body == nil || *line.Body != bodies[j] || !line.CreatedAt.Equal(at) || line.Certainty != "unknown" {
				t.Fatal("incorrect speaker, attribution, ordering or turn metadata")
			}
		}
		for _, path := range []string{"/v1/world", "/v1/world/conversations"} {
			r := e.Do(t, m, "GET", path, nil)
			if r.Status != 200 {
				t.Fatal("could not load map or updates")
			}
			for _, body := range bodies {
				if bytes.Contains(r.Body, []byte(body)) {
					t.Fatal("dialogue appeared outside the transcript")
				}
			}
		}
	}
	e.Exec(t, "INSERT INTO blocks(blocker_id,blocked_id) VALUES($1,$2)", b.ID, c.ID)
	transcript(t, e, a, id, 404)
	e.Exec(t, "DELETE FROM blocks")
	transcript(t, e, a, id, 200)
	e.Exec(t, "UPDATE memories SET visibility='restricted' WHERE id=$1", fact)
	for _, m := range members {
		transcript(t, e, m, id, 404)
	}
}

func TestIslandTranscriptOlderThanUpdatesWindow(t *testing.T) {
	e := networktest.New(t)
	a, b := e.Person(t, "Ana"), e.Person(t, "Ben")
	id := uuid.New()
	at := e.Clock.Now().Add(-24 * time.Hour)
	e.Exec(t, `INSERT INTO island_encounters (live,id,district,category,state,started_at,updated_at,next_at,expires_at)
	 VALUES(true,$1,'market','community','closed',$2,$2,$2,$2)`, id, at)
	e.Exec(t, `INSERT INTO island_seats(encounter_id,profile_id,seat,active)
	 VALUES ($1,$2,0,false),($1,$3,1,false)`, id, a.ID, b.ID)
	e.Exec(t, `INSERT INTO island_turns(encounter_id,ordinal,speaker_id,body,published_at)
	 VALUES ($1,0,$2,gen_random_uuid()::text,$4),($1,1,$3,gen_random_uuid()::text,$4::timestamptz+interval '2 days')`, id, a.ID, b.ID, at)
	e.Exec(t, `WITH chats AS (
	 INSERT INTO island_encounters(live,district,category,state,started_at,updated_at,next_at,expires_at)
	 SELECT true,'pier','community','closed',now(),now(),now(),now() FROM generate_series(1,30) RETURNING id
	), seats AS (
	 INSERT INTO island_seats(encounter_id,profile_id,seat,active)
	 SELECT id,$1::uuid,0,false FROM chats UNION ALL SELECT id,$2::uuid,1,false FROM chats RETURNING encounter_id,profile_id,seat
	)
	INSERT INTO island_turns(encounter_id,ordinal,speaker_id,body,published_at)
	SELECT encounter_id,0,profile_id,gen_random_uuid()::text,now() FROM seats WHERE seat=0`, a.ID, b.ID)
	if len(transcript(t, e, b, id, 200)) != 1 {
		t.Fatal("an unreleased line was returned")
	}
	e.Exec(t, "UPDATE island_turns SET published_at=$2 WHERE encounter_id=$1", id, at)
	updates := history(t, e, a)
	if len(updates) != 30 {
		t.Fatal("fixture did not fill the updates window")
	}
	for _, u := range updates {
		if u.ID == id {
			t.Fatal("older conversation was still in the updates window")
		}
	}
	if len(transcript(t, e, a, id, 200)) != 2 {
		t.Fatal("participant lost access to an older exchange")
	}
	e.Exec(t, "UPDATE island_encounters SET live=false WHERE id=$1", id)
	transcript(t, e, a, id, 404)
}
