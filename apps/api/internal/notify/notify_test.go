package notify_test

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/mail"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"alter/internal/notify"
	"alter/internal/peopletest"
	"alter/internal/platform/testkit"
)

func prefs(change map[string]any) map[string]any {
	in := map[string]any{"email_enabled": true, "email_mode": "immediate", "muted_kinds": []string{}, "quiet_start": nil, "quiet_end": nil, "hide_content": true}
	for k, v := range change {
		in[k] = v
	}
	return in
}

func save(t *testing.T, e *peopletest.Env, m testkit.Member, change map[string]any) {
	t.Helper()
	testkit.Call[notify.Preferences](t, e.Env, m, "PUT", "/v1/notifications/preferences", prefs(change), 200)
}

func send(t *testing.T, e *peopletest.Env, m testkit.Member, n notify.Notice) {
	t.Helper()
	e.Tx(t, func(tx pgx.Tx) error { return e.Notify.Send(context.Background(), tx, m.ID, n) })
}

func notice(key string) notify.Notice {
	return notify.Notice{Kind: notify.Discovery, Title: "Milo met Daniel", Body: "He plays tennis in Mississauga.", Link: "/world", DedupeKey: key}
}

type inbox struct {
	Items      []notify.Item
	NextCursor *string `json:"next_cursor"`
	Unread     int
}

func TestOneAlertPerEvent(t *testing.T) {
	t.Parallel()
	e := peopletest.New(t)
	maya, noah := e.Member(t, "Maya"), e.Member(t, "Noah")
	save(t, e, maya, nil)
	s := e.Connect(t, maya)
	for range 3 {
		send(t, e, maya, notice("a"))
	}
	e.WorkJobs(t)
	e.Exec(t, `UPDATE river_job SET state = 'available', attempt = 0, finalized_at = NULL WHERE kind LIKE 'notify.%'`)
	e.WorkJobs(t) // every job runs again
	if ev := e.Drain(t, maya, s); len(ev) != 1 || ev[0].Type != "notification.created" || len(ev[0].Payload) != 1 {
		t.Fatalf("%+v", ev)
	}
	if n := len(e.Mail.Take()); n != 1 {
		t.Fatalf("%d emails", n)
	}
	list := testkit.Call[inbox](t, e.Env, maya, "GET", "/v1/notifications", nil, 200)
	if len(list.Items) != 1 || list.Unread != 1 {
		t.Fatalf("%+v", list)
	}
	ids := map[string]any{"ids": []uuid.UUID{list.Items[0].ID}}
	if res := e.Do(t, noah, "POST", "/v1/notifications/read", ids); res.Status != 204 {
		t.Fatal(res.Status)
	}
	if testkit.Call[inbox](t, e.Env, maya, "GET", "/v1/notifications", nil, 200).Unread != 1 {
		t.Fatal("Noah marked Maya's notification as read")
	}
	for _, k := range []string{"b", "c"} {
		send(t, e, maya, notice(k))
	}
	page := testkit.Call[inbox](t, e.Env, maya, "GET", "/v1/notifications?limit=2", nil, 200)
	rest := testkit.Call[inbox](t, e.Env, maya, "GET", "/v1/notifications?limit=2&cursor="+*page.NextCursor, nil, 200)
	if len(page.Items) != 2 || len(rest.Items) != 1 || rest.NextCursor != nil || rest.Unread != 3 {
		t.Fatalf("%+v %+v", page, rest)
	}
	e.Do(t, maya, "POST", "/v1/notifications/read", ids)
	if e.Do(t, maya, "POST", "/v1/notifications/read", map[string]any{"all": true}).Status != 204 ||
		testkit.Call[inbox](t, e.Env, maya, "GET", "/v1/notifications", nil, 200).Unread != 0 {
		t.Fatal("still unread")
	}
	e.WorkJobs(t)
	if n := len(e.Mail.Take()); n != 0 {
		t.Fatalf("%d emails about read notifications", n)
	}
}

