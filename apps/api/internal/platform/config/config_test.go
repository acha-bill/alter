package config

import (
	"strings"
	"testing"
)

func env(m map[string]string) func(string) string { return func(k string) string { return m[k] } }

func production() map[string]string {
	return map[string]string{
		"APP_ENV": "production", "PUBLIC_URL": "https://alter.example", "DATABASE_URL": "postgres://u:p@db/alter",
		"HASH_KEY":            "a-made-up-hash-key-with-enough-characters",
		"SUPABASE_JWKS_URL":   "https://x.supabase.co/auth/v1/.well-known/jwks.json",
		"SUPABASE_JWT_ISSUER": "https://x.supabase.co/auth/v1", "SUPABASE_ADMIN_URL": "https://x.supabase.co/auth/v1",
		"SUPABASE_SERVICE_ROLE_KEY": "key", "S3_ENDPOINT": "https://bucket.example", "S3_BUCKET": "b",
		"S3_ACCESS_KEY_ID": "a", "S3_SECRET_ACCESS_KEY": "s", "RESEND_API_KEY": "re", "EMAIL_FROM": "Alter <a@alter.example>",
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
