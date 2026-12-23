package group_test

import (
	"context"
	"encoding/json"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"alter/internal/chat"
	"alter/internal/group"
	"alter/internal/peopletest"
	"alter/internal/platform/testkit"
)

func start(t *testing.T, e *peopletest.Env, owner testkit.Member, size int, guests ...testkit.Member) group.Group {
	t.Helper()
	ids := []uuid.UUID{}
	for _, g := range guests {
		c, _ := e.Introduce(t, owner, g, "sports")
		ids = append(ids, c)
	}
	return testkit.Call[group.Group](t, e.Env, owner, "POST", "/v1/groups", map[string]any{"name": "Book club", "purpose": "Read together",
		"category": "entertainment", "cadence": "monthly", "target_size": size, "invite_connection_ids": ids}, 201)
}

func act(t *testing.T, e *peopletest.Env, m testkit.Member, g group.Group, action string, status int) group.Group {
	t.Helper()
	return testkit.Call[group.Group](t, e.Env, m, "POST", "/v1/groups/"+g.ID.String()+"/"+action, nil, status)
}

func view(t *testing.T, e *peopletest.Env, m testkit.Member, g group.Group) group.Group {
	t.Helper()
	return testkit.Call[group.Group](t, e.Env, m, "GET", "/v1/groups/"+g.ID.String(), nil, 200)
}

func TestFormingAndPrivateDecline(t *testing.T) {
	t.Parallel()
	e := peopletest.New(t)
	maya, noah, ines, omar := e.Member(t, "Maya"), e.Member(t, "Noah"), e.Member(t, "Ines"), e.Member(t, "Omar")
	outsider := e.Member(t, "Eve")
	g := start(t, e, maya, 4, noah, ines, omar)
	if g.State != "forming" || g.PendingCount != 3 || g.JoinedCount != 1 || g.ConversationID != nil || !g.IsOwner {
		t.Fatalf("new group %+v", g)
	}
	if res := e.Do(t, outsider, "GET", "/v1/groups/"+g.ID.String(), nil); res.Status != 404 {
		t.Fatal(res.Status)
	}
	s := e.Connect(t, maya)
	if got := act(t, e, omar, g, "decline", 200); got.MyState != "declined" || len(got.Members) != 0 {
		t.Fatalf("declined view %+v", got)
	}
	if ev := e.Drain(t, maya, s); len(ev) != 0 {
		t.Fatalf("the owner was told about a decline: %+v", ev)
	}
	after := view(t, e, maya, g)
	a, _ := json.Marshal(after)
	b, _ := json.Marshal(g)
	if string(a) != string(b) {
		t.Fatalf("a decline shows:\n%s\n%s", b, a)
	}
	if res := e.Do(t, omar, "GET", "/v1/groups/"+g.ID.String(), nil); res.Status != 404 {
		t.Fatal("a declined invitation stays visible")
	}
	// Inviting again neither reveals the decline nor asks again.
	before := e.Count(t, `SELECT count(*) FROM notifications WHERE profile_id = $1`, omar.ID)
	c := e.Count(t, `SELECT 1`)
	var connection uuid.UUID
	if err := e.Deps.DB.QueryRow(context.Background(), `SELECT id FROM connections WHERE $1 IN (a_id, b_id)`, omar.ID).Scan(&connection); err != nil || c != 1 {
		t.Fatal(err)
	}
	again := testkit.Call[group.Group](t, e.Env, maya, "POST", "/v1/groups/"+g.ID.String()+"/invitations", map[string]any{"connection_ids": []uuid.UUID{connection}}, 200)
	if again.PendingCount != 3 || e.Count(t, `SELECT count(*) FROM notifications WHERE profile_id = $1`, omar.ID) != before {
		t.Fatal("a second invitation gives the decline away")
	}

	if got := act(t, e, noah, g, "join", 200); got.State != "forming" {
		t.Fatal(got.State)
	}
	got := act(t, e, ines, g, "join", 200)
	if got.State != "active" || got.ConversationID == nil || got.JoinedCount != 3 || len(got.Members) != 2 {
		t.Fatalf("third person: %+v", got)
	}
	act(t, e, ines, g, "join", 200) // again
	act(t, e, noah, g, "close", 409)
	act(t, e, noah, g, "decline", 409)
}