func TestEmailFallbackDefaultsAndPreferences(t *testing.T) {
	t.Parallel()
	e, maya, attempts := pushEnv(t)
	p := testkit.Call[notify.Preferences](t, e.Env, maya, "GET", "/v1/notifications/preferences", nil, 200)
	if !p.EmailEnabled || !p.HideContent || p.EmailMode != "immediate" || p.QuietStart != nil {
		t.Fatalf("defaults %+v", p)
	}
	send(t, e, maya, notice("default"))
	e.WorkJobs(t)
	if got := e.Mail.Take(); attempts.Load() != 0 || len(got) != 1 || got[0].To != maya.Email || got[0].UnsubscribeURL == "" {
		t.Fatal("a member without a push device should receive one immediate email with an unsubscribe link")
	}
	save(t, e, maya, map[string]any{"muted_kinds": []string{"discovery"}})
	send(t, e, maya, notice("muted"))
	e.WorkJobs(t)
	if n := len(e.Mail.Take()); n != 0 || e.Count(t, `SELECT count(*) FROM notifications`) != 1 {
		t.Fatalf("%d emails", n)
	}
	for name, change := range map[string]map[string]any{
		"mode": {"email_mode": "hourly"}, "kind": {"muted_kinds": []string{"nope"}}, "safety": {"muted_kinds": []string{"safety"}},
		"half": {"quiet_start": "22:00"}, "time": {"quiet_start": "22:00", "quiet_end": "7:00"}, "same": {"quiet_start": "22:00", "quiet_end": "22:00"},
	} {
		if res := e.Do(t, maya, "PUT", "/v1/notifications/preferences", prefs(change)); res.Status != 422 {
			t.Errorf("%s: %d", name, res.Status)
		}
	}
	save(t, e, maya, map[string]any{"quiet_start": "22:00", "quiet_end": "07:15"})
	if p = testkit.Call[notify.Preferences](t, e.Env, maya, "GET", "/v1/notifications/preferences", nil, 200); *p.QuietEnd != "07:15" {
		t.Fatalf("%+v", p)
	}
}

func TestEmailFallbackRequiresVerifiedMailbox(t *testing.T) {
	t.Parallel()
	e := peopletest.New(t)
	maya, noah := e.Member(t, "Maya"), e.Member(t, "Noah")
	send(t, e, maya, notice("before"))
	e.Exec(t, `UPDATE profiles SET email_verified_at = NULL WHERE id = $1`, maya.ID)
	e.Exec(t, `UPDATE profiles SET synthetic = true WHERE id = $1`, noah.ID)
	send(t, e, maya, notice("after"))
	send(t, e, noah, notice("synthetic"))
	e.WorkJobs(t)
	if e.Count(t, `SELECT count(*) FROM notifications`) != 3 ||
		e.Count(t, `SELECT count(*) FROM email_deliveries`) != 1 ||
		e.Count(t, `SELECT count(*) FROM email_deliveries WHERE state = 'suppressed'`) != 1 || len(e.Mail.Take()) != 0 {
		t.Fatal("only active members with a verified mailbox should receive fallback email")
	}
}

func TestEmailContentPrivacy(t *testing.T) {
	t.Parallel()
	e := peopletest.New(t)
	maya, noah := e.Member(t, "Maya"), e.Member(t, "Daniel")
	d := e.Discover(t, maya, noah, "dating")
	n := notice("a")
	n.Link = "/discoveries/" + d.String()
	n.Title = "Milo met <Daniel>"

	send(t, e, maya, n)
	e.WorkJobs(t)
	m := e.Mail.Take()[0]
	all := strings.ToLower(m.Subject + m.Text + m.HTML)
	for _, word := range []string{"daniel", "milo", "maya", "tennis", "mississauga", "dating", "discover", d.String()} {
		if strings.Contains(all, word) {
			t.Errorf("a hidden email contains %q", word)
		}
	}
	if m.To != maya.Email || m.UnsubscribeURL == "" || !strings.Contains(m.HTML, `lang="en"`) || !strings.Contains(m.Text, "/unsubscribe/") {
		t.Errorf("%+v", m)
	}

	// With content shown, dating still never reaches the subject line.
	save(t, e, maya, map[string]any{"hide_content": false})
	n.DedupeKey = "b"
	send(t, e, maya, n)
	n.DedupeKey, n.Link = "c", "/world"
	send(t, e, maya, n)
	n.DedupeKey, n.Title = "d", "Your dating search is paused"
	send(t, e, maya, n)
	e.WorkJobs(t)
	subjects := map[string]int{}
	for _, m := range e.Mail.Take() {
		subjects[m.Subject]++
		if strings.Contains(m.HTML, "<Daniel>") {
			t.Error("the title is not escaped")
		}
	}
	if subjects["You have an update on Say Hi For Me"] != 2 || subjects["Milo met <Daniel>"] != 1 {
		t.Errorf("%v", subjects)
	}
}

