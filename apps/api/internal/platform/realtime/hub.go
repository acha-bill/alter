package realtime

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"sync"
	"time"

	"github.com/coder/websocket"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/time/rate"

	"alter/internal/platform/auth"
	"alter/internal/platform/httpx"
)

// Close codes. The web client reconnects after any of them with a fresh token.
const (
	CloseUnauthorized websocket.StatusCode = 4401 // missing, invalid or expired token
	CloseInactive     websocket.StatusCode = 4403 // suspended or deleted account
	CloseTooMany      websocket.StatusCode = 4429 // too many connections, or a client that stopped reading
)

const (
	maxPerProfile = 10
	queueSize     = 64
)

// Hub holds the WebSockets of this process. Every process listens to PostgreSQL,
// so an event reaches a member whichever process they are connected to.
type Hub struct {
	databaseURL string
	pool        *pgxpool.Pool
	auth        *auth.Service
	log         *slog.Logger
	origin      string
	now         func() time.Time

	authTimeout time.Duration // for the first message
	pingEvery   time.Duration // also how often an account is rechecked

	mu      sync.Mutex
	clients map[uuid.UUID]map[*client]struct{}
	up      bool // the PostgreSQL listener is connected
}

type client struct {
	send  chan []byte
	close func(websocket.StatusCode, string) // safe to call more than once
}

func NewHub(databaseURL, publicURL string, pool *pgxpool.Pool, a *auth.Service, log *slog.Logger, now func() time.Time) *Hub {
	origin := publicURL
	if u, err := url.Parse(publicURL); err == nil {
		origin = u.Host
	}
	return &Hub{databaseURL: databaseURL, pool: pool, auth: a, log: log, origin: origin, now: now,
		authTimeout: 10 * time.Second, pingEvery: 25 * time.Second, clients: map[uuid.UUID]map[*client]struct{}{}}
}

// Run listens until ctx ends. If the listener drops, events may have been missed,
// so every client is disconnected and catches up over REST when it returns.
func (h *Hub) Run(ctx context.Context) {
	delay := time.Second
	for ctx.Err() == nil {
		started := time.Now()
		err := h.listen(ctx)
		h.closeAll(websocket.StatusTryAgainLater, "reconnect")
		if ctx.Err() != nil {
			return
		}
		h.log.Warn("realtime listener stopped, reconnecting", "error", err)
		if time.Since(started) > time.Minute {
			delay = time.Second
		}
		select {
		case <-ctx.Done():
		case <-time.After(delay):
		}
		delay = min(delay*2, 30*time.Second)
	}
}

func (h *Hub) listen(ctx context.Context) error {
	conn, err := pgx.Connect(ctx, h.databaseURL)
	if err != nil {
		return errors.New("could not connect to PostgreSQL")
	}
	defer conn.Close(context.WithoutCancel(ctx))
	if _, err := conn.Exec(ctx, "LISTEN "+channel); err != nil {
		return err
	}
	h.setUp(true)
	defer h.setUp(false)
	// Disconnected sockets normally remove themselves. Sweep any left behind
	// after crashes. World always checks expiry independently of this cleanup.
	sweep := time.NewTicker(time.Minute)
	defer sweep.Stop()
	for {
		select {
		case <-sweep.C:
			cleanup, cancel := context.WithTimeout(ctx, 2*time.Second)
			_, err := h.pool.Exec(cleanup, "DELETE FROM realtime_presence WHERE expires_at <= $1", h.now())
			cancel()
			if err != nil && ctx.Err() == nil {
				h.log.Warn("could not clean up expired realtime presence")
			}
		default:
		}
		// The timeout checks a connection that may have died silently.
		wait, cancel := context.WithTimeout(ctx, time.Minute)
		n, err := conn.WaitForNotification(wait)
		timedOut := wait.Err() != nil && ctx.Err() == nil
		cancel()
		if err != nil {
			if timedOut && !conn.IsClosed() {
				if err := conn.Ping(ctx); err != nil {
					return err
				}
				continue
			}
			return err
		}
		h.deliver([]byte(n.Payload))
	}
}

