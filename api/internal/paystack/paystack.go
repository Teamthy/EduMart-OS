// Package paystack talks to Paystack: it opens a transaction, asks what became of one, and
// checks that a webhook really came from Paystack. It never retries a request by itself and
// never logs; errors carry Paystack's message but not the key or any header.
package paystack

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha512"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// DefaultBaseURL is Paystack's API.
const DefaultBaseURL = "https://api.paystack.co"

// SignatureHeader carries the HMAC of a webhook's body.
const SignatureHeader = "X-Paystack-Signature"

const (
	requestTimeout   = 10 * time.Second
	maxResponseBytes = 1 << 20
)

// Transaction statuses Paystack reports. Anything else means "not finished yet".
const (
	StatusSuccess   = "success"
	StatusFailed    = "failed"
	StatusAbandoned = "abandoned"
	StatusReversed  = "reversed"
)

// Kind says what sort of failure an Error is.
type Kind int

const (
	// Unavailable means Paystack could not be reached or did not give a usable answer. The
	// request may be tried again later.
	Unavailable Kind = iota + 1
	// Rejected means Paystack understood the request and refused it.
	Rejected
)

// Error is a failed call to Paystack.
type Error struct {
	Kind Kind
	// Status is the HTTP status, or 0 when there was no response.
	Status int
	// Message is Paystack's own explanation, when it gave one. It is for logs, not students.
	Message string
	cause   error
}

func (e *Error) Error() string {
	kind := "unavailable"
	if e.Kind == Rejected {
		kind = "rejected"
	}
	msg := fmt.Sprintf("paystack %s", kind)
	if e.Status != 0 {
		msg += fmt.Sprintf(" (HTTP %d)", e.Status)
	}
	if e.Message != "" {
		msg += ": " + e.Message
	}
	return msg
}

func (e *Error) Unwrap() error { return e.cause }

// IsUnavailable reports whether err is Paystack being unreachable or unusable.
func IsUnavailable(err error) bool {
	var pe *Error
	return errors.As(err, &pe) && pe.Kind == Unavailable
}

// IsRejected reports whether err is Paystack refusing the request.
func IsRejected(err error) bool {
	var pe *Error
	return errors.As(err, &pe) && pe.Kind == Rejected
}

// IsUnknown reports whether err is Paystack saying it has no such transaction. Any other
// refusal, such as a key it does not accept, says nothing about whether a payment was made.
func IsUnknown(err error) bool {
	var pe *Error
	return errors.As(err, &pe) && pe.Kind == Rejected &&
		(pe.Status == http.StatusNotFound || pe.Status == http.StatusBadRequest)
}

// Client calls Paystack with one secret key.
type Client struct {
	baseURL string
	secret  string
	http    *http.Client
}

// New builds a client. baseURL is DefaultBaseURL outside tests.
func New(secretKey, baseURL string) (*Client, error) {
	if secretKey == "" {
		return nil, errors.New("paystack: a secret key is required")
	}
	if baseURL == "" {
		baseURL = DefaultBaseURL
	}
	u, err := url.Parse(baseURL)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" {
		return nil, errors.New("paystack: the base URL must be an http(s) address")
	}
	return &Client{
		baseURL: strings.TrimRight(baseURL, "/"),
		secret:  secretKey,
		http: &http.Client{
			Timeout: requestTimeout,
			// The key is sent to the configured host and nowhere it might point us to.
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
	}, nil
}

// InitializeRequest opens a transaction. The amount is in kobo and always comes from the
// server's own plan data.
type InitializeRequest struct {
	Email       string
	AmountKobo  int64
	Currency    string
	Reference   string
	CallbackURL string
	Metadata    map[string]string
}

// Authorization is where the student goes to pay.
type Authorization struct {
	AuthorizationURL string
	AccessCode       string
	Reference        string
}