func TestInviteOnlyOwnConnections(t *testing.T) {
	t.Parallel()
	e := peopletest.New(t)
	maya, noah, ines := e.Member(t, "Maya"), e.Member(t, "Noah"), e.Member(t, "Ines")
	g := start(t, e, maya, 3, noah)
	theirs, _ := e.Introduce(t, noah, ines, "sports")
	path := "/v1/groups/" + g.ID.String() + "/invitations"
	body := map[string]any{"connection_ids": []uuid.UUID{theirs}}
	if res := e.Do(t, maya, "POST", path, body); res.Status != 422 {
		t.Fatalf("someone else's connection: %d", res.Status)
	}
	if res := e.Do(t, noah, "POST", path, body); res.Status != 404 {
		t.Fatalf("an invitee who has not joined invited someone: %d", res.Status)
	}
	act(t, e, noah, g, "join", 200)
	if res := e.Do(t, noah, "POST", path, body); res.Status != 409 {
		t.Fatalf("a member who does not run the group: %d", res.Status)
	}
	for name, change := range map[string]map[string]any{
		"dating": {"category": "dating"}, "unknown": {"category": "nope"}, "tiny": {"target_size": 2}, "huge": {"target_size": 13}, "blank": {"name": " "},
	} {
		in := map[string]any{"name": "x", "purpose": "y", "category": "sports", "target_size": 3}
		for k, v := range change {
			in[k] = v
		}
		if res := e.Do(t, maya, "POST", "/v1/groups", in); res.Status != 422 {
			t.Errorf("%s: %d", name, res.Status)
		}
	}
}

func TestLastPlace(t *testing.T) {
	t.Parallel()
	e := peopletest.New(t)
	owner := e.Member(t, "Maya")
	guests := []testkit.Member{e.Member(t, "A"), e.Member(t, "B"), e.Member(t, "C"), e.Member(t, "D"), e.Member(t, "E")}
	g := start(t, e, owner, 3, guests...)
	act(t, e, guests[0], g, "join", 200)
	var wg sync.WaitGroup
	results := make([]testkit.Response, 4)
	for i := range results {
		wg.Go(func() { results[i] = e.Do(t, guests[i+1], "POST", "/v1/groups/"+g.ID.String()+"/join", nil) })
	}
	wg.Wait()
	won := 0
	for _, r := range results {
		if r.Status == 200 {
			won++
		} else if r.ErrorCode() != "group_full" {
			t.Errorf("%d %s", r.Status, r.Body)
		}
	}
	if n := e.Count(t, `SELECT count(*) FROM group_members WHERE state = 'joined'`); won != 1 || n != 3 {
		t.Fatalf("%d won, %d joined", won, n)
	}
	if n := e.Count(t, `SELECT count(*) FROM conversation_members WHERE left_at IS NULL`); n != 3+10 { // plus five direct chats
		t.Fatalf("%d chat members", n)
	}
}

func TestLeavingDuringSend(t *testing.T) {
	t.Parallel()
	e := peopletest.New(t)
	maya, noah, ines := e.Member(t, "Maya"), e.Member(t, "Noah"), e.Member(t, "Ines")
	g := start(t, e, maya, 5, noah, ines)
	act(t, e, noah, g, "join", 200)
	g = act(t, e, ines, g, "join", 200)
	path := "/v1/conversations/" + g.ConversationID.String()
	s, stays := e.Connect(t, ines), e.Connect(t, noah)

	var wg sync.WaitGroup
	for range 20 {
		wg.Go(func() {
			testkit.Call[chat.Message](t, e.Env, maya, "POST", path+"/messages", map[string]any{"client_id": uuid.New(), "body": "x"}, 201)
		})
	}
	wg.Go(func() { act(t, e, ines, g, "leave", 200) })
	wg.Wait()

	var left float64 // the highest message committed before she left
	delivered := map[float64]bool{}
	for _, ev := range e.Drain(t, ines, s) {
		if ev.Type == "message.created" {
			delivered[ev.Payload["seq"].(float64)] = true
			left = max(left, ev.Payload["seq"].(float64))
		}
	}
	seqs := []float64{}
	for _, ev := range e.Drain(t, noah, stays) {
		if ev.Type == "message.created" {
			seqs = append(seqs, ev.Payload["seq"].(float64))
		}
	}
	if len(seqs) != 20 {
		t.Fatalf("Noah received %d of 20", len(seqs))
	}
	for i, n := range seqs {
		if i > 0 && n < seqs[i-1] {
			t.Error("events are out of order")
		}
		if delivered[n] != (n <= left) {
			t.Errorf("message %v: delivered to the leaver %v, she left at %v", n, delivered[n], left)
		}
	}
	for _, p := range []string{path, path + "/messages", path + "/messages?after=0", path + "/activities", "/v1/groups/" + g.ID.String()} {
		if res := e.Do(t, ines, "GET", p, nil); res.Status != 404 {
			t.Errorf("GET %s after leaving: %d", p, res.Status)
		}
	}
	if res := e.Do(t, ines, "POST", path+"/messages", map[string]any{"client_id": uuid.New(), "body": "x"}); res.Status != 404 {
		t.Errorf("sent after leaving: %d", res.Status)
	}
	// The owner leaving hands the group over.
	act(t, e, maya, g, "leave", 200)
	if v := view(t, e, noah, g); !v.IsOwner || v.State != "forming" {
		t.Fatalf("after the owner left: %+v", v)
	}
	if v := act(t, e, noah, g, "leave", 200); v.State != "closed" {
		t.Fatal("an empty group is still open")
	}
}

