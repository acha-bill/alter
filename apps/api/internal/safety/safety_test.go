package safety_test

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"alter/internal/chat"
	"alter/internal/group"
	"alter/internal/notify"
	"alter/internal/peopletest"
	"alter/internal/platform/testkit"
	"alter/internal/safety"
)

func say() map[string]any { return map[string]any{"client_id": uuid.New(), "body": "hello"} }

type items[T any] struct{ Items []T }

func TestMembersCannotCreateBlocks(t *testing.T) {
	t.Parallel()
	e := peopletest.New(t)
	maya, noah := e.Member(t, "Maya"), e.Member(t, "Noah")
	_, id := e.Introduce(t, maya, noah, "sports")
	subject := map[string]any{"kind": "conversation", "id": id}
	if res := e.Do(t, maya, "POST", "/v1/blocks", subject); res.Status != 404 {
		t.Fatalf("retired route returned %d", res.Status)
	}
	if res := e.Do(t, maya, "POST", "/v1/reports", map[string]any{"subject": subject, "reason": "spam", "also_block": true}); res.Status != 422 {
		t.Fatalf("retired report option returned %d", res.Status)
	}
	if e.Count(t, `SELECT count(*) FROM reports`) != 0 {
		t.Fatal("rejected option filed a report")
	}
	testkit.Call[any](t, e.Env, maya, "POST", "/v1/reports", map[string]any{"subject": subject, "reason": "spam"}, 201)
	if e.Count(t, `SELECT count(*) FROM blocks`) != 0 {
		t.Fatal("a new block was created")
	}
	if e.Count(t, `SELECT count(*) FROM reports WHERE reporter_id=$1 AND subject_id=$2`, maya.ID, noah.ID) != 1 {
		t.Fatal("missing report")
	}
	for _, m := range []testkit.Member{maya, noah} {
		if c := testkit.Call[chat.Conversation](t, e.Env, m, "GET", "/v1/conversations/"+id.String(), nil, 200); !c.CanSend {
			t.Fatal("a report closed the chat")
		}
	}
}

func TestExistingBlockProtectsContact(t *testing.T) {
	t.Parallel()
	e := peopletest.New(t)
	maya, noah := e.MemberWithAgent(t, "Maya", "Milo"), e.MemberWithAgent(t, "Noah", "Luna")
	connection, id := e.Introduce(t, maya, noah, "sports")
	discovery := e.Discover(t, noah, maya, "sports")
	path := "/v1/conversations/" + id.String()
	testkit.Call[any](t, e.Env, noah, "POST", path+"/activities", map[string]any{"title": "Tennis", "starts_at": e.Clock.Now().Add(48 * time.Hour)}, 201)
	testkit.Call[any](t, e.Env, noah, "POST", "/v1/reminders", map[string]any{"connection_id": connection, "body": "Write to Maya", "due_at": e.Clock.Now().Add(time.Hour)}, 201)
	hers, his := e.Connect(t, maya), e.Connect(t, noah)
	testkit.Call[chat.Message](t, e.Env, noah, "POST", path+"/messages", say(), 201)
	peopletest.Until(t, hers, "message.created")
	e.Drain(t, noah, his)

	e.SeedBlock(t, maya, noah)
	// Both sockets were open the whole time.
	for _, m := range []testkit.Member{noah, maya} {
		if res := e.Do(t, m, "POST", path+"/messages", say()); res.Status != 409 || res.ErrorCode() != "conversation_closed" || strings.Contains(strings.ToLower(string(res.Body)), "block") {
			t.Errorf("post-block send: %d %s", res.Status, res.Body)
		}
		if res := e.Do(t, m, "POST", path+"/activities", map[string]any{"title": "x", "starts_at": e.Clock.Now().Add(time.Hour)}); res.Status != 409 {
			t.Errorf("post-block plan: %d", res.Status)
		}
		if got := testkit.Call[items[any]](t, e.Env, m, "GET", "/v1/connections", nil, 200); len(got.Items) != 0 {
			t.Error("still connected")
		}
		if c := testkit.Call[chat.Conversation](t, e.Env, m, "GET", path, nil, 200); c.CanSend {
			t.Error("can_send is still true")
		}
	}
	if ev := e.Drain(t, maya, hers); peopletest.Has(ev, "message.created") {
		t.Errorf("a message arrived after the block: %+v", ev)
	}
	if ev := e.Drain(t, noah, his); peopletest.Has(ev, "message.created") || !peopletest.Has(ev, "conversation.updated") {
		t.Errorf("Noah's socket: %+v", ev)
	}
	for what, sql := range map[string]string{
		"open discoveries": `SELECT count(*) FROM discoveries WHERE status <> 'closed'`,
		"open plans":       `SELECT count(*) FROM activities WHERE state <> 'cancelled'`,
		"reminders":        `SELECT count(*) FROM reminders`,
		"notifications":    `SELECT count(*) FROM notifications`,
	} {
		if n := e.Count(t, sql); n != 0 {
			t.Errorf("%s left: %d", what, n)
		}
	}
	// Only the blocker sees the block.
	if got := testkit.Call[items[struct{ ID uuid.UUID }]](t, e.Env, maya, "GET", "/v1/blocks", nil, 200); len(got.Items) != 1 || got.Items[0].ID != noah.ID {
		t.Fatalf("%+v", got)
	}
	if got := testkit.Call[items[any]](t, e.Env, noah, "GET", "/v1/blocks", nil, 200); len(got.Items) != 0 {
		t.Fatal("Noah can see the block")
	}
	if res := e.Do(t, noah, "DELETE", "/v1/blocks/"+maya.ID.String(), nil); res.Status != 404 {
		t.Fatal("Noah lifted Maya's block")
	}
	if err := pgx.BeginFunc(context.Background(), e.Deps.DB, func(tx pgx.Tx) error {
		_, err := e.Chat.OpenDirect(context.Background(), tx, connection, maya.ID, noah.ID, "again")
		return err
	}); err == nil {
		t.Fatal("a chat opened between blocked people")
	}
	// Unblocking leaves the past closed.
	if res := e.Do(t, maya, "DELETE", "/v1/blocks/"+noah.ID.String(), nil); res.Status != 204 {
		t.Fatal(res.Status)
	}
	if res := e.Do(t, noah, "POST", path+"/messages", say()); res.Status != 409 {
		t.Fatalf("unblocking reopened the chat: %d", res.Status)
	}
	if n := e.Count(t, `SELECT count(*) FROM discoveries WHERE id = $1 AND status = 'closed'`, discovery); n != 1 {
		t.Fatal("unblocking reopened a discovery")
	}
	e.WorkJobs(t)
}

