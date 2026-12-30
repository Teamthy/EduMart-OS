// Package config reads the service's settings from environment variables and nothing else.
package config

import (
	"errors"
	"fmt"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
)

// Config is everything the API and worker need to start.
type Config struct {
	Env         string // "development", "staging" or "production"
	Version     string
	HTTPAddr    string
	DatabaseURL string
	// WorkerDatabaseURL must be a direct or session-mode connection: River uses LISTEN/NOTIFY
	// and advisory locks, which a transaction-mode pooler breaks. Defaults to DatabaseURL.
	WorkerDatabaseURL string
	DBMaxConns        int32
	RedisURL          string

	// Token verification. Set JWKSURL for asymmetric signing keys (hosted Supabase), and/or
	// JWTSecret for HS256 (the local auth container). At least one is required.
	AuthJWKSURL   string
	AuthJWTSecret string
	AuthIssuer    string
	AuthAudience  string
	// Deleting an account also deletes its sign-in, which only the auth service's admin API can
	// do. AuthAdminKey is the project's secret key (never the publishable one); with only
	// AuthJWTSecret, as on the local stack, the API signs its own short-lived admin token.
	// AuthAdminURL is where the auth service answers this server; it defaults to AuthIssuer.
	AuthAdminKey string
	AuthAdminURL string

	AllowedOrigins []string
	// TrustProxy makes rate limiting key on X-Forwarded-For. Only correct behind a proxy that
	// sets it; otherwise the caller chooses their own key.
	TrustProxy bool
	// ClientIPHeader names a header in which the platform's edge always writes the visitor's
	// address, replacing anything the visitor sent. It wins over X-Forwarded-For. Render needs
	// CF-Connecting-IP: its own proxies are the last entries of X-Forwarded-For there.
	ClientIPHeader string
	// PrepareOnStart makes the API apply migrations and the seed data before it listens. It is
	// for a single-instance staging copy on a host with no release step; production runs the
	// migrate command as its own step instead.
	PrepareOnStart bool
	// SeedSamples makes the seed command load the sample questions as well as the exams, subjects
	// and topics. On by default everywhere but production.
	SeedSamples     bool
	RateLimitPerMin int

	// AdminUserIDs are the accounts made admins when they are first seen: auth user IDs (the
	// token's `sub`), not emails, because an unconfirmed email proves nothing.
	AdminUserIDs []uuid.UUID

	// Payments. With no secret key payments are switched off: nothing can be bought and the
	// webhook answers 503. The key is never logged.
	PaystackSecretKey string
	PaystackBaseURL   string
	// PaymentCallbackURL is the web page a student returns to after paying.
	PaymentCallbackURL string

	SentryDSN       string
	OTLPEndpoint    string
	ShutdownTimeout time.Duration
}

// PaymentsEnabled reports whether a payment provider is configured.
func (c Config) PaymentsEnabled() bool { return c.PaystackSecretKey != "" }

// DeletionEnabled reports whether students can delete their accounts here.
func (c Config) DeletionEnabled() bool {
	return c.AuthAdminURL != "" && (c.AuthAdminKey != "" || c.AuthJWTSecret != "")
}

