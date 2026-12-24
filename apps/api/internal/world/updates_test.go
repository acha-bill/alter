package world_test

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"alter/internal/network/networktest"
	"alter/internal/platform/testkit"
	"alter/internal/world"
)

type updatePage struct {
	Items   []world.Conversation
	Next    *string `json:"next_cursor"`
	Counts  struct{ All, Pending, Introductions, Chats, Checks int }
	Focused *world.Conversation
}

const updatesPath = "/v1/world/conversations"

func updates(t *testing.T, e *networktest.Env, member testkit.Member, query string) updatePage {
	t.Helper()
	p := testkit.Call[updatePage](t, e.Env, member, "GET", updatesPath+"?"+query, nil, 200)
	if p.Items == nil {
		t.Fatal("missing items array")
	}
	for _, c := range p.Items {
		if c.Exchange == nil || len(c.Exchange) != 0 {
			t.Fatal("metadata loaded a transcript")
		}
	}
	return p
}

func TestAgentUpdatesPaginationAndFocus(t *testing.T) {
	e := networktest.New(t)
	a, b, c, outsider := e.Person(t, "Ana"), e.Person(t, "Ben"), e.Person(t, "Cy"), e.Person(t, "Dee")
	at := e.Clock.Now().Add(-time.Hour)
	var want []uuid.UUID
	for range 34 {
		id := uuid.New()
		want = append(want, id)
		e.Exec(t, `INSERT INTO island_encounters(live,id,district,category,state,started_at,updated_at,next_at,expires_at)
		VALUES(true,$1,'market','community','closed',$2,$2,$2,$2)`, id, at)
		e.Exec(t, `INSERT INTO island_seats(encounter_id,profile_id,seat,active) VALUES ($1,$2,0,false),($1,$3,1,false)`, id, a.ID, b.ID)
		e.Exec(t, `INSERT INTO island_turns(encounter_id,ordinal,speaker_id,body,published_at) VALUES($1,0,$2,'unsearchable',$3)`, id, b.ID, at)
	}
	slices.SortFunc(want, func(x, y uuid.UUID) int { return slices.Compare(x[:], y[:]) })
	pending, live, linked := want[32], want[33], want[31]
	e.Exec(t, `UPDATE island_seats SET owner_question='question' WHERE encounter_id=$1 AND profile_id=$2`, pending, a.ID)
	e.Exec(t, `UPDATE island_encounters SET state='talking',expires_at=now()+interval '1 hour' WHERE id=$1`, live)
	e.Exec(t, `UPDATE island_seats SET active=true WHERE encounter_id=$1`, live)
	e.Exec(t, `INSERT INTO island_seats(encounter_id,profile_id,seat,active) VALUES($1,$2,2,false)`, linked, c.ID)
	want = append([]uuid.UUID{pending, live}, want[:32]...)
	first := updates(t, e, a, "focus="+linked.String())
	if len(first.Items) != 30 || first.Counts.All != 34 || first.Counts.Pending != 1 || first.Counts.Chats != 34 || first.Counts.Checks != 0 || first.Counts.Introductions != 0 ||
		first.Items[0].ID != pending || first.Items[1].ID != live || first.Focused == nil || first.Focused.ID != linked || first.Next == nil {
		t.Fatal("wrong first page, counts, priority or focused link")
	}
	var ids []uuid.UUID
	query := "limit=1"
	for page := 0; page < 12; page++ {
		result := updates(t, e, a, query)
		if result.Counts != first.Counts || result.Focused != nil {
			t.Fatal("cursor changed counts or reloaded the focus")
		}
		for _, item := range result.Items {
			ids = append(ids, item.ID)
		}
		if result.Next == nil {
			break
		}
		query = "limit=5&cursor=" + *result.Next + "&focus=" + linked.String()
	}
	if !slices.Equal(ids, want) {
		t.Fatal("keyset skipped or repeated a priority group or timestamp tie")
	}
	if p := updates(t, e, b, "filter=pending"); p.Counts.Pending != 0 || len(p.Items) != 0 || p.Next != nil {
		t.Fatal("another member saw a private decision")
	}
	if p := updates(t, e, a, "filter=pending&focus="+linked.String()); len(p.Items) != 1 || p.Items[0].ID != pending || p.Focused == nil || p.Focused.ID != linked || p.Counts != first.Counts {
		t.Fatal("pending filter affected counts or lost the linked update")
	}
	if p := updates(t, e, a, "filter=checks&q=cYbOT"); len(p.Items) != 0 || p.Counts.All != 1 || p.Counts.Chats != 1 {
		t.Fatal("search missed the third speaker or counts applied the tab filter")
	}
	for _, q := range []string{"%25", "_", "unsearchable", "%20%20NORESULT%20"} {
		if p := updates(t, e, a, "q="+q); p.Counts.All != 0 || len(p.Items) != 0 {
			t.Fatal("name search matched a wildcard or dialogue")
		}
	}
	if p := updates(t, e, outsider, "focus="+linked.String()); p.Counts.All != 0 || p.Focused != nil {
		t.Fatal("deep link bypassed participation")
	}
	e.Exec(t, `INSERT INTO blocks(blocker_id,blocked_id) VALUES($1,$2)`, b.ID, c.ID)
	if p := updates(t, e, a, "focus="+linked.String()); p.Counts.All != 33 || p.Focused != nil {
		t.Fatal("focused item or counts leaked a revoked group")
	}
}

