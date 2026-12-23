package config

import (
	"strings"
	"testing"
)

func env(m map[string]string) func(string) string { return func(k string) string { return m[k] } }

func production() map[string]string {
	return map[string]string{
		"APP_ENV": "production", "PUBLIC_URL": "https://alter.example", "DATABASE_URL": "postgres://u:p@db/alter",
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
