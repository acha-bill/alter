package admin

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/rsa"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"alter/internal/adminops"
	"alter/internal/catalog"
	"alter/internal/platform/testkit"
)

func TestAccessAndWorld(t *testing.T) {
	ctx := context.Background()
	pool := testkit.DB(t)
	id, subject, other := uuid.New(), uuid.New(), uuid.New()
	const email = "ops@example.test"
	const issuer = "https://example.cloudflareaccess.com"
	const site = "https://admin.example.test"
	_, err := pool.Exec(ctx, `INSERT INTO profiles(id,auth_subject,email,email_verified_at) VALUES($1,$2,'ops@example.test',now()),($3,'other','second@example.test',now())`, id, subject.String(), other)
	if err != nil {
		t.Fatal(err)
	}
	if Bootstrap(ctx, pool, uuid.New(), email) == nil {
		t.Fatal("wrong subject accepted")
	}
	if err := Bootstrap(ctx, pool, subject, email); err != nil {
		t.Fatal(err)
	}
	if err := Bootstrap(ctx, pool, uuid.New(), "second@example.test"); err != nil {
		t.Fatal(err)
	}
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	restricted := operatorPool(t, pool)
	routes := http.NewServeMux()
	adminops.Register(routes, restricted, Actor, Audit)
	h, err := handler(restricted, issuer, "console", site, func(*jwt.Token) (any, error) { return &key.PublicKey, nil }, routes)
	if err != nil {
		t.Fatal(err)
	}
	sign := func(address, aud string, age time.Duration) string {
		now := time.Now()
		tok := jwt.NewWithClaims(jwt.SigningMethodRS256, jwt.MapClaims{"email": address, "aud": aud, "iss": issuer, "sub": "access-id", "type": "app", "exp": now.Add(30*time.Minute - age).Unix(), "iat": now.Add(-age).Unix()})
		raw, err := tok.SignedString(key)
		if err != nil {
			t.Fatal(err)
		}
		return raw
	}
	call := func(code int, token, csrf, method, path string, data any) object {
		t.Helper()
		body, _ := json.Marshal(data)
		r := httptest.NewRequest(method, site+"/admin-api/"+path, bytes.NewReader(body))
		r.Header.Set("Cf-Access-Jwt-Assertion", token)
		r.Header.Set("Cf-Access-Authenticated-User-Email", email)
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Origin", site)
		r.Header.Set("X-CSRF-Token", csrf)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r)
		if rec.Code != code {
			t.Fatalf("%s %s got %d want %d", method, path, rec.Code, code)
		}
		var res object
		if err := json.Unmarshal(rec.Body.Bytes(), &res); err != nil {
			t.Fatal(err)
		}
		return res
	}
	for _, bad := range []string{"", sign(email, "other-app", 0), sign(email, "console", time.Hour)} {
		call(401, bad, "", "GET", "session", nil)
	}
	second := sign("second@example.test", "console", 0)
	call(403, second, "", "GET", "session", nil)
	raw := sign(email, "console", 0)
	csrf := call(200, raw, "", "GET", "session", nil)["csrf"].(string)
	for _, path := range []string{"overview", "members", "members/" + other.String(), "reports", "notifications", "health"} {
		call(200, raw, "", "GET", path, nil)
	}
	grant := object{"profile_id": other, "reason": "Operator coverage"}
	call(403, raw, "", "POST", "admins", grant)
	stale := sign(email, "console", 15*time.Minute)
	staleCSRF := call(200, stale, "", "GET", "session", nil)["csrf"].(string)
	call(428, stale, staleCSRF, "POST", "admins", grant)
	call(409, raw, csrf, "DELETE", "admins/"+id.String(), grant)
	call(200, raw, csrf, "POST", "admins", grant)
	call(200, second, "", "GET", "session", nil)
	items := call(200, raw, "", "GET", "admins", nil)["items"].([]any)
	if len(items) != 2 || items[0].(object)["id"] != id.String() {
		t.Fatal("bad operator list")
	}
	call(200, raw, csrf, "DELETE", "admins/"+other.String(), grant)
	call(403, second, "", "GET", "session", nil)
	world := call(200, raw, "", "GET", "world", nil)
	list := world["residents"].([]any)
	if len(list) != 10 {
		t.Fatal("missing residents")
	}
	cat, err := catalog.Load()
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range list {
		res := row.(object)
		delete(res, "id")
		data, _ := json.Marshal(res)
		var v resident
		if json.Unmarshal(data, &v) != nil || !(&server{cat: cat}).validResident(v) {
			t.Fatalf("invalid seed %v", res["name"])
		}
	}
	res := list[0].(object)
	res["name"] = "New walker"
	updated := call(200, raw, csrf, "POST", "residents", object{"revision": 1, "resident": res})
	call(409, raw, csrf, "POST", "residents", object{"revision": 1, "resident": res})
	var rid string
	for _, row := range updated["residents"].([]any) {
		if row.(object)["name"] == "New walker" {
			rid = row.(object)["id"].(string)
		}
	}
	if rid == "" {
		t.Fatal("missing new resident")
	}
	res["active"] = false
	call(200, raw, csrf, "PUT", "residents/"+rid, object{"revision": 2, "resident": res})
	res["districts"] = []string{"home"}
	call(422, raw, csrf, "PUT", "residents/"+rid, object{"revision": 3, "resident": res})
	call(200, raw, csrf, "DELETE", "residents/"+rid, object{"revision": 3})
	cfg := world["settings"].(object)
	cfg["enabled"] = false
	call(200, raw, csrf, "PUT", "world", object{"revision": 4, "settings": cfg})
	audit := call(200, raw, "", "GET", "audit", nil)
	b, _ := json.Marshal(audit)
	if audit["total"] != float64(7) || strings.Contains(string(b), email) {
		t.Fatal("unexpected audit")
	}
	if os.Getenv("ADMIN_BROWSER_TEST") == "1" {
		// Reuse the signed test identity on loopback only. This helper never ships.
		mux := http.NewServeMux()
		test := httptest.NewServer(mux)
		defer test.Close()
		realRoutes := http.NewServeMux()
		adminops.Register(realRoutes, restricted, Actor, Audit)
		api, err := handler(restricted, issuer, "console", test.URL, func(*jwt.Token) (any, error) { return &key.PublicKey, nil }, realRoutes)
		if err != nil {
			t.Fatal(err)
		}
		mux.HandleFunc("/admin-api/", func(w http.ResponseWriter, r *http.Request) {
			r.Header.Set("Cf-Access-Jwt-Assertion", raw)
			api.ServeHTTP(w, r)
		})
		mux.Handle("/", http.FileServer(http.Dir("../../../admin/dist")))
		cmd := exec.CommandContext(ctx, "node", "../../../admin/scripts/integration.mjs", test.URL)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("browser: %v: %s", err, out)
		}
	}
	if _, err := pool.Exec(ctx, "UPDATE profiles SET auth_subject='reassigned' WHERE id=$1", id); err != nil {
		t.Fatal(err)
	}
	call(403, raw, "", "GET", "session", nil)
}

