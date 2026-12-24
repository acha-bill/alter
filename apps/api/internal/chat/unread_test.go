package chat_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"alter/internal/chat"
	"alter/internal/group"
	"alter/internal/notify"
	"alter/internal/peopletest"
	"alter/internal/platform/testkit"
)

func notices(t *testing.T, e *peopletest.Env, m testkit.Member) (out []notify.Item) {
	t.Helper()
	for _, i := range testkit.Call[struct{ Items []notify.Item }](t, e.Env, m, "GET", "/v1/notifications", nil, 200).Items {
		if i.Kind == "message" {
			out = append(out, i)
		}
	}
	return out
}

func post(t *testing.T, e *peopletest.Env, m testkit.Member, chatID uuid.UUID, body string) int64 {
	t.Helper()
	return testkit.Call[chat.Message](t, e.Env, m, "POST", "/v1/conversations/"+chatID.String()+"/messages", say(body), 201).Seq
}

func read(t *testing.T, e *peopletest.Env, m testkit.Member, chatID uuid.UUID, seq int64) {
	t.Helper()
	testkit.Call[any](t, e.Env, m, "PATCH", "/v1/conversations/"+chatID.String(), map[string]any{"last_read_seq": seq}, 200)
}

func emailPrefs(t *testing.T, e *peopletest.Env, m testkit.Member, change map[string]any) {
	t.Helper()
	in := map[string]any{"email_enabled": true, "email_mode": "immediate", "muted_kinds": []string{}, "quiet_start": nil, "quiet_end": nil, "hide_content": true}
	for k, v := range change {
		in[k] = v
	}
	testkit.Call[any](t, e.Env, m, "PUT", "/v1/notifications/preferences", in, 200)
}

func pass(t *testing.T, e *peopletest.Env, d time.Duration) {
	t.Helper()
	e.Clock.Advance(d)
	e.WorkJobs(t)
}

func TestUnreadMessagesAreAnnouncedOnce(t *testing.T) {
	t.Parallel()
	e := peopletest.New(t)
	maya, noah := e.Member(t, "Maya"), e.Member(t, "Noah")
	_, id := e.Introduce(t, maya, noah, "sports")
	emailPrefs(t, e, maya, nil)
	post(t, e, noah, id, "secretword one")
	pass(t, e, 9*time.Minute)
	post(t, e, noah, id, "secretword two")
	if len(notices(t, e, maya)) != 0 {
		t.Fatal("too early")
	}
	pass(t, e, 2*time.Minute)
	list := notices(t, e, maya)
	if len(list) != 1 || list[0].Title != "Noah wrote to you" || list[0].Link != "/chats/"+id.String() || strings.Contains(list[0].Body, "secretword") {
		t.Fatalf("%+v", list)
	}
	post(t, e, noah, id, "secretword three")
	pass(t, e, time.Hour)
	e.Exec(t, `UPDATE river_job SET state = 'available', attempt = 0, finalized_at = NULL WHERE kind IN ('chat.unread', 'notify.email')`)
	e.WorkJobs(t) // every job runs again
	if n := len(notices(t, e, maya)); n != 1 {
		t.Fatalf("%d notices before she read the chat", n)
	}
	if n := len(notices(t, e, noah)); n != 0 {
		t.Fatal("the sender was told about their own messages")
	}
	mail := e.Mail.Take()
	if len(mail) != 1 {
		t.Fatalf("%d emails", len(mail))
	}
	all := strings.ToLower(mail[0].Subject + mail[0].Text + mail[0].HTML)
	for _, word := range []string{"noah", "secretword", "chat", "message", "wrote", id.String()} {
		if strings.Contains(all, word) {
			t.Errorf("a hidden email contains %q", word)
		}
	}

	// Reading starts over. With details on, the email names the sender and quotes nothing.
	emailPrefs(t, e, maya, map[string]any{"hide_content": false})
	read(t, e, maya, id, 1<<40)
	if !notices(t, e, maya)[0].Read {
		t.Fatal("reading the chat left the notice unread")
	}
	post(t, e, noah, id, "secretword four")
	pass(t, e, 11*time.Minute)
	if n := len(notices(t, e, maya)); n != 2 {
		t.Fatalf("%d notices after reading", n)
	}
	if mail = e.Mail.Take(); len(mail) != 1 || mail[0].Subject != "Noah wrote to you" || strings.Contains(mail[0].Text+mail[0].HTML, "secretword") {
		t.Fatalf("%+v", mail)
	}
}

