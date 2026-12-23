package app

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/riverqueue/river"

	"alter/internal/platform/storage"
	"alter/internal/platform/testkit"
)

type sweepAccounts struct{}

func (sweepAccounts) Kind() string { return "account.sweep" }

// leaving is a backend whose accounts can be erased: files and sign-ins are stand-ins.
func leaving(t *testing.T) (e *testkit.Env, count func(sql string, args ...any) int) {
	t.Helper()
	e = testkit.New(t)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasPrefix(r.URL.Path, "/auth/") {
			w.Header().Set("Content-Type", "application/xml")
			w.Write([]byte(`<ListBucketResult></ListBucketResult>`))
		}
	}))
	t.Cleanup(server.Close)
	e.Deps.Config.Auth.AdminURL = server.URL + "/auth"
	s3 := e.Deps.Config.S3
	s3.Endpoint, s3.PublicURL = server.URL, server.URL
	files, err := storage.New(s3)
	if err != nil {
		t.Fatal(err)
	}
	e.Deps.Files = files
	e.Use(Modules(e.Deps)...)
	return e, func(sql string, args ...any) (n int) {
		t.Helper()
		if err := e.Deps.DB.QueryRow(context.Background(), sql, args...).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
}

type blockList struct {
	Items []struct {
		ID             uuid.UUID `json:"id"`
		FirstName      string    `json:"first_name"`
		DeletedAccount bool      `json:"deleted_account"`
		TestMember     bool      `json:"test_member"`
		Agent          struct{ Name string }
	}
}

// Deleting an account and signing up again does not end a block, and the blocker
// does not learn that the person returned.
func TestABlockSurvivesANewAccount(t *testing.T) {
	t.Parallel()
	e, count := leaving(t)
	maya, noah, ines := e.MemberWithAgent(t, "Maya", "Pip"), e.MemberWithAgent(t, "Noah", "Bo"), e.MemberWithAgent(t, "Ines", "Luna")
	e.Exec(t, `INSERT INTO blocks (blocker_id, blocked_id, created_at) VALUES ($1, $2, now() - interval '3 days'), ($3, $2, now())`, maya.ID, noah.ID, ines.ID)
	list := func(m testkit.Member) string {
		return string(e.Do(t, m, "GET", "/v1/blocks", nil).Body)
	}
	leave := func(m testkit.Member) {
		t.Helper()
		testkit.Call[any](t, e, m, "DELETE", "/v1/me", `{"confirm":"DELETE"}`, 202)
		e.WorkJobs(t)
	}
	join := func(email string) testkit.Member {
		t.Helper()
		m := testkit.Member{Subject: uuid.NewString(), Email: email}
		m.Token = e.Token(m.Subject, email, nil)
		m.ID = testkit.Call[struct{ ID uuid.UUID }](t, e, m, "GET", "/v1/me", nil, 200).ID
		e.Exec(t, `UPDATE profiles SET first_name = 'Newname', birth_date = '1990-05-01', onboarding_step = 'done' WHERE id = $1`, m.ID)
		return m
	}

	leave(noah)
	gone := list(maya)
	v := testkit.Call[blockList](t, e, maya, "GET", "/v1/blocks", nil, 200)
	if len(v.Items) != 1 || v.Items[0].FirstName != "A deleted account" || !v.Items[0].DeletedAccount || v.Items[0].ID == noah.ID || strings.Contains(gone, "Bo\"") {
		t.Fatal(gone)
	}
	if n := count(`SELECT count(*) FROM former_blocks WHERE strpos(former_blocks::text, $1) + strpos(former_blocks::text, $2) > 0`, noah.Email, noah.ID.String()); n != 0 {
		t.Fatal("the email or the profile id is stored")
	}

	stranger := join("someone.else@example.test")
	if n := count(`SELECT count(*) FROM blocks WHERE blocked_id = $1`, stranger.ID); n != 0 {
		t.Fatal("a stranger was blocked")
	}
	back := join(strings.ToUpper(noah.Email))
	if n := count(`SELECT count(*) FROM blocks WHERE blocked_id = $1 AND is_blocked($2, $1)`, back.ID, maya.ID); n != 2 {
		t.Fatal("the block did not return:", n)
	}
	if n := count(`SELECT count(*) FROM former_blocks`); n != 0 {
		t.Fatal("the hash was kept although it is no longer needed")
	}
	if now := list(maya); now != gone {
		t.Fatalf("the blocker can see that the person returned:\n%s\n%s", gone, now)
	}
	if x := string(e.Do(t, maya, "GET", "/v1/me/export", nil).Body); strings.Contains(x, "Newname") || !strings.Contains(x, "A deleted account") {
		t.Fatal("the export names the person who returned")
	}
	for _, sub := range []string{back.ID.String(), v.Items[0].ID.String()} {
		if s := e.Do(t, maya, "POST", "/v1/reports", map[string]any{"subject": map[string]any{"kind": "profile", "id": sub}, "reason": "spam"}).Status; s != 404 {
			t.Errorf("a report confirmed the person: %d", s)
		}
	}
	if s := e.Do(t, maya, "DELETE", "/v1/blocks/"+back.ID.String(), nil).Status; s != 404 {
		t.Errorf("unblocking by profile id confirmed the person: %d", s)
	}
	if s := list(back); s != `{"items":[]}`+"\n" && s != `{"items":[]}` {
		t.Error("the person who returned sees something:", s)
	}

	// Leaving and returning once more changes nothing for the blocker.
	leave(back)
	if now := list(maya); now != gone {
		t.Fatalf("a second departure shows:\n%s\n%s", gone, now)
	}
	back = join(noah.Email)
	if now := list(maya); now != gone {
		t.Fatal(now)
	}

	// Maya unblocks. Ines still blocks, and leaving removes what is kept for Ines.
	path := "/v1/blocks/" + v.Items[0].ID.String()
	if s := e.Do(t, ines, "DELETE", path, nil).Status; s != 404 {
		t.Fatal("somebody else lifted the block:", s)
	}
	testkit.Call[any](t, e, maya, "DELETE", path, nil, 204)
	if s := e.Do(t, maya, "DELETE", path, nil).Status; s != 404 || count(`SELECT count(*) FROM blocks WHERE blocker_id = $1`, maya.ID) != 0 {
		t.Fatal("the block is still there:", s)
	}
	leave(back)
	if n := count(`SELECT count(*) FROM former_blocks`); n != 1 {
		t.Fatal("only Ines still blocks:", n)
	}
	leave(ines)
	if n := count(`SELECT count(*) FROM former_blocks`); n != 0 {
		t.Fatal("the hash outlived the blocker")
	}
}

