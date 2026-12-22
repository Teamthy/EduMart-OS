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
		"EDUMART_HTTP_ADDR", "WORKER_DATABASE_URL", "RATE_LIMIT_PER_MINUTE", "TRUST_PROXY", "SHUTDOWN_TIMEOUT", "PREPARE_ON_START"}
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
