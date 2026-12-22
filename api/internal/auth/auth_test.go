package auth

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
)

const secret = "0123456789abcdef0123456789abcdef"

func sign(t *testing.T, method jwt.SigningMethod, key any, kid string, mc jwt.MapClaims) string {
	t.Helper()
	tok := jwt.NewWithClaims(method, mc)
	if kid != "" {
		tok.Header["kid"] = kid
	}
	s, err := tok.SignedString(key)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func baseClaims(sub string) jwt.MapClaims {
	return jwt.MapClaims{
		"sub": sub, "aud": "authenticated", "iss": "https://auth.test/auth/v1",
		"exp": time.Now().Add(time.Hour).Unix(), "email": "ada@example.com",
		"user_metadata": map[string]any{"full_name": "Adaeze Okafor"},
	}
}

func with(c jwt.MapClaims, k string, v any) jwt.MapClaims {
	out := jwt.MapClaims{}
	for kk, vv := range c {
		out[kk] = vv
	}
	if v == nil {
		delete(out, k)
	} else {
		out[k] = v
	}
	return out
}

func TestVerifyHMAC(t *testing.T) {
	v, err := NewVerifier(context.Background(), Options{
		HMACSecret: secret, Issuer: "https://auth.test/auth/v1", Audience: "authenticated",
	})
	if err != nil {
		t.Fatal(err)
	}
	user := uuid.NewString()
	ok := baseClaims(user)

	tests := []struct {
		name  string
		token string
		valid bool
	}{
		{"valid", sign(t, jwt.SigningMethodHS256, []byte(secret), "", ok), true},
		{"wrong secret", sign(t, jwt.SigningMethodHS256, []byte(strings.Repeat("x", 32)), "", ok), false},
		{"expired", sign(t, jwt.SigningMethodHS256, []byte(secret), "", with(ok, "exp", time.Now().Add(-time.Hour).Unix())), false},
		{"no expiry", sign(t, jwt.SigningMethodHS256, []byte(secret), "", with(ok, "exp", nil)), false},
		{"wrong audience", sign(t, jwt.SigningMethodHS256, []byte(secret), "", with(ok, "aud", "anon")), false},
		{"wrong issuer", sign(t, jwt.SigningMethodHS256, []byte(secret), "", with(ok, "iss", "https://evil.test")), false},
		{"subject not a uuid", sign(t, jwt.SigningMethodHS256, []byte(secret), "", with(ok, "sub", "admin")), false},
		{"anonymous session", sign(t, jwt.SigningMethodHS256, []byte(secret), "", with(ok, "is_anonymous", true)), false},
		{"unsigned", unsigned(t, ok), false},
		{"garbage", "not.a.token", false},
		{"empty", "", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			id, err := v.Verify(tt.token)
			if tt.valid {
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				if id.UserID.String() != user || id.Email != "ada@example.com" || id.FirstName != "Adaeze" {
					t.Fatalf("identity: %+v", id)
				}
				return
			}
			if !errors.Is(err, ErrInvalidToken) {
				t.Fatalf("want ErrInvalidToken, got %v", err)
			}
		})
	}
}

func unsigned(t *testing.T, mc jwt.MapClaims) string {
	t.Helper()
	s, err := jwt.NewWithClaims(jwt.SigningMethodNone, mc).SignedString(jwt.UnsafeAllowNoneSignatureType)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestVerifyJWKS(t *testing.T) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	other, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	b64 := func(b []byte) string { return base64.RawURLEncoding.EncodeToString(b) }
	pad := func(b []byte) []byte {
		out := make([]byte, 32)
		copy(out[32-len(b):], b)
		return out
	}
	jwks := map[string]any{"keys": []map[string]any{{
		"kty": "EC", "crv": "P-256", "kid": "k1", "use": "sig", "alg": "ES256",
		"x": b64(pad(key.X.Bytes())), "y": b64(pad(key.Y.Bytes())),
	}}}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(jwks)
	}))
	defer srv.Close()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	// No HMAC secret configured: this is the hosted configuration.
	v, err := NewVerifier(ctx, Options{JWKSURL: srv.URL, Audience: "authenticated"})
	if err != nil {
		t.Fatal(err)
	}
	user := uuid.NewString()
	ok := baseClaims(user)

	if _, err := v.Verify(sign(t, jwt.SigningMethodES256, key, "k1", ok)); err != nil {
		t.Fatalf("valid ES256 token refused: %v", err)
	}
	if _, err := v.Verify(sign(t, jwt.SigningMethodES256, other, "k1", ok)); !errors.Is(err, ErrInvalidToken) {
		t.Fatalf("token signed by another key accepted: %v", err)
	}
	if _, err := v.Verify(sign(t, jwt.SigningMethodES256, key, "unknown", ok)); !errors.Is(err, ErrInvalidToken) {
		t.Fatalf("unknown key id accepted: %v", err)
	}
	// The classic confusion attack: an HS256 token "signed" with the public key material.
	if _, err := v.Verify(sign(t, jwt.SigningMethodHS256, []byte(b64(pad(key.X.Bytes()))), "k1", ok)); !errors.Is(err, ErrInvalidToken) {
		t.Fatalf("HS256 token accepted by a JWKS-only verifier: %v", err)
	}
}

func TestBearerToken(t *testing.T) {
	tests := []struct {
		in   string
		want string
		ok   bool
	}{
		{"Bearer abc", "abc", true},
		{"bearer abc", "abc", true},
		{"Bearer   abc ", "abc", true},
		{"Basic abc", "", false},
		{"Bearer", "", false},
		{"Bearer ", "", false},
		{"", "", false},
	}
	for _, tt := range tests {
		got, ok := BearerToken(tt.in)
		if got != tt.want || ok != tt.ok {
			t.Errorf("BearerToken(%q) = %q, %v; want %q, %v", tt.in, got, ok, tt.want, tt.ok)
		}
	}
}
