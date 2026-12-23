package chat_test

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"alter/internal/chat"
	"alter/internal/peopletest"
	"alter/internal/platform/testkit"
)

type page struct {
	Items   []chat.Message
	HasMore bool `json:"has_more"`
}

func say(body string) map[string]any { return map[string]any{"client_id": uuid.New(), "body": body} }

func TestMessagesReachOnlyMembers(t *testing.T) {
	t.Parallel()
	e := peopletest.New(t)
	maya, noah, eve := e.MemberWithAgent(t, "Maya", "Milo"), e.MemberWithAgent(t, "Noah", "Luna"), e.Member(t, "Eve")
	_, id := e.Introduce(t, maya, noah, "sports")
	path := "/v1/conversations/" + id.String()
	phone, laptop, his, outsider := e.Connect(t, maya), e.Connect(t, maya), e.Connect(t, noah), e.Connect(t, eve)

	sent := testkit.Call[chat.Message](t, e.Env, maya, "POST", path+"/messages", say("Hello Noah, secret words"), 201)
	for name, s := range map[string]*testkit.Socket{"phone": phone, "laptop": laptop, "noah": his} {
		ev := peopletest.Until(t, s, "message.created")
		last := ev[len(ev)-1]
		if last.Payload["seq"] != float64(sent.Seq) || len(last.Payload) != 3 {
			t.Errorf("%s got %+v", name, last)
		}
		if raw, _ := json.Marshal(last); strings.Contains(string(raw), "secret") {
			t.Error("the event carries message text")
		}
	}
	if got := e.Drain(t, eve, outsider); len(got) != 0 {
		t.Errorf("an outsider received %+v", got)
	}
	for _, c := range []struct{ method, path string }{{"GET", path}, {"GET", path + "/messages"}, {"PATCH", path}, {"POST", path + "/messages"}, {"GET", path + "/activities"}, {"POST", path + "/suggestions"}} {
		var body any
		if c.method == "PATCH" {
			body = map[string]any{"agent_access": true}
		} else if strings.HasSuffix(c.path, "messages") && c.method == "POST" {
			body = say("let me in")
		}
		if res := e.Do(t, eve, c.method, c.path, body); res.Status != 404 {
			t.Errorf("outsider %s %s: %d", c.method, c.path, res.Status)
		}
	}
	c := testkit.Call[chat.Conversation](t, e.Env, noah, "GET", path, nil, 200)
	if c.Title != "Maya" || c.Unread != 1 || !c.CanSend || len(c.Members) != 1 || c.Members[0].Agent.Name != "Milo" || c.LastMessage.Body != sent.Body {
		t.Errorf("conversation %+v", c)
	}
	c = testkit.Call[chat.Conversation](t, e.Env, noah, "PATCH", path, map[string]any{"last_read_seq": 1 << 40}, 200)
	if c.Unread != 0 || c.LastReadSeq != sent.Seq {
		t.Errorf("after reading: %+v", c)
	}
	if c = testkit.Call[chat.Conversation](t, e.Env, noah, "PATCH", path, map[string]any{"last_read_seq": 0}, 200); c.LastReadSeq != sent.Seq {
		t.Error("read state moved back")
	}
	for name, body := range map[string]string{"blank": " \n ", "long": strings.Repeat("é", 4001), "nul": "a\x00b"} {
		if res := e.Do(t, maya, "POST", path+"/messages", say(body)); res.Status != 422 {
			t.Errorf("%s: %d", name, res.Status)
		}
	}
	testkit.Call[chat.Message](t, e.Env, maya, "POST", path+"/messages", say(strings.Repeat("é", 4000)), 201)
}

func TestSameClientIDSendsOnce(t *testing.T) {
	t.Parallel()
	e := peopletest.New(t)
	maya, noah := e.Member(t, "Maya"), e.Member(t, "Noah")
	_, id := e.Introduce(t, maya, noah, "sports")
	path, body := "/v1/conversations/"+id.String()+"/messages", say("once")
	var wg sync.WaitGroup
	ids := make([]uuid.UUID, 8)
	for i := range ids {
		wg.Go(func() { ids[i] = testkit.Call[chat.Message](t, e.Env, maya, "POST", path, body, 201).ID })
	}
	wg.Wait()
	for _, got := range ids {
		if got != ids[0] {
			t.Fatal("a retry created another message")
		}
	}
	if n := e.Count(t, `SELECT count(*) FROM messages`); n != 1 {
		t.Fatalf("%d messages", n)
	}
	// The same id from someone else is a different message.
	if m := testkit.Call[chat.Message](t, e.Env, noah, "POST", path, body, 201); m.ID == ids[0] {
		t.Fatal("client ids collide between senders")
	}
	// A retry after the chat closed still reports the message that was sent.
	e.Tx(t, func(tx pgx.Tx) error { return e.Safety.Block(context.Background(), tx, noah.ID, maya.ID) })
	if m := testkit.Call[chat.Message](t, e.Env, maya, "POST", path, body, 201); m.ID != ids[0] {
		t.Fatal("the retry did not return the first message")
	}
}

