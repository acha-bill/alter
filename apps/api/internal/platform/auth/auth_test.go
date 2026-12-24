package auth_test

import (
	"context"
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"maps"
	"math/big"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"

	"alter/internal/platform/auth"
	"alter/internal/platform/config"
	"alter/internal/platform/httpx"
	"alter/internal/platform/testkit"
)

func whoami(e *testkit.Env) {
	e.Router().Handle("GET /v1/whoami", httpx.Handle(func(ctx context.Context, _ *http.Request) (any, error) {
		return map[string]any{"id": auth.Profile(ctx).ID, "email": auth.Profile(ctx).Email}, nil
	}))
}

type who struct {
	ID    uuid.UUID `json:"id"`
	Email string    `json:"email"`
}

func TestRejectedTokens(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	whoami(e)
	m := e.Member(t, "Maya")
	other := e.Member(t, "Noah")
	with := func(change func(jwt.MapClaims)) string { return e.Token(m.Subject, m.Email, change) }
	set := func(key string, value any) string {
		return with(func(c jwt.MapClaims) { c[key] = value })
	}
	sign := func(method jwt.SigningMethod, key any) string {
		s, err := jwt.NewWithClaims(method, jwt.MapClaims{"sub": m.Subject, "email": m.Email, "role": "authenticated",
			"aud": "authenticated", "iss": e.Deps.Config.Auth.Issuer, "exp": e.Clock.Now().Add(time.Hour).Unix()}).SignedString(key)
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	// A valid signature over Maya's claims with Noah's subject swapped in afterwards.
	parts := strings.Split(m.Token, ".")
	payload, _ := base64.RawURLEncoding.DecodeString(parts[1])
	parts[1] = base64.RawURLEncoding.EncodeToString([]byte(strings.Replace(string(payload), m.Subject, other.Subject, 1)))
	ec, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)

	for name, token := range map[string]string{
		"missing":         "",
		"garbage":         "not-a-token",
		"expired":         set("exp", e.Clock.Now().Add(-time.Second).Unix()),
		"no expiry":       with(func(c jwt.MapClaims) { delete(c, "exp") }),
		"wrong issuer":    set("iss", "https://evil.example/auth/v1"),
		"wrong audience":  set("aud", "other"),
		"alg none":        sign(jwt.SigningMethodNone, jwt.UnsafeAllowNoneSignatureType),
		"other secret":    sign(jwt.SigningMethodHS256, []byte("another-secret-that-is-long-enough!!")),
		"HS512":           sign(jwt.SigningMethodHS512, []byte(e.Deps.Config.Auth.JWTSecret)),
		"ES256 no JWKS":   sign(jwt.SigningMethodES256, ec),
		"swapped subject": strings.Join(parts, "."),
		"service role":    set("role", "service_role"),
		"anonymous":       set("is_anonymous", true),
		"no email":        set("email", ""),
		"bad subject":     set("sub", "1"),
	} {
		res := e.DoToken(t, token, "GET", "/v1/whoami", nil)
		if res.Status != 401 || res.ErrorCode() != "unauthenticated" {
			t.Errorf("%s: %d %s", name, res.Status, res.Body)
		}
	}
}

