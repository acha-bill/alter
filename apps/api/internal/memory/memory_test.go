package memory_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math/rand/v2"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"alter/internal/match"
	"alter/internal/memory"
	"alter/internal/platform/db"
	"alter/internal/platform/testkit"
	"alter/internal/profile"
)

var ctx = context.Background()

type world struct {
	*testkit.Env
	mem        *memory.Service
	maya, noah testkit.Member
	inv        uuid.UUID // a sports investigation between them
}

func setup(t *testing.T) *world {
	t.Helper()
	e := testkit.New(t)
	w := &world{Env: e, mem: memory.New(e.Deps, profile.New(e.Deps))}
	e.Use(w.mem)
	w.maya, w.noah = e.MemberWithAgent(t, "Maya", "Pip"), e.MemberWithAgent(t, "Noah", "Bo")
	w.inv = w.investigate(t, w.noah, w.maya, "sports")
	return w
}

func (w *world) investigate(t *testing.T, seeker, candidate testkit.Member, category string) uuid.UUID {
	t.Helper()
	return scalar[uuid.UUID](t, w, `INSERT INTO investigations (category, seeker_id, candidate_id, pair_key)
		VALUES ($1, $2, $3, gen_random_uuid()::text) RETURNING id`, category, seeker.ID, candidate.ID)
}

func scalar[T any](t *testing.T, w *world, sql string, args ...any) T {
	t.Helper()
	var v T
	if err := w.Deps.DB.QueryRow(ctx, sql, args...).Scan(&v); err != nil {
		t.Fatal(err)
	}
	return v
}

func (w *world) add(t *testing.T, category, body, visibility string) memory.Memory {
	t.Helper()
	return testkit.Call[memory.Memory](t, w.Env, w.maya, "POST", "/v1/memories",
		map[string]string{"category": category, "body": body, "visibility": visibility}, 201)
}

func (w *world) cleared(t *testing.T) memory.Facts {
	t.Helper()
	f, err := w.mem.Cleared(ctx, w.Deps.DB, w.maya.ID, w.noah.ID, w.inv, "sports")
	if err != nil {
		t.Fatal(err)
	}
	return f
}

func (w *world) ask(t *testing.T, id *uuid.UUID, question string) (uuid.UUID, error) {
	t.Helper()
	var out uuid.UUID
	err := db.Tx(ctx, w.Deps.DB, func(tx pgx.Tx) (err error) {
		out, err = w.mem.Ask(ctx, tx, memory.Question{Owner: w.maya.ID, Recipient: w.noah.ID, Investigation: w.inv,
			Category: "sports", Memory: id, Question: question, Purpose: "To see if you could play tennis together"})
		return err
	})
	return out, err
}

func (w *world) mustAsk(t *testing.T, id uuid.UUID) uuid.UUID {
	t.Helper()
	req, err := w.ask(t, &id, "May I share this?")
	if err != nil {
		t.Fatal(err)
	}
	return req
}

func (w *world) decide(t *testing.T, m testkit.Member, req uuid.UUID, body string) testkit.Response {
	t.Helper()
	return w.Do(t, m, "POST", "/v1/disclosure/requests/"+req.String(), body)
}

func bodies(in []memory.Fact) string {
	var out []string
	for _, f := range in {
		out = append(out, f.Body)
	}
	return strings.Join(out, "|")
}

// where says which list a single fact landed in.
func where(f memory.Facts) string {
	switch {
	case len(f.Shareable) == 1 && len(f.Matching)+len(f.AskFirst)+f.Withheld == 0:
		return "shareable"
	case len(f.Matching) == 1 && len(f.Shareable)+len(f.AskFirst)+f.Withheld == 0:
		return "matching"
	case len(f.AskFirst) == 1 && len(f.Shareable)+len(f.Matching)+f.Withheld == 0:
		return "ask"
	case f.Withheld == 1 && len(f.Shareable)+len(f.Matching)+len(f.AskFirst) == 0:
		return "withheld"
	case f.Withheld+len(f.Shareable)+len(f.Matching)+len(f.AskFirst) == 0:
		return "empty"
	}
	return fmt.Sprintf("%+v", f)
}

