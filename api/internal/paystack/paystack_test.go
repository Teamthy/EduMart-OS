package paystack

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

const testKey = "sk_test_unit_0123456789"

func TestVerifySignature(t *testing.T) {
	body := []byte(`{"event":"charge.success","data":{"reference":"edm_abc","amount":500000}}`)
	good := Sign(testKey, body)
	tests := []struct {
		name   string
		key    string
		body   []byte
		header string
		want   bool
	}{
		{"the right signature", testKey, body, good, true},
		{"upper-case hex and spaces around it", testKey, body, " " + strings.ToUpper(good) + " ", true},
		{"no header", testKey, body, "", false},
		{"signed with another key", testKey, body, Sign("sk_test_someone_else", body), false},
		{"a signature for a different body", testKey, []byte(strings.Replace(string(body), "500000", "100", 1)), good, false},
		{"one byte added to the body", testKey, append(append([]byte{}, body...), ' '), good, false},
		{"not hex", testKey, body, strings.Repeat("z", 128), false},
		{"too short", testKey, body, good[:64], false},
		{"a SHA-256 HMAC instead of SHA-512", testKey, body, strings.Repeat("ab", 32), false},
		{"no key configured never verifies", "", body, Sign("", body), false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := VerifySignature(tt.key, tt.body, tt.header); got != tt.want {
				t.Fatalf("VerifySignature = %v, want %v", got, tt.want)
			}
		})
	}
	if len(good) != 128 {
		t.Fatalf("a signature is %d hex characters, want 128", len(good))
	}
}