func TestReadingInTimeMeansSilence(t *testing.T) {
	t.Parallel()
	e := peopletest.New(t)
	maya, noah := e.Member(t, "Maya"), e.Member(t, "Noah")
	_, id := e.Introduce(t, maya, noah, "sports")
	emailPrefs(t, e, maya, nil)
	// An open chat reads each message as it arrives.
	s := e.Connect(t, maya)
	for range 5 {
		post(t, e, noah, id, "hi")
		ev := peopletest.Until(t, s, "message.created")
		read(t, e, maya, id, int64(ev[len(ev)-1].Payload["seq"].(float64)))
		pass(t, e, 4*time.Minute)
	}
	pass(t, e, time.Hour)
	// Answering counts as reading.
	post(t, e, noah, id, "hi")
	post(t, e, maya, id, "hello")
	read(t, e, noah, id, 1<<40)
	pass(t, e, time.Hour)
	if n := e.Count(t, `SELECT count(*) FROM notifications`); n != 0 || len(e.Mail.Take()) != 0 {
		t.Fatalf("%d notices with the chat open", n)
	}
	// Reading only part of it leaves the rest to be announced at its own time.
	first := post(t, e, noah, id, "a")
	pass(t, e, 6*time.Minute)
	post(t, e, noah, id, "b")
	read(t, e, maya, id, first)
	pass(t, e, 5*time.Minute)
	if len(notices(t, e, maya)) != 0 {
		t.Fatal("announced before the second message was ten minutes old")
	}
	pass(t, e, 6*time.Minute)
	if len(notices(t, e, maya)) != 1 {
		t.Fatal("the second message was forgotten")
	}
}

func TestLosingContactCancelsTheNotice(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	for name, end := range map[string]func(*testing.T, *peopletest.Env, testkit.Member, testkit.Member, uuid.UUID){
		"block": func(t *testing.T, e *peopletest.Env, maya, noah testkit.Member, _ uuid.UUID) {
			e.SeedBlock(t, maya, noah)
		},
		"end contact": func(t *testing.T, e *peopletest.Env, maya, noah testkit.Member, connection uuid.UUID) {
			if s := e.Do(t, noah, "DELETE", "/v1/connections/"+connection.String(), nil).Status; s != 204 {
				t.Fatal(s)
			}
		},
		"sender suspended": func(t *testing.T, e *peopletest.Env, _, noah testkit.Member, _ uuid.UUID) {
			e.Tx(t, func(tx pgx.Tx) error { return e.Safety.Suspend(ctx, tx, noah.ID) })
		},
		"reader suspended": func(t *testing.T, e *peopletest.Env, maya, _ testkit.Member, _ uuid.UUID) {
			e.Tx(t, func(tx pgx.Tx) error { return e.Safety.Suspend(ctx, tx, maya.ID) })
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			for _, announced := range []bool{false, true} { // before and after the inbox was told, with the email still waiting
				e := peopletest.New(t)
				maya, noah := e.Member(t, "Maya"), e.Member(t, "Noah")
				connection, id := e.Introduce(t, maya, noah, "sports")
				emailPrefs(t, e, maya, map[string]any{"email_mode": "summary"})
				post(t, e, noah, id, "hi")
				if announced {
					pass(t, e, 11*time.Minute)
				}
				if n := len(notices(t, e, maya)); (n == 1) != announced {
					t.Fatalf("%d notices", n)
				}
				end(t, e, maya, noah, connection)
				pass(t, e, 26*time.Hour)
				if n := len(e.Mail.Take()); n != 0 {
					t.Errorf("announced %v: %d emails", announced, n)
				}
				if name == "reader suspended" {
					continue // cannot open the inbox
				}
				if n := e.Count(t, `SELECT count(*) FROM notifications WHERE kind = 'message'`); n != 0 {
					t.Errorf("announced %v: %d notices left", announced, n)
				}
				c := testkit.Call[chat.Conversation](t, e.Env, maya, "GET", "/v1/conversations/"+id.String(), nil, 200)
				res := e.Do(t, maya, "POST", "/v1/conversations/"+id.String()+"/messages", say("hi"))
				if c.CanSend || c.ClosedText == nil || !strings.Contains(string(res.Body), *c.ClosedText) || strings.Contains(*c.ClosedText, "Noah") {
					t.Errorf("closed_text %v against %s", c.ClosedText, res.Body)
				}
				if name == "sender suspended" { // and back again
					e.Tx(t, func(tx pgx.Tx) error { return e.Safety.Reinstate(ctx, tx, noah.ID) })
					pass(t, e, 11*time.Minute)
					if n := len(notices(t, e, maya)); n != 1 {
						t.Errorf("%d notices after the sender returned", n)
					}
					if c := testkit.Call[chat.Conversation](t, e.Env, maya, "GET", "/v1/conversations/"+id.String(), nil, 200); c.ClosedText != nil {
						t.Error("closed_text is set while she can write")
					}
				}
			}
		})
	}
}

