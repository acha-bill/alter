package config

import (
	"strings"
	"testing"
)

func env(m map[string]string) func(string) string { return func(k string) string { return m[k] } }

func TestCloudflareEmailConfig(t *testing.T) {
	const account = "0123456789abcdef0123456789abcdef"
	for _, tc := range []struct {
		name, id, token, resend string
		wantError               bool
	}{
		{"ready", account, "test-only", "", false},
		{"missing token", account, "", "", true},
		{"missing account", "", "test-only", "", true},
		{"invalid account", "../test", "test-only", "", true},
		{"ambiguous provider", account, "test-only", "re", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := production()
			m["CLOUDFLARE_EMAIL_ACCOUNT_ID"], m["CLOUDFLARE_EMAIL_API_TOKEN"], m["RESEND_API_KEY"] = tc.id, tc.token, tc.resend
			c, err := From(env(m))
			if (err != nil) != tc.wantError || (err != nil && strings.Contains(err.Error(), "test-only")) {
				t.Fatal("incorrect email configuration validation")
			}
			if err == nil && (c.Email.CloudflareAccountID != account || c.Email.CloudflareAPIToken != tc.token || c.Email.Disabled) {
				t.Fatal("Cloudflare not selected")
			}
		})
	}
}

func production() map[string]string {
	return map[string]string{
		"APP_ENV": "production", "PUBLIC_URL": "https://alter.example", "DATABASE_URL": "postgres://u:p@db/alter",
		"HASH_KEY":            "a-made-up-hash-key-with-enough-characters",
		"SUPABASE_JWKS_URL":   "https://x.supabase.co/auth/v1/.well-known/jwks.json",
		"SUPABASE_JWT_ISSUER": "https://x.supabase.co/auth/v1", "SUPABASE_ADMIN_URL": "https://x.supabase.co/auth/v1",
		"SUPABASE_SERVICE_ROLE_KEY": "key", "S3_ENDPOINT": "https://bucket.example", "S3_BUCKET": "b",
		"S3_ACCESS_KEY_ID": "a", "S3_SECRET_ACCESS_KEY": "s", "RESEND_API_KEY": "re", "EMAIL_FROM": "Say Hi For Me <a@alter.example>",
	}
}

func TestDevelopmentNeedsOnlyAppEnv(t *testing.T) {
	c, err := From(env(map[string]string{"APP_ENV": "development"}))
	if err != nil {
		t.Fatal(err)
	}
	if c.AgentEngine() != "rules" || c.BillingEnabled() || c.Auth.ServiceRoleKey == "" {
		t.Fatalf("unexpected development defaults: engine=%s billing=%v", c.AgentEngine(), c.BillingEnabled())
	}
}

func TestProductionAcceptsCompleteSettings(t *testing.T) {
	if _, err := From(env(production())); err != nil {
		t.Fatal(err)
	}
}

func TestSupabaseProject(t *testing.T) {
	const origin = "https://x.supabase.co"
	const issuer = origin + "/auth/v1"
	for _, mode := range []string{Development, Test, Staging, Production} {
		t.Run(mode, func(t *testing.T) {
			m := production()
			m["APP_ENV"] = mode
			m["PUBLIC_AUTH_URL"] = origin + "/"
			m["LOCAL_AUTH_ADMIN_URL"] = "http://auth:9999"
			// Matching explicit values remain valid during an upgrade.
			if _, err := From(env(m)); err != nil {
				t.Fatal(err)
			}
			for _, name := range []string{"SUPABASE_JWT_ISSUER", "SUPABASE_ADMIN_URL", "SUPABASE_JWKS_URL"} {
				delete(m, name)
			}
			m["SUPABASE_SERVICE_ROLE_KEY"] = ""
			if mode == Staging || mode == Production {
				if _, err := From(env(m)); err == nil || !strings.Contains(err.Error(), "SUPABASE_SERVICE_ROLE_KEY") {
					t.Fatal("a hosted deployment still needs credentials to erase sign-ins")
				}
				m["SUPABASE_SERVICE_ROLE_KEY"] = "sb_secret_test"
			}
			cfg, err := From(env(m))
			if err != nil {
				t.Fatal(err)
			}
			a := cfg.Auth
			if a.Issuer != issuer || a.AdminURL != issuer || a.JWKSURL != issuer+"/.well-known/jwks.json" ||
				a.Audience != "authenticated" || a.JWTSecret != "" || a.ServiceRoleKey != m["SUPABASE_SERVICE_ROLE_KEY"] {
				t.Fatal("incorrect hosted auth settings or leaked standalone defaults")
			}
		})
	}
}