// Load reads and validates the environment.
func Load() (Config, error) {
	c := Config{
		Env:                get("EDUMART_ENV", "development"),
		Version:            get("EDUMART_VERSION", "dev"),
		HTTPAddr:           get("EDUMART_HTTP_ADDR", ":"+get("PORT", "8080")),
		DatabaseURL:        os.Getenv("DATABASE_URL"),
		WorkerDatabaseURL:  os.Getenv("WORKER_DATABASE_URL"),
		RedisURL:           os.Getenv("REDIS_URL"),
		AuthJWKSURL:        os.Getenv("AUTH_JWKS_URL"),
		AuthJWTSecret:      os.Getenv("AUTH_JWT_SECRET"),
		AuthIssuer:         os.Getenv("AUTH_ISSUER"),
		AuthAudience:       get("AUTH_AUDIENCE", "authenticated"),
		AuthAdminKey:       strings.TrimSpace(os.Getenv("AUTH_ADMIN_KEY")),
		AuthAdminURL:       get("AUTH_ADMIN_URL", os.Getenv("AUTH_ISSUER")),
		PaystackSecretKey:  strings.TrimSpace(os.Getenv("PAYSTACK_SECRET_KEY")),
		PaystackBaseURL:    get("PAYSTACK_BASE_URL", "https://api.paystack.co"),
		PaymentCallbackURL: os.Getenv("PAYMENT_CALLBACK_URL"),
		SentryDSN:          os.Getenv("SENTRY_DSN"),
		ClientIPHeader:     strings.TrimSpace(os.Getenv("CLIENT_IP_HEADER")),
		OTLPEndpoint:       os.Getenv("OTEL_EXPORTER_OTLP_ENDPOINT"),
	}
	if c.WorkerDatabaseURL == "" {
		c.WorkerDatabaseURL = c.DatabaseURL
	}
	for _, o := range strings.Split(get("ALLOWED_ORIGINS", "http://localhost:3000"), ",") {
		if o = strings.TrimSpace(o); o != "" {
			c.AllowedOrigins = append(c.AllowedOrigins, o)
		}
	}

	var errs []error
	maxConns, err := getInt("DB_MAX_CONNS", 10)
	errs = append(errs, err)
	if maxConns < 1 || maxConns > 1000 {
		errs = append(errs, errors.New("DB_MAX_CONNS must be between 1 and 1000"))
		maxConns = 1
	}
	c.DBMaxConns = int32(maxConns) //nolint:gosec // bounded just above
	c.RateLimitPerMin, err = getInt("RATE_LIMIT_PER_MINUTE", 120)
	errs = append(errs, err)
	c.TrustProxy, err = getBool("TRUST_PROXY", false)
	errs = append(errs, err)
	c.PrepareOnStart, err = getBool("PREPARE_ON_START", false)
	errs = append(errs, err)
	c.SeedSamples, err = getBool("SEED_SAMPLE_QUESTIONS", !c.IsProduction())
	errs = append(errs, err)
	c.ShutdownTimeout, err = getDuration("SHUTDOWN_TIMEOUT", 20*time.Second)
	errs = append(errs, err)

	for _, v := range strings.Split(os.Getenv("ADMIN_USER_IDS"), ",") {
		if v = strings.TrimSpace(v); v == "" {
			continue
		}
		id, err := uuid.Parse(v)
		if err != nil {
			errs = append(errs, fmt.Errorf("ADMIN_USER_IDS: %q is not a user ID (a UUID); emails are not accepted", v))
			continue
		}
		c.AdminUserIDs = append(c.AdminUserIDs, id)
	}

	switch c.Env {
	case "development", "staging", "production":
	default:
		errs = append(errs, fmt.Errorf("EDUMART_ENV: %q is not development, staging or production", c.Env))
	}
	if c.PrepareOnStart && c.Env == "production" {
		errs = append(errs, errors.New("PREPARE_ON_START is not allowed in production; run the migrate command before the release"))
	}
	if c.DatabaseURL == "" {
		errs = append(errs, errors.New("DATABASE_URL is required"))
	}
	if c.RateLimitPerMin < 1 {
		errs = append(errs, errors.New("RATE_LIMIT_PER_MINUTE must be at least 1"))
	}
	errs = append(errs, c.validatePayments()...)
	for _, o := range c.AllowedOrigins {
		if o == "*" {
			errs = append(errs, errors.New("ALLOWED_ORIGINS must list origins; * is not allowed"))
		}
	}
	return c, errors.Join(errs...)
}