// Transaction is what Paystack says became of a transaction.
type Transaction struct {
	Status          string
	Reference       string
	AmountKobo      int64
	Currency        string
	Channel         string
	GatewayResponse string
	PaidAt          *time.Time
	// Raw is Paystack's data for the transaction with the card authorisation removed: that
	// part holds a token that can charge the card again and is never kept.
	Raw json.RawMessage
}

type envelope struct {
	Status  bool            `json:"status"`
	Message string          `json:"message"`
	Data    json.RawMessage `json:"data"`
}

// Initialize opens a transaction for a reference of ours. Paystack refuses a reference it has
// seen before, so a repeated call can never create a second charge.
func (c *Client) Initialize(ctx context.Context, r InitializeRequest) (Authorization, error) {
	body := map[string]any{
		"email": r.Email, "amount": r.AmountKobo, "currency": r.Currency, "reference": r.Reference,
	}
	if r.CallbackURL != "" {
		body["callback_url"] = r.CallbackURL
	}
	if len(r.Metadata) > 0 {
		body["metadata"] = r.Metadata
	}
	raw, err := json.Marshal(body)
	if err != nil {
		return Authorization{}, fmt.Errorf("paystack: encode initialize request: %w", err)
	}
	data, err := c.do(ctx, http.MethodPost, "/transaction/initialize", raw)
	if err != nil {
		return Authorization{}, err
	}
	var out struct {
		AuthorizationURL string `json:"authorization_url"`
		AccessCode       string `json:"access_code"`
		Reference        string `json:"reference"`
	}
	if err := json.Unmarshal(data, &out); err != nil {
		return Authorization{}, &Error{Kind: Unavailable, Status: http.StatusOK, Message: "unreadable initialize answer", cause: err}
	}
	u, err := url.Parse(out.AuthorizationURL)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" {
		return Authorization{}, &Error{Kind: Unavailable, Status: http.StatusOK, Message: "initialize answer has no checkout address"}
	}
	if out.Reference != "" && out.Reference != r.Reference {
		return Authorization{}, &Error{Kind: Unavailable, Status: http.StatusOK, Message: "initialize answer is for another reference"}
	}
	return Authorization{AuthorizationURL: out.AuthorizationURL, AccessCode: out.AccessCode, Reference: r.Reference}, nil
}

// Verify asks Paystack what became of a transaction. This, not anything a browser says, is
// what decides whether a payment was made.
func (c *Client) Verify(ctx context.Context, reference string) (Transaction, error) {
	data, err := c.do(ctx, http.MethodGet, "/transaction/verify/"+url.PathEscape(reference), nil)
	if err != nil {
		return Transaction{}, err
	}
	return parseTransaction(data, reference)
}