func TestQuietHoursAndSummary(t *testing.T) {
	t.Parallel()
	e := peopletest.New(t)
	maya := e.Member(t, "Maya")
	mails := func() int { e.WorkJobs(t); return len(e.Mail.Take()) }

	// Change quiet hours after queuing. River snoozes relative to real time,
	// so exercise that path before advancing the test clock past the snooze.
	e.Exec(t, `UPDATE profiles SET timezone = 'UTC' WHERE id = $1`, maya.ID)
	save(t, e, maya, nil)
	send(t, e, maya, notice("morning"))
	now := e.Clock.Now()
	save(t, e, maya, map[string]any{
		"quiet_start": now.Add(-time.Hour).Format("15:04"),
		"quiet_end":   now.Add(time.Hour).Format("15:04"),
	})
	if mails() != 0 {
		t.Fatal("new quiet hours were ignored")
	}
	e.Clock.Advance(65 * time.Minute)
	if mails() != 1 {
		t.Fatal("the snoozed email never came")
	}

	loc, _ := time.LoadLocation("America/Toronto")
	e.Exec(t, `UPDATE profiles SET timezone = 'America/Toronto' WHERE id = $1`, maya.ID)
	to := func(hour int) { // the next time the clock shows this hour where Maya lives
		local := e.Clock.Now().In(loc)
		next := time.Date(local.Year(), local.Month(), local.Day(), hour, 5, 0, 0, loc)
		if !next.After(local) {
			next = next.AddDate(0, 0, 1)
		}
		e.Clock.Advance(next.Sub(e.Clock.Now()))
	}
	save(t, e, maya, map[string]any{"quiet_start": "22:00", "quiet_end": "07:00"})
	to(23)
	send(t, e, maya, notice("night"))
	if mails() != 0 {
		t.Fatal("an email went out in quiet hours")
	}
	to(6)
	if mails() != 0 {
		t.Fatal("an email went out in quiet hours")
	}
	to(7)
	if mails() != 1 {
		t.Fatal("the email did not arrive after quiet hours")
	}

	save(t, e, maya, map[string]any{"email_mode": "summary", "hide_content": false})
	for _, k := range []string{"one", "two", "three"} {
		send(t, e, maya, notice(k))
	}
	e.Exec(t, `UPDATE notifications SET read_at = now() WHERE dedupe_key = 'three'`)
	if mails() != 0 {
		t.Fatal("a summary went out early")
	}
	to(18)
	e.WorkJobs(t)
	got := e.Mail.Take()
	if len(got) != 1 || got[0].Subject != "Your daily summary: 2 updates" || strings.Count(got[0].Text, "* Milo met Daniel") != 2 {
		t.Fatalf("%+v", got)
	}
	to(18)
	if mails() != 0 {
		t.Fatal("an empty summary was sent")
	}
}

