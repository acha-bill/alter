// Package config reads and validates the environment. Development fills in
// clearly named defaults. Every other environment must set its own values.
package config

import (
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/jackc/pgx/v5/pgconn"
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
	DevHashKey     = "dev-only-hash-key-never-use-outside-this-machine"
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

	Auth    Auth
	S3      S3
	OpenAI  OpenAI
	Stripe  Stripe
	Email   Email
	WebPush WebPush

	IntroductionPriority int // 0–100, shared by all island conversations

	SeedMembers   bool // `alter migrate` also creates synthetic members
	SeedAutopilot bool // synthetic members answer introductions and messages
}

// Auth describes Supabase Auth. HS256 tokens are checked against JWTSecret and
// RS256 or ES256 tokens against JWKSURL. An algorithm with no key is refused.
type Auth struct {
	TurnstileSecret string // server only, empty disables the challenge
	TurnstileHost   string // derived from PUBLIC_URL
	JWTSecret       string
	JWKSURL         string
	Issuer          string
	Audience        string
	AdminURL        string // server-to-server base for /admin/users
	ServiceRoleKey  string // never send to a browser
	HashKey         string // keys the hash that recognises a blocked person's address
}

// SignAdmin authorizes a request to the admin API. A new secret key is not a token,
// so it belongs in apikey only. A legacy service_role key goes in both headers.
func (a Auth) SignAdmin(r *http.Request) {
	r.Header.Set("apikey", a.ServiceRoleKey)
	if !strings.HasPrefix(a.ServiceRoleKey, "sb_secret_") {
		r.Header.Set("Authorization", "Bearer "+a.ServiceRoleKey)
	}
}

