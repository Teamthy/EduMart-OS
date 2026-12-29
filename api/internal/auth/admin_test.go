package auth

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
)

func TestDeleteUser(t *testing.T) {
	id := uuid.New()
	const secret = "test-secret-test-secret-test-secret-0123"
	tests := []struct {
		name     string
		key      string
		status   int
		body     string
		location string
		wantErr  bool
	}{
		{name: "deleted", key: "sb_secret_x", status: 200, body: `{}`},
		{name: "own token on the local stack", status: 200, body: `{}`},
		{name: "already gone", key: "sb_secret_x", status: 404, body: `{"code":404,"error_code":"user_not_found"}`},
		{name: "a wrong address is not a deletion", key: "sb_secret_x", status: 404, body: `404 page not found`, wantErr: true},
		{name: "wrong key", key: "sb_secret_x", status: 401, body: `{}`, wantErr: true},
		{name: "auth service down", key: "sb_secret_x", status: 503, wantErr: true},
		{name: "a redirect is not followed", key: "sb_secret_x", status: 302, location: "https://elsewhere.test/", wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != http.MethodDelete || r.URL.Path != "/auth/v1/admin/users/"+id.String() {
					t.Errorf("asked for %s %s", r.Method, r.URL.Path)
				}
				got := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
				if tt.key != "" && (got != tt.key || r.Header.Get("apikey") != tt.key) {
					t.Errorf("sent the wrong key")
				}
				if tt.key == "" {
					claims := jwt.MapClaims{}
					if _, err := jwt.ParseWithClaims(got, claims, func(*jwt.Token) (any, error) { return []byte(secret), nil }); err != nil || claims["role"] != "service_role" {
						t.Errorf("own token: %v %v", claims, err)
					}
				}
				if tt.location != "" {
					w.Header().Set("Location", tt.location)
				}
				w.WriteHeader(tt.status)
				_, _ = w.Write([]byte(tt.body))
			}))
			defer srv.Close()
			err := NewAdmin(srv.URL+"/auth/v1/", tt.key, secret).DeleteUser(context.Background(), id)
			if (err != nil) != tt.wantErr {
				t.Fatalf("err = %v", err)
			}
			if err != nil && tt.key != "" && strings.Contains(err.Error(), tt.key) {
				t.Fatal("the error repeats the key")
			}
		})
	}
}
