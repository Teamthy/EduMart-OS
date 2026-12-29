package auth

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
)

// Admin calls the auth service's admin API. Its errors never carry the key.
type Admin struct {
	url, key, secret string
	client           *http.Client
}

// NewAdmin builds the client. With no key it signs its own token with the JWT secret, which
// works where this server holds that secret (the local stack).
func NewAdmin(url, key, jwtSecret string) *Admin {
	return &Admin{
		url: strings.TrimRight(url, "/"), key: key, secret: jwtSecret,
		// A redirect would carry the key to wherever it points.
		client: &http.Client{Timeout: 10 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }},
	}
}

// DeleteUser deletes a person's sign-in for good. One that is already gone counts as deleted.
func (a *Admin) DeleteUser(ctx context.Context, id uuid.UUID) error {
	key := a.key
	if key == "" {
		var err error
		key, err = jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{
			"role": "service_role", "aud": "authenticated", "exp": time.Now().Add(time.Minute).Unix(),
		}).SignedString([]byte(a.secret))
		if err != nil {
			return fmt.Errorf("sign admin token: %w", err)
		}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodDelete, a.url+"/admin/users/"+id.String(), nil)
	if err != nil {
		return fmt.Errorf("auth admin: %w", err)
	}
	req.Header.Set("apikey", key)
	req.Header.Set("Authorization", "Bearer "+key)
	res, err := a.client.Do(req)
	if err != nil {
		return fmt.Errorf("auth admin: %w", err)
	}
	defer func() { _ = res.Body.Close() }()
	switch res.StatusCode {
	case http.StatusOK, http.StatusNoContent:
		return nil
	case http.StatusNotFound:
		// Only the auth service's own word for it counts: a wrong address answers 404 too.
		var body struct {
			Code string `json:"error_code"`
		}
		if json.NewDecoder(io.LimitReader(res.Body, 1<<16)).Decode(&body) == nil && body.Code == "user_not_found" {
			return nil
		}
	}
	return fmt.Errorf("auth admin: delete user answered HTTP %d", res.StatusCode)
}