// validatePayments checks the payment settings. The messages never repeat the key.
func (c Config) validatePayments() []error {
	var errs []error
	if !c.PaymentsEnabled() {
		return nil
	}
	// A live key outside production would take real money on a test copy; a test key in
	// production would hand out access for pretend payments.
	live := strings.HasPrefix(c.PaystackSecretKey, "sk_live_")
	switch {
	case c.IsProduction() && !live:
		errs = append(errs, errors.New("PAYSTACK_SECRET_KEY must be a live key (sk_live_...) in production"))
	case !c.IsProduction() && live:
		errs = append(errs, errors.New("PAYSTACK_SECRET_KEY is a live key; only production may use one. Use a test key (sk_test_...)"))
	}
	if u, err := url.Parse(c.PaystackBaseURL); err != nil || u.Host == "" || (u.Scheme != "https" && (u.Scheme != "http" || c.IsProduction())) {
		errs = append(errs, errors.New("PAYSTACK_BASE_URL must be an https address"))
	}
	if u, err := url.Parse(c.PaymentCallbackURL); err != nil || u.Host == "" || (u.Scheme != "https" && (u.Scheme != "http" || c.IsProduction())) {
		errs = append(errs, errors.New("PAYMENT_CALLBACK_URL is required when PAYSTACK_SECRET_KEY is set: the https address of the web page a student returns to after paying"))
	}
	return errs
}

// ValidateAuth checks the settings only the API needs. The worker and the one-off commands
// never verify tokens, so they do not call it.
func (c Config) ValidateAuth() error {
	var errs []error
	if c.AuthJWKSURL == "" && c.AuthJWTSecret == "" {
		errs = append(errs, errors.New("set AUTH_JWKS_URL or AUTH_JWT_SECRET"))
	}
	if c.AuthJWTSecret != "" && len(c.AuthJWTSecret) < 32 {
		errs = append(errs, errors.New("AUTH_JWT_SECRET must be at least 32 characters"))
	}
	// The secret in .env.example is public: with it anyone could sign themselves in as anyone.
	if c.Env != "development" && strings.HasPrefix(c.AuthJWTSecret, "local-only") {
		errs = append(errs, errors.New("AUTH_JWT_SECRET is the example from .env.example; it may only be used in development"))
	}
	if c.Env != "development" && c.AuthIssuer == "" {
		errs = append(errs, errors.New("AUTH_ISSUER is required outside development"))
	}
	if strings.HasPrefix(c.AuthAdminKey, "sb_publishable_") {
		errs = append(errs, errors.New("AUTH_ADMIN_KEY is the publishable key; it must be the secret one (sb_secret_...)"))
	}
	if u, err := url.Parse(c.AuthAdminURL); c.AuthAdminKey != "" && (err != nil || u.Host == "" || (u.Scheme != "https" && c.Env != "development")) {
		errs = append(errs, errors.New("AUTH_ADMIN_URL must be an https address"))
	}
	// Students are promised that they can delete their account.
	if c.IsProduction() && !c.DeletionEnabled() {
		errs = append(errs, errors.New("AUTH_ADMIN_KEY is required in production: without it nobody can delete their account"))
	}
	// Without Redis the API counts requests in its own memory, which is only right for a
	// single instance. Production may run several, so it must have Redis.
	if c.RedisURL == "" && c.IsProduction() {
		errs = append(errs, errors.New("REDIS_URL is required in production"))
	}
	return errors.Join(errs...)
}

// IsProduction reports whether production-only hardening applies.
func (c Config) IsProduction() bool { return c.Env == "production" }

func get(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func getInt(key string, fallback int) (int, error) {
	v := os.Getenv(key)
	if v == "" {
		return fallback, nil
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return 0, fmt.Errorf("%s: %q is not a whole number", key, v)
	}
	return n, nil
}

func getBool(key string, fallback bool) (bool, error) {
	v := os.Getenv(key)
	if v == "" {
		return fallback, nil
	}
	b, err := strconv.ParseBool(v)
	if err != nil {
		return false, fmt.Errorf("%s: %q is not true or false", key, v)
	}
	return b, nil
}

func getDuration(key string, fallback time.Duration) (time.Duration, error) {
	v := os.Getenv(key)
	if v == "" {
		return fallback, nil
	}
	d, err := time.ParseDuration(v)
	if err != nil {
		return 0, fmt.Errorf("%s: %q is not a duration such as 20s", key, v)
	}
	return d, nil
}