func TestMessageNoticePreferences(t *testing.T) {
	t.Parallel()
	e := peopletest.New(t)
	maya, noah := e.Member(t, "Maya"), e.Member(t, "Noah")
	_, id := e.Introduce(t, maya, noah, "sports")
	now := e.Clock.Now().UTC()
	from, to := now.Add(-time.Hour).Format("15:04"), now.Add(2*time.Hour).Format("15:04")

	emailPrefs(t, e, maya, map[string]any{"muted_kinds": []string{"message"}})
	post(t, e, noah, id, "hi")
	pass(t, e, 11*time.Minute)
	if len(notices(t, e, maya)) != 0 || len(e.Mail.Take()) != 0 {
		t.Fatal("a muted kind was announced")
	}
	read(t, e, maya, id, 1<<40)

	emailPrefs(t, e, maya, map[string]any{"quiet_start": from, "quiet_end": to})
	post(t, e, noah, id, "hi")
	pass(t, e, 11*time.Minute)
	if len(notices(t, e, maya)) != 1 || len(e.Mail.Take()) != 0 {
		t.Fatal("quiet hours: want the inbox only")
	}
	pass(t, e, 3*time.Hour)
	if n := len(e.Mail.Take()); n != 1 {
		t.Fatalf("%d emails after quiet hours", n)
	}
	read(t, e, maya, id, 1<<40)

	// Read before the summary goes out, then not.
	emailPrefs(t, e, maya, map[string]any{"email_mode": "summary"})
	post(t, e, noah, id, "hi")
	pass(t, e, 11*time.Minute)
	read(t, e, maya, id, 1<<40)
	pass(t, e, 24*time.Hour)
	if n := len(e.Mail.Take()); n != 0 {
		t.Fatalf("%d summaries about a chat she has read", n)
	}
	maya.Token, noah.Token = e.Token(maya.Subject, maya.Email, nil), e.Token(noah.Subject, noah.Email, nil)
	post(t, e, noah, id, "hi")
	pass(t, e, 11*time.Minute)
	pass(t, e, 24*time.Hour)
	if n := len(e.Mail.Take()); n != 1 {
		t.Fatalf("%d summaries", n)
	}
}

func TestGroupMessagesAreAnnouncedTheSameWay(t *testing.T) {
	t.Parallel()
	e := peopletest.New(t)
	maya, noah, ines := e.Member(t, "Maya"), e.Member(t, "Noah"), e.Member(t, "Ines")
	// Isolate Noah's pending digest from the other members' immediate alerts.
	for _, member := range []testkit.Member{maya, ines} {
		emailPrefs(t, e, member, map[string]any{"email_enabled": false})
	}
	a, _ := e.Introduce(t, maya, noah, "sports")
	b, _ := e.Introduce(t, maya, ines, "sports")
	g := testkit.Call[group.Group](t, e.Env, maya, "POST", "/v1/groups", map[string]any{"name": "Hikers", "purpose": "Hike", "category": "sports",
		"target_size": 4, "invite_connection_ids": []uuid.UUID{a, b}}, 201)
	path := "/v1/groups/" + g.ID.String()
	testkit.Call[any](t, e.Env, noah, "POST", path+"/join", nil, 200)
	g = testkit.Call[group.Group](t, e.Env, ines, "POST", path+"/join", nil, 200)
	id := *g.ConversationID
	emailPrefs(t, e, noah, map[string]any{"email_mode": "summary", "hide_content": false})

	post(t, e, maya, id, "one")
	post(t, e, ines, id, "two") // Ines has read Maya's by answering
	pass(t, e, 11*time.Minute)
	for m, want := range map[testkit.Member]int{maya: 1, noah: 1, ines: 0} {
		list := notices(t, e, m)
		if len(list) != want || want == 1 && list[0].Title != "New in the group chat “Hikers”" {
			t.Fatalf("%+v, want %d", list, want)
		}
	}
	testkit.Call[any](t, e.Env, noah, "POST", path+"/leave", nil, 200)
	if len(notices(t, e, noah)) != 0 {
		t.Fatal("a notice about a group he left")
	}
	read(t, e, maya, id, 1<<40)
	post(t, e, maya, id, "three")
	testkit.Call[any](t, e.Env, ines, "POST", path+"/leave", nil, 200)
	pass(t, e, 24*time.Hour)
	if len(notices(t, e, ines)) != 0 || len(e.Mail.Take()) != 0 {
		t.Fatal("leaving did not cancel the notice")
	}
}