// Sends that race with a block either finished first or were refused.
func TestBlockDuringSend(t *testing.T) {
	t.Parallel()
	e := peopletest.New(t)
	maya, noah := e.Member(t, "Maya"), e.Member(t, "Noah")
	_, id := e.Introduce(t, maya, noah, "sports")
	hers := e.Connect(t, maya)
	var wg sync.WaitGroup
	for range 20 {
		wg.Go(func() {
			if s := e.Do(t, noah, "POST", "/v1/conversations/"+id.String()+"/messages", say()).Status; s != 201 && s != 409 {
				t.Errorf("send: %d", s)
			}
		})
	}
	wg.Go(func() { e.SeedBlock(t, maya, noah) })
	wg.Wait()
	closed := false
	for _, ev := range e.Drain(t, maya, hers) {
		if ev.Type == "conversation.updated" {
			closed = true
		} else if ev.Type == "message.created" && closed {
			t.Error("a message was delivered after the block")
		}
	}
	if !closed {
		t.Error("the chat did not close")
	}
}

func TestSubjects(t *testing.T) {
	t.Parallel()
	e := peopletest.New(t)
	maya, noah, eve := e.Member(t, "Maya"), e.Member(t, "Noah"), e.Member(t, "Eve")
	d := e.Discover(t, maya, noah, "sports")
	_, c := e.Introduce(t, noah, eve, "sports")
	for name, tc := range map[string]struct {
		who    testkit.Member
		body   map[string]any
		status int
	}{
		"someone else's discovery":    {eve, map[string]any{"kind": "discovery", "id": d}, 404},
		"someone else's conversation": {maya, map[string]any{"kind": "conversation", "id": c}, 404},
		"a stranger's profile":        {maya, map[string]any{"kind": "profile", "id": eve.ID}, 404},
		"an unknown profile":          {maya, map[string]any{"kind": "profile", "id": uuid.New()}, 404},
		"themselves":                  {maya, map[string]any{"kind": "profile", "id": maya.ID}, 404},
		"a group without a person":    {maya, map[string]any{"kind": "group", "id": uuid.New()}, 422},
		"nonsense":                    {maya, map[string]any{"kind": "planet", "id": uuid.New()}, 422},
		"their own discovery":         {maya, map[string]any{"kind": "discovery", "id": d}, 201},
		"a profile they met":          {maya, map[string]any{"kind": "profile", "id": noah.ID}, 201},
	} {
		if res := e.Do(t, tc.who, "POST", "/v1/reports", map[string]any{"subject": tc.body, "reason": "spam"}); res.Status != tc.status {
			t.Errorf("%s: %d %s", name, res.Status, res.Body)
		}
	}
	// Naming a guest who has not joined would confirm the invitation.
	conn, _ := e.Introduce(t, maya, eve, "sports")
	g := testkit.Call[group.Group](t, e.Env, maya, "POST", "/v1/groups", map[string]any{"name": "g", "purpose": "p", "category": "sports", "target_size": 3, "invite_connection_ids": []uuid.UUID{conn}}, 201)
	if res := e.Do(t, maya, "POST", "/v1/reports", map[string]any{"subject": map[string]any{"kind": "group", "id": g.ID, "profile_id": eve.ID}, "reason": "spam"}); res.Status != 404 {
		t.Errorf("an invited person was confirmed: %d", res.Status)
	}
}