func fake(t *testing.T, h http.HandlerFunc) *Client {
	t.Helper()
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	c, err := New(testKey, srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestInitialize(t *testing.T) {
	var got map[string]any
	c := fake(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/transaction/initialize" || r.Header.Get("Authorization") != "Bearer "+testKey {
			t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
		}
		raw, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(raw, &got)
		_, _ = io.WriteString(w, `{"status":true,"message":"Authorization URL created","data":{"authorization_url":"https://checkout.paystack.com/abc","access_code":"abc","reference":"edm_ref1"}}`)
	})
	a, err := c.Initialize(context.Background(), InitializeRequest{
		Email: "ada@example.com", AmountKobo: 500000, Currency: "NGN", Reference: "edm_ref1", CallbackURL: "https://app.example/pay/return",
		Metadata: map[string]string{"payment_id": "p1"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if a.AuthorizationURL != "https://checkout.paystack.com/abc" || a.AccessCode != "abc" || a.Reference != "edm_ref1" {
		t.Fatalf("authorization: %+v", a)
	}
	if got["email"] != "ada@example.com" || got["amount"] != float64(500000) || got["currency"] != "NGN" ||
		got["reference"] != "edm_ref1" || got["callback_url"] != "https://app.example/pay/return" {
		t.Fatalf("request body: %v", got)
	}
}

func TestVerify(t *testing.T) {
	c := fake(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/transaction/verify/edm_ref1" {
			t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
		}
		_, _ = io.WriteString(w, `{"status":true,"message":"Verification successful","data":{"id":4099260516,"status":"success","reference":"edm_ref1","amount":500000,"currency":"NGN","channel":"card","gateway_response":"Successful","paid_at":"2026-12-25T09:15:02.000Z","authorization":{"authorization_code":"AUTH_secret","last4":"4081"},"customer":{"email":"ada@example.com"}}}`)
	})
	tx, err := c.Verify(context.Background(), "edm_ref1")
	if err != nil {
		t.Fatal(err)
	}
	if tx.Status != StatusSuccess || tx.AmountKobo != 500000 || tx.Currency != "NGN" || tx.Channel != "card" || tx.Reference != "edm_ref1" {
		t.Fatalf("transaction: %+v", tx)
	}
	if tx.PaidAt == nil || !tx.PaidAt.Equal(time.Date(2026, 12, 25, 9, 15, 2, 0, time.UTC)) {
		t.Fatalf("paid at: %v", tx.PaidAt)
	}
	if s := string(tx.Raw); strings.Contains(s, "AUTH_secret") || strings.Contains(s, "ada@example.com") || !strings.Contains(s, `"amount":500000`) {
		t.Fatalf("the kept payload still holds the card authorisation or the customer, or lost the amount: %s", s)
	}
}

func TestClientFailures(t *testing.T) {
	tests := []struct {
		name        string
		status      int
		body        string
		unavailable bool
		rejected    bool
	}{
		{"server error", 502, `<html>bad gateway</html>`, true, false},
		{"too many requests", 429, `{"status":false,"message":"slow down"}`, true, false},
		{"unknown reference", 400, `{"status":false,"message":"Transaction reference not found"}`, false, true},
		{"bad key", 401, `{"status":false,"message":"Invalid key"}`, false, true},
		{"200 that says no", 200, `{"status":false,"message":"no"}`, false, true},
		{"200 that is not JSON", 200, `ok`, true, false},
		{"200 without data", 200, `{"status":true,"message":"ok"}`, true, false},
		{"an amount that is not a whole number", 200, `{"status":true,"data":{"status":"success","reference":"edm_ref1","amount":5000.5,"currency":"NGN"}}`, true, false},
		{"an amount sent as text that is not a number", 200, `{"status":true,"data":{"status":"success","reference":"edm_ref1","amount":"lots","currency":"NGN"}}`, true, false},
		{"an answer about another reference", 200, `{"status":true,"data":{"status":"success","reference":"edm_other","amount":500000,"currency":"NGN"}}`, true, false},
		{"an answer with no status", 200, `{"status":true,"data":{"reference":"edm_ref1","amount":500000,"currency":"NGN"}}`, true, false},
		{"an answer larger than the limit", 200, `{"status":true,"data":{"pad":"` + strings.Repeat("x", maxResponseBytes) + `"}}`, true, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := fake(t, func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(tt.status)
				_, _ = io.WriteString(w, tt.body)
			})
			_, err := c.Verify(context.Background(), "edm_ref1")
			if err == nil || IsUnavailable(err) != tt.unavailable || IsRejected(err) != tt.rejected {
				t.Fatalf("error %v: unavailable=%v rejected=%v", err, IsUnavailable(err), IsRejected(err))
			}
			if strings.Contains(err.Error(), testKey) {
				t.Fatalf("the error text holds the key: %v", err)
			}
		})
	}

	t.Run("no answer at all", func(t *testing.T) {
		srv := httptest.NewServer(http.NotFoundHandler())
		c, err := New(testKey, srv.URL)
		if err != nil {
			t.Fatal(err)
		}
		srv.Close()
		_, err = c.Initialize(context.Background(), InitializeRequest{Email: "a@b.c", AmountKobo: 1, Currency: "NGN", Reference: "edm_x"})
		if !IsUnavailable(err) || strings.Contains(err.Error(), testKey) {
			t.Fatalf("error: %v", err)
		}
	})

	t.Run("the caller's deadline is honoured", func(t *testing.T) {
		release := make(chan struct{})
		c := fake(t, func(http.ResponseWriter, *http.Request) { <-release })
		defer close(release)
		ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
		defer cancel()
		_, err := c.Verify(ctx, "edm_ref1")
		if !IsUnavailable(err) || !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("error: %v", err)
		}
	})

	t.Run("a redirect is not followed with the key", func(t *testing.T) {
		elsewhere := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
			t.Error("the client followed a redirect")
		}))
		defer elsewhere.Close()
		c := fake(t, func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, elsewhere.URL, http.StatusFound) })
		if _, err := c.Verify(context.Background(), "edm_ref1"); !IsRejected(err) {
			t.Fatalf("error: %v", err)
		}
	})

	t.Run("an initialize answer without a checkout address", func(t *testing.T) {
		c := fake(t, func(w http.ResponseWriter, _ *http.Request) {
			_, _ = io.WriteString(w, `{"status":true,"data":{"authorization_url":"javascript:alert(1)","reference":"edm_x"}}`)
		})
		if _, err := c.Initialize(context.Background(), InitializeRequest{Email: "a@b.c", AmountKobo: 1, Currency: "NGN", Reference: "edm_x"}); !IsUnavailable(err) {
			t.Fatalf("error: %v", err)
		}
	})
}

func TestNew(t *testing.T) {
	if _, err := New("", ""); err == nil {
		t.Fatal("a client was built without a key")
	}
	if _, err := New(testKey, "ftp://example.com"); err == nil {
		t.Fatal("a client was built with a base URL that is not http(s)")
	}
	c, err := New(testKey, "")
	if err != nil || c.baseURL != DefaultBaseURL {
		t.Fatalf("default base URL: %v %v", c, err)
	}
}

func TestRedact(t *testing.T) {
	in := `{"event":"charge.success","data":{"id":1,"ip_address":"197.210.1.2","log":{"history":[]},"reference":"edm_a","authorization":{"authorization_code":"AUTH_x"},"customer":{"email":"a@b.c"}}}`
	out := string(Redact([]byte(in)))
	if strings.Contains(out, "AUTH_x") || strings.Contains(out, "a@b.c") || strings.Contains(out, "197.210") || strings.Contains(out, "history") || !strings.Contains(out, `"reference":"edm_a"`) {
		t.Fatalf("redacted: %s", out)
	}
	if got := string(Redact([]byte(`not json`))); got != `{}` {
		t.Fatalf("not JSON: %s", got)
	}
}
