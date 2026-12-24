package adminops

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"alter/internal/platform/testkit"
)

type fixture struct {
	*testkit.Env
	actor, member testkit.Member
	mux           *http.ServeMux
	rejectAudit   bool
}

func setup(t *testing.T) *fixture {
	t.Helper()
	t.Setenv("PUBLIC_URL", "https://example.test")
	t.Setenv("ADMIN_EMAIL_ENABLED", "true")
	t.Setenv("ADMIN_PUSH_ENABLED", "true")
	t.Setenv("WORKER_HEALTH_URL", "")
	t.Setenv("API_HEALTH_URL", "")
	e := testkit.New(t)
	a := e.MemberWithAgent(t, "Operator", "Scout")
	m := e.MemberWithAgent(t, "Fern", "River")
	e.Exec(t, `INSERT INTO admin_grants(profile_id,identity_hash) SELECT id,sha256(convert_to(auth_subject||':'||lower(email),'UTF8')) FROM profiles WHERE id=$1`, a.ID)
	f := &fixture{Env: e, actor: a, member: m, mux: http.NewServeMux()}
	Register(f.mux, e.Deps.DB, func(*http.Request) uuid.UUID { return f.actor.ID },
		func(ctx context.Context, tx pgx.Tx, actor uuid.UUID, action, target string, meta any) error {
			if f.rejectAudit {
				return errors.New("private audit failure")
			}
			_, err := tx.Exec(ctx, `INSERT INTO admin_audit(actor_id,action,target,details) VALUES($1,$2,$3,$4)`, actor, action, target, meta)
			return err
		})
	return f
}

func (f *fixture) call(t *testing.T, path string, body object, status int) object {
	t.Helper()
	method := "GET"
	if body != nil {
		method = "POST"
	}
	data, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(method, "/admin-api/"+path, bytes.NewReader(data))
	res := httptest.NewRecorder()
	f.mux.ServeHTTP(res, req)
	var out object
	if err := json.Unmarshal(res.Body.Bytes(), &out); err != nil {
		t.Fatalf("%s: %d, invalid response", path, res.Code)
	}
	if res.Code != status {
		t.Fatalf("%s: got %d, want %d", path, res.Code, status)
	}
	if strings.Contains(res.Body.String(), "private audit failure") || strings.Contains(res.Body.String(), "private-message") || strings.Contains(res.Body.String(), f.member.Subject) {
		t.Fatal("private data appeared in console response")
	}
	return out
}

func (f *fixture) count(t *testing.T, expect int, query string, args ...any) {
	t.Helper()
	var n int
	if err := f.Deps.DB.QueryRow(context.Background(), query, args...).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != expect {
		t.Fatalf("got %d rows, expected %d", n, expect)
	}
}