func TestOutdatedEmailIsDropped(t *testing.T) {
	t.Parallel()
	e := peopletest.New(t)
	maya, noah, ines := e.Member(t, "Maya"), e.Member(t, "Noah"), e.Member(t, "Ines")
	save(t, e, maya, nil)
	about := func(kind, id string) {
		n := notice(kind + id)
		n.Link = "/" + kind + "/" + id
		send(t, e, maya, n)
	}
	d1, d2, d3 := e.Discover(t, maya, noah, "sports"), e.Discover(t, maya, ines, "sports"), e.Discover(t, maya, ines, "learning")
	_, chat := e.Introduce(t, maya, noah, "sports")
	_, alive := e.Introduce(t, maya, ines, "sports")
	about("discoveries", d1.String()) // blocked below
	about("chats", chat.String())     // blocked below
	about("discoveries", d2.String()) // closed below
	about("discoveries", d3.String()) // still true
	about("chats", alive.String())    // still true
	e.Exec(t, `UPDATE discoveries SET status = 'closed' WHERE id = $1`, d2)
	e.SeedBlock(t, maya, noah)
	e.WorkJobs(t)
	if n := len(e.Mail.Take()); n != 2 {
		t.Fatalf("%d emails, want the 2 that still hold", n)
	}
	if n := e.Count(t, `SELECT count(*) FROM email_deliveries WHERE state = 'suppressed'`); n != 1 {
		t.Fatalf("%d suppressed", n)
	}
	// Nothing follows a suspension.
	about("chats", alive.String()+"?again")
	e.Exec(t, `UPDATE profiles SET suspended_at = now() WHERE id = $1`, maya.ID)
	e.WorkJobs(t)
	if n := len(e.Mail.Take()); n != 0 {
		t.Fatalf("%d emails to a suspended member", n)
	}
}

func TestUnsubscribe(t *testing.T) {
	t.Parallel()
	e := peopletest.New(t)
	maya := e.Member(t, "Maya")
	send(t, e, maya, notice("a"))
	e.WorkJobs(t)
	link := e.Mail.Take()[0].UnsubscribeURL
	path := link[strings.Index(link, "/v1/"):]
	send(t, e, maya, notice("b")) // queued when she unsubscribes
	// What a mail client sends: no sign-in and a form body.
	if res := e.DoToken(t, "", "POST", path, "List-Unsubscribe=One-Click"); res.Status != 204 {
		t.Fatalf("%d %s", res.Status, res.Body)
	}
	if res := e.DoToken(t, "", "POST", path, nil); res.Status != 204 {
		t.Fatal("unsubscribing twice fails")
	}
	send(t, e, maya, notice("c"))
	e.WorkJobs(t)
	if n := len(e.Mail.Take()); n != 0 {
		t.Fatalf("%d emails after unsubscribing", n)
	}
	if list := testkit.Call[inbox](t, e.Env, maya, "GET", "/v1/notifications", nil, 200); len(list.Items) != 3 {
		t.Fatal("the inbox stopped too")
	}
	if res := e.DoToken(t, "", "POST", "/v1/unsubscribe/"+uuid.NewString(), nil); res.Status != 404 {
		t.Fatal(res.Status)
	}
}

func TestRetriesAreBounded(t *testing.T) {
	t.Parallel()
	e := peopletest.New(t)
	maya := e.Member(t, "Maya")
	save(t, e, maya, nil)
	e.Mail.Fail = errors.New("down")
	send(t, e, maya, notice("a"))
	for range 10 {
		e.TryJobs(t)
	}
	if e.Count(t, `SELECT attempts FROM email_deliveries`) != 5 || e.Count(t, `SELECT count(*) FROM email_deliveries WHERE state = 'failed'`) != 1 {
		t.Fatal("not five attempts and then a stop")
	}
	e.Mail.Fail = notify.Permanent{Err: errors.New("no such address")}
	send(t, e, maya, notice("b"))
	if f := e.TryJobs(t); len(f) != 0 || e.Count(t, `SELECT count(*) FROM email_deliveries WHERE state = 'failed'`) != 2 {
		t.Fatalf("%v", f)
	}
}