func TestAFormerBlockCanBeRemovedAndExpires(t *testing.T) {
	t.Parallel()
	e, count := leaving(t)
	maya, noah, omar := e.Member(t, "Maya"), e.Member(t, "Noah"), e.Member(t, "Omar")
	e.Exec(t, `INSERT INTO blocks (blocker_id, blocked_id) VALUES ($1, $2), ($1, $3)`, maya.ID, noah.ID, omar.ID)
	for _, m := range []testkit.Member{noah, omar} {
		testkit.Call[any](t, e, m, "DELETE", "/v1/me", `{"confirm":"DELETE"}`, 202)
	}
	e.WorkJobs(t)
	items := testkit.Call[blockList](t, e, maya, "GET", "/v1/blocks", nil, 200).Items
	if len(items) != 2 {
		t.Fatal(items)
	}
	testkit.Call[any](t, e, maya, "DELETE", "/v1/blocks/"+items[0].ID.String(), nil, 204)
	sweep := func() int {
		if _, err := e.Deps.Jobs.Insert(context.Background(), river.JobArgs(sweepAccounts{}), nil); err != nil {
			t.Fatal(err)
		}
		e.WorkJobs(t)
		return count(`SELECT count(*) FROM former_blocks`)
	}
	e.Clock.Advance(360 * 24 * time.Hour)
	if n := sweep(); n != 1 {
		t.Fatal("removed too early or not unblocked:", n)
	}
	e.Clock.Advance(7 * 24 * time.Hour)
	if n := sweep(); n != 0 {
		t.Fatal("kept for more than 12 months")
	}
}

// A new account may arrive while the erasure of the old one still waits, for example
// because file storage is down.
func TestABlockReturnsBeforeTheErasure(t *testing.T) {
	t.Parallel()
	e, count := leaving(t)
	maya, noah := e.Member(t, "Maya"), e.Member(t, "Noah")
	e.Exec(t, `INSERT INTO blocks (blocker_id, blocked_id) VALUES ($1, $2)`, maya.ID, noah.ID)
	testkit.Call[any](t, e, noah, "DELETE", "/v1/me", `{"confirm":"DELETE"}`, 202)
	back := testkit.Member{Token: e.Token(uuid.NewString(), noah.Email, nil)}
	id := testkit.Call[struct{ ID uuid.UUID }](t, e, back, "GET", "/v1/me", nil, 200).ID
	e.WorkJobs(t)
	if n := count(`SELECT count(*) FROM blocks WHERE blocked_id = $1 AND former_id IS NOT NULL`, id); n != 1 {
		t.Fatal("the block was lost")
	}
}

func TestTheBlocksListIsLimited(t *testing.T) {
	t.Parallel()
	e, _ := leaving(t)
	maya := e.Member(t, "Maya")
	e.Exec(t, `WITH p AS (INSERT INTO profiles (auth_subject, email, first_name) SELECT gen_random_uuid(), n || '@example.test', 'P' || n FROM generate_series(1, 505) n RETURNING id, first_name)
		INSERT INTO blocks (blocker_id, blocked_id, created_at) SELECT $1, id, now() + substr(first_name, 2)::int * interval '1 second' FROM p`, maya.ID)
	items := testkit.Call[blockList](t, e, maya, "GET", "/v1/blocks", nil, 200).Items
	if len(items) != 500 || items[0].FirstName != "P505" {
		t.Fatal(len(items), items[0])
	}
}