// Exercise the exact production grants against a fresh, disposable role.
func operatorPool(t *testing.T, root *pgxpool.Pool) *pgxpool.Pool {
	t.Helper()
	ctx := context.Background()
	grants, err := os.ReadFile("../../cmd/admin-setup/grants.sql")
	if err != nil {
		t.Fatal(err)
	}
	role := "testadmin_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	if _, err := root.Exec(ctx, "CREATE ROLE "+role+" NOLOGIN"); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := root.Exec(ctx, "DROP OWNED BY "+role+"; DROP ROLE "+role); err != nil {
			t.Error(err)
		}
	})
	if _, err := root.Exec(ctx, strings.ReplaceAll(string(grants), "sayhi_admin", role)); err != nil {
		t.Fatal(err)
	}
	cfg := root.Config()
	cfg.AfterConnect = func(ctx context.Context, c *pgx.Conn) error { _, err := c.Exec(ctx, "SET ROLE "+role); return err }
	limited, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(limited.Close)
	for _, sql := range []string{"SELECT body FROM messages LIMIT 0", "SELECT * FROM agent_messages LIMIT 0", "DELETE FROM admin_audit WHERE false", "UPDATE admin_audit SET details='{}' WHERE false", "DELETE FROM admin_bootstrap WHERE false"} {
		if _, err := limited.Exec(ctx, sql); err == nil {
			t.Fatalf("unexpected permission %s", sql)
		}
	}
	return limited
}