func TestBlockedPeopleAreNeverTogether(t *testing.T) {
	t.Parallel()
	e := peopletest.New(t)
	ctx := context.Background()
	maya, noah, ines := e.Member(t, "Maya"), e.Member(t, "Noah"), e.Member(t, "Ines")
	e.Exec(t, `INSERT INTO blocks (blocker_id, blocked_id) VALUES ($1, $2)`, noah.ID, ines.ID)

	// Invited together: whoever joins first stays, the other is quietly out.
	g := start(t, e, maya, 5, noah, ines)
	act(t, e, noah, g, "join", 200)
	if v := view(t, e, maya, g); v.PendingCount != 1 {
		t.Fatalf("the owner can tell: pending %d", v.PendingCount)
	}
	if res := e.Do(t, ines, "POST", "/v1/groups/"+g.ID.String()+"/join", nil); res.Status != 404 {
		t.Fatalf("%d", res.Status)
	}
	// Invited after the other joined: the owner sees an ordinary invitation.
	omar := e.Member(t, "Omar")
	e.Exec(t, `INSERT INTO blocks (blocker_id, blocked_id) VALUES ($1, $2)`, omar.ID, noah.ID)
	c, _ := e.Introduce(t, maya, omar, "sports")
	v := testkit.Call[group.Group](t, e.Env, maya, "POST", "/v1/groups/"+g.ID.String()+"/invitations", map[string]any{"connection_ids": []uuid.UUID{c}}, 200)
	if v.PendingCount != 2 || e.Count(t, `SELECT count(*) FROM notifications WHERE profile_id = $1`, omar.ID) != 0 {
		t.Fatalf("pending %d", v.PendingCount)
	}

	// A stranger may be proposed, but never next to someone they blocked.
	lea, sam := e.Member(t, "Lea"), e.Member(t, "Sam")
	e.Exec(t, `INSERT INTO blocks (blocker_id, blocked_id) VALUES ($1, $2)`, lea.ID, maya.ID)
	for who, want := range map[uuid.UUID]bool{lea.ID: false, sam.ID: true} {
		e.Tx(t, func(tx pgx.Tx) error {
			got, err := e.Group.Propose(ctx, tx, g.ID, who, "You both enjoy reading.")
			if got != want {
				t.Errorf("proposed = %v, want %v", got, want)
			}
			return err
		})
	}
	if v := view(t, e, sam, g); v.Reason != "You both enjoy reading." || v.MyState != "invited" || v.ConversationID != nil {
		t.Fatalf("%+v", v)
	}
	act(t, e, sam, g, "join", 200)

	// Blocking inside a group: the blocker steps out, unless they run it.
	e.Introduce(t, noah, sam, "sports")
	sock := e.Connect(t, noah)
	res := e.Do(t, sam, "POST", "/v1/blocks", map[string]any{"kind": "group", "id": g.ID, "profile_id": noah.ID})
	if res.Status != 204 {
		t.Fatalf("%d %s", res.Status, res.Body)
	}
	if e.Do(t, sam, "GET", "/v1/groups/"+g.ID.String(), nil).Status != 404 || e.Do(t, noah, "GET", "/v1/groups/"+g.ID.String(), nil).Status != 200 {
		t.Fatal("the wrong person left")
	}
	for _, ev := range e.Drain(t, noah, sock) {
		if raw, _ := json.Marshal(ev); strings.Contains(string(raw), "block") {
			t.Errorf("%s", raw)
		}
	}
	if res := e.Do(t, maya, "POST", "/v1/blocks", map[string]any{"kind": "group", "id": g.ID, "profile_id": noah.ID}); res.Status != 204 {
		t.Fatal(res.Status)
	}
	if e.Do(t, noah, "GET", "/v1/groups/"+g.ID.String(), nil).Status != 404 {
		t.Fatal("the owner blocked Noah and he is still in the group")
	}
}