func (h *Hub) setUp(up bool) {
	h.mu.Lock()
	h.up = up
	h.mu.Unlock()
}

// Listening reports whether events are arriving.
func (h *Hub) Listening() bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.up
}

func (h *Hub) deliver(raw []byte) {
	var e envelope
	if err := json.Unmarshal(raw, &e); err != nil {
		h.log.Error("realtime event could not be read")
		return
	}
	msg := message(e.Type, e.Payload)
	h.mu.Lock()
	defer h.mu.Unlock()
	for c := range h.clients[e.Profile] {
		if e.Type == disconnect {
			c.close(CloseInactive, "account is not active")
			continue
		}
		select {
		case c.send <- msg:
		default:
			// Dropping one event silently would leave a gap. A reconnect fills it.
			c.close(CloseTooMany, "client is too slow")
		}
	}
}

func message(eventType string, payload Payload) []byte {
	raw, _ := json.Marshal(struct {
		Type    string  `json:"type"`
		Payload Payload `json:"payload"`
	}{eventType, payload})
	return raw
}

func (h *Hub) closeAll(code websocket.StatusCode, reason string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, set := range h.clients {
		for c := range set {
			c.close(code, reason)
		}
	}
}

// add refuses a client while the listener is down, because it would look live and
// receive nothing.
func (h *Hub) add(id uuid.UUID, c *client) (websocket.StatusCode, string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if !h.up {
		return websocket.StatusTryAgainLater, "reconnect"
	}
	if len(h.clients[id]) >= maxPerProfile {
		return CloseTooMany, "too many connections"
	}
	if h.clients[id] == nil {
		h.clients[id] = map[*client]struct{}{}
	}
	h.clients[id][c] = struct{}{}
	return 0, ""
}

func (h *Hub) remove(id uuid.UUID, c *client) {
	h.mu.Lock()
	defer h.mu.Unlock()
	delete(h.clients[id], c)
	if len(h.clients[id]) == 0 {
		delete(h.clients, id)
	}
}

type clientMessage struct {
	Type  string `json:"type"`
	Token string `json:"token"`
}