func TestModeration(t *testing.T) {
	t.Parallel()
	e := peopletest.New(t)
	maya, noah, ines, mod := e.MemberWithAgent(t, "Maya", "Milo"), e.MemberWithAgent(t, "Noah", "Luna"), e.Member(t, "Ines"), e.Member(t, "Ada")
	e.Exec(t, `UPDATE profiles SET role = 'moderator' WHERE id = $1`, mod.ID)
	_, id := e.Introduce(t, maya, noah, "sports")
	link, other := e.Introduce(t, ines, noah, "sports")
	filed := testkit.Call[struct{ ID uuid.UUID }](t, e.Env, maya, "POST", "/v1/reports", map[string]any{
		"subject": map[string]any{"kind": "conversation", "id": id}, "reason": "harassment", "details": "Kept writing."}, 201)
	kept := testkit.Call[struct{ ID uuid.UUID }](t, e.Env, ines, "POST", "/v1/reports", map[string]any{
		"subject": map[string]any{"kind": "conversation", "id": other}, "reason": "spam", "also_block": false}, 201)
	if n := e.Count(t, `SELECT count(*) FROM blocks`); n != 0 {
		t.Fatal("reports must never block")
	}

	act := "/v1/moderation/reports/" + filed.ID.String() + "/actions"
	for _, m := range []testkit.Member{maya, noah} {
		if s := e.Do(t, m, "GET", "/v1/moderation/reports", nil).Status; s != 404 {
			t.Errorf("a member read the queue: %d", s)
		}
		if s := e.Do(t, m, "POST", act, map[string]any{"action": "suspend", "note": "because"}).Status; s != 404 {
			t.Errorf("a member moderated: %d", s)
		}
	}
	queue := testkit.Call[items[safety.Report]](t, e.Env, mod, "GET", "/v1/moderation/reports?state=open", nil, 200)
	if len(queue.Items) != 2 || queue.Items[0].Subject.FirstName != "Noah" || queue.Items[1].PreviousReports != 1 {
		t.Fatalf("%+v", queue)
	}
	if res := e.Do(t, mod, "POST", act, map[string]any{"action": "suspend", "note": "x"}); res.Status != 422 {
		t.Fatal("a note is required")
	}
	r := testkit.Call[safety.Report](t, e.Env, mod, "POST", act, map[string]any{"action": "review", "note": "Reading it"}, 200)
	if r.State != "reviewing" {
		t.Fatal(r.State)
	}

	his, hers := e.Connect(t, noah), e.Connect(t, ines)
	r = testkit.Call[safety.Report](t, e.Env, mod, "POST", act, map[string]any{"action": "suspend", "note": "Repeated harassment"}, 200)
	if r.State != "actioned" || !r.SubjectSuspended || len(r.Actions) != 2 || r.Actions[0].Action != "review" || r.Actions[1].Moderator != "Ada" {
		t.Fatalf("%+v", r)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	for {
		if _, _, err := his.Read(ctx); err != nil {
			if websocket.CloseStatus(err) != 4403 {
				t.Fatalf("the suspended socket closed with %v", err)
			}
			break
		}
	}
	if res := e.Do(t, noah, "GET", "/v1/conversations", nil); res.Status != 403 {
		t.Fatalf("a suspended member got in: %d", res.Status)
	}
	path := "/v1/conversations/" + other.String()
	if c := testkit.Call[chat.Conversation](t, e.Env, ines, "GET", path, nil, 200); c.CanSend || c.Title != chat.FormerMember || c.Members[0].FirstName != chat.FormerMember {
		t.Fatalf("still visible: %+v", c)
	}
	peopletest.Until(t, hers, "conversation.updated")
	if s := e.Do(t, ines, "POST", path+"/messages", say()).Status; s != 409 {
		t.Fatalf("wrote to a suspended member: %d", s)
	}
	if s := e.Do(t, ines, "GET", "/v1/connections/"+link.String(), nil).Status; s != 404 {
		t.Fatalf("connection: %d", s)
	}
	if res := e.Do(t, mod, "POST", act, map[string]any{"action": "suspend", "note": "again"}); res.Status != 409 {
		t.Fatal(res.Status)
	}
	if n := e.Count(t, `SELECT count(*) FROM moderation_actions`); n != 2 {
		t.Fatalf("a refused action was recorded: %d", n)
	}
	testkit.Call[safety.Report](t, e.Env, mod, "POST", act, map[string]any{"action": "reinstate", "note": "Appeal accepted"}, 200)
	if c := testkit.Call[chat.Conversation](t, e.Env, noah, "GET", path, nil, 200); !c.CanSend || c.Title != "Ines" {
		t.Fatalf("reinstating did not restore: %+v", c)
	}
	testkit.Call[safety.Report](t, e.Env, mod, "POST", act, map[string]any{"action": "warn", "note": "Final warning"}, 200)
	list := testkit.Call[items[notify.Item]](t, e.Env, noah, "GET", "/v1/notifications", nil, 200)
	if len(list.Items) != 1 || list.Items[0].Kind != "safety" || strings.Contains(list.Items[0].Body, "Maya") {
		t.Fatalf("%+v", list)
	}

	// A report about the moderator goes to someone else.
	e.Exec(t, `UPDATE reports SET subject_id = $1 WHERE id = $2`, mod.ID, kept.ID)
	if res := e.Do(t, mod, "POST", "/v1/moderation/reports/"+kept.ID.String()+"/actions", map[string]any{"action": "dismiss", "note": "It was me"}); res.Status != 409 {
		t.Fatal(res.Status)
	}
}

func TestReportsAreErasedAfterAYear(t *testing.T) {
	t.Parallel()
	e := peopletest.New(t)
	maya, noah := e.Member(t, "Maya"), e.Member(t, "Noah")
	d := e.Discover(t, maya, noah, "sports")
	testkit.Call[any](t, e.Env, maya, "POST", "/v1/reports", map[string]any{"subject": map[string]any{"kind": "discovery", "id": d}, "reason": "other"}, 201)
	purge := func() int {
		e.RunJob(t, "safety.purge")
		return e.Count(t, `SELECT count(*) FROM reports`)
	}
	e.Clock.Advance(360 * 24 * time.Hour)
	if purge() != 1 {
		t.Fatal("erased too early")
	}
	e.Clock.Advance(10 * 24 * time.Hour)
	if purge() != 0 {
		t.Fatal("kept too long")
	}
}

func TestModeratorCannotSuspendAdministrator(t *testing.T) {
	t.Parallel()
	e := peopletest.New(t)
	mod, admin := e.Member(t, "Moderator"), e.Member(t, "Operator")
	report := uuid.New()
	e.Exec(t, `UPDATE profiles SET role='moderator' WHERE id=$1`, mod.ID)
	e.Exec(t, `INSERT INTO admin_grants(profile_id,identity_hash)
 SELECT id,sha256(convert_to(auth_subject||':'||lower(email),'UTF8')) FROM profiles WHERE id=$1`, admin.ID)
	e.Exec(t, `INSERT INTO reports(id,subject_id,subject_kind,reason) VALUES ($1,$2,'profile','spam')`, report, admin.ID)
	path := "/v1/moderation/reports/" + report.String() + "/actions"
	body := map[string]any{"action": "suspend", "note": "Reported abuse"}
	res := e.Do(t, mod, "POST", path, body)
	if res.Status != 409 || res.ErrorCode() != "protected_account" {
		t.Fatalf("suspension of administrator: %d", res.Status)
	}
	if e.Count(t, `SELECT count(*) FROM profiles WHERE id=$1 AND suspended_at IS NULL`, admin.ID) != 1 ||
		e.Count(t, `SELECT count(*) FROM reports WHERE id=$1 AND state='open'`, report) != 1 ||
		e.Count(t, `SELECT count(*) FROM moderation_actions WHERE report_id=$1`, report) != 0 {
		t.Fatal("failed suspension must leave the member, report and decision history unchanged")
	}
	e.Exec(t, `UPDATE admin_grants SET revoked_at=now() WHERE profile_id=$1`, admin.ID)
	testkit.Call[safety.Report](t, e.Env, mod, "POST", path, body, 200)
}
