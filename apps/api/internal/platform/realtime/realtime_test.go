package realtime_test

import (
	"context"
	"errors"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/golang-jwt/jwt/v5"
	"github.com/jackc/pgx/v5"

	"alter/internal/platform/db"
	"alter/internal/platform/realtime"
	"alter/internal/platform/testkit"
)

func publish(t *testing.T, e *testkit.Env, m testkit.Member, n int) {
	t.Helper()
	if err := e.Deps.Realtime.Publish(context.Background(), e.Deps.DB, m.ID, realtime.MessageCreated, realtime.Payload{"seq": n}); err != nil {
		t.Fatal(err)
	}
}

func closeCode(t *testing.T, s *testkit.Socket) websocket.StatusCode {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	for {
		if _, _, err := s.Read(ctx); err != nil {
			return websocket.CloseStatus(err)
		}
	}
}

func TestDelivery(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	ctx := context.Background()
	maya, noah := e.Member(t, "Maya"), e.Member(t, "Noah")
	phone, laptop, stranger := e.Connect(t, maya), e.Connect(t, maya), e.Connect(t, noah)

	// A rolled back transaction says nothing.
	undo := errors.New("undo")
	if err := db.Tx(ctx, e.Deps.DB, func(tx pgx.Tx) error {
		if err := e.Deps.Realtime.Publish(ctx, tx, maya.ID, realtime.MessageCreated, realtime.Payload{"seq": 0}); err != nil {
			t.Error(err)
		}
		return undo
	}); !errors.Is(err, undo) {
		t.Fatal(err)
	}
	publish(t, e, maya, 1)
	publish(t, e, noah, 2)
	for name, tc := range map[string]struct {
		socket *testkit.Socket
		want   float64
	}{"phone": {phone, 1}, "laptop": {laptop, 1}, "other member": {stranger, 2}} {
		if ev := tc.socket.Next(t); ev.Type != realtime.MessageCreated || ev.Payload["seq"] != tc.want {
			t.Errorf("%s got %+v, want seq %v", name, ev, tc.want)
		}
	}
}

func TestPublishRefusesWhatClientsCannotUse(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	m := e.Member(t, "Maya")
	ctx := context.Background()
	if err := e.Deps.Realtime.Publish(ctx, e.Deps.DB, m.ID, "typo", nil); err == nil {
		t.Error("an unknown event type was accepted")
	}
	big := realtime.Payload{"x": strings.Repeat("a", 8000)}
	if err := e.Deps.Realtime.Publish(ctx, e.Deps.DB, m.ID, realtime.WorldEvent, big); err == nil {
		t.Error("an oversized payload was accepted")
	}
	// The largest accepted payload really fits through NOTIFY.
	fits := realtime.Payload{"x": strings.Repeat("a", 7999-len(`{"to":"`)-36-len(`","type":"world.event","payload":{"x":""}}`))}
	if err := e.Deps.Realtime.Publish(ctx, e.Deps.DB, m.ID, realtime.WorldEvent, fits); err != nil {
		t.Error(err)
	}
}

func TestConnectionEnds(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	ctx := context.Background()

	t.Run("suspended", func(t *testing.T) {
		m := e.Member(t, "Maya")
		s := e.Connect(t, m)
		if err := db.Tx(ctx, e.Deps.DB, func(tx pgx.Tx) error {
			if _, err := tx.Exec(ctx, `UPDATE profiles SET suspended_at = now() WHERE id = $1`, m.ID); err != nil {
				return err
			}
			return e.Deps.Realtime.Disconnect(ctx, tx, m.ID)
		}); err != nil {
			t.Fatal(err)
		}
		if c := closeCode(t, s); c != realtime.CloseInactive {
			t.Fatalf("close code %d", c)
		}
	})
	t.Run("token expires", func(t *testing.T) {
		m := e.Member(t, "Noah")
		m.Token = e.Token(m.Subject, m.Email, func(c jwt.MapClaims) { c["exp"] = e.Clock.Now().Add(2 * time.Second).Unix() })
		if c := closeCode(t, e.Connect(t, m)); c != realtime.CloseUnauthorized {
			t.Fatalf("close code %d", c)
		}
	})
	t.Run("a newer token keeps it open", func(t *testing.T) {
		m := e.Member(t, "Ines")
		fresh := m.Token
		m.Token = e.Token(m.Subject, m.Email, func(c jwt.MapClaims) { c["exp"] = e.Clock.Now().Add(2 * time.Second).Unix() })
		s := e.Connect(t, m)
		s.Send(t, map[string]string{"type": "auth", "token": fresh})
		time.Sleep(2500 * time.Millisecond)
		publish(t, e, m, 7)
		if ev := s.Next(t); ev.Payload["seq"] != float64(7) {
			t.Fatalf("got %+v", ev)
		}
	})
	t.Run("another member's token", func(t *testing.T) {
		m, other := e.Member(t, "Omar"), e.Member(t, "Lea")
		s := e.Connect(t, m)
		s.Send(t, map[string]string{"type": "auth", "token": other.Token})
		if c := closeCode(t, s); c != realtime.CloseUnauthorized {
			t.Fatalf("close code %d", c)
		}
	})
	t.Run("bad first message", func(t *testing.T) {
		conn, _, err := websocket.Dial(ctx, e.Serve(t).URL+"/v1/realtime?token="+e.Member(t, "Ada").Token, nil)
		if err != nil {
			t.Fatal(err)
		}
		s := &testkit.Socket{Conn: conn}
		s.Send(t, map[string]string{"type": "hello"})
		if c := closeCode(t, s); c != realtime.CloseUnauthorized {
			t.Fatalf("close code %d", c)
		}
	})
	t.Run("another website", func(t *testing.T) {
		_, res, err := websocket.Dial(ctx, e.Serve(t).URL+"/v1/realtime", &websocket.DialOptions{HTTPHeader: map[string][]string{"Origin": {"https://evil.example"}}})
		if err == nil || res.StatusCode != 403 {
			t.Fatalf("a foreign origin connected: %v", err)
		}
	})
}