// Every visibility × override × override category × recipient × ask state.
func TestDisclosureMatrix(t *testing.T) {
	t.Parallel()
	w := setup(t)
	lena := w.MemberWithAgent(t, "Lena", "Oz")
	other := w.investigate(t, lena, w.maya, "sports")
	id := w.add(t, "interests", "Likes chess", "private").ID
	levels := []string{"private", "matching", "ask", "shareable", "restricted"}
	states := []string{"", "pending", "approved", "denied", "revoked", "expired", "approved but run out"}

	for _, base := range levels {
		for _, override := range append([]string{""}, levels...) {
			for _, overrideFor := range []string{"sports", "friendship"} { // only the first is being pursued
				for _, state := range states {
					w.Exec(t, `UPDATE memories SET visibility = $1::visibility`, base)
					w.Exec(t, `DELETE FROM disclosure_overrides`)
					w.Exec(t, `DELETE FROM disclosure_requests`)
					if override != "" {
						w.Exec(t, `INSERT INTO disclosure_overrides VALUES ($1, $2, 'interests', $3)`, w.maya.ID, overrideFor, override)
					}
					if state != "" {
						stored, life := state, time.Hour
						if state == "approved but run out" {
							stored, life = "approved", -time.Second
						}
						w.Exec(t, `INSERT INTO disclosure_requests (owner_id, recipient_id, investigation_id, memory_id, question, purpose, state, expires_at)
							VALUES ($1, $2, $3, $4, 'q', 'p', $5, $6)`, w.maya.ID, w.noah.ID, w.inv, id, stored, w.Clock.Now().Add(life))
					}

					// The rule, written out independently of the implementation.
					level := base
					if override != "" && overrideFor == "sports" && base != "restricted" {
						level = override
					}
					expect := func(asked string) string {
						switch level {
						case "shareable", "matching":
							return level
						case "ask":
							switch asked {
							case "", "pending":
								return "ask"
							case "approved":
								return "shareable"
							}
						}
						return "withheld"
					}
					name := fmt.Sprintf("%s, override %q for %s, request %q", base, override, overrideFor, state)
					if got := where(w.cleared(t)); got != expect(state) {
						t.Errorf("%s: %s, want %s", name, got, expect(state))
					}
					// A decision about one person means nothing for another.
					f, err := w.mem.Cleared(ctx, w.Deps.DB, w.maya.ID, lena.ID, other, "sports")
					if err != nil || where(f) != expect("") {
						t.Errorf("%s, other recipient: %s %v, want %s", name, where(f), err, expect(""))
					}
				}
			}
		}
	}
}

func TestClearedIsEmptyWhenTheyMayNotTalk(t *testing.T) {
	t.Parallel()
	w := setup(t)
	w.add(t, "interests", "Likes chess", "shareable")
	for name, sql := range map[string][2]string{
		"owner paused":        {`UPDATE agents SET paused_at = now() WHERE profile_id = $1 AND $2::uuid IS NOT NULL`, `UPDATE agents SET paused_at = NULL`},
		"recipient paused":    {`UPDATE agents SET paused_at = now() WHERE profile_id = $2 AND $1::uuid IS NOT NULL`, `UPDATE agents SET paused_at = NULL`},
		"owner suspended":     {`UPDATE profiles SET suspended_at = now() WHERE id = $1 AND $2::uuid IS NOT NULL`, `UPDATE profiles SET suspended_at = NULL`},
		"recipient suspended": {`UPDATE profiles SET suspended_at = now() WHERE id = $2 AND $1::uuid IS NOT NULL`, `UPDATE profiles SET suspended_at = NULL`},
		"owner deleted":       {`UPDATE profiles SET deleted_at = now() WHERE id = $1 AND $2::uuid IS NOT NULL`, `UPDATE profiles SET deleted_at = NULL`},
		"recipient deleted":   {`UPDATE profiles SET deleted_at = now() WHERE id = $2 AND $1::uuid IS NOT NULL`, `UPDATE profiles SET deleted_at = NULL`},
		"owner blocked":       {`INSERT INTO blocks VALUES ($1, $2)`, `DELETE FROM blocks`},
		"recipient blocked":   {`INSERT INTO blocks VALUES ($2, $1)`, `DELETE FROM blocks`},
		"closed":              {`UPDATE investigations SET state = 'closed' WHERE $1::uuid <> $2::uuid`, `UPDATE investigations SET state = 'open'`},
		"rejected":            {`UPDATE investigations SET state = 'rejected' WHERE $1::uuid <> $2::uuid`, `UPDATE investigations SET state = 'open'`},
	} {
		w.Exec(t, sql[0], w.maya.ID, w.noah.ID)
		if got := where(w.cleared(t)); got != "empty" {
			t.Errorf("%s: %s", name, got)
		}
		w.Exec(t, sql[1])
		if got := where(w.cleared(t)); got != "shareable" {
			t.Fatalf("after %s: %s", name, got)
		}
	}

	if _, err := w.mem.Cleared(ctx, w.Deps.DB, w.maya.ID, w.noah.ID, w.inv, "friendship"); !errors.Is(err, memory.ErrWrongInvestigation) {
		t.Error("another category was accepted:", err)
	}
	lena := w.MemberWithAgent(t, "Lena", "Oz")
	if _, err := w.mem.Cleared(ctx, w.Deps.DB, w.maya.ID, lena.ID, w.inv, "sports"); !errors.Is(err, memory.ErrWrongInvestigation) {
		t.Error("another person was accepted:", err)
	}

	// Dating needs both people's own choice, whatever else they agreed to.
	dating := w.investigate(t, w.noah, w.maya, "dating")
	for _, both := range []bool{false, true} {
		w.Exec(t, `INSERT INTO intentions (profile_id,category,objective,status) VALUES ($1,'dating','x','active')`, map[bool]uuid.UUID{false: w.maya.ID, true: w.noah.ID}[both])
		f, err := w.mem.Cleared(ctx, w.Deps.DB, w.maya.ID, w.noah.ID, dating, "dating")
		if want := map[bool]string{false: "empty", true: "shareable"}[both]; err != nil || where(f) != want {
			t.Errorf("dating, both have dating intentions %v: %s %v", both, where(f), err)
		}
	}
}