func parseTransaction(data []byte, reference string) (Transaction, error) {
	bad := func(msg string, cause error) (Transaction, error) {
		return Transaction{}, &Error{Kind: Unavailable, Status: http.StatusOK, Message: msg, cause: cause}
	}
	var t struct {
		Status          string      `json:"status"`
		Reference       string      `json:"reference"`
		Amount          json.Number `json:"amount"`
		Currency        string      `json:"currency"`
		Channel         string      `json:"channel"`
		GatewayResponse string      `json:"gateway_response"`
		PaidAt          *string     `json:"paid_at"`
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	if err := dec.Decode(&t); err != nil {
		return bad("unreadable verify answer", err)
	}
	if t.Status == "" {
		return bad("verify answer has no status", nil)
	}
	if t.Reference != reference {
		return bad("verify answer is for another reference", nil)
	}
	// The amount must be a whole number of kobo. Anything else is not believed.
	amount, err := t.Amount.Int64()
	if err != nil || amount < 0 {
		return bad("verify answer has no usable amount", err)
	}
	out := Transaction{
		Status: strings.ToLower(t.Status), Reference: t.Reference, AmountKobo: amount, Currency: strings.ToUpper(t.Currency),
		Channel: t.Channel, GatewayResponse: t.GatewayResponse, Raw: Redact(data),
	}
	if t.PaidAt != nil && *t.PaidAt != "" {
		if at, err := time.Parse(time.RFC3339, *t.PaidAt); err == nil {
			at = at.UTC()
			out.PaidAt = &at
		}
	}
	return out, nil
}

func (c *Client) do(ctx context.Context, method, path string, body []byte) (json.RawMessage, error) {
	var reader io.Reader
	if body != nil {
		reader = bytes.NewReader(body)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.baseURL+path, reader)
	if err != nil {
		return nil, fmt.Errorf("paystack: build request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+c.secret)
	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	res, err := c.http.Do(req)
	if err != nil {
		// A url.Error names the address, never the headers, so the key cannot leak from here.
		return nil, &Error{Kind: Unavailable, Message: "no answer", cause: err}
	}
	defer func() { _ = res.Body.Close() }()
	raw, err := io.ReadAll(io.LimitReader(res.Body, maxResponseBytes+1))
	if err != nil {
		return nil, &Error{Kind: Unavailable, Status: res.StatusCode, Message: "answer cut short", cause: err}
	}
	if len(raw) > maxResponseBytes {
		return nil, &Error{Kind: Unavailable, Status: res.StatusCode, Message: "answer too large"}
	}
	var env envelope
	parseErr := json.Unmarshal(raw, &env)
	switch {
	case res.StatusCode >= 500 || res.StatusCode == http.StatusTooManyRequests || res.StatusCode == http.StatusRequestTimeout:
		return nil, &Error{Kind: Unavailable, Status: res.StatusCode, Message: clip(env.Message)}
	case res.StatusCode >= 300:
		return nil, &Error{Kind: Rejected, Status: res.StatusCode, Message: clip(env.Message)}
	case parseErr != nil:
		return nil, &Error{Kind: Unavailable, Status: res.StatusCode, Message: "unreadable answer", cause: parseErr}
	case !env.Status:
		return nil, &Error{Kind: Rejected, Status: res.StatusCode, Message: clip(env.Message)}
	case len(env.Data) == 0:
		return nil, &Error{Kind: Unavailable, Status: res.StatusCode, Message: "answer has no data"}
	}
	return env.Data, nil
}

func clip(s string) string {
	if len(s) > 200 {
		return s[:200]
	}
	return s
}

// Redact removes the card authorisation, the customer record, their address on the internet
// and the log of what they did on the checkout page from a transaction or event payload before
// it is stored. What is left is still valid JSON; input that is not a JSON
// object comes back as an empty object.
func Redact(payload []byte) json.RawMessage {
	var doc map[string]json.RawMessage
	if err := json.Unmarshal(payload, &doc); err != nil {
		return json.RawMessage(`{}`)
	}
	strip(doc)
	if inner, ok := doc["data"]; ok {
		var data map[string]json.RawMessage
		if json.Unmarshal(inner, &data) == nil {
			strip(data)
			if raw, err := json.Marshal(data); err == nil {
				doc["data"] = raw
			}
		}
	}
	out, err := json.Marshal(doc)
	if err != nil {
		return json.RawMessage(`{}`)
	}
	return out
}

func strip(doc map[string]json.RawMessage) {
	for _, key := range []string{"authorization", "customer", "ip_address", "log"} {
		delete(doc, key)
	}
}

// Sign returns the signature Paystack puts on a webhook body: HMAC-SHA512 with the secret
// key, in hex.
func Sign(secretKey string, body []byte) string {
	mac := hmac.New(sha512.New, []byte(secretKey))
	mac.Write(body)
	return hex.EncodeToString(mac.Sum(nil))
}

// VerifySignature reports whether header is the signature of exactly these bytes under the
// secret key. The comparison takes the same time whatever the header holds.
func VerifySignature(secretKey string, body []byte, header string) bool {
	if secretKey == "" {
		return false
	}
	got, err := hex.DecodeString(strings.TrimSpace(header))
	if err != nil || len(got) != sha512.Size {
		return false
	}
	mac := hmac.New(sha512.New, []byte(secretKey))
	mac.Write(body)
	return hmac.Equal(got, mac.Sum(nil))
}
