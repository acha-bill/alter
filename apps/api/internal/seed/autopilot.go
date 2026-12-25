package seed

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"alter/internal/platform/auth"
	"alter/internal/platform/httpx"
)

const (
	thinkFor = 20 * time.Second // before answering an introduction, request, invitation or plan
	typeFor  = 6 * time.Second  // before answering a message
	restFor  = 10 * time.Minute // after a refused action
)

// pilot answers for test members with ordinary requests to the ordinary routes,
// signed in as that member. It has no other way to change anything.
type pilot struct {
	api     http.Handler
	refused map[string]time.Time
}

// Answer does everything that is waiting for a test member.
func (s *Service) Answer(ctx context.Context) error {
	if !s.on() || !s.Config.SeedAutopilot || s.Config.Auth.JWTSecret == "" {
		return nil
	}
	if s.pilot == nil {
		verifier, err := auth.New(context.WithoutCancel(ctx), s.Config.Auth, s.DB, s.Clock)
		if err != nil {
			return err
		}
		mux := httpx.New(httpx.Options{Log: s.Log, Authenticate: verifier.Middleware})
		for _, m := range s.modules {
			m.Routes(mux)
		}
		s.pilot = &pilot{api: mux, refused: map[string]time.Time{}}
	}
	var subjects, decliners []string
	for _, p := range people {
		switch {
		case p.login != "": // a person plays this one
		case p.declines:
			decliners = append(decliners, p.subject())
			fallthrough
		default:
			subjects = append(subjects, p.subject())
		}
	}
	for _, step := range []struct {
		sql  string
		args []any
		do   func(context.Context, task) error
	}{
		// Introductions. Somebody who says no does so after the other person said yes.
		{`SELECT p.auth_subject, p.email, d.id, CASE WHEN p.auth_subject = ANY ($3) THEN 'pass' ELSE 'accept' END
			FROM introductions n JOIN discoveries d ON d.investigation_id = n.investigation_id JOIN profiles p ON p.id = d.profile_id
			WHERE p.synthetic AND p.auth_subject = ANY ($1) AND d.status IN ('new', 'seen', 'saved') AND n.updated_at <= $2
			  AND CASE WHEN n.a_id = p.id THEN n.a_decision ELSE n.b_decision END = 'pending'
			  AND (NOT p.auth_subject = ANY ($3) OR CASE WHEN n.a_id = p.id THEN n.b_decision ELSE n.a_decision END = 'accepted')
			ORDER BY n.updated_at LIMIT 20`, []any{thinkFor, decliners},
			func(ctx context.Context, t task) error {
				return s.request(ctx, t, "POST", "/v1/discoveries/"+t.ID.String()+"/"+t.Note, nil, nil)
			}},
		{`SELECT p.auth_subject, p.email, r.id, r.question FROM disclosure_requests r JOIN profiles p ON p.id = r.owner_id
			WHERE p.synthetic AND p.auth_subject = ANY ($1) AND r.state = 'pending' AND r.created_at <= $2 LIMIT 20`, []any{thinkFor}, s.decide},
		{`SELECT p.auth_subject, p.email, g.group_id, '' FROM group_members g JOIN profiles p ON p.id = g.profile_id
			WHERE p.synthetic AND p.auth_subject = ANY ($1) AND g.state = 'invited' AND g.invited_at <= $2 LIMIT 20`, []any{thinkFor},
			func(ctx context.Context, t task) error {
				return s.request(ctx, t, "POST", "/v1/groups/"+t.ID.String()+"/join", nil, nil)
			}},
		{`SELECT p.auth_subject, p.email, a.id, '' FROM activities a JOIN conversation_members c ON c.conversation_id = a.conversation_id AND c.left_at IS NULL
			JOIN profiles p ON p.id = c.profile_id
			WHERE p.synthetic AND p.auth_subject = ANY ($1) AND a.state = 'proposed' AND a.created_at <= $2 AND a.starts_at > now()
			  AND NOT EXISTS (SELECT 1 FROM activity_responses x WHERE x.activity_id = a.id AND x.profile_id = p.id) LIMIT 20`, []any{thinkFor},
			func(ctx context.Context, t task) error {
				return s.request(ctx, t, "POST", "/v1/activities/"+t.ID.String(), map[string]any{"response": "yes"}, nil)
			}},
		// Messages. In a group one test member answers, not all of them.
		{`SELECT DISTINCT ON (l.id) p.auth_subject, p.email, l.conversation_id, l.id::text
			FROM (SELECT DISTINCT ON (conversation_id) * FROM messages ORDER BY conversation_id, seq DESC) l
			JOIN profiles h ON h.id = l.sender_id AND NOT (h.synthetic AND h.auth_subject = ANY ($1))
			JOIN conversation_members c ON c.conversation_id = l.conversation_id AND c.left_at IS NULL AND c.joined_at <= l.created_at
			JOIN profiles p ON p.id = c.profile_id
			WHERE p.synthetic AND p.auth_subject = ANY ($1) AND l.created_at <= $2 AND l.created_at > $2::timestamptz - interval '1 day'
			ORDER BY l.id, md5(p.id::text || l.id::text) LIMIT 20`, []any{typeFor}, s.reply},
	} {
		wait := step.args[0].(time.Duration)
		args := append([]any{subjects, s.Clock().Add(-wait)}, step.args[1:]...)
		rows, err := s.DB.Query(ctx, step.sql, args...)
		if err != nil {
			return err
		}
		tasks, err := pgx.CollectRows(rows, pgx.RowToStructByPos[task])
		if err != nil {
			return err
		}
		for _, t := range tasks {
			key := t.Subject + "/" + t.ID.String()
			if until, ok := s.pilot.refused[key]; ok && s.Clock().Before(until) {
				continue
			}
			delete(s.pilot.refused, key)
			if err := step.do(ctx, t); err != nil {
				if ctx.Err() != nil {
					return ctx.Err()
				}
				// Blocked, withdrawn or expired in the meantime is normal.
				s.Log.Debug("test member action refused", "error", err)
				s.pilot.refused[key] = s.Clock().Add(restFor)
			}
		}
	}
	return nil
}