func TestCatchUpAfterReconnect(t *testing.T) {
	t.Parallel()
	e := peopletest.New(t)
	maya, noah := e.Member(t, "Maya"), e.Member(t, "Noah")
	_, id := e.Introduce(t, maya, noah, "sports")
	path := "/v1/conversations/" + id.String() + "/messages"
	first := testkit.Call[chat.Message](t, e.Env, maya, "POST", path, say("0"), 201)

	s := e.Connect(t, noah)
	s.CloseNow()
	// Several people and devices write at once while Noah is away.
	var wg sync.WaitGroup
	for i := range 24 {
		wg.Go(func() {
			from := []testkit.Member{maya, noah}[i%2]
			testkit.Call[chat.Message](t, e.Env, from, "POST", path, say(fmt.Sprint(i)), 201)
		})
	}
	// Following along by seq while writers race must never skip one.
	seen, after := map[uuid.UUID]bool{}, first.Seq
	for len(seen) < 24 {
		// Counted before reading: with everything committed, an empty page means one was skipped.
		all := e.Count(t, `SELECT count(*) FROM messages`) == 25
		p := testkit.Call[page](t, e.Env, noah, "GET", fmt.Sprintf("%s?after=%d&limit=5", path, after), nil, 200)
		for _, m := range p.Items {
			if m.Seq <= after || seen[m.ID] {
				t.Fatal("messages are out of order")
			}
			seen[m.ID], after = true, m.Seq
		}
		if all && len(p.Items) == 0 {
			break
		}
	}
	wg.Wait()
	if len(seen) != 24 {
		t.Fatalf("caught up with %d of 24", len(seen))
	}
	// Paging back returns the same messages, oldest first.
	total, before := 0, int64(1<<60)
	for {
		p := testkit.Call[page](t, e.Env, noah, "GET", fmt.Sprintf("%s?before=%d&limit=10", path, before), nil, 200)
		total += len(p.Items)
		before = p.Items[0].Seq
		if !p.HasMore {
			break
		}
	}
	if total != 25 {
		t.Fatalf("paged back through %d", total)
	}
	again := e.Connect(t, noah)
	m := testkit.Call[chat.Message](t, e.Env, maya, "POST", path, say("live"), 201)
	if ev := peopletest.Until(t, again, "message.created"); ev[len(ev)-1].Payload["seq"] != float64(m.Seq) {
		t.Fatal("no live message after reconnecting")
	}
}

func TestAgentAccessIsPersonalAndVisible(t *testing.T) {
	t.Parallel()
	e := peopletest.New(t)
	maya, noah := e.MemberWithAgent(t, "Maya", "Milo"), e.MemberWithAgent(t, "Noah", "Luna")
	connection, id := e.Introduce(t, maya, noah, "sports")
	path := "/v1/conversations/" + id.String()
	testkit.Call[chat.Message](t, e.Env, noah, "POST", path+"/messages", say("Shall we try climbing?"), 201)

	c := testkit.Call[chat.Conversation](t, e.Env, maya, "GET", path, nil, 200)
	if c.AgentAccess || len(c.AgentsReading) != 0 {
		t.Fatal("an agent can read by default")
	}
	testkit.Call[any](t, e.Env, maya, "POST", path+"/suggestions", nil, 200)
	if e.Engine.Last.ChatPermitted || len(e.Engine.Last.Chat) != 0 {
		t.Fatal("the agent read the chat without permission")
	}
	his := e.Connect(t, noah)
	testkit.Call[chat.Conversation](t, e.Env, maya, "PATCH", path, map[string]any{"agent_access": true}, 200)
	peopletest.Until(t, his, "conversation.updated")
	c = testkit.Call[chat.Conversation](t, e.Env, noah, "GET", path, nil, 200)
	if c.AgentAccess || len(c.AgentsReading) != 1 || c.AgentsReading[0] != maya.ID {
		t.Fatalf("Noah sees %+v", c)
	}
	testkit.Call[any](t, e.Env, maya, "POST", path+"/suggestions", nil, 200)
	if in := e.Engine.Last; len(in.Chat) != 1 || in.Chat[0].Role != "them" {
		t.Fatalf("the agent read %+v", in.Chat)
	}
	testkit.Call[any](t, e.Env, noah, "POST", path+"/suggestions", nil, 200)
	if len(e.Engine.Last.Chat) != 0 {
		t.Fatal("Maya's choice let Noah's agent read")
	}

	// Ending contact is neutral, keeps history and stops the agent.
	if res := e.Do(t, noah, "DELETE", "/v1/connections/"+connection.String(), nil); res.Status != 204 {
		t.Fatal(res.Status)
	}
	c = testkit.Call[chat.Conversation](t, e.Env, maya, "GET", path, nil, 200)
	if c.CanSend || c.AgentAccess || len(c.AgentsReading) != 0 || c.Title != "Noah" {
		t.Fatalf("after ending: %+v", c)
	}
	if res := e.Do(t, maya, "POST", path+"/messages", say("still there?")); res.Status != 409 || res.ErrorCode() != "conversation_closed" {
		t.Fatalf("%d %s", res.Status, res.Body)
	}
	if p := testkit.Call[page](t, e.Env, maya, "GET", path+"/messages", nil, 200); len(p.Items) != 1 {
		t.Fatal("history is gone")
	}
	if res := e.Do(t, maya, "GET", "/v1/connections/"+connection.String(), nil); res.Status != 404 {
		t.Fatal("the ended connection is still listed")
	}
}

func TestSpamIsSlowed(t *testing.T) {
	t.Parallel()
	e := peopletest.New(t)
	maya, noah := e.Member(t, "Maya"), e.Member(t, "Noah")
	_, id := e.Introduce(t, maya, noah, "sports")
	// All at once: on a busy machine, one after another could be slow enough to be allowed.
	var slowed atomic.Int32
	var wg sync.WaitGroup
	for range 60 {
		wg.Go(func() {
			if e.Do(t, maya, "POST", "/v1/conversations/"+id.String()+"/messages", say("hi")).Status == 429 {
				slowed.Add(1)
			}
		})
	}
	wg.Wait()
	if slowed.Load() == 0 {
		t.Fatal("60 messages at once were all sent")
	}
}