func TestSupabaseProjectRefusals(t *testing.T) {
	for _, tc := range []struct{ key, value string }{
		{"PUBLIC_AUTH_URL", "http://x.supabase.co"},
		{"PUBLIC_AUTH_URL", "https://user:password@x.supabase.co"},
		{"PUBLIC_AUTH_URL", "https://x.supabase.co/auth/v1"},
		{"PUBLIC_AUTH_URL", "https://x.supabase.co/?query"},
		{"PUBLIC_AUTH_URL", "https://x.supabase.co#fragment"},
		{"PUBLIC_AUTH_URL", "https://:443"},
		{"SUPABASE_JWT_ISSUER", "https://other.supabase.co/auth/v1"},
		{"SUPABASE_ADMIN_URL", "http://auth:9999"},
		{"SUPABASE_JWKS_URL", "https://other.supabase.co/auth/v1/.well-known/jwks.json"},
		{"SUPABASE_JWT_AUDIENCE", "other-audience"},
		{"SUPABASE_JWT_SECRET", DevJWTSecret},
		{"SUPABASE_JWT_SECRET", strings.Repeat("s", 32)},
		{"SUPABASE_SERVICE_ROLE_KEY", "sb_publishable_test"},
		{"SUPABASE_SERVICE_ROLE_KEY", "dev-only-placeholder"},
	} {
		t.Run(tc.key, func(t *testing.T) {
			m := map[string]string{"APP_ENV": Development, "PUBLIC_AUTH_URL": "https://x.supabase.co"}
			m[tc.key] = tc.value
			_, err := From(env(m))
			if err == nil || !strings.Contains(err.Error(), tc.key) || strings.Contains(err.Error(), tc.value) {
				t.Fatalf("expected a value-free configuration error naming %s", tc.key)
			}
		})
	}
}

func TestStandaloneSupabaseAuth(t *testing.T) {
	m := map[string]string{"APP_ENV": Development, "LOCAL_AUTH_ADMIN_URL": "http://auth:9999"}
	c, err := From(env(m))
	if err != nil || c.Auth.AdminURL != m["LOCAL_AUTH_ADMIN_URL"] || c.Auth.JWTSecret != DevJWTSecret || c.Auth.ServiceRoleKey == "" {
		t.Fatal("local GoTrue defaults did not work")
	}
	m["SUPABASE_JWKS_URL"] = "https://x.supabase.co/auth/v1/.well-known/jwks.json"
	m["SUPABASE_JWT_SECRET"] = DevJWTSecret
	if _, err := From(env(m)); err == nil || !strings.Contains(err.Error(), "SUPABASE_JWT_SECRET") {
		t.Fatal("explicit JWKS settings must not allow the local JWT secret")
	}
	m = production()
	delete(m, "SUPABASE_JWKS_URL")
	m["SUPABASE_JWT_SECRET"] = strings.Repeat("s", 32)
	c, err = From(env(m))
	if err != nil || c.Auth.JWTSecret != m["SUPABASE_JWT_SECRET"] || c.Auth.JWKSURL != "" {
		t.Fatal("legacy standalone JWT settings did not work")
	}
}