type S3 struct {
	Endpoint   string // used by the server; may include a path such as /files
	PublicURL  string // host used to sign browser requests, with an optional path prefix
	BrowserURL string // optional reverse proxy that restores the signed host and path
	Region     string
	Bucket     string
	AccessKey  string
	SecretKey  string
	Virtual    bool // the bucket is part of the host name instead of the path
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
	Disabled            bool // EMAIL_DELIVERY=off leaves inbox and device delivery available
	From                string
	ResendAPIKey        string
	CloudflareAccountID string
	CloudflareAPIToken  string
	SMTPAddr            string // local development only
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

	// The browser and API must use the same project. An explicit endpoint
	// from an older deployment may agree with the project but never override it.
	project := get("PUBLIC_AUTH_URL")
	if project != "" {
		u, err := url.Parse(project)
		if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil ||
			strings.TrimSuffix(project, "/") != "https://"+u.Host {
			fail("PUBLIC_AUTH_URL must be an HTTPS origin without credentials, path, query or fragment")
		}
	}
	authEndpoint := func(key, suffix, fallback string) string {
		if project == "" {
			if fallback == "" {
				return get(key)
			}
			return required(key, fallback)
		}
		target := strings.TrimSuffix(project, "/") + "/auth/v1" + suffix
		if explicit := get(key); explicit != "" && strings.TrimSuffix(explicit, "/") != target {
			fail("%s must match PUBLIC_AUTH_URL", key)
		}
		return target
	}
	const localAuth = "http://localhost:8088/auth/v1"
	c := Config{
		Env:         env,
		PublicURL:   strings.TrimRight(required("PUBLIC_URL", "http://localhost:8088"), "/"),
		DatabaseURL: required("DATABASE_URL", DevDatabaseURL),
		LogLevel:    optional("LOG_LEVEL", "info"),
		Auth: Auth{
			TurnstileSecret: get("TURNSTILE_SECRET"),
			JWTSecret:       get("SUPABASE_JWT_SECRET"),
			JWKSURL:         authEndpoint("SUPABASE_JWKS_URL", "/.well-known/jwks.json", ""),
			Issuer:          authEndpoint("SUPABASE_JWT_ISSUER", "", localAuth),
			Audience:        optional("SUPABASE_JWT_AUDIENCE", "authenticated"),
			AdminURL:        strings.TrimRight(authEndpoint("SUPABASE_ADMIN_URL", "", optional("LOCAL_AUTH_ADMIN_URL", localAuth)), "/"),
			ServiceRoleKey:  get("SUPABASE_SERVICE_ROLE_KEY"),
			HashKey:         required("HASH_KEY", DevHashKey),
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
		SeedMembers:   flag("SEED_MEMBERS"),
		SeedAutopilot: flag("SEED_AUTOPILOT"),
	}
	push, err := webPushConfig(get)
	if err != nil {
		errs = append(errs, err)
	}
	c.WebPush = push
	switch get("EMAIL_DELIVERY") {
	case "", "on":
		c.Email = Email{
			From:                required("EMAIL_FROM", "Say Hi For Me <hello@alter.test>"),
			ResendAPIKey:        get("RESEND_API_KEY"),
			CloudflareAccountID: get("CLOUDFLARE_EMAIL_ACCOUNT_ID"),
			CloudflareAPIToken:  get("CLOUDFLARE_EMAIL_API_TOKEN"),
			SMTPAddr:            get("SMTP_ADDR"),
		}
		if c.Email.CloudflareAccountID != "" || c.Email.CloudflareAPIToken != "" {
			if decoded, err := hex.DecodeString(c.Email.CloudflareAccountID); err != nil || len(decoded) != 16 || c.Email.CloudflareAPIToken == "" {
				fail("set a valid CLOUDFLARE_EMAIL_ACCOUNT_ID and CLOUDFLARE_EMAIL_API_TOKEN together")
			}
			if c.Email.ResendAPIKey != "" {
				fail("choose one email provider, Cloudflare or Resend")
			}
		}
	case "off":
		c.Email.Disabled = true
	default:
		fail("EMAIL_DELIVERY must be on or off")
	}
	priority, err := strconv.Atoi(optional("INTRODUCTION_PRIORITY", "60"))
	if err != nil || priority < 0 || priority > 100 {
		fail("INTRODUCTION_PRIORITY must be an integer from 0 to 100")
	}
	c.IntroductionPriority = priority
	c.S3.PublicURL = strings.TrimRight(optional("S3_PUBLIC_URL", c.S3.Endpoint), "/")
	c.S3.BrowserURL = strings.TrimRight(get("S3_BROWSER_URL"), "/")

	switch get("S3_URL_STYLE") {
	case "", "path":
	case "virtual":
		c.S3.Virtual = true
	default:
		fail("S3_URL_STYLE must be path or virtual")
	}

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
		"PUBLIC_URL": c.PublicURL, "S3_ENDPOINT": c.S3.Endpoint, "S3_PUBLIC_URL": c.S3.PublicURL, "S3_BROWSER_URL": c.S3.BrowserURL,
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
		if key == "PUBLIC_URL" {
			c.Auth.TurnstileHost = strings.ToLower(u.Hostname())
			if c.Auth.TurnstileSecret != "" && c.Auth.TurnstileHost == "" {
				fail("PUBLIC_URL needs a hostname for Turnstile")
			}
		}
		if !local && u.Scheme != "https" && key != "S3_ENDPOINT" {
			fail("%s must use https in %s", key, env)
		}
		if key == "S3_BROWSER_URL" && (u.User != nil || strings.ContainsAny(raw, "?#")) {
			fail("S3_BROWSER_URL must not contain credentials, a query or a fragment")
		}
	}

	if flag("TURNSTILE_ENABLED") && c.Auth.TurnstileSecret == "" {
		fail("TURNSTILE_SECRET is required when TURNSTILE_ENABLED is true")
	}
	if c.Auth.JWKSURL != "" && c.Auth.JWTSecret != "" {
		fail("SUPABASE_JWT_SECRET must be empty when verifying Supabase signing keys")
	}
	if key := c.Auth.ServiceRoleKey; c.Auth.JWKSURL != "" && (strings.Contains(key, devMarker) || strings.HasPrefix(key, "sb_publishable_")) {
		fail("SUPABASE_SERVICE_ROLE_KEY must be a server key for the hosted project")
	}
	if project != "" && c.Auth.Audience != "authenticated" {
		fail("SUPABASE_JWT_AUDIENCE must be authenticated with PUBLIC_AUTH_URL")
	}
	if local {
		if c.Auth.JWTSecret == "" && c.Auth.JWKSURL == "" {
			c.Auth.JWTSecret = DevJWTSecret
		}
		if c.Auth.ServiceRoleKey == "" && c.Auth.JWTSecret != "" && c.Auth.JWKSURL == "" {
			c.Auth.ServiceRoleKey = devServiceRoleKey(c.Auth)
		}
		if !c.Email.Disabled && c.Email.ResendAPIKey == "" && c.Email.CloudflareAPIToken == "" && c.Email.SMTPAddr == "" {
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
		if !c.Email.Disabled && c.Email.ResendAPIKey == "" && c.Email.CloudflareAPIToken == "" {
			fail("RESEND_API_KEY is required in %s unless Cloudflare Email Sending is configured", env)
		}
	}
	if s := c.Auth.HashKey; s != "" && len(s) < 32 {
		fail("HASH_KEY must have at least 32 characters")
	}
	if env == Production && c.DatabaseURL != "" {
		if secure, err := databaseIsSecure(c.DatabaseURL); err != nil {
			fail("DATABASE_URL is not a valid PostgreSQL address")
		} else if !secure {
			fail("DATABASE_URL has a public host: add sslmode=require, or use the private address")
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
	if allowed := flag("STRIPE_ALLOW_TEST"); !allowed && env == Production &&
		(strings.HasPrefix(s.SecretKey, "sk_test_") || strings.HasPrefix(s.SecretKey, "rk_test_")) {
		fail("STRIPE_SECRET_KEY is a test key: use a live key, or set STRIPE_ALLOW_TEST=true to take test payments only")
	}
	return c, errors.Join(errs...)
}

// databaseIsSecure reports whether every connection is encrypted or stays on a
// private network. "prefer" is not enough: it falls back to an open connection.
func databaseIsSecure(address string) (bool, error) {
	cfg, err := pgconn.ParseConfig(address)
	if err != nil {
		return false, err
	}
	if cfg.TLSConfig == nil && !internalHost(cfg.Host) {
		return false, nil
	}
	for _, f := range cfg.Fallbacks {
		if f.TLSConfig == nil && !internalHost(f.Host) {
			return false, nil
		}
	}
	return true, nil
}

var sharedNetwork = netip.MustParsePrefix("100.64.0.0/10")

// internalHost accepts a socket, a private address and a name that no public DNS
// serves, such as db or postgres.railway.internal.
func internalHost(host string) bool {
	if strings.HasPrefix(host, "/") {
		return true
	}
	if ip, err := netip.ParseAddr(host); err == nil {
		ip = ip.Unmap()
		return ip.IsPrivate() || ip.IsLoopback() || ip.IsLinkLocalUnicast() || sharedNetwork.Contains(ip)
	}
	host = strings.ToLower(strings.TrimSuffix(host, "."))
	return !strings.Contains(host, ".") || strings.HasSuffix(host, ".internal") ||
		strings.HasSuffix(host, ".local") || strings.HasSuffix(host, ".localhost")
}

// devServiceRoleKey signs the admin token that a local auth server accepts.
func devServiceRoleKey(a Auth) string {
	key, _ := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{
		"role": "service_role", "iss": a.Issuer, "aud": a.Audience,
		"exp": time.Now().AddDate(1, 0, 0).Unix(),
	}).SignedString([]byte(a.JWTSecret))
	return key
}