// Whichever commits first, a blocked pair never ends up joined.
func TestBlockRacesWithJoin(t *testing.T) {
	t.Parallel()
	e := peopletest.New(t)
	for range 6 {
		maya, noah, ines := e.Member(t, "Maya"), e.Member(t, "Noah"), e.Member(t, "Ines")
		g := start(t, e, maya, 5, noah, ines)
		act(t, e, noah, g, "join", 200)
		var wg sync.WaitGroup
		wg.Go(func() { e.Do(t, ines, "POST", "/v1/groups/"+g.ID.String()+"/join", nil) })
		wg.Go(func() {
			if res := e.Do(t, ines, "POST", "/v1/blocks", map[string]any{"kind": "group", "id": g.ID, "profile_id": noah.ID}); res.Status != 204 {
				t.Errorf("block: %d %s", res.Status, res.Body)
			}
		})
		wg.Wait()
		if n := e.Count(t, `SELECT count(*) FROM group_members a JOIN group_members b USING (group_id)
			WHERE a.state = 'joined' AND b.state = 'joined' AND is_blocked(a.profile_id, b.profile_id)`); n != 0 {
			t.Fatal("a blocked pair shares a group")
		}
	}
}

// Alter sends a group's name and purpose by email, so they may not carry links.
func TestGroupTextCannotCarryLinks(t *testing.T) {
	t.Parallel()
	e := peopletest.New(t)
	maya := e.Member(t, "Maya")
	for _, in := range [][2]string{{"Win at https://evil.example", "Read"}, {"Readers", "Confirm your account at www.evil.example/login"}, {"Readers\nYour account is closed", "Read"}} {
		body := map[string]any{"name": in[0], "purpose": in[1], "category": "entertainment", "cadence": "once", "target_size": 4}
		res := e.Do(t, maya, "POST", "/v1/groups", body)
		if res.Status == 201 {
			var g group.Group
			json.Unmarshal(res.Body, &g)
			if !strings.Contains(g.Name, "\n") && in[1] == "Read" && !strings.Contains(g.Name, "evil") {
				continue // the line break became a space
			}
		}
		if res.Status != 422 {
			t.Errorf("%q: %d", in, res.Status)
		}
	}
}

// Somebody whose invitation a block ended never declined. Their row carries no
// date, which keeps it out of their data export: it would hint at the block.
func TestInvitationEndedByABlockIsNotADecline(t *testing.T) {
	t.Parallel()
	e := peopletest.New(t)
	maya, noah, ines, lea := e.Member(t, "Maya"), e.Member(t, "Noah"), e.Member(t, "Ines"), e.Member(t, "Lea")
	undecided := func(m testkit.Member) int {
		return e.Count(t, `SELECT count(*) FROM group_members WHERE profile_id = $1 AND state = 'declined' AND decided_at IS NULL`, m.ID)
	}
	e.Exec(t, `INSERT INTO blocks (blocker_id, blocked_id) VALUES ($1, $2)`, noah.ID, ines.ID)
	g := start(t, e, maya, 5, noah, ines, lea)
	act(t, e, noah, g, "join", 200)
	if undecided(ines) != 1 {
		t.Error("Ines was dropped when Noah joined, and looks as if she declined")
	}
	_, chat := e.Introduce(t, noah, lea, "sports")
	if res := e.Do(t, noah, "POST", "/v1/blocks", map[string]any{"kind": "conversation", "id": chat}); res.Status != 204 {
		t.Fatalf("%d %s", res.Status, res.Body)
	}
	if undecided(lea) != 1 {
		t.Error("Lea was dropped by a block, and looks as if she declined")
	}
	e.Exec(t, `DELETE FROM blocks`)
	e.Exec(t, `UPDATE group_members SET state = 'invited', decided_at = NULL WHERE profile_id = $1`, lea.ID)
	act(t, e, lea, g, "decline", 200)
	c := e.Count(t, `SELECT count(*) FROM group_members WHERE profile_id = $1 AND decided_at IS NOT NULL`, lea.ID)
	if c != 1 {
		t.Error("a real decline lost its date")
	}
}