func TestRefusals(t *testing.T) {
	for name, tc := range map[string]struct {
		key, value, want string
	}{
		"no environment":     {"APP_ENV", "", "APP_ENV is required"},
		"unknown env":        {"APP_ENV", "prod", "APP_ENV must be"},
		"seed members":       {"SEED_MEMBERS", "true", "SEED_MEMBERS is only allowed"},
		"autopilot":          {"SEED_AUTOPILOT", "true", "SEED_AUTOPILOT is only allowed"},
		"missing database":   {"DATABASE_URL", "", "DATABASE_URL is required"},
		"dev database":       {"DATABASE_URL", DevDatabaseURL, "development-only"},
		"dev storage secret": {"S3_SECRET_ACCESS_KEY", DevS3SecretKey, "development-only"},
		"dev jwt secret":     {"SUPABASE_JWT_SECRET", DevJWTSecret, "development-only"},
		"no token keys":      {"SUPABASE_JWKS_URL", "", "SUPABASE_JWKS_URL"},
		"plain http":         {"PUBLIC_URL", "http://alter.example", "must use https"},
		"no email provider":  {"RESEND_API_KEY", "", "RESEND_API_KEY is required"},
		"half of Stripe":     {"STRIPE_PRICE_ID", "price_1", "together"},
		"test Stripe":        {"STRIPE_SECRET_KEY", "sk_test_1", "STRIPE_ALLOW_TEST"},
		"no hash key":        {"HASH_KEY", "", "HASH_KEY is required"},
		"dev hash key":       {"HASH_KEY", DevHashKey, "development-only"},
		"short hash key":     {"HASH_KEY", "short-hash-key", "at least 32"},
		"bucket style":       {"S3_URL_STYLE", "host-style", "S3_URL_STYLE must be"},
		"plain file proxy":   {"S3_BROWSER_URL", "http://app.example/files", "S3_BROWSER_URL must use https"},
		"file proxy user":    {"S3_BROWSER_URL", "https://user@app.example/files", "S3_BROWSER_URL must not contain"},
		"file proxy query":   {"S3_BROWSER_URL", "https://app.example/files?a=b", "S3_BROWSER_URL must not contain"},
		"file proxy hash":    {"S3_BROWSER_URL", "https://app.example/files#hash", "S3_BROWSER_URL must not contain"},
		"open database":      {"DATABASE_URL", "postgres://u:p@db.example.com/alter", "sslmode=require"},
		"database prefers":   {"DATABASE_URL", "postgres://u:p@db.example.com/alter?sslmode=prefer", "sslmode=require"},
		"open public IP":     {"DATABASE_URL", "postgres://u:p@203.0.113.7/alter?sslmode=disable", "sslmode=require"},
		"one open host":      {"DATABASE_URL", "postgres://u:p@db,db.example.com/alter?sslmode=disable", "sslmode=require"},
		"broken database":    {"DATABASE_URL", "postgres://u:p@db.example.com:port/alter", "not a valid"},
		"live Stripe":        {"STRIPE_SECRET_KEY", "sk_live_1", "STRIPE_LIVE_ENABLED"},
		"model missing":      {"OPENAI_API_KEY", "sk", "OPENAI_MODEL"},
	} {
		t.Run(name, func(t *testing.T) {
			m := production()
			m[tc.key] = tc.value
			_, err := From(env(m))
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("want an error containing %q, got %v", tc.want, err)
			}
			if len(tc.value) > 8 && strings.Contains(err.Error(), tc.value) {
				t.Fatal("the error repeats a configured value")
			}
		})
	}
}