func TestMemberOps(t *testing.T) {
	f := setup(t)
	member := "members/" + f.member.ID.String()
	admin := "members/" + f.actor.ID.String()
	f.Exec(t, `WITH c AS (INSERT INTO connections(a_id,b_id,category) VALUES(least($1::uuid,$2::uuid),greatest($1,$2),'friends') RETURNING id),
 v AS (INSERT INTO conversations(kind,connection_id) SELECT 'direct',id FROM c RETURNING id),
 seats AS (INSERT INTO conversation_members(profile_id,conversation_id) SELECT unnest(ARRAY[$1,$2]),id FROM v)
 INSERT INTO messages(conversation_id,sender_id,client_id,body) SELECT id,$1,gen_random_uuid(),'private-message' FROM v`, f.member.ID, f.actor.ID)
	for _, path := range []string{"members?q=river", "members?q=" + f.member.ID.String(), "members?q=FERN&plan=free&status=active"} {
		if f.call(t, path, nil, 200)["total"] != float64(1) {
			t.Fatal("member search failed")
		}
	}
	f.call(t, "members?plan=bad", nil, 422)
	f.call(t, "overview?days=8", nil, 422)
	overview := f.call(t, "overview?days=7", nil, 200)
	if overview["current"].(object)["connections"] != float64(1) {
		t.Fatal("connection missing from overview")
	}
	f.call(t, admin+"/actions", object{"action": "suspend", "reason": "policy violation"}, 409)
	f.call(t, member+"/actions", object{"action": "delete", "reason": "duplicate", "confirm": "wrong"}, 422)
	f.rejectAudit = true
	f.call(t, member+"/actions", object{"action": "pause", "reason": "investigating"}, 500)
	if f.call(t, member, nil, 200)["agent_paused"] != false {
		t.Fatal("audit failure must roll back transaction")
	}
	f.rejectAudit = false
	for _, step := range []struct {
		action, key string
		want        any
	}{
		{"suspend", "status", "suspended"}, {"restore", "status", "active"}, {"pause", "agent_paused", true}, {"resume", "agent_paused", false},
		{"grant_moderator", "role", "moderator"}, {"revoke_moderator", "role", "member"}, {"grant_premium", "complimentary", true}, {"revoke_premium", "plan", "free"},
	} {
		f.call(t, member+"/actions", object{"action": step.action, "reason": "test action"}, 200)
		if got := f.call(t, member, nil, 200)[step.key]; got != step.want {
			t.Fatalf("%s failed", step.action)
		}
	}
	f.Exec(t, `UPDATE subscriptions SET stripe_customer_id='cust_example' WHERE profile_id=$1`, f.member.ID)
	f.call(t, member+"/actions", object{"action": "grant_premium", "reason": "test action"}, 409)
	del := object{"action": "delete", "reason": "duplicate profile", "confirm": f.member.Email}
	f.call(t, member+"/actions", del, 409)
	f.Exec(t, `UPDATE subscriptions SET stripe_customer_id=NULL WHERE profile_id=$1`, f.member.ID)
	f.call(t, member+"/actions", del, 200)
	f.call(t, member, nil, 404)
	f.count(t, 1, `SELECT count(*) FROM account_deletions WHERE auth_subject=$1`, f.member.Subject)
	f.count(t, 9, `SELECT count(*) FROM admin_audit`)
	f.Exec(t, `UPDATE profiles SET email='changed@example.test' WHERE id=$1`, f.actor.ID)
	f.call(t, "members", nil, 404)
	f.Exec(t, `UPDATE profiles SET email=$2 WHERE id=$1`, f.actor.ID, f.actor.Email)
	f.Exec(t, `UPDATE admin_grants SET revoked_at=now()`)
	f.call(t, "members", nil, 404)
	f.call(t, "notifications/test", object{}, 404)
}

func TestReports(t *testing.T) {
	f := setup(t)
	for _, final := range []string{"warn", "suspend", "dismiss"} {
		id := uuid.New()
		path := "reports/" + id.String() + "/actions"
		f.Exec(t, `INSERT INTO reports(id,subject_id,subject_kind,reason,details) VALUES ($1,$2,'profile','spam','Reported behavior')`, id, f.member.ID)
		f.call(t, path, object{"action": "review", "note": "in review"}, 200)
		f.call(t, path, object{"action": "review", "note": "in review"}, 409)
		if f.call(t, "reports?state=reviewing", nil, 200)["total"] != float64(1) {
			t.Fatal("wrong report count")
		}
		f.call(t, path, object{"action": final, "note": "internal decision"}, 200)
		f.call(t, path, object{"action": "dismiss", "note": "already resolved"}, 409)
		if final == "suspend" {
			f.call(t, path, object{"action": "reinstate", "note": "appeal accepted"}, 200)
		}
	}
	f.count(t, 1, `SELECT count(*) FROM notifications WHERE kind='safety' AND body NOT LIKE '%internal decision%'`)
	if got := f.call(t, "members/"+f.member.ID.String(), nil, 200); len(got["history"].([]any)) != 7 {
		t.Fatal("missing case history")
	}
	id := uuid.New()
	f.Exec(t, `INSERT INTO reports(id,subject_id,subject_kind,reason) VALUES($1,$2,'profile','spam')`, id, f.actor.ID)
	f.call(t, "reports/"+id.String()+"/actions", object{"action": "dismiss", "note": "own report"}, 409)
}