func TestSensitiveDetailsNeverLeave(t *testing.T) {
	t.Parallel()
	w := setup(t)
	w.add(t, "identity", "I live at 12 Elm Street", "shareable")
	w.add(t, "identity", "Lives in Mississauga", "shareable")
	f := w.cleared(t)
	if bodies(f.Shareable) != "Lives in Mississauga" || f.Withheld != 1 {
		t.Fatalf("%+v", f)
	}
	p := testkit.Call[map[string][]string](t, w.Env, w.maya, "GET", "/v1/disclosure/preview?category=sports", nil, 200)
	if len(p["never"]) != 1 || len(p["shared"]) != 1 {
		t.Fatalf("%v", p)
	}
}

// Whatever a member stores and overrides, text at Private or Restricted is never
// in what Cleared returns, nor in anything another member can fetch.
func TestHiddenTextNeverAppears(t *testing.T) {
	t.Parallel()
	w := setup(t)
	levels := []string{"private", "matching", "ask", "shareable", "restricted"}
	categories := []string{"identity", "background", "interests", "preferences", "boundaries"}
	rng := rand.New(rand.NewPCG(1, 2))
	for round := range 40 {
		w.Exec(t, `DELETE FROM memories`)
		w.Exec(t, `DELETE FROM disclosure_overrides`)
		overrides := map[string]string{}
		for _, c := range categories {
			if rng.IntN(3) == 0 {
				overrides[c] = levels[rng.IntN(len(levels))]
				w.Exec(t, `INSERT INTO disclosure_overrides VALUES ($1, 'sports', $2, $3)`, w.maya.ID, c, overrides[c])
			}
		}
		hidden, unquotable := []string{}, []string{}
		for i := range 12 {
			c, v := categories[rng.IntN(len(categories))], levels[rng.IntN(len(levels))]
			body := fmt.Sprintf("secret-%d-%d", round, i)
			w.Exec(t, `INSERT INTO memories (profile_id, category, key, body, visibility, source) VALUES ($1, $2, $3, $3, $4, 'chat')`, w.maya.ID, c, body, v)
			if o := overrides[c]; o != "" && v != "restricted" {
				v = o
			}
			switch v {
			case "private", "restricted":
				hidden = append(hidden, body)
			case "matching", "ask":
				unquotable = append(unquotable, body)
			}
		}
		f := w.cleared(t)
		all, _ := json.Marshal(f)
		shareable, _ := json.Marshal(f.Shareable)
		for _, h := range hidden {
			if strings.Contains(string(all), h+`"`) {
				t.Fatalf("round %d: %s appeared in %s", round, h, all)
			}
		}
		for _, u := range unquotable {
			if strings.Contains(string(shareable), u+`"`) {
				t.Fatalf("round %d: %s is shareable", round, u)
			}
		}
		for _, path := range []string{"/v1/memories", "/v1/disclosure", "/v1/disclosure/requests", "/v1/disclosure/preview?category=sports"} {
			if res := w.Do(t, w.noah, "GET", path, nil); res.Status != 200 || strings.Contains(string(res.Body), "secret-") {
				t.Fatalf("%s as another member: %d %s", path, res.Status, res.Body)
			}
		}
	}
}

