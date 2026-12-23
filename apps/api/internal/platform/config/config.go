// Package config reads and validates the environment. Development fills in
// clearly named defaults. Every other environment must set its own values.
package config

import (
	"errors"
	"fmt"
	"net/netip"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

const (
	Development = "development"
	Test        = "test"
	Staging     = "staging"
	Production  = "production"
)

// Development-only defaults. Load refuses them outside development and test.
const (
	DevDatabaseURL = "postgres://alter:dev-only-db@127.0.0.1:55432/alter?sslmode=disable"
	DevJWTSecret   = "dev-only-jwt-secret-never-use-outside-this-machine"
	DevS3AccessKey = "dev-only-access"
	DevS3SecretKey = "dev-only-storage-secret"
	devMarker      = "dev-only"
)

type Config struct {
	Env         string
	Port        int
	PublicURL   string // the origin members open, without a trailing slash
	DatabaseURL string
	LogLevel    string

	// TrustedProxies are the networks whose X-Forwarded-For header is believed.
	TrustedProxies []netip.Prefix

	Auth   Auth
	S3     S3
	OpenAI OpenAI
	Stripe Stripe
	Email  Email

	SeedMembers   bool // `alter migrate` also creates synthetic members
	SeedAutopilot bool // synthetic members answer introductions and messages
}

// Auth describes Supabase Auth. HS256 tokens are checked against JWTSecret and
// RS256 or ES256 tokens against JWKSURL. An algorithm with no key is refused.
type Auth struct {
	JWTSecret      string
	JWKSURL        string
	Issuer         string
	Audience       string
	AdminURL       string // server-to-server base for /admin/users
	ServiceRoleKey string // never send to a browser
}

type S3 struct {
	Endpoint  string // used by the server; may include a path such as /files
	PublicURL string // used in signed URLs handed to browsers; may include a path
	Region    string
	Bucket    string
	AccessKey string
	SecretKey string
}

type OpenAI struct {
	APIKey string
	Model  string
}

type Stripe struct {
	SecretKey     string
	WebhookSecret string
	PriceID       string
}

type Email struct {
	From         string
	ResendAPIKey string
	SMTPAddr     string // used when there is no Resend key
}

func (c Config) IsProduction() bool { return c.Env == Production }

// BillingEnabled reports whether Stripe is configured.
func (c Config) BillingEnabled() bool { return c.Stripe.SecretKey != "" }

// AgentEngine is "openai" when a key is set and "rules" otherwise.
func (c Config) AgentEngine() string {
	if c.OpenAI.APIKey != "" {
		return "openai"
	}
	return "rules"
}

// Load reads the process environment.
func Load() (Config, error) { return From(os.Getenv) }

// From reads configuration through getenv and reports every problem at once.
// Messages name variables and never include their values.
func From(getenv func(string) string) (Config, error) {
	var errs []error
	fail := func(format string, args ...any) { errs = append(errs, fmt.Errorf(format, args...)) }
	get := func(key string) string { return strings.TrimSpace(getenv(key)) }

	env := get("APP_ENV")
	if env == "" {
		// Forgetting APP_ENV must never relax a hosted service.
		return Config{}, errors.New("APP_ENV is required: development, test, staging or production")
	}
	switch env {
	case Development, Test, Staging, Production:
	default:
		return Config{}, errors.New("APP_ENV must be development, test, staging or production")
	}
	local := env == Development || env == Test

	required := func(key, dev string) string {
		v := get(key)
		if v == "" && local {
			return dev
		}
		if v == "" {
			fail("%s is required in %s", key, env)
		} else if !local && strings.Contains(v, devMarker) {
			fail("%s still has a development-only value", key)
		}
		return v
	}
	optional := func(key, fallback string) string {
		if v := get(key); v != "" {
			return v
		}
		return fallback
	}
	flag := func(key string) bool {
		v := get(key)
		if v == "" {
			return false
		}
		b, err := strconv.ParseBool(v)
		if err != nil {
			fail("%s must be true or false", key)
		}
		return b
	}

	c := Config{
		Env:         env,
		PublicURL:   strings.TrimRight(required("PUBLIC_URL", "http://localhost:8088"), "/"),
		DatabaseURL: required("DATABASE_URL", DevDatabaseURL),
		LogLevel:    optional("LOG_LEVEL", "info"),
		Auth: Auth{
			JWTSecret:      get("SUPABASE_JWT_SECRET"),
			JWKSURL:        get("SUPABASE_JWKS_URL"),
			Issuer:         required("SUPABASE_JWT_ISSUER", "http://localhost:8088/auth/v1"),
			Audience:       optional("SUPABASE_JWT_AUDIENCE", "authenticated"),
			AdminURL:       strings.TrimRight(required("SUPABASE_ADMIN_URL", "http://localhost:8088/auth/v1"), "/"),
			ServiceRoleKey: get("SUPABASE_SERVICE_ROLE_KEY"),
		},
		S3: S3{
			Endpoint:  strings.TrimRight(required("S3_ENDPOINT", "http://localhost:8088/files"), "/"),
			Region:    optional("S3_REGION", "us-east-1"),
			Bucket:    required("S3_BUCKET", "alter"),
			AccessKey: required("S3_ACCESS_KEY_ID", DevS3AccessKey),
			SecretKey: required("S3_SECRET_ACCESS_KEY", DevS3SecretKey),
		},
		OpenAI: OpenAI{APIKey: get("OPENAI_API_KEY"), Model: get("OPENAI_MODEL")},
		Stripe: Stripe{
			SecretKey:     get("STRIPE_SECRET_KEY"),
			WebhookSecret: get("STRIPE_WEBHOOK_SECRET"),
			PriceID:       get("STRIPE_PRICE_ID"),
		},
		Email: Email{
			From:         required("EMAIL_FROM", "Alter <hello@alter.test>"),
			ResendAPIKey: get("RESEND_API_KEY"),
			SMTPAddr:     get("SMTP_ADDR"),
		},
		SeedMembers:   flag("SEED_MEMBERS"),
		SeedAutopilot: flag("SEED_AUTOPILOT"),
	}
	c.S3.PublicURL = strings.TrimRight(optional("S3_PUBLIC_URL", c.S3.Endpoint), "/")

	port, err := strconv.Atoi(optional("PORT", "8080"))
	if err != nil || port < 1 || port > 65535 {
		fail("PORT must be a port number")
	}
	c.Port = port

	for _, cidr := range strings.Split(optional("TRUSTED_PROXIES", "127.0.0.0/8,::1/128,10.0.0.0/8,172.16.0.0/12,192.168.0.0/16,100.64.0.0/10,fc00::/7"), ",") {
		p, err := netip.ParsePrefix(strings.TrimSpace(cidr))
		if err != nil {
			fail("TRUSTED_PROXIES must be a comma-separated list of networks such as 10.0.0.0/8")
			break
		}
		c.TrustedProxies = append(c.TrustedProxies, p)
	}

	for key, raw := range map[string]string{
		"PUBLIC_URL": c.PublicURL, "S3_ENDPOINT": c.S3.Endpoint, "S3_PUBLIC_URL": c.S3.PublicURL,
		"SUPABASE_JWT_ISSUER": c.Auth.Issuer, "SUPABASE_ADMIN_URL": c.Auth.AdminURL, "SUPABASE_JWKS_URL": c.Auth.JWKSURL,
	} {
		if raw == "" {
			continue // reported above when required
		}
		u, err := url.Parse(raw)
		if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
			fail("%s must be an http or https URL", key)
			continue
		}
		if !local && u.Scheme != "https" && key != "S3_ENDPOINT" {
			fail("%s must use https in %s", key, env)
		}
	}

	if local {
		if c.Auth.JWTSecret == "" && c.Auth.JWKSURL == "" {
			c.Auth.JWTSecret = DevJWTSecret
		}
		if c.Auth.ServiceRoleKey == "" && c.Auth.JWTSecret != "" {
			c.Auth.ServiceRoleKey = devServiceRoleKey(c.Auth)
		}
		if c.Email.ResendAPIKey == "" && c.Email.SMTPAddr == "" {
			c.Email.SMTPAddr = "127.0.0.1:1025"
		}
	} else {
		if c.Auth.JWTSecret == "" && c.Auth.JWKSURL == "" {
			fail("set SUPABASE_JWKS_URL, or SUPABASE_JWT_SECRET for a legacy project")
		}
		if strings.Contains(c.Auth.JWTSecret, devMarker) {
			fail("SUPABASE_JWT_SECRET still has a development-only value")
		}
		if c.Auth.ServiceRoleKey == "" {
			fail("SUPABASE_SERVICE_ROLE_KEY is required in %s to erase deleted accounts", env)
		}
		if c.Email.ResendAPIKey == "" {
			fail("RESEND_API_KEY is required in %s", env)
		}
	}
	if s := c.Auth.JWTSecret; s != "" && len(s) < 32 {
		fail("SUPABASE_JWT_SECRET must have at least 32 characters")
	}
	if c.SeedMembers && env != Development {
		fail("SEED_MEMBERS is only allowed when APP_ENV=development")
	}
	if c.SeedAutopilot && env != Development {
		fail("SEED_AUTOPILOT is only allowed when APP_ENV=development")
	}
	if c.OpenAI.APIKey != "" && c.OpenAI.Model == "" {
		fail("OPENAI_MODEL is required with OPENAI_API_KEY")
	}
	s := c.Stripe
	if set := (s.SecretKey != "") || (s.WebhookSecret != "") || (s.PriceID != ""); set &&
		(s.SecretKey == "" || s.WebhookSecret == "" || s.PriceID == "") {
		fail("set STRIPE_SECRET_KEY, STRIPE_WEBHOOK_SECRET and STRIPE_PRICE_ID together, or none of them")
	}
	if strings.HasPrefix(s.SecretKey, "sk_live_") || strings.HasPrefix(s.SecretKey, "rk_live_") {
		if env != Production {
			fail("STRIPE_SECRET_KEY is a live key: use a test key in %s", env)
		} else if !flag("STRIPE_LIVE_ENABLED") {
			fail("STRIPE_SECRET_KEY is a live key: set STRIPE_LIVE_ENABLED=true once live billing is approved")
		}
	}
	return c, errors.Join(errs...)
}

// devServiceRoleKey signs the admin token that a local auth server accepts.
func devServiceRoleKey(a Auth) string {
	key, _ := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{
		"role": "service_role", "iss": a.Issuer, "aud": a.Audience,
		"exp": time.Now().AddDate(1, 0, 0).Unix(),
	}).SignedString([]byte(a.JWTSecret))
	return key
}