// task is one thing waiting for one member.
type task struct {
	Subject, Email string
	ID             uuid.UUID
	Note           string
}

func (s *Service) request(ctx context.Context, t task, method, path string, in, out any) error {
	raw := []byte("{}")
	if in != nil {
		var err error
		if raw, err = json.Marshal(in); err != nil {
			return err
		}
	}
	now := s.Clock()
	token, err := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{
		"sub": t.Subject, "email": t.Email, "role": "authenticated", "aud": s.Config.Auth.Audience, "iss": s.Config.Auth.Issuer,
		"iat": now.Unix(), "exp": now.Add(time.Minute).Unix(),
	}).SignedString([]byte(s.Config.Auth.JWTSecret))
	if err != nil {
		return err
	}
	var body io.Reader = http.NoBody
	if method != http.MethodGet {
		body = bytes.NewReader(raw)
	}
	r := httptest.NewRequestWithContext(ctx, method, path, body)
	r.Header.Set("Authorization", "Bearer "+token)
	r.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	s.pilot.api.ServeHTTP(w, r)
	if w.Code/100 != 2 {
		return fmt.Errorf("status %d", w.Code) // the body may quote somebody
	}
	if out != nil {
		return json.Unmarshal(w.Body.Bytes(), out)
	}
	return nil
}

