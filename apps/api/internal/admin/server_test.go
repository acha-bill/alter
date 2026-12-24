package admin

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/rsa"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"alter/internal/catalog"
	"alter/internal/platform/testkit"
	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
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
	h, err := handler(pool, issuer, "console", site, func(*jwt.Token) (any, error) { return &key.PublicKey, nil }, http.NewServeMux())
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
	if _, err := pool.Exec(ctx, "UPDATE profiles SET auth_subject='reassigned' WHERE id=$1", id); err != nil {
		t.Fatal(err)
	}
	call(403, raw, "", "GET", "session", nil)
}