func TestAnotherMemberGets404(t *testing.T) {
	t.Parallel()
	w := setup(t)
	m := w.add(t, "interests", "Likes chess", "ask")
	req := w.mustAsk(t, m.ID)
	for _, id := range []string{m.ID.String(), uuid.NewString(), "nonsense"} {
		for _, c := range [][2]string{{"PATCH", `{"visibility":"shareable"}`}, {"DELETE", ""}} {
			if res := w.Do(t, w.noah, c[0], "/v1/memories/"+id, c[1]); res.Status != 404 {
				t.Errorf("%s %s: %d", c[0], id, res.Status)
			}
		}
	}
	// The recipient of a request learns nothing about it either.
	for _, decision := range []string{"approve", "deny", "revoke"} {
		if res := w.decide(t, w.noah, req, `{"decision":"`+decision+`"}`); res.Status != 404 {
			t.Errorf("%s: %d", decision, res.Status)
		}
	}
	if got := scalar[string](t, w, `SELECT visibility::text || state FROM memories, disclosure_requests`); got != "askpending" {
		t.Fatal(got)
	}
}

func TestMemoryLifecycle(t *testing.T) {
	t.Parallel()
	w := setup(t)
	m := testkit.Call[memory.Memory](t, w.Env, w.maya, "POST", "/v1/memories", `{"category":"availability","body":" Free on Saturday mornings "}`, 201)
	if m.Visibility != "matching" || m.Body != "Free on Saturday mornings" || m.Certainty != "confirmed" || m.NeedsReview ||
		!strings.HasPrefix(m.SourceText, "You added this on ") {
		t.Fatalf("%+v", m)
	}
	again := testkit.Call[memory.Memory](t, w.Env, w.maya, "POST", "/v1/memories", `{"category":"availability","body":"free on saturday  mornings"}`, 201)
	if again.ID != m.ID {
		t.Fatal("a repeated memory was stored twice")
	}
	path := "/v1/memories/" + m.ID.String()

	w.Clock.Advance(91 * 24 * time.Hour)
	list := func() memory.Memory {
		return testkit.Call[struct{ Items []memory.Memory }](t, w.Env, testkit.Member{Token: w.Token(w.maya.Subject, w.maya.Email, nil)}, "GET", "/v1/memories", nil, 200).Items[0]
	}
	w.maya.Token = w.Token(w.maya.Subject, w.maya.Email, nil)
	if !list().NeedsReview {
		t.Fatal("availability should need a review after 90 days")
	}
	if f := w.cleared(t); f.Matching[0].Certainty != "inferred" {
		t.Fatal("an outdated fact is still presented as confirmed")
	}
	if got := testkit.Call[memory.Memory](t, w.Env, w.maya, "PATCH", path, `{"confirm":true}`, 200); got.NeedsReview {
		t.Fatal("confirming did not renew it")
	}
	got := testkit.Call[memory.Memory](t, w.Env, w.maya, "PATCH", path, `{"body":"Free on Sundays","visibility":"shareable"}`, 200)
	if got.Body != "Free on Sundays" || got.Visibility != "shareable" || bodies(w.cleared(t).Shareable) != "Free on Sundays" {
		t.Fatalf("%+v", got)
	}
	for _, bad := range []string{`{}`, `{"body":" "}`, `{"visibility":"public"}`, `{"body":"` + strings.Repeat("a", 501) + `"}`} {
		if res := w.Do(t, w.maya, "PATCH", path, bad); res.Status != 422 {
			t.Errorf("%.40s: %d", bad, res.Status)
		}
	}
	if res := w.Do(t, w.maya, "DELETE", path, nil); res.Status != 204 {
		t.Fatal(res.Status)
	}
	if res := w.Do(t, w.maya, "DELETE", path, nil); res.Status != 404 {
		t.Fatal(res.Status)
	}
	if got := where(w.cleared(t)); got != "empty" {
		t.Fatal("a deleted memory is still used in an open investigation:", got)
	}
}

