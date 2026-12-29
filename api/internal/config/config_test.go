package config

import (
	"strings"
	"testing"
)

func TestLoad(t *testing.T) {
	tests := []struct {
		name    string
		env     map[string]string
		wantErr string
		check   func(*testing.T, Config)
	}{
		{
			name: "defaults",
			env:  map[string]string{"DATABASE_URL": "postgres://x"},
			check: func(t *testing.T, c Config) {
				if c.HTTPAddr != ":8080" || c.DBMaxConns != 10 || c.WorkerDatabaseURL != "postgres://x" {
					t.Fatalf("unexpected defaults: %+v", c)
				}
				if len(c.AllowedOrigins) != 1 || c.AllowedOrigins[0] != "http://localhost:3000" {
					t.Fatalf("origins: %v", c.AllowedOrigins)
				}
			},
		},
		{name: "missing database", env: map[string]string{}, wantErr: "DATABASE_URL is required"},
		{
			name:    "wildcard origin refused",
			env:     map[string]string{"DATABASE_URL": "postgres://x", "ALLOWED_ORIGINS": "https://a.example, *"},
			wantErr: "* is not allowed",
		},
		{
			name:    "bad number",
			env:     map[string]string{"DATABASE_URL": "postgres://x", "DB_MAX_CONNS": "many"},
			wantErr: "DB_MAX_CONNS",
		},
		{
			name:    "unknown environment",
			env:     map[string]string{"DATABASE_URL": "postgres://x", "EDUMART_ENV": "prod"},
			wantErr: "EDUMART_ENV",
		},
		{
			name:    "prepare on start refused in production",
			env:     map[string]string{"DATABASE_URL": "postgres://x", "EDUMART_ENV": "production", "PREPARE_ON_START": "true"},
			wantErr: "PREPARE_ON_START",
		},
		{
			name: "prepare on start allowed on staging",
			env:  map[string]string{"DATABASE_URL": "postgres://x", "EDUMART_ENV": "staging", "PREPARE_ON_START": "true"},
			check: func(t *testing.T, c Config) {
				if !c.PrepareOnStart {
					t.Fatal("PrepareOnStart not set")
				}
			},
		},
		{
			name: "no bootstrap admins by default",
			env:  map[string]string{"DATABASE_URL": "postgres://x"},
			check: func(t *testing.T, c Config) {
				if len(c.AdminUserIDs) != 0 {
					t.Fatalf("admins: %v", c.AdminUserIDs)
				}
			},
		},
		{
			name: "bootstrap admins are user ids",
			env: map[string]string{"DATABASE_URL": "postgres://x",
				"ADMIN_USER_IDS": " 7b0c3f0e-6a55-4d0f-9a57-1f0d8d1c2a11, ,A3F1C2D4-0000-4000-8000-000000000001,"},
			check: func(t *testing.T, c Config) {
				if len(c.AdminUserIDs) != 2 || c.AdminUserIDs[0].String() != "7b0c3f0e-6a55-4d0f-9a57-1f0d8d1c2a11" ||
					c.AdminUserIDs[1].String() != "a3f1c2d4-0000-4000-8000-000000000001" {
					t.Fatalf("admins: %v", c.AdminUserIDs)
				}
			},
		},
		{
			name:    "an email is not a bootstrap admin",
			env:     map[string]string{"DATABASE_URL": "postgres://x", "ADMIN_USER_IDS": "owner@example.com"},
			wantErr: "ADMIN_USER_IDS",
		},
		{
			name: "one bad id among good ones is still an error",
			env: map[string]string{"DATABASE_URL": "postgres://x",
				"ADMIN_USER_IDS": "7b0c3f0e-6a55-4d0f-9a57-1f0d8d1c2a11,not-a-uuid"},
			wantErr: `"not-a-uuid" is not a user ID`,
		},
		{
			name: "payments are off without a key",
			env:  map[string]string{"DATABASE_URL": "postgres://x"},
			check: func(t *testing.T, c Config) {
				if c.PaymentsEnabled() || c.PaystackBaseURL != "https://api.paystack.co" {
					t.Fatalf("payments: enabled=%v base=%s", c.PaymentsEnabled(), c.PaystackBaseURL)
				}
			},
		},
		{
			name: "a test key with a callback page",
			env: map[string]string{"DATABASE_URL": "postgres://x", "PAYSTACK_SECRET_KEY": "sk_test_abc",
				"PAYMENT_CALLBACK_URL": "http://localhost:3000/pay/return"},
			check: func(t *testing.T, c Config) {
				if !c.PaymentsEnabled() || c.PaymentCallbackURL != "http://localhost:3000/pay/return" {
					t.Fatalf("payments: %+v", c.PaymentsEnabled())
				}
			},
		},
		{
			name:    "a key needs a callback page",
			env:     map[string]string{"DATABASE_URL": "postgres://x", "PAYSTACK_SECRET_KEY": "sk_test_abc"},
			wantErr: "PAYMENT_CALLBACK_URL is required",
		},
		{
			name: "a live key is refused outside production",
			env: map[string]string{"DATABASE_URL": "postgres://x", "EDUMART_ENV": "staging", "PAYSTACK_SECRET_KEY": "sk_live_abc",
				"PAYMENT_CALLBACK_URL": "https://staging.example/pay/return"},
			wantErr: "only production may use one",
		},
		{
			name: "a test key is refused in production",
			env: map[string]string{"DATABASE_URL": "postgres://x", "EDUMART_ENV": "production", "PAYSTACK_SECRET_KEY": "sk_test_abc",
				"PAYMENT_CALLBACK_URL": "https://app.example/pay/return"},
			wantErr: "must be a live key",
		},
		{
			name: "render style port",
			env:  map[string]string{"DATABASE_URL": "postgres://x", "PORT": "10000"},
			check: func(t *testing.T, c Config) {
				if c.HTTPAddr != ":10000" {
					t.Fatalf("addr: %s", c.HTTPAddr)
				}
			},
		},
	}
	keys := []string{"DATABASE_URL", "ALLOWED_ORIGINS", "DB_MAX_CONNS", "EDUMART_ENV", "PORT",
		"EDUMART_HTTP_ADDR", "WORKER_DATABASE_URL", "RATE_LIMIT_PER_MINUTE", "TRUST_PROXY", "SHUTDOWN_TIMEOUT", "PREPARE_ON_START", "ADMIN_USER_IDS",
		"PAYSTACK_SECRET_KEY", "PAYSTACK_BASE_URL", "PAYMENT_CALLBACK_URL"}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			for _, k := range keys {
				t.Setenv(k, "")
			}
			for k, v := range tt.env {
				t.Setenv(k, v)
			}
			c, err := Load()
			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("want error containing %q, got %v", tt.wantErr, err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			tt.check(t, c)
		})
	}
}

