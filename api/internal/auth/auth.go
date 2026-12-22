// Package auth verifies the access tokens Supabase Auth issues. It decides who the caller is;
// what they may do is decided by the services, from roles stored in our own database.
package auth

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/MicahParks/keyfunc/v3"
	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
)

// ErrInvalidToken covers every reason a token is refused. Callers must not tell the client
// which reason applied.
var ErrInvalidToken = errors.New("invalid token")

// Identity is what a verified token says about the caller.
type Identity struct {
	UserID uuid.UUID
	Email  string
	// FirstName is a hint from the sign-up form or the Google profile, used once to
	// pre-fill a new profile. It is never trusted for anything else.
	FirstName string
}

// Options configure a Verifier.
type Options struct {
	// JWKSURL is the issuer's key set, for ES256 and RS256 tokens.
	JWKSURL string
	// HMACSecret verifies HS256 tokens. Used by the local auth container.
	HMACSecret string
	Issuer     string
	Audience   string
}

// Verifier checks signatures and claims.
type Verifier struct {
	opts   Options
	jwks   keyfunc.Keyfunc
	parser *jwt.Parser
}

type claims struct {
	jwt.RegisteredClaims
	Email        string         `json:"email"`
	UserMetadata map[string]any `json:"user_metadata"`
	IsAnonymous  bool           `json:"is_anonymous"`
}

// NewVerifier builds a verifier. With a JWKS URL it fetches the key set and keeps it fresh in
// the background until ctx is cancelled.
func NewVerifier(ctx context.Context, opts Options) (*Verifier, error) {
	if opts.JWKSURL == "" && opts.HMACSecret == "" {
		return nil, errors.New("auth: a JWKS URL or an HMAC secret is required")
	}
	v := &Verifier{opts: opts}
	var methods []string
	if opts.JWKSURL != "" {
		k, err := keyfunc.NewDefaultCtx(ctx, []string{opts.JWKSURL})
		if err != nil {
			return nil, fmt.Errorf("auth: load key set: %w", err)
		}
		v.jwks = k
		methods = append(methods, "ES256", "RS256")
	}
	if opts.HMACSecret != "" {
		methods = append(methods, "HS256")
	}
	parserOpts := []jwt.ParserOption{
		jwt.WithValidMethods(methods),
		jwt.WithExpirationRequired(),
		jwt.WithLeeway(30 * time.Second),
	}
	if opts.Issuer != "" {
		parserOpts = append(parserOpts, jwt.WithIssuer(opts.Issuer))
	}
	if opts.Audience != "" {
		parserOpts = append(parserOpts, jwt.WithAudience(opts.Audience))
	}
	v.parser = jwt.NewParser(parserOpts...)
	return v, nil
}

// Verify returns the caller's identity, or ErrInvalidToken wrapped with the reason for logs.
func (v *Verifier) Verify(token string) (Identity, error) {
	var c claims
	_, err := v.parser.ParseWithClaims(token, &c, func(t *jwt.Token) (any, error) {
		// The algorithm picks the key, never the other way round: an HS256 token must not be
		// checked against a public key, and an asymmetric token must not reach the secret.
		if _, ok := t.Method.(*jwt.SigningMethodHMAC); ok {
			if v.opts.HMACSecret == "" {
				return nil, errors.New("HS256 is not accepted")
			}
			return []byte(v.opts.HMACSecret), nil
		}
		if v.jwks == nil {
			return nil, errors.New("asymmetric tokens are not accepted")
		}
		return v.jwks.Keyfunc(t)
	})
	if err != nil {
		return Identity{}, fmt.Errorf("%w: %w", ErrInvalidToken, err)
	}
	if c.IsAnonymous {
		return Identity{}, fmt.Errorf("%w: anonymous session", ErrInvalidToken)
	}
	id, err := uuid.Parse(c.Subject)
	if err != nil {
		return Identity{}, fmt.Errorf("%w: subject is not a user id", ErrInvalidToken)
	}
	ident := Identity{UserID: id, Email: c.Email}
	for _, key := range []string{"first_name", "given_name", "full_name", "name"} {
		if s, ok := c.UserMetadata[key].(string); ok && strings.TrimSpace(s) != "" {
			ident.FirstName = firstWord(s)
			break
		}
	}
	return ident, nil
}

func firstWord(s string) string {
	fields := strings.Fields(s)
	if len(fields) == 0 {
		return ""
	}
	name := fields[0]
	if r := []rune(name); len(r) > 60 {
		name = string(r[:60])
	}
	return name
}

// BearerToken extracts the token from an Authorization header value.
func BearerToken(header string) (string, bool) {
	scheme, token, ok := strings.Cut(header, " ")
	if !ok || !strings.EqualFold(scheme, "Bearer") {
		return "", false
	}
	token = strings.TrimSpace(token)
	return token, token != ""
}

type ctxKey struct{}

// WithIdentity stores the verified identity on the context.
func WithIdentity(ctx context.Context, id Identity) context.Context {
	return context.WithValue(ctx, ctxKey{}, id)
}

// FromContext returns the verified identity, if the request carried one.
func FromContext(ctx context.Context) (Identity, bool) {
	id, ok := ctx.Value(ctxKey{}).(Identity)
	return id, ok
}