func TestRemember(t *testing.T) {
	t.Parallel()
	w := setup(t)
	keep := func(f memory.NewFact) memory.Memory {
		t.Helper()
		var id uuid.UUID
		if err := db.Tx(ctx, w.Deps.DB, func(tx pgx.Tx) (err error) {
			id, err = w.mem.Remember(ctx, tx, w.maya.ID, f)
			return err
		}); err != nil {
			t.Fatal(err)
		}
		for _, m := range testkit.Call[struct{ Items []memory.Memory }](t, w.Env, w.maya, "GET", "/v1/memories", nil, 200).Items {
			if m.ID == id {
				return m
			}
		}
		t.Fatal("not found")
		return memory.Memory{}
	}
	guess := memory.NewFact{Category: "interests", Key: "interest.tennis", Body: "May like tennis", Certainty: memory.Inferred, Source: memory.FromChat}
	m := keep(guess)
	if m.Certainty != "inferred" || !strings.HasPrefix(m.SourceText, "Your agent worked this out from your chat on ") {
		t.Fatalf("%+v", m)
	}
	path := "/v1/memories/" + m.ID.String()
	testkit.Call[memory.Memory](t, w.Env, w.maya, "PATCH", path, `{"body":"Loves tennis","visibility":"private"}`, 200)
	if m = keep(guess); m.Body != "Loves tennis" || m.Certainty != "confirmed" {
		t.Fatal("a guess replaced a correction:", m)
	}
	said := guess
	said.Body, said.Certainty, said.Visibility = "Plays tennis weekly", "", memory.Shareable
	if m = keep(said); m.Body != "Plays tennis weekly" || m.Visibility != "private" {
		t.Fatal("new words changed the chosen privacy:", m)
	}
	c := keep(memory.NewFact{Category: "background", Body: "I am a practising muslim", Visibility: memory.Shareable, Source: memory.FromChat})
	if c.Visibility != "ask" {
		t.Fatal("a sensitive fact became shareable without the member's choice:", c)
	}

	// Many at once end as one row.
	var wg sync.WaitGroup
	for i := range 8 {
		wg.Go(func() {
			err := db.Tx(ctx, w.Deps.DB, func(tx pgx.Tx) error {
				_, err := w.mem.Remember(ctx, tx, w.maya.ID, memory.NewFact{Category: "interests", Key: "interest.go",
					Body: fmt.Sprint("Version ", i), Source: memory.FromChat})
				return err
			})
			if err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	if n := scalar[int](t, w, `SELECT count(*) FROM memories WHERE key = 'interest.go'`); n != 1 {
		t.Fatal(n)
	}
}

func TestDisclosureOverrides(t *testing.T) {
	t.Parallel()
	w := setup(t)
	w.add(t, "interests", "Likes chess", "shareable")
	w.add(t, "background", "Is a nurse", "private")
	save := func(body string) testkit.Response { return w.Do(t, w.maya, "PUT", "/v1/disclosure", body) }
	res := save(`{"overrides":[{"intention_category":"sports","memory_category":"interests","visibility":"private"},
		{"intention_category":"professional_networking","memory_category":"background","visibility":"shareable"}]}`)
	if res.Status != 200 {
		t.Fatalf("%d %s", res.Status, res.Body)
	}
	if f := w.cleared(t); f.Withheld != 2 {
		t.Fatalf("%+v", f)
	}
	p := testkit.Call[map[string][]string](t, w.Env, w.maya, "GET", "/v1/disclosure/preview?category=professional_networking", nil, 200)
	if fmt.Sprint(p["shared"]) != "[Is a nurse Likes chess]" {
		t.Fatalf("%v", p)
	}
	for _, bad := range []string{
		`{"overrides":[{"intention_category":"x","memory_category":"interests","visibility":"private"}]}`,
		`{"overrides":[{"intention_category":"sports","memory_category":"x","visibility":"private"}]}`,
		`{"overrides":[{"intention_category":"sports","memory_category":"interests","visibility":"x"}]}`,
		`{"overrides":[{"intention_category":"sports","memory_category":"interests","visibility":"ask"},{"intention_category":"sports","memory_category":"interests","visibility":"private"}]}`,
	} {
		if res := save(bad); res.Status != 422 {
			t.Errorf("%s: %d", bad, res.Status)
		}
	}
	// Two different saves at once leave one of them, never a mix or an error.
	var wg sync.WaitGroup
	for i := range 6 {
		wg.Go(func() {
			v := []string{"ask", "matching"}[i%2]
			if res := save(fmt.Sprintf(`{"overrides":[{"intention_category":"sports","memory_category":"interests","visibility":%q},
				{"intention_category":"sports","memory_category":"background","visibility":%q}]}`, v, v)); res.Status != 200 {
				t.Errorf("%d %s", res.Status, res.Body)
			}
		})
	}
	wg.Wait()
	if n := scalar[int](t, w, `SELECT count(DISTINCT visibility) * 10 + count(*) FROM disclosure_overrides`); n != 12 {
		t.Fatal(n)
	}
	testkit.Call[any](t, w.Env, w.maya, "PUT", "/v1/disclosure", `{"overrides":[]}`, 200)
}

func TestAskAndDecide(t *testing.T) {
	t.Parallel()
	w := setup(t)
	var told []uuid.UUID
	w.mem.Decided = func(_ context.Context, _ pgx.Tx, id uuid.UUID) error { told = append(told, id); return nil }
	m := w.add(t, "background", "Recently moved to Canada", "ask")
	private := w.add(t, "background", "Has debts", "private")

	if _, err := w.ask(t, &private.ID, "Any debts?"); !errors.Is(err, memory.ErrNotAskable) {
		t.Fatal("asked about a private memory:", err)
	}
	socket := w.Connect(t, w.maya)
	req := w.mustAsk(t, m.ID)
	if ev := socket.Next(t); ev.Type != "disclosure.requested" || strings.Contains(fmt.Sprint(ev.Payload), "Canada") {
		t.Fatalf("%+v", ev)
	}
	if again := w.mustAsk(t, m.ID); again != req {
		t.Fatal("asked twice about one fact")
	}
	if f := w.cleared(t); len(f.AskFirst) != 1 || !f.AskFirst[0].Pending {
		t.Fatalf("%+v", f)
	}
	list := testkit.Call[struct{ Items []memory.Request }](t, w.Env, w.maya, "GET", "/v1/disclosure/requests", nil, 200).Items
	if len(list) != 1 || *list[0].Fact != "Recently moved to Canada" || list[0].Recipient.FirstName != "Noah" || list[0].Recipient.PhotoURL != nil {
		t.Fatalf("%+v", list)
	}

	if res := w.decide(t, w.maya, req, `{"decision":"approve"}`); res.Status != 200 {
		t.Fatalf("%d %s", res.Status, res.Body)
	}
	if res := w.decide(t, w.maya, req, `{"decision":"approve"}`); res.Status != 200 { // repeated tap
		t.Fatal(res.Status)
	}
	if bodies(w.cleared(t).Shareable) != "Recently moved to Canada" || len(told) != 1 || told[0] != w.inv {
		t.Fatal(told)
	}
	// The approval ends with the words it was given for.
	testkit.Call[memory.Memory](t, w.Env, w.maya, "PATCH", "/v1/memories/"+m.ID.String(), `{"body":"Moved in March"}`, 200)
	if got := where(w.cleared(t)); got != "withheld" && w.cleared(t).Withheld != 2 {
		t.Fatal("changed words are still approved:", got)
	}

	// Revoking works until the words were recorded as disclosed.
	second := w.add(t, "background", "Speaks Portuguese", "ask")
	req = w.mustAsk(t, second.ID)
	w.decide(t, w.maya, req, `{"decision":"approve"}`)
	if res := w.decide(t, w.maya, req, `{"decision":"revoke"}`); res.Status != 200 || len(w.cleared(t).Shareable) != 0 {
		t.Fatalf("%d %s", res.Status, res.Body)
	}
	third := w.add(t, "background", "Studied law", "ask")
	req = w.mustAsk(t, third.ID)
	w.decide(t, w.maya, req, `{"decision":"approve"}`)
	w.Exec(t, `INSERT INTO investigation_messages (investigation_id, sender_id, kind, body, memory_ids) VALUES ($1, $2, 'answer', 'x', ARRAY[$3::uuid])`,
		w.inv, w.maya.ID, third.ID)
	if res := w.decide(t, w.maya, req, `{"decision":"revoke"}`); res.ErrorCode() != "already_shared" {
		t.Fatalf("%d %s", res.Status, res.Body)
	}

	// Denied stays denied and is never asked again here.
	fourth := w.add(t, "background", "Was divorced", "ask")
	req = w.mustAsk(t, fourth.ID)
	w.decide(t, w.maya, req, `{"decision":"deny"}`)
	if again := w.mustAsk(t, fourth.ID); again != req {
		t.Fatal("asked again after a no")
	}
	if res := w.decide(t, w.maya, req, `{"decision":"approve"}`); res.ErrorCode() != "already_decided" {
		t.Fatal(res.Status)
	}
	if res := w.decide(t, w.maya, req, `{"decision":"maybe"}`); res.Status != 422 {
		t.Fatal(res.Status)
	}
}

func TestTypedAnswer(t *testing.T) {
	t.Parallel()
	w := setup(t)
	req, err := w.ask(t, nil, "Do you own a racket?")
	if err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{`{"decision":"approve"}`, `{"decision":"approve","answer":" "}`, `{"decision":"approve","answer":"Come to 12 Elm Street"}`} {
		if res := w.decide(t, w.maya, req, bad); res.Status != 422 {
			t.Errorf("%s: %d", bad, res.Status)
		}
	}
	if res := w.decide(t, w.maya, req, `{"decision":"approve","answer":"Yes, two"}`); res.Status != 200 {
		t.Fatalf("%d %s", res.Status, res.Body)
	}
	f := w.cleared(t)
	if bodies(f.Shareable) != "Yes, two" || f.Shareable[0].ID != req {
		t.Fatalf("%+v", f)
	}
	w.Exec(t, `INSERT INTO investigation_messages (investigation_id, sender_id, kind, body, memory_ids) VALUES ($1, $2, 'answer', 'x', ARRAY[$3::uuid])`,
		w.inv, w.maya.ID, req)
	if res := w.decide(t, w.maya, req, `{"decision":"revoke"}`); res.ErrorCode() != "already_shared" {
		t.Fatalf("%d %s", res.Status, res.Body)
	}
}

type expire struct{}

func (expire) Kind() string { return "memory.expire_requests" }

func TestRequestsExpireAndEnd(t *testing.T) {
	t.Parallel()
	w := setup(t)
	told := 0
	w.mem.Decided = func(context.Context, pgx.Tx, uuid.UUID) error { told++; return nil }
	pending, approved := w.add(t, "background", "One", "ask"), w.add(t, "background", "Two", "ask")
	a, b := w.mustAsk(t, pending.ID), w.mustAsk(t, approved.ID)
	w.decide(t, w.maya, b, `{"decision":"approve"}`)
	told = 0

	w.Clock.Advance(8 * 24 * time.Hour)
	if f := w.cleared(t); f.Withheld != 2 { // before any clean-up ran
		t.Fatalf("%+v", f)
	}
	if res := w.decide(t, w.maya, a, `{"decision":"approve"}`); res.ErrorCode() != "request_expired" {
		t.Fatalf("%d %s", res.Status, res.Body)
	}
	if _, err := w.Deps.Jobs.Insert(ctx, expire{}, nil); err != nil {
		t.Fatal(err)
	}
	w.WorkJobs(t)
	if n := scalar[int](t, w, `SELECT count(*) FROM disclosure_requests WHERE state = 'expired'`); n != 2 || told != 1 {
		t.Fatal(n, told)
	}

	// Nothing can be approved for someone blocked or in a closed investigation.
	third := w.add(t, "background", "Three", "ask")
	c := w.mustAsk(t, third.ID)
	w.Exec(t, `UPDATE investigations SET state = 'closed'`)
	if res := w.decide(t, w.maya, c, `{"decision":"approve"}`); res.ErrorCode() != "investigation_closed" {
		t.Fatalf("%d %s", res.Status, res.Body)
	}
	w.Exec(t, `INSERT INTO blocks VALUES ($1, $2)`, w.maya.ID, w.noah.ID)
	if res := w.decide(t, w.maya, c, `{"decision":"approve"}`); res.Status != 404 {
		t.Fatal(res.Status)
	}
	if n := len(testkit.Call[struct{ Items []memory.Request }](t, w.Env, w.maya, "GET", "/v1/disclosure/requests", nil, 200).Items); n != 0 {
		t.Fatal("a blocked person is still listed")
	}
}

// A member who takes a memory back waits for the disclosure in progress. The
// next one no longer sees it.
func TestChangesWaitForADisclosureInProgress(t *testing.T) {
	t.Parallel()
	w := setup(t)
	m := w.add(t, "interests", "Likes chess", "shareable")
	tx, err := w.Deps.DB.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	if f, err := w.mem.Cleared(ctx, tx, w.maya.ID, w.noah.ID, w.inv, "sports"); err != nil || len(f.Shareable) != 1 {
		t.Fatal(f, err)
	}
	done := make(chan int, 1)
	go func() { done <- w.Do(t, w.maya, "DELETE", "/v1/memories/"+m.ID.String(), nil).Status }()
	select {
	case s := <-done:
		t.Fatal("the deletion did not wait:", s)
	case <-time.After(200 * time.Millisecond):
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	if s := <-done; s != 204 {
		t.Fatal(s)
	}
	if got := where(w.cleared(t)); got != "empty" {
		t.Fatal(got)
	}
}

// Sharing was chosen for the old words. New ones about faith, or ones the agent
// was told to keep private, do not inherit it.
func TestNewWordsDoNotInheritSharing(t *testing.T) {
	t.Parallel()
	w := setup(t)
	for i, c := range []struct {
		body, visibility, want string
	}{
		{"Plays tennis with a group from the mosque, as a practising muslim", "", memory.AskFirst},
		{"Plays tennis since the divorce", memory.Private, memory.Private},
		{"Plays tennis on Sundays", "", memory.Shareable},
	} {
		m := w.add(t, "interests", fmt.Sprint("Plays tennis ", i), "shareable")
		if err := db.Tx(ctx, w.Deps.DB, func(tx pgx.Tx) error {
			_, err := w.mem.Remember(ctx, tx, w.maya.ID, memory.NewFact{Category: "interests", Key: scalar[string](t, w, `SELECT key FROM memories WHERE id = $1`, m.ID),
				Body: c.body, Visibility: c.visibility, Source: memory.FromChat})
			return err
		}); err != nil {
			t.Fatal(err)
		}
		if got := scalar[string](t, w, `SELECT visibility::text FROM memories WHERE id = $1`, m.ID); got != c.want {
			t.Errorf("%q is %s, want %s", c.body, got, c.want)
		}
	}
}

func TestNotebookLimitHoldsInParallel(t *testing.T) {
	t.Parallel()
	w := setup(t)
	w.Exec(t, `INSERT INTO memories (profile_id, category, key, body, source) SELECT $1, 'interests', 'k' || n, 'x', 'manual' FROM generate_series(1, 499) n`, w.maya.ID)
	var wg sync.WaitGroup
	for i := range 12 {
		wg.Go(func() {
			w.Do(t, w.maya, "POST", "/v1/memories", map[string]string{"category": "interests", "body": fmt.Sprint("Extra ", i)})
		})
	}
	wg.Wait()
	if n := scalar[int](t, w, `SELECT count(*) FROM memories WHERE profile_id = $1`, w.maya.ID); n != 500 {
		t.Fatalf("%d memories", n)
	}
}

func TestOnboardingSharingAndTopicLookup(t *testing.T) {
	t.Parallel()
	w := setup(t)
	w.Exec(t, `UPDATE profiles SET onboarding_step='about' WHERE id=$1`, w.maya.ID)
	add := func(category, body string) memory.Memory {
		t.Helper()
		return testkit.Call[memory.Memory](t, w.Env, w.maya, "POST", "/v1/memories", map[string]string{"category": category, "body": body}, 201)
	}
	if add("availability", "Free on Saturdays").Visibility != memory.Shareable ||
		add("experiences", "I saw a play").Visibility != memory.Private ||
		add("interests", "I am a practising muslim").Visibility != memory.AskFirst {
		t.Fatal("incorrect setup defaults or sensitive topic protection")
	}
	if pref := add("interests", "Enjoys I don’t like hot chocolate"); pref.Category != "preferences" || pref.Visibility != memory.Private || pref.Body != "Doesn't like hot chocolate" {
		t.Fatal("a dislike became a shareable interest")
	}
	add("interests", "Enjoys chess")
	m := add("interests", "Enjoys hiking")
	if m.Visibility != memory.Shareable || m.Source != memory.FromOnboarding {
		t.Fatal("onboarding interest should be shareable")
	}
	w.Exec(t, `UPDATE profiles SET onboarding_step='done' WHERE id=$1`, w.maya.ID)
	if add("interests", "Enjoys running").Visibility != memory.Matching {
		t.Fatal("manual memory default was changed")
	}
	viewer := w.MemberWithAgent(t, "Lee", "Sky")
	candidates := func(topic string, want int) {
		t.Helper()
		search := match.Want{ProfileID: viewer.ID, Category: "shared_activities", Topics: []string{topic}, RemoteOK: true, MaxDistanceKM: 25}
		got, err := match.OpenTo(ctx, w.Deps.DB, search, w.Clock.Now(), &w.maya.ID, 1)
		if err != nil {
			t.Fatal(err)
		}
		if len(got) != want {
			t.Errorf("got %d candidates, want %d", len(got), want)
		}
	}
	candidates("hiking", 1)
	path := "/v1/memories/" + m.ID.String()
	if got := w.Do(t, w.maya, "PATCH", path, `{"body":"Enjoys chess"}`).Status; got != 422 {
		t.Fatalf("editing an interest into a duplicate returned %d", got)
	}
	testkit.Call[memory.Memory](t, w.Env, w.maya, "PATCH", path, `{"body":"Enjoys pottery"}`, 200)
	candidates("hiking", 0)
	candidates("pottery", 1)
	testkit.Call[memory.Memory](t, w.Env, w.maya, "PATCH", path, `{"visibility":"restricted"}`, 200)
	candidates("pottery", 0)
}