func TestWeeklySummaryNeedsSomethingReal(t *testing.T) {
	t.Parallel()
	e := peopletest.New(t)
	maya, noah := e.MemberWithAgent(t, "Maya", "Milo"), e.MemberWithAgent(t, "Noah", "Luna")
	e.Exec(t, `UPDATE profiles SET timezone = 'Asia/Tokyo'`)
	loc, _ := time.LoadLocation("Asia/Tokyo")
	local := e.Clock.Now().In(loc)
	monday := time.Date(local.Year(), local.Month(), local.Day()+int((8-local.Weekday())%7), 8, 0, 0, 0, loc)
	if !monday.After(local) {
		monday = monday.AddDate(0, 0, 7)
	}
	e.Clock.Advance(monday.Sub(e.Clock.Now()))
	e.Discover(t, maya, noah, "dating")
	e.Exec(t, `UPDATE discoveries SET created_at = $1`, e.Clock.Now().Add(-time.Hour))
	e.RunJob(t, "notify.weekly") // Monday 08:00 there
	if n := e.Count(t, `SELECT count(*) FROM notifications`); n != 0 {
		t.Fatal("too early")
	}
	for range 3 {
		e.Clock.Advance(70 * time.Minute)
		e.RunJob(t, "notify.weekly")
	}
	list := testkit.Call[inbox](t, e.Env, maya, "GET", "/v1/notifications", nil, 200).Items
	if len(list) != 1 || list[0].Title != "Milo: your week on Say Hi For Me" || list[0].Body != "In the last seven days, I found 1 person worth your time." {
		t.Fatalf("%+v", list)
	}
	if n := e.Count(t, `SELECT count(*) FROM notifications WHERE profile_id = $1`, noah.ID); n != 0 {
		t.Fatal("an empty week was announced")
	}
}

func email() notify.Email {
	return notify.Email{Key: "notification/1", To: "maya@example.test", Subject: "Café\r\nBcc: eve@example.test",
		Text: "Hello é", HTML: "<p>Hello é</p>", UnsubscribeURL: "https://alter.test/v1/unsubscribe/x"}
}

func TestResend(t *testing.T) {
	t.Parallel()
	status, answer := 200, `{"id":"re_1"}`
	var got map[string]any
	var header http.Header
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		header = r.Header
		json.NewDecoder(r.Body).Decode(&got)
		w.WriteHeader(status)
		io.WriteString(w, answer)
	}))
	defer srv.Close()
	r := &notify.Resend{Key: "k", From: "Say Hi For Me <hello@alter.test>", URL: srv.URL, Client: srv.Client()}
	id, err := r.Send(context.Background(), email())
	h := got["headers"].(map[string]any)
	if err != nil || id != "re_1" || header.Get("Idempotency-Key") != "notification/1" || h["List-Unsubscribe-Post"] != "List-Unsubscribe=One-Click" || h["List-Unsubscribe"] != "<https://alter.test/v1/unsubscribe/x>" {
		t.Fatalf("%v %v %v %v", id, err, header, got)
	}
	var permanent notify.Permanent
	for _, tc := range []struct {
		status           int
		body             string
		ok, permanentErr bool
	}{{429, `{}`, false, false}, {500, `{}`, false, false}, {422, `{}`, false, true},
		{409, `{"name":"concurrent_idempotent_requests"}`, false, false}, {409, `{"name":"invalid_idempotent_request"}`, true, false}} {
		status, answer = tc.status, tc.body
		_, err := r.Send(context.Background(), email())
		if (err == nil) != tc.ok || errors.As(err, &permanent) != tc.permanentErr {
			t.Errorf("%d %s: %v", tc.status, tc.body, err)
		}
		if err != nil && strings.Contains(err.Error(), "maya") {
			t.Error("the error names the recipient")
		}
	}
}