func TestClientCannotNameTheCaller(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	whoami(e)
	maya, noah := e.Member(t, "Maya"), e.Member(t, "Noah")
	r := httptest.NewRequest("GET", "/v1/whoami?profile_id="+noah.ID.String(), nil)
	r.Header.Set("Authorization", "Bearer "+maya.Token)
	r.Header.Set("X-Profile-Id", noah.ID.String())
	w := httptest.NewRecorder()
	e.Router().(http.Handler).ServeHTTP(w, r)
	var got who
	json.Unmarshal(w.Body.Bytes(), &got)
	if w.Code != 200 || got.ID != maya.ID {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
}

func TestProfileLifecycle(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	whoami(e)
	ctx := context.Background()
	subject := uuid.NewString()
	m := testkit.Member{Token: e.Token(subject, "New@Example.test", nil)}

	// Ten first requests at once still create one profile.
	var wg sync.WaitGroup
	ids := make([]uuid.UUID, 10)
	for i := range ids {
		wg.Go(func() {
			var v who
			json.Unmarshal(e.Do(t, m, "GET", "/v1/whoami", nil).Body, &v)
			ids[i] = v.ID
		})
	}
	wg.Wait()
	for _, id := range ids {
		if id == uuid.Nil || id != ids[0] {
			t.Fatalf("profiles differ: %v", ids)
		}
	}

	e.Clock.Advance(time.Minute)
	m.Token = e.Token(subject, "changed@example.test", nil)
	testkit.Call[who](t, e, m, "GET", "/v1/whoami", nil, 200)
	var email string
	var verified time.Time
	if err := e.Deps.DB.QueryRow(ctx, `SELECT email, email_verified_at FROM profiles WHERE id = $1`, ids[0]).Scan(&email, &verified); err != nil {
		t.Fatal(err)
	}
	if email != "changed@example.test" || e.Clock.Now().Sub(verified) > 30*time.Second {
		t.Fatalf("email %q verified %s", email, verified)
	}

	e.Exec(t, `UPDATE profiles SET suspended_at = now() WHERE id = $1`, ids[0])
	if res := e.Do(t, m, "GET", "/v1/whoami", nil); res.Status != 403 || res.ErrorCode() != "account_suspended" {
		t.Fatalf("suspended: %d %s", res.Status, res.Body)
	}
	e.Exec(t, `UPDATE profiles SET suspended_at = NULL, deleted_at = now() WHERE id = $1`, ids[0])
	if res := e.Do(t, m, "GET", "/v1/whoami", nil); res.Status != 401 || res.ErrorCode() != "account_deleted" {
		t.Fatalf("deleted: %d %s", res.Status, res.Body)
	}
	// Erased completely, with a token that has not expired yet.
	e.Exec(t, `INSERT INTO account_deletions (auth_subject) VALUES ($1)`, subject)
	e.Exec(t, `DELETE FROM profiles WHERE id = $1`, ids[0])
	if res := e.Do(t, m, "GET", "/v1/whoami", nil); res.ErrorCode() != "account_deleted" {
		t.Fatalf("erased: %d %s", res.Status, res.Body)
	}
}

func TestModeratorRoutesAreHidden(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	e.Router().Handle("GET /v1/moderation/x", auth.Moderator(httpx.Handle(func(context.Context, *http.Request) (any, error) { return nil, nil })))
	m := e.Member(t, "Maya")
	if res := e.Do(t, m, "GET", "/v1/moderation/x", nil); res.Status != 404 {
		t.Fatalf("member got %d", res.Status)
	}
	e.Exec(t, `UPDATE profiles SET role = 'moderator' WHERE id = $1`, m.ID)
	if res := e.Do(t, m, "GET", "/v1/moderation/x", nil); res.Status != 204 {
		t.Fatalf("moderator got %d", res.Status)
	}
}

// Hosted Supabase signs with asymmetric keys published as a JWKS.
func TestJWKS(t *testing.T) {
	t.Parallel()
	pool := testkit.DB(t)
	ec, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	rs, _ := rsa.GenerateKey(rand.Reader, 2048)
	b64 := func(b []byte) string { return base64.RawURLEncoding.EncodeToString(b) }
	point, err := ec.PublicKey.Bytes() // 0x04 || X || Y
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		json.NewEncoder(w).Encode(map[string]any{"keys": []map[string]string{
			{"kty": "EC", "crv": "P-256", "alg": "ES256", "use": "sig", "kid": "ec", "x": b64(point[1:33]), "y": b64(point[33:])},
			{"kty": "RSA", "alg": "RS256", "use": "sig", "kid": "rs", "n": b64(rs.N.Bytes()), "e": b64(big.NewInt(int64(rs.E)).Bytes())},
		}})
	}))
	t.Cleanup(server.Close)
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	const issuer = "https://project.supabase.co/auth/v1"
	service, err := auth.New(ctx, config.Auth{JWKSURL: server.URL, Issuer: issuer, Audience: "authenticated"}, pool, time.Now)
	if err != nil {
		t.Fatal(err)
	}
	mint := func(method jwt.SigningMethod, kid string, key any, extra ...jwt.MapClaims) string {
		claims := jwt.MapClaims{"sub": uuid.NewString(), "email": "a@example.test", "role": "authenticated",
			"iss": issuer, "aud": "authenticated", "exp": time.Now().Add(time.Hour).Unix()}
		for _, values := range extra {
			maps.Copy(claims, values)
		}
		token := jwt.NewWithClaims(method, claims)
		token.Header["kid"] = kid
		s, err := token.SignedString(key)
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	for name, token := range map[string]string{
		"ES256": mint(jwt.SigningMethodES256, "ec", ec), "RS256": mint(jwt.SigningMethodRS256, "rs", rs),
	} {
		if _, _, err := service.Authenticate(ctx, token); err != nil {
			t.Errorf("%s was refused: %v", name, err)
		}
	}
	t.Run("Google sessions use the Supabase identity", func(t *testing.T) {
		subject := uuid.NewString()
		google := jwt.MapClaims{
			"sub": subject, "email": "Maya@example.test",
			"app_metadata": map[string]any{"provider": "google", "providers": []string{"google", "email"}},
			// Editable metadata must never identify a caller or bypass onboarding.
			"user_metadata": map[string]any{"sub": "1234", "email": "other@example.test", "email_verified": true,
				"role": "moderator", "first_name": "Other", "onboarding_step": "done"},
		}
		login := func(values jwt.MapClaims) (auth.Caller, error) {
			c, _, err := service.Authenticate(ctx, mint(jwt.SigningMethodES256, "ec", ec, values))
			return c, err
		}
		member, err := login(google)
		if err != nil || member.Subject != subject || member.Email != "maya@example.test" ||
			member.Role != "member" || member.FirstName != "" || member.OnboardingStep != "eligibility" {
			t.Fatal("expected a new ordinary profile for the Supabase subject")
		}
		var verified bool
		if err := pool.QueryRow(ctx, "SELECT email_verified_at IS NOT NULL FROM profiles WHERE id=$1", member.ID).Scan(&verified); err != nil || !verified {
			t.Fatal("the confirmed Supabase email was not recorded")
		}
		linked, err := login(jwt.MapClaims{"sub": subject, "email": google["email"], "app_metadata": map[string]string{"provider": "email"}})
		if err != nil || linked.ID != member.ID {
			t.Fatal("a linked email login should resume the same profile")
		}
		google["sub"] = uuid.NewString()
		other, err := login(google)
		if err != nil || other.ID == member.ID {
			t.Fatal("different Supabase subjects must not merge on the basis of email")
		}
		google["email"] = ""
		if _, err := login(google); !errors.Is(err, auth.ErrUnauthenticated) {
			t.Fatal("editable Google metadata must not replace a missing email claim")
		}
	})
	// The classic confusion attack: HMAC keyed with the published public key.
	der, _ := x509.MarshalPKIXPublicKey(crypto.PublicKey(&rs.PublicKey))
	public := pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: der})
	stranger, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	for name, token := range map[string]string{
		"HS256 with the public key": mint(jwt.SigningMethodHS256, "rs", public),
		"unknown key id":            mint(jwt.SigningMethodES256, "nope", stranger),
		"another key":               mint(jwt.SigningMethodES256, "ec", stranger),
		"RS256 with the EC key id":  mint(jwt.SigningMethodRS256, "ec", rs),
	} {
		if _, _, err := service.Authenticate(ctx, token); !errors.Is(err, auth.ErrUnauthenticated) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// After a member moves to a new address, a session that is still open on another
// device carries the old one for up to an hour. It must not bring it back.
func TestOlderTokenDoesNotRestoreAnOldAddress(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	whoami(e)
	m := e.Member(t, "Maya")
	old := m
	e.Clock.Advance(time.Minute)
	m.Token = e.Token(m.Subject, "new@example.test", nil)
	testkit.Call[who](t, e, m, "GET", "/v1/whoami", nil, 200)
	e.Clock.Advance(time.Minute)
	if got := testkit.Call[who](t, e, old, "GET", "/v1/whoami", nil, 200); got.Email != "new@example.test" {
		t.Errorf("the caller is known as %q", got.Email)
	}
	var email string
	if err := e.Deps.DB.QueryRow(context.Background(), `SELECT email FROM profiles WHERE id = $1`, m.ID).Scan(&email); err != nil {
		t.Fatal(err)
	}
	if email != "new@example.test" {
		t.Fatalf("mail goes to %q again", email)
	}
}