// Events sent while the listener is down are lost, so clients must reconnect.
func TestListenerRecovers(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	m := e.Member(t, "Maya")
	s := e.Connect(t, m)
	e.Exec(t, `SELECT pg_terminate_backend(pid) FROM pg_stat_activity
		WHERE datname = current_database() AND query LIKE 'LISTEN alter_realtime%'`)
	if c := closeCode(t, s); c != websocket.StatusTryAgainLater {
		t.Fatalf("close code %d", c)
	}
	time.Sleep(1500 * time.Millisecond) // the first retry comes after one second
	again := e.Connect(t, m)
	publish(t, e, m, 1)
	if ev := again.Next(t); ev.Payload["seq"] != float64(1) {
		t.Fatalf("got %+v", ev)
	}
}

// Every auth message reads the database, so one connection may not repeat it freely.
func TestAuthMessagesAreLimited(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	m := e.Member(t, "Maya")
	s := e.Connect(t, m)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	go func() {
		for range 50 {
			if s.Write(ctx, websocket.MessageText, []byte(`{"type":"auth","token":"`+m.Token+`"}`)) != nil {
				return
			}
		}
	}()
	if _, _, err := s.Read(ctx); websocket.CloseStatus(err) != realtime.CloseTooMany {
		t.Fatalf("50 auth messages were served: %v", err)
	}
}

func TestPresenceAcrossHubs(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	m := e.MemberWithAgent(t, "Ana", "Pip")
	fresh := m.Token
	short := e.Clock.Now().Add(20 * time.Second).Truncate(time.Second)
	m.Token = e.Token(m.Subject, m.Email, func(c jwt.MapClaims) { c["exp"] = short.Unix() })
	phone := e.Connect(t, m)

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	check := func(sockets, renewed int) {
		t.Helper()
		for deadline := time.Now().Add(2 * time.Second); ; time.Sleep(5 * time.Millisecond) {
			var n, long int
			if err := e.Deps.DB.QueryRow(ctx, `SELECT count(*), count(*) FILTER (WHERE expires_at > $2)
				FROM realtime_presence WHERE profile_id = $1`, m.ID, short).Scan(&n, &long); err != nil {
				t.Fatal(err)
			}
			if n == sockets && long == renewed {
				return
			}
			if time.Now().After(deadline) {
				t.Fatalf("got %d sockets, %d renewed, want %d and %d", n, long, sockets, renewed)
			}
		}
	}
	check(1, 0)

	// Another process may serve this member's second device.
	hub := realtime.NewHub(e.Deps.Config.DatabaseURL, e.Deps.Config.PublicURL, e.Deps.DB, e.Auth, e.Deps.Log, e.Clock.Now)
	done := make(chan struct{})
	go func() { hub.Run(ctx); close(done) }()
	defer func() { cancel(); <-done }()
	for !hub.Listening() {
		if ctx.Err() != nil {
			t.Fatal(ctx.Err())
		}
		time.Sleep(5 * time.Millisecond)
	}
	server := httptest.NewServer(hub)
	defer server.Close()
	conn, _, err := websocket.Dial(ctx, server.URL, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.CloseNow()
	laptop := &testkit.Socket{Conn: conn}
	laptop.Send(t, map[string]string{"type": "auth", "token": m.Token})
	if ev := laptop.Next(t); ev.Type != "ready" {
		t.Fatal("second hub did not become ready")
	}
	check(2, 0)
	phone.Send(t, map[string]string{"type": "auth", "token": fresh})
	check(2, 1)
	laptop.CloseNow()
	check(1, 1)
	phone.CloseNow()
	check(0, 0)
}