func TestSMTP(t *testing.T) {
	t.Parallel()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	reply := make(chan string, 2)
	data := make(chan string, 2)
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			rcpt := <-reply
			in := bufio.NewReader(c)
			io.WriteString(c, "220 test\r\n")
			for {
				line, err := in.ReadString('\n')
				if err != nil {
					break
				}
				switch cmd := strings.ToUpper(line); {
				case strings.HasPrefix(cmd, "RCPT"):
					io.WriteString(c, rcpt+"\r\n")
				case strings.HasPrefix(cmd, "DATA"):
					io.WriteString(c, "354 go\r\n")
					var b strings.Builder
					for {
						l, err := in.ReadString('\n')
						if err != nil || l == ".\r\n" {
							break
						}
						b.WriteString(l)
					}
					data <- b.String()
					io.WriteString(c, "250 ok\r\n")
				default:
					io.WriteString(c, "250 ok\r\n")
				}
			}
			c.Close()
		}
	}()
	s := &notify.SMTP{Addr: l.Addr().String(), From: "Say Hi For Me <hello@alter.test>"}
	reply <- "250 ok"
	id, err := s.Send(context.Background(), email())
	if err != nil {
		t.Fatal(err)
	}
	m, err := mail.ReadMessage(strings.NewReader(<-data))
	if err != nil {
		t.Fatal(err)
	}
	if m.Header.Get("Bcc") != "" || m.Header.Get("Message-Id") != "<"+id+">" || m.Header.Get("List-Unsubscribe-Post") == "" || !strings.HasPrefix(m.Header.Get("Content-Type"), "multipart/alternative") {
		t.Fatalf("%v", m.Header)
	}
	reply <- "550 no maya@example.test here"
	_, err = s.Send(context.Background(), email())
	var permanent notify.Permanent
	if !errors.As(err, &permanent) || strings.Contains(err.Error(), "maya") {
		t.Fatalf("%v", err)
	}
	reply <- "451 later"
	if _, err = s.Send(context.Background(), email()); err == nil || errors.As(err, &permanent) {
		t.Fatalf("%v", err)
	}
}

func TestInAppOnlyNotifications(t *testing.T) {
	t.Parallel()
	e := peopletest.New(t)
	maya, noah := e.Member(t, "Maya"), e.Member(t, "Noah")
	save(t, e, maya, nil)
	save(t, e, noah, map[string]any{"email_mode": "summary"})
	send(t, e, maya, notice("old-immediate"))
	send(t, e, noah, notice("old-summary"))
	if e.Count(t, `SELECT count(*) FROM email_deliveries WHERE state = 'queued'`) != 2 {
		t.Fatal("expected pending immediate and summary deliveries")
	}

	e.Notify.Config.Email.Disabled = true
	ines := e.Member(t, "Ines")
	send(t, e, ines, notice("new-default"))
	if got := testkit.Call[notify.Preferences](t, e.Env, ines, "GET", "/v1/notifications/preferences", nil, 200); got.EmailEnabled {
		t.Fatal("fallback must be unavailable by default without a provider")
	}
	send(t, e, maya, notice("new-immediate"))
	send(t, e, noah, notice("new-summary"))
	if e.Count(t, `SELECT count(*) FROM email_deliveries`) != 2 || e.Count(t, `SELECT count(*) FROM river_job WHERE kind IN ('notify.email','notify.digest')`) != 2 {
		t.Fatal("in-app notifications created a delivery backlog")
	}
	e.Clock.Advance(26 * time.Hour)
	e.WorkJobs(t)
	if len(e.Mail.Take()) != 0 || e.Count(t, `SELECT count(*) FROM email_deliveries WHERE state = 'suppressed' AND attempts = 0`) != 2 {
		t.Fatal("pending mail must be suppressed without contacting a provider")
	}
	for _, member := range []testkit.Member{maya, noah} {
		if got := testkit.Call[inbox](t, e.Env, member, "GET", "/v1/notifications", nil, 200); got.Unread != 2 || len(got.Items) != 2 {
			t.Fatal("in-app notices must still be delivered")
		}
		if got := testkit.Call[notify.Preferences](t, e.Env, member, "GET", "/v1/notifications/preferences", nil, 200); got.EmailEnabled {
			t.Fatal("must not show email delivery as active")
		}
	}
	if res := e.Do(t, maya, "PUT", "/v1/notifications/preferences", prefs(nil)); res.Status != 422 {
		t.Fatalf("email opt-in returned %d", res.Status)
	}
	save(t, e, maya, map[string]any{"email_enabled": false, "muted_kinds": []string{"discovery"}})
	send(t, e, maya, notice("muted"))
	if e.Count(t, `SELECT count(*) FROM notifications`) != 5 {
		t.Fatal("in-app mute preferences were ignored")
	}
}