func TestAnnouncements(t *testing.T) {
	f := setup(t)
	f.Exec(t, `INSERT INTO push_subscriptions(endpoint,profile_id,p256dh,auth)
 VALUES('https://push.example.test/token',$1,'example','example')`, f.actor.ID)
	f.call(t, "notifications/test", object{"recipient": f.member.ID}, 400)
	f.call(t, "notifications/test", object{}, 200)
	f.count(t, 1, `SELECT count(*) FROM notifications WHERE profile_id=$1`, f.actor.ID)
	f.count(t, 1, `SELECT count(*) FROM river_job WHERE kind='notify.push'`)
	other := f.Member(t, "Jordan")
	f.Exec(t, `INSERT INTO notification_preferences(profile_id,muted_kinds) VALUES ($1,'{summary}')`, other.ID)
	draft := object{"audience": "all", "title": "A test update", "body": "Note for active accounts."}
	preview := f.call(t, "notifications/preview", draft, 200)
	if preview["count"] != float64(2) {
		t.Fatal("muted recipient included")
	}
	draft["token"] = preview["token"]
	f.call(t, "notifications/announce", draft, 422)
	draft["confirm"] = "SEND"
	draft["body"] = "different body"
	f.call(t, "notifications/announce", draft, 409)
	draft["body"] = "Note for active accounts."
	f.Exec(t, `UPDATE profiles SET suspended_at=now() WHERE id=$1`, f.member.ID)
	f.call(t, "notifications/announce", draft, 409)
	f.Exec(t, `UPDATE profiles SET suspended_at=NULL WHERE id=$1`, f.member.ID)
	f.call(t, "notifications/announce", draft, 200)
	f.call(t, "notifications/announce", draft, 409)
	f.count(t, 2, `SELECT count(*) FROM notifications WHERE dedupe_key LIKE 'announcement/%'`)
	f.count(t, 1, `SELECT count(*) FROM email_deliveries`)
	f.count(t, 0, `SELECT count(*) FROM admin_audit WHERE details::text LIKE '%active accounts%'`)
	summary := f.call(t, "notifications?days=30", nil, 200)
	if summary["emails_queued"] != float64(1) || summary["notifications"] != float64(3) || len(summary["templates"].([]any)) != 3 {
		t.Fatal("notification metrics or templates are incorrect")
	}
}

func TestHealthAndRetry(t *testing.T) {
	f := setup(t)
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/readyz" {
			w.WriteHeader(503)
		}
	}))
	defer ts.Close()
	t.Setenv("API_HEALTH_URL", ts.URL+"/readyz")
	t.Setenv("WORKER_HEALTH_URL", ts.URL+"/unavailable")
	f.Exec(t, `INSERT INTO river_job (kind,args,max_attempts,attempt,state,finalized_at,created_at)
 VALUES('notify.welcome','{"private":"private-message"}',3,3,'discarded',now(),now()),
 ('account.erase','{}',3,3,'discarded',now(),now()),
 ('notify.push','{}',3,3,'discarded',now(),now()-interval '3 days')`)
	h := f.call(t, "health", nil, 200)
	if h["api"] != true || h["worker"] != false || h["failed_jobs"] != float64(3) {
		t.Fatal("health check failed")
	}
	for _, x := range h["jobs"].([]any) {
		j := x.(object)
		path := "jobs/" + j["id"].(string) + "/retry"
		if j["kind"] == "notify.welcome" {
			if j["retryable"] != true {
				t.Fatal("recent notification should be retryable")
			}
			f.call(t, path, object{"reason": "provider recovered"}, 200)
		}
		f.call(t, path, object{"reason": "retry anyway"}, 409)
	}
	f.count(t, 1, `SELECT count(*) FROM admin_audit WHERE action='job.retry'`)
}