func TestValidateAuth(t *testing.T) {
	tests := []struct {
		name    string
		c       Config
		wantErr string
	}{
		{"secret ok in development", Config{Env: "development", AuthJWTSecret: strings.Repeat("s", 32), RedisURL: "redis://x"}, ""},
		{"nothing to verify with", Config{Env: "development", RedisURL: "redis://x"}, "AUTH_JWKS_URL or AUTH_JWT_SECRET"},
		{"short secret", Config{Env: "development", AuthJWTSecret: "short", RedisURL: "redis://x"}, "at least 32"},
		{"issuer needed in production", Config{Env: "production", AuthJWKSURL: "https://x/jwks", RedisURL: "redis://x"}, "AUTH_ISSUER"},
		{"redis needed in production", Config{Env: "production", AuthJWKSURL: "https://x/jwks", AuthIssuer: "https://x"}, "REDIS_URL"},
		{"the example secret outside development", Config{Env: "staging", AuthJWTSecret: "local-only-jwt-secret-at-least-32-characters", AuthIssuer: "https://x"}, "example"},
		{"deletion needed in production", Config{Env: "production", AuthJWKSURL: "https://x/jwks", AuthIssuer: "https://x", AuthAdminURL: "https://x", RedisURL: "redis://x"}, "AUTH_ADMIN_KEY is required"},
		{"publishable key as the admin key", Config{Env: "staging", AuthJWKSURL: "https://x/jwks", AuthIssuer: "https://x", AuthAdminURL: "https://x", AuthAdminKey: "sb_publishable_x"}, "publishable"},
		{"admin key over plain http", Config{Env: "staging", AuthJWKSURL: "https://x/jwks", AuthIssuer: "https://x", AuthAdminURL: "http://x", AuthAdminKey: "sb_secret_x"}, "https"},
		{"complete production", Config{Env: "production", AuthJWKSURL: "https://x/jwks", AuthIssuer: "https://x", AuthAdminURL: "https://x", AuthAdminKey: "sb_secret_x", RedisURL: "redis://x"}, ""},
		{"redis optional on staging", Config{Env: "staging", AuthJWKSURL: "https://x/jwks", AuthIssuer: "https://x"}, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.c.ValidateAuth()
			if tt.wantErr == "" {
				if err != nil {
					t.Fatal(err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
				t.Fatalf("want error containing %q, got %v", tt.wantErr, err)
			}
		})
	}
}