// ServeHTTP upgrades GET /v1/realtime. The first message must be
// {"type":"auth","token":"..."}: a token in the URL would end up in logs.
// Sending auth again with a newer token keeps the connection open past expiry.
func (h *Hub) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	conn, err := websocket.Accept(w, r, &websocket.AcceptOptions{OriginPatterns: []string{h.origin}})
	if err != nil {
		return // Accept has already answered
	}
	defer conn.CloseNow()
	conn.SetReadLimit(16 << 10)

	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()

	first, stop := context.WithTimeout(ctx, h.authTimeout)
	caller, expires, err := h.readAuth(first, conn)
	stop()
	if err != nil {
		closeFor(conn, err)
		return
	}
	httpx.SetCaller(r.Context(), caller.ID.String())

	type closing struct {
		code   websocket.StatusCode
		reason string
	}
	closed := make(chan closing, 1)
	c := &client{send: make(chan []byte, queueSize), close: func(code websocket.StatusCode, reason string) {
		select {
		case closed <- closing{code, reason}:
		default:
		}
	}}
	if code, reason := h.add(caller.ID, c); code != 0 {
		conn.Close(code, reason)
		return
	}
	defer h.remove(caller.ID, c)
	// The account may have been suspended between authentication and add.
	if ok, err := h.auth.Active(ctx, caller.ID); err != nil || !ok {
		conn.Close(CloseInactive, "account is not active")
		return
	}

	renewed := make(chan time.Time)
	readFailed := make(chan error, 1)
	// A client renews about once an hour. Each message reads the database.
	renewals := rate.NewLimiter(rate.Every(10*time.Second), 10)
	go func() {
		for {
			if !renewals.Allow() {
				c.close(CloseTooMany, "too many messages")
				return
			}
			again, until, err := h.readAuth(ctx, conn)
			if err == nil && again.ID != caller.ID {
				err = auth.ErrUnauthenticated
			}
			if err != nil {
				readFailed <- err
				return
			}
			select {
			case renewed <- until:
			case <-ctx.Done():
				return
			}
		}
	}()

	write := func(b []byte) error {
		wctx, cancel := context.WithTimeout(ctx, 10*time.Second)
		defer cancel()
		return conn.Write(wctx, websocket.MessageText, b)
	}
	socket := uuid.New()
	h.touchPresence(ctx, socket, caller.ID, expires)
	defer h.dropPresence(context.WithoutCancel(ctx), socket)
	if write(message(ready, Payload{"profile_id": caller.ID})) != nil {
		return
	}
	expiry := time.NewTimer(expires.Sub(h.now()))
	defer expiry.Stop()
	ping := time.NewTicker(h.pingEvery)
	defer ping.Stop()
	for {
		select {
		case b := <-c.send:
			if write(b) != nil {
				return
			}
		case until := <-renewed:
			expires = until
			expiry.Reset(until.Sub(h.now()))
			h.touchPresence(ctx, socket, caller.ID, expires)
		case <-expiry.C:
			conn.Close(CloseUnauthorized, "token expired")
			return
		case x := <-closed:
			conn.Close(x.code, x.reason)
			return
		case err := <-readFailed:
			closeFor(conn, err)
			return
		case <-ping.C:
			// A suspension written without Disconnect is still caught here.
			if ok, err := h.auth.Active(ctx, caller.ID); err == nil && !ok {
				conn.Close(CloseInactive, "account is not active")
				return
			}
			pctx, cancel := context.WithTimeout(ctx, 10*time.Second)
			err := conn.Ping(pctx)
			cancel()
			if err != nil {
				return
			}
			h.touchPresence(ctx, socket, caller.ID, expires)
		case <-ctx.Done():
			return
		}
	}
}

// Each device holds its own lease, even when two tabs reach different servers.
// A missed write is retried on the next successful ping. A crashed process can
// leave a lease for at most three ping intervals, never past token expiry.
func (h *Hub) touchPresence(ctx context.Context, socket, profile uuid.UUID, expires time.Time) {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	if limit := h.now().Add(3 * h.pingEvery); limit.Before(expires) {
		expires = limit
	}
	_, err := h.pool.Exec(ctx, `INSERT INTO realtime_presence (socket_id, profile_id, expires_at)
		VALUES ($1, $2, $3) ON CONFLICT (socket_id) DO UPDATE SET expires_at = EXCLUDED.expires_at`, socket, profile, expires)
	if err != nil {
		h.log.Warn("could not refresh realtime presence")
	}
}

func (h *Hub) dropPresence(ctx context.Context, socket uuid.UUID) {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	if _, err := h.pool.Exec(ctx, "DELETE FROM realtime_presence WHERE socket_id = $1", socket); err != nil {
		h.log.Warn("could not remove realtime presence")
	}
}

func (h *Hub) readAuth(ctx context.Context, conn *websocket.Conn) (auth.Caller, time.Time, error) {
	_, raw, err := conn.Read(ctx)
	if err != nil {
		return auth.Caller{}, time.Time{}, err
	}
	var m clientMessage
	if json.Unmarshal(raw, &m) != nil || m.Type != "auth" {
		return auth.Caller{}, time.Time{}, auth.ErrUnauthenticated
	}
	return h.auth.Authenticate(ctx, m.Token)
}

func closeFor(conn *websocket.Conn, err error) {
	var e httpx.Error
	switch {
	case errors.Is(err, auth.ErrSuspended), errors.Is(err, auth.ErrDeleted):
		conn.Close(CloseInactive, "account is not active")
	case errors.As(err, &e), errors.Is(err, context.DeadlineExceeded):
		conn.Close(CloseUnauthorized, "sign in again")
	case websocket.CloseStatus(err) != -1:
		conn.CloseNow()
	default:
		conn.Close(websocket.StatusInternalError, "try again")
	}
}