// decide shares a fact that was asked for. A question without one is answered
// from what this member has already chosen to share, and otherwise declined: a
// test member makes nothing up.
func (s *Service) decide(ctx context.Context, t task) error {
	path := "/v1/disclosure/requests/" + t.ID.String()
	var list struct {
		Items []struct {
			ID   uuid.UUID `json:"id"`
			Kind string    `json:"kind"`
			Fact *string   `json:"fact"`
		} `json:"items"`
	}
	if err := s.request(ctx, t, "GET", "/v1/disclosure/requests", nil, &list); err != nil {
		return err
	}
	for _, r := range list.Items {
		// A test member has no opinion of their own to compare, so none is made up.
		if r.ID == t.ID && r.Kind == "match" {
			return s.request(ctx, t, "POST", path, map[string]any{"decision": "deny"}, nil)
		}
		if r.ID == t.ID && r.Fact != nil {
			return s.request(ctx, t, "POST", path, map[string]any{"decision": "approve"}, nil)
		}
	}
	var known struct {
		Items []struct {
			Body       string `json:"body"`
			Visibility string `json:"visibility"`
		} `json:"items"`
	}
	if err := s.request(ctx, t, "GET", "/v1/memories", nil, &known); err != nil {
		return err
	}
	asked := roots(t.Note)
	for _, m := range known.Items {
		if m.Visibility != "shareable" {
			continue
		}
		for _, w := range roots(m.Body) {
			if slices.Contains(asked, w) {
				return s.request(ctx, t, "POST", path, map[string]any{"decision": "approve", "answer": m.Body}, nil)
			}
		}
	}
	return s.request(ctx, t, "POST", path, map[string]any{"decision": "deny"}, nil)
}

var common = []string{"about", "could", "would", "there", "their", "right", "really", "like", "likes", "most", "with", "that", "this", "does", "have", "from", "what", "when", "where"}

// roots are the first letters of the telling words, so "tennis" meets "Tennis?".
func roots(text string) (out []string) {
	for _, w := range strings.FieldsFunc(strings.ToLower(text), func(r rune) bool { return !unicode.IsLetter(r) }) {
		if r := []rune(w); len(r) >= 4 && !slices.Contains(common, w) {
			out = append(out, string(r[:min(len(r), 5)]))
		}
	}
	return out
}

func (s *Service) reply(ctx context.Context, t task) error {
	path := "/v1/conversations/" + t.ID.String() + "/messages"
	var page struct {
		Items []struct {
			ID   uuid.UUID `json:"id"`
			Body string    `json:"body"`
		} `json:"items"`
	}
	if err := s.request(ctx, t, "GET", path+"?limit=5", nil, &page); err != nil {
		return err
	}
	if len(page.Items) == 0 || page.Items[len(page.Items)-1].ID.String() != t.Note {
		return nil // something newer arrived: the next round answers that
	}
	last := page.Items[len(page.Items)-1]
	return s.request(ctx, t, "POST", path, map[string]any{"client_id": stable("reply", t.Note), "body": answerTo(last.Body, int(last.ID[0]))}, nil)
}

var lines = []struct {
	words   []string
	answers []string
}{
	{[]string{"thank", "thanks", "cheers"}, []string{"Anytime!", "Happy to. Talk soon."}},
	{[]string{"bye", "goodnight", "later"}, []string{"Talk soon!", "Have a good one."}},
	{[]string{"where", "place", "location", "address", "meet"}, []string{"Somewhere public and easy to reach works for me. Do you have a spot in mind?", "I'm flexible. A café near transit is usually easiest."}},
	{[]string{"when", "time", "day", "weekend", "saturday", "sunday", "tomorrow", "week", "free", "available"}, []string{"That could work. Want to propose a time here so we both get a reminder?", "I'm usually flexible with a day's notice. What suits you?"}},
	{[]string{"hi", "hello", "hey", "salut", "hola"}, []string{"Hi! Good to meet you. How's your week going?", "Hey, nice to meet you! What made you say yes to the introduction?"}},
}

// answerTo picks a short, ordinary reply. It claims nothing about the member.
func answerTo(text string, n int) string {
	words := strings.FieldsFunc(strings.ToLower(text), func(r rune) bool { return !unicode.IsLetter(r) })
	for _, l := range lines {
		if slices.ContainsFunc(words, func(w string) bool { return slices.Contains(l.words, w) }) {
			return l.answers[n%len(l.answers)]
		}
	}
	if strings.Contains(text, "?") {
		return []string{"Good question. Let me think about it. What about you?", "I'm open to it. What would you prefer?"}[n%2]
	}
	return []string{"Sounds good to me!", "Nice, tell me more.", "I like that. What would be a good first step?"}[n%3]
}