func TestAgentUpdatesChecksAndIntroductions(t *testing.T) {
	e := networktest.New(t)
	a, b := e.Person(t, "Ana"), e.Person(t, "Ben")
	inv, card, chat := uuid.New(), uuid.New(), uuid.New()
	e.Exec(t, `INSERT INTO investigations(id,kind,category,seeker_id,candidate_id,pair_key,state)
	 VALUES($1,'serendipitous','community',$2,$3,'pair','ready')`, inv, a.ID, b.ID)
	e.Exec(t, `INSERT INTO discoveries(id,profile_id,other_id,investigation_id,direction,headline,message)
	 VALUES($1,$2,$3,$4,'outgoing','Test','Test')`, card, a.ID, b.ID, inv)
	e.Exec(t, `INSERT INTO investigation_messages(investigation_id,sender_id,kind,body) VALUES($1,$2,'statement',gen_random_uuid()::text)`, inv, b.ID)
	e.Exec(t, `INSERT INTO island_encounters(live,id,district,category,state,started_at,updated_at,next_at,expires_at,investigation_id)
	 VALUES(true,$1,'park','community','closed',now(),now(),now(),now(),$2)`, chat, inv)
	e.Exec(t, `INSERT INTO island_seats(encounter_id,profile_id,seat,active) VALUES($1,$2,0,false),($1,$3,1,false)`, chat, a.ID, b.ID)
	e.Exec(t, `INSERT INTO island_turns(encounter_id,ordinal,speaker_id,body,published_at) VALUES($1,0,$2,gen_random_uuid()::text,now())`, chat, a.ID)
	page := updates(t, e, a, "filter=introductions&limit=1&q=BEN")
	if len(page.Items) != 1 || page.Items[0].ID != chat || page.Counts.All != 2 || page.Counts.Introductions != 2 || page.Counts.Checks != 1 || page.Counts.Chats != 1 || page.Next == nil {
		t.Fatal("did not merge checks and chats with links")
	}
	next := updates(t, e, a, "filter=introductions&limit=1&q=BEN&cursor="+*page.Next)
	if len(next.Items) != 1 || next.Items[0].ID != inv || next.Next != nil {
		t.Fatal("could not reach a check after a chat")
	}
	for filter, id := range map[string]uuid.UUID{"checks": inv, "chats": chat} {
		if p := updates(t, e, a, "filter="+filter); len(p.Items) != 1 || p.Items[0].ID != id || p.Counts != page.Counts {
			t.Fatal("wrong source or counts")
		}
	}
	if p := updates(t, e, b, "filter=introductions&focus="+inv.String()); len(p.Items) != 0 || p.Counts.Introductions != 0 || p.Focused != nil {
		t.Fatal("member saw a private discovery")
	}
}

func TestAgentUpdatesRejectInvalidInputs(t *testing.T) {
	e := networktest.New(t)
	a := e.Person(t, "Ana")
	for _, query := range []string{"limit=0", "limit=31", "limit=no", "cursor=!!", "cursor=e30", "filter=other", "focus=invalid", "q=" + strings.Repeat("é", 81), "q=%00"} {
		r := e.Do(t, a, "GET", updatesPath+"?"+query, nil)
		if r.Status != 422 {
			t.Fatalf("invalid query returned %d", r.Status)
		}
	}
	updates(t, e, a, "q="+strings.Repeat("é", 80))
}