func TestProductionAcceptsSafeVariants(t *testing.T) {
	for _, change := range []map[string]string{
		{"DATABASE_URL": "postgres://u:p@db.example.com/alter?sslmode=require"},
		{"DATABASE_URL": "postgres://u:p@db.example.com/alter?sslmode=verify-full"},
		{"DATABASE_URL": "postgres://u:p@postgres.railway.internal:5432/alter"},
		{"DATABASE_URL": "postgres://u:p@10.1.2.3/alter?sslmode=disable"},
		{"DATABASE_URL": "postgres://u:p@[fd12::1]:5432/alter?sslmode=disable"},
		{"DATABASE_URL": "host=/var/run/postgresql dbname=alter"},
		{"S3_URL_STYLE": "virtual"}, {"S3_URL_STYLE": "path"},
		{"S3_URL_STYLE": "virtual", "S3_BROWSER_URL": "https://app.example/files/"},
		{"STRIPE_SECRET_KEY": "sk_test_1", "STRIPE_WEBHOOK_SECRET": "w", "STRIPE_PRICE_ID": "p", "STRIPE_ALLOW_TEST": "true"},
	} {
		m := production()
		for k, v := range change {
			m[k] = v
		}
		c, err := From(env(m))
		if err != nil {
			t.Errorf("%v: %v", change, err)
		}
		if c.S3.Virtual != (change["S3_URL_STYLE"] == "virtual") {
			t.Errorf("%v: virtual is %v", change, c.S3.Virtual)
		}
		if c.S3.BrowserURL != strings.TrimRight(change["S3_BROWSER_URL"], "/") || c.S3.PublicURL != c.S3.Endpoint {
			t.Error("browser proxy must be optional and leave the signing endpoint unchanged")
		}
	}
}

func TestIntroductionPriority(t *testing.T) {
	for input, want := range map[string]int{"": 60, "0": 0, " 39 ": 39, "60": 60, "100": 100} {
		cfg, err := From(env(map[string]string{"APP_ENV": "development", "INTRODUCTION_PRIORITY": input}))
		if err != nil || cfg.IntroductionPriority != want {
			t.Fatalf("priority %q: got %d, %v, want %d", input, cfg.IntroductionPriority, err, want)
		}
	}
	for _, input := range []string{"-1", "101", "0.5", "urgent"} {
		m := production()
		m["INTRODUCTION_PRIORITY"] = input
		if _, err := From(env(m)); err == nil || !strings.Contains(err.Error(), "INTRODUCTION_PRIORITY") {
			t.Fatalf("accepted invalid priority %q or missed diagnostic: %v", input, err)
		}
	}
}

func TestEmailDeliveryRequiresExplicitOptOut(t *testing.T) {
	for _, mode := range []string{Staging, Production} {
		m := production()
		m["APP_ENV"] = mode
		delete(m, "EMAIL_FROM")
		delete(m, "RESEND_API_KEY")
		for _, delivery := range []string{"", "on"} {
			m["EMAIL_DELIVERY"] = delivery
			if _, err := From(env(m)); err == nil || !strings.Contains(err.Error(), "EMAIL_FROM") || !strings.Contains(err.Error(), "RESEND_API_KEY") {
				t.Fatalf("%s must require email credentials by default and when enabled", mode)
			}
		}
		m["EMAIL_DELIVERY"] = "off"
		c, err := From(env(m))
		if err != nil || !c.Email.Disabled {
			t.Fatalf("%s in-app only: %v", mode, err)
		}
		delete(m, "SUPABASE_SERVICE_ROLE_KEY")
		if _, err := From(env(m)); err == nil || !strings.Contains(err.Error(), "SUPABASE_SERVICE_ROLE_KEY") {
			t.Fatal("email opt-out must not disable account erasure checks")
		}
	}
	m := production()
	m["EMAIL_DELIVERY"] = "of"
	if _, err := From(env(m)); err == nil || !strings.Contains(err.Error(), "EMAIL_DELIVERY") {
		t.Fatal("unknown delivery mode must fail startup")
	}
	m["EMAIL_DELIVERY"], m["SMTP_ADDR"] = "off", "localhost:1025"
	for _, mode := range []string{Production, Development} {
		m["APP_ENV"] = mode
		if c, err := From(env(m)); err != nil || c.Email != (Email{Disabled: true}) {
			t.Fatalf("disabled mode must ignore mail credentials and local defaults: %v", err)
		}
	}
}
