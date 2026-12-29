package http_test

import (
	"net/http"
	"testing"
)

// An unchecked header on a public route must not buy the higher allowance meant for
// requests whose credentials are checked.
func TestMadeUpCredentialsDoNotRaiseAPublicLimit(t *testing.T) {
	e := newEnv(t, 3)
	var got int
	for range 5 {
		got = e.call("GET", "/v1/exams", nil, bearer("made-up")).status
	}
	if got != http.StatusTooManyRequests {
		t.Fatalf("fifth request with a limit of three: %d", got)
	}
}

func TestGuestSessionsHaveALowLimitPerAddress(t *testing.T) {
	e := newEnv(t, 1000)
	made := 0
	for range 45 {
		switch s := e.call("POST", "/v1/guest-sessions", nil, nil).status; s {
		case http.StatusCreated:
			made++
		case http.StatusTooManyRequests:
		default:
			t.Fatalf("status %d", s)
		}
	}
	if made != 40 {
		t.Fatalf("%d sessions opened in a minute, want 40", made)
	}
	if s := e.call("GET", "/v1/exams", nil, nil).status; s != http.StatusOK {
		t.Fatalf("the rest of the API is not affected: %d", s)
	}
}
