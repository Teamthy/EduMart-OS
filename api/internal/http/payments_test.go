package http_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"

	"github.com/teamthy/edumart/api/internal/http/api"
	"github.com/teamthy/edumart/api/internal/paystack"
	"github.com/teamthy/edumart/api/internal/service"
)

// A key in the shape of a Paystack test key. It is not a real one.
const fakePaystackKey = "sk_test_0123456789abcdef0123456789abcdef01234567"

// fakeTx is what the stand-in for Paystack says about one transaction.
type fakeTx struct {
	Status, Currency, Email string
	AmountKobo              int64
	Gateway                 string
}

// fakePaystack stands in for api.paystack.co: initialize and verify, with the answers under
// each test's control.
type fakePaystack struct {
	t      *testing.T
	server *httptest.Server

	mu          sync.Mutex
	txs         map[string]*fakeTx
	initCalls   int
	verifyCalls int
	// initStatus and verifyStatus, when not zero, make the endpoint answer that status.
	initStatus, verifyStatus int
	// initGate, when set, holds every initialize call until it is closed.
	initGate chan struct{}
	badAuth  int
}

func newFakePaystack(t *testing.T) *fakePaystack {
	f := &fakePaystack{t: t, txs: map[string]*fakeTx{}}
	mux := http.NewServeMux()
	answer := func(w http.ResponseWriter, status int, body any) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_ = json.NewEncoder(w).Encode(body)
	}
	authorised := func(w http.ResponseWriter, r *http.Request) bool {
		if r.Header.Get("Authorization") == "Bearer "+fakePaystackKey {
			return true
		}
		f.mu.Lock()
		f.badAuth++
		f.mu.Unlock()
		answer(w, 401, map[string]any{"status": false, "message": "Invalid key"})
		return false
	}
	mux.HandleFunc("POST /transaction/initialize", func(w http.ResponseWriter, r *http.Request) {
		if !authorised(w, r) {
			return
		}
		var in struct {
			Email       string `json:"email"`
			Amount      int64  `json:"amount"`
			Currency    string `json:"currency"`
			Reference   string `json:"reference"`
			CallbackURL string `json:"callback_url"`
		}
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			answer(w, 400, map[string]any{"status": false, "message": "bad body"})
			return
		}
		f.mu.Lock()
		f.initCalls++
		status, gate := f.initStatus, f.initGate
		f.mu.Unlock()
		if gate != nil {
			<-gate
		}
		if status != 0 {
			answer(w, status, map[string]any{"status": false, "message": "The stand-in was told to fail"})
			return
		}
		f.mu.Lock()
		_, dup := f.txs[in.Reference]
		if !dup {
			f.txs[in.Reference] = &fakeTx{Status: "abandoned", Currency: in.Currency, AmountKobo: in.Amount, Email: in.Email}
		}
		f.mu.Unlock()
		if dup {
			answer(w, 400, map[string]any{"status": false, "message": "Duplicate Transaction Reference"})
			return
		}
		answer(w, 200, map[string]any{"status": true, "message": "Authorization URL created", "data": map[string]any{
			"authorization_url": "https://checkout.paystack.test/" + in.Reference, "access_code": "ac_" + in.Reference, "reference": in.Reference,
		}})
	})
	mux.HandleFunc("GET /transaction/verify/{reference}", func(w http.ResponseWriter, r *http.Request) {
		if !authorised(w, r) {
			return
		}
		f.mu.Lock()
		f.verifyCalls++
		status := f.verifyStatus
		var tx *fakeTx
		if got, ok := f.txs[r.PathValue("reference")]; ok {
			copied := *got
			tx = &copied
		}
		f.mu.Unlock()
		if status != 0 {
			answer(w, status, map[string]any{"status": false, "message": "The stand-in was told to fail"})
			return
		}
		if tx == nil {
			answer(w, 400, map[string]any{"status": false, "message": "Transaction reference not found"})
			return
		}
		data := map[string]any{
			"id": 4099260516, "status": tx.Status, "reference": r.PathValue("reference"), "amount": tx.AmountKobo, "currency": tx.Currency,
			"channel": "card", "gateway_response": tx.Gateway,
			// What must never be kept: the reusable card authorisation and the customer.
			"authorization": map[string]any{"authorization_code": "AUTH_secret_card_token", "last4": "4081", "bin": "408408"},
			"customer":      map[string]any{"email": tx.Email, "customer_code": "CUS_private"},
		}
		if tx.Status == "success" {
			data["paid_at"] = "2026-06-01T10:00:00.000Z"
		}
		answer(w, 200, map[string]any{"status": true, "message": "Verification successful", "data": data})
	})
	f.server = httptest.NewServer(mux)
	t.Cleanup(f.server.Close)
	return f
}

// set changes what the stand-in says about a transaction.
func (f *fakePaystack) set(reference string, change func(tx *fakeTx)) {
	f.mu.Lock()
	defer f.mu.Unlock()
	tx, ok := f.txs[reference]
	if !ok {
		tx = &fakeTx{}
		f.txs[reference] = tx
	}
	change(tx)
}

// pay makes the stand-in say the transaction was paid in full.
func (f *fakePaystack) pay(reference string) {
	f.set(reference, func(tx *fakeTx) { tx.Status, tx.Gateway = "success", "Successful" })
}

func (f *fakePaystack) down(init, verify int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.initStatus, f.verifyStatus = init, verify
}

func (f *fakePaystack) inits() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.initCalls
}

func (f *fakePaystack) verifies() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.verifyCalls
}

func (f *fakePaystack) tx(reference string) fakeTx {
	f.mu.Lock()
	defer f.mu.Unlock()
	if tx, ok := f.txs[reference]; ok {
		return *tx
	}
	return fakeTx{}
}

// syncBuffer is a log destination several goroutines can write to.
type syncBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (s *syncBuffer) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}

func (s *syncBuffer) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.String()
}

// payEnv is the service with payments switched on against the stand-in, logging at debug
// level into a buffer the test can read.
type payEnv struct {
	*env
	fake  *fakePaystack
	logs  *syncBuffer
	admin map[string]string
}

func newPayEnv(t *testing.T) *payEnv {
	e := newEnv(t, 1_000_000)
	e.shippedPricing()
	fake := newFakePaystack(t)
	client, err := paystack.New(fakePaystackKey, fake.server.URL)
	if err != nil {
		t.Fatal(err)
	}
	logs := &syncBuffer{}
	log := slog.New(slog.NewJSONHandler(logs, &slog.HandlerOptions{Level: slog.LevelDebug}))
	// Opening top-ups is limited to 10 a minute for each student, which TestPaymentsSwitchedOff
	// tests. The limit is configuration, and here it is set out of the way of the other tests.
	e.checkoutPerMin = 1000
	e.server.Close()
	e.server = httptest.NewServer(e.handlerWith(e.verifier, e.rateLimit, log, service.PaymentsConfig{
		Client: client, SecretKey: fakePaystackKey, CallbackURL: "https://app.edumart.test/wallet/return",
	}))
	t.Cleanup(e.server.Close)
	_, admin := e.person("Root", service.RoleAdmin)
	return &payEnv{env: e, fake: fake, logs: logs, admin: admin}
}

func topup(naira any) map[string]any {
	return map[string]any{"amountNaira": naira, "clientRequestId": uuid.New()}
}

// checkout opens a top-up and insists that it worked.
func (e *payEnv) checkout(auth map[string]string, body map[string]any) api.Payment {
	e.t.Helper()
	r := e.call("POST", "/v1/payments", body, auth)
	if r.status != 201 {
		e.t.Fatalf("checkout: %d %s", r.status, r.body)
	}
	var p api.Payment
	r.decode(e.t, &p)
	return p
}

func (e *payEnv) payment(auth map[string]string, id uuid.UUID) api.Payment {
	e.t.Helper()
	r := e.call("GET", "/v1/payments/"+id.String(), nil, auth)
	if r.status != 200 {
		e.t.Fatalf("get payment: %d %s", r.status, r.body)
	}
	var p api.Payment
	r.decode(e.t, &p)
	return p
}

func (e *payEnv) adminPayment(id uuid.UUID) api.AdminPaymentDetail {
	e.t.Helper()
	r := e.call("GET", "/v1/admin/payments/"+id.String(), nil, e.admin)
	if r.status != 200 {
		e.t.Fatalf("admin get payment: %d %s", r.status, r.body)
	}
	var p api.AdminPaymentDetail
	r.decode(e.t, &p)
	return p
}

// event builds the body of a webhook the way Paystack does.
func event(kind string, id int64, reference string) []byte {
	raw, err := json.Marshal(map[string]any{"event": kind, "data": map[string]any{
		"id": id, "reference": reference, "status": "success", "amount": 99999999, "currency": "NGN",
		"authorization": map[string]any{"authorization_code": "AUTH_secret_card_token"},
		"customer":      map[string]any{"email": "student@example.com"},
	}})
	if err != nil {
		panic(err)
	}
	return raw
}

// webhook delivers a body with the given signature header ("" sends none).
func (e *payEnv) webhook(body []byte, signature string) response {
	e.t.Helper()
	headers := map[string]string{}
	if signature != "" {
		headers["X-Paystack-Signature"] = signature
	}
	return e.call("POST", "/v1/webhooks/paystack", string(body), headers)
}

// deliver sends a correctly signed webhook.
func (e *payEnv) deliver(body []byte) response {
	e.t.Helper()
	return e.webhook(body, paystack.Sign(fakePaystackKey, body))
}

var eventIDs struct {
	mu   sync.Mutex
	next int64
}

func nextEventID() int64 {
	eventIDs.mu.Lock()
	defer eventIDs.mu.Unlock()
	eventIDs.next++
	return 7_000_000 + eventIDs.next
}

func (e *payEnv) exec(sql string, args ...any) {
	e.t.Helper()
	if _, err := e.st.Pool().Exec(context.Background(), sql, args...); err != nil {
		e.t.Fatal(err)
	}
}

func (e *payEnv) topups(payment uuid.UUID) int {
	e.t.Helper()
	return e.count(`SELECT count(*) FROM wallet_entries WHERE payment_id = $1 AND kind = 'topup'`, payment)
}

func TestPayments(t *testing.T) {
	e := newPayEnv(t)
	scenario := func(name string, fn func(t *testing.T)) {
		t.Run(name, func(t *testing.T) {
			e.fake.down(0, 0)
			fn(t)
			e.ledgersBalance(t)
		})
	}

	scenario("pricing is public and comes from the database", func(t *testing.T) {
		r := e.call("GET", "/v1/pricing", nil, nil)
		var p api.Pricing
		r.decode(t, &p)
		if r.status != 200 || !p.Purchasable || p.Currency != api.NGN || p.PointsPerNaira != 1 || p.TopupMinNaira != 200 || p.TopupMaxNaira != 20000 ||
			fmt.Sprint(p.TopupPresetsNaira) != "[200 500 1000 2000]" || p.FreeQuestionsPerDay != 20 || p.FreeMockExams != 1 ||
			p.PointsPerExtraQuestion != 1 || p.PointsPerSittingMock != 50 || p.PointsPerSubjectMock != 20 {
			t.Fatalf("pricing: %d %s", r.status, r.body)
		}
	})

	scenario("a top-up must be a whole number of naira within the limits, and nothing else may be sent", func(t *testing.T) {
		id, me := e.student()
		before := e.fake.inits()
		request := uuid.New().String()
		bad := map[string]string{
			"below the minimum":           `{"amountNaira": 199, "clientRequestId": "` + request + `"}`,
			"above the maximum":           `{"amountNaira": 20001, "clientRequestId": "` + request + `"}`,
			"zero":                        `{"amountNaira": 0, "clientRequestId": "` + request + `"}`,
			"negative":                    `{"amountNaira": -500, "clientRequestId": "` + request + `"}`,
			"a fraction of a naira":       `{"amountNaira": 200.5, "clientRequestId": "` + request + `"}`,
			"a number written as text":    `{"amountNaira": "500", "clientRequestId": "` + request + `"}`,
			"far too large":               `{"amountNaira": 99999999999999999999, "clientRequestId": "` + request + `"}`,
			"no amount":                   `{"clientRequestId": "` + request + `"}`,
			"no request id":               `{"amountNaira": 500}`,
			"the nil request id":          `{"amountNaira": 500, "clientRequestId": "00000000-0000-0000-0000-000000000000"}`,
			"the client names the points": `{"amountNaira": 500, "points": 1000000, "clientRequestId": "` + request + `"}`,
			"the client names the kobo":   `{"amountNaira": 500, "amountKobo": 1, "clientRequestId": "` + request + `"}`,
			"the client names the status": `{"amountNaira": 500, "status": "success", "clientRequestId": "` + request + `"}`,
			"the client names the email":  `{"amountNaira": 500, "email": "other@example.com", "clientRequestId": "` + request + `"}`,
			"the old plan purchase":       `{"planCode": "monthly", "clientRequestId": "` + request + `"}`,
		}
		for name, body := range bad {
			if r := e.call("POST", "/v1/payments", body, me); r.status != 422 || r.errorCode(t) != "validation_failed" {
				t.Errorf("%s: %d %s", name, r.status, r.body)
			}
		}
		// A request id that is not an id at all is refused before it is even read as a top-up.
		if r := e.call("POST", "/v1/payments", `{"amountNaira": 500, "clientRequestId": "again"}`, me); r.status != 400 && r.status != 422 {
			t.Errorf("a request id that is no id: %d %s", r.status, r.body)
		}
		if n := e.count(`SELECT count(*) FROM payments WHERE profile_id = $1`, id); n != 0 || e.fake.inits() != before {
			t.Fatalf("refused top-ups left %d payments and made %d calls to the provider", n, e.fake.inits()-before)
		}
		// The limits themselves are allowed.
		low, high := e.checkout(me, topup(200)), e.checkout(me, topup(20000))
		if low.Points != 200 || low.AmountKobo != 20000 || high.Points != 20000 || high.AmountKobo != 2000000 {
			t.Fatalf("the limits: %+v %+v", low, high)
		}
		if r := e.call("POST", "/v1/payments", topup(500), nil); r.status != 401 {
			t.Fatalf("a top-up without signing in: %d", r.status)
		}
	})

	scenario("₦200 becomes 200 points after a signed webhook, and only then", func(t *testing.T) {
		id, me := e.student()
		p := e.checkout(me, topup(200))
		if p.Status != api.PaymentStatusPending || p.Points != 200 || p.AmountKobo != 20000 || p.Currency != "NGN" ||
			p.AuthorizationUrl == nil || *p.AuthorizationUrl != "https://checkout.paystack.test/"+p.Reference || !strings.HasPrefix(p.Reference, service.ReferencePrefix) {
			t.Fatalf("the new payment: %+v", p)
		}
		// What the provider was asked for is the server's doing: kobo, and the token's email.
		if tx := e.fake.tx(p.Reference); tx.AmountKobo != 20000 || tx.Currency != "NGN" || tx.Email != "student@example.com" {
			t.Fatalf("the provider was asked for %+v", tx)
		}
		if w := e.wallet(me); w.Balance != 0 {
			t.Fatalf("points before paying: %d", w.Balance)
		}
		// Coming back from the checkout page proves nothing: the provider still says unpaid.
		if got := e.payment(me, p.Id); got.Status != api.PaymentStatusPending {
			t.Fatalf("status before paying: %s", got.Status)
		}
		if w := e.wallet(me); w.Balance != 0 {
			t.Fatalf("points after looking: %d", w.Balance)
		}

		e.fake.pay(p.Reference)
		if r := e.deliver(event("charge.success", nextEventID(), p.Reference)); r.status != 200 {
			t.Fatalf("webhook: %d %s", r.status, r.body)
		}
		if w := e.wallet(me); w.Balance != 200 {
			t.Fatalf("balance after the webhook: %d, want 200", w.Balance)
		}
		got := e.payment(me, p.Id)
		if got.Status != api.PaymentStatusSuccess || got.PaidAt == nil || got.AuthorizationUrl != nil || got.Points != 200 {
			t.Fatalf("the paid payment: %+v", got)
		}
		list := e.entries(me, "")
		if len(list.Data) != 1 || list.Data[0].Kind != api.Topup || list.Data[0].Delta != 200 || list.Data[0].BalanceAfter != 200 ||
			list.Data[0].PaymentId == nil || *list.Data[0].PaymentId != p.Id {
			t.Fatalf("the ledger: %+v", list.Data)
		}
		// The card authorisation and the customer are never stored, in the payment or the event.
		for _, query := range []string{
			`SELECT provider_payload::text FROM payments WHERE reference = $1`,
			`SELECT payload::text FROM payment_events WHERE reference = $1 LIMIT 1`,
		} {
			var kept string
			if err := e.st.Pool().QueryRow(context.Background(), query, p.Reference).Scan(&kept); err != nil {
				t.Fatal(err)
			}
			if strings.Contains(kept, "AUTH_secret_card_token") || strings.Contains(kept, "CUS_private") || strings.Contains(kept, "408408") || !strings.Contains(kept, p.Reference) {
				t.Fatalf("stored what must not be kept, or not what must: %s", kept)
			}
		}
		// The points can now be spent.
		e.exec(`INSERT INTO daily_usage (profile_id, day, questions_served, questions_answered) VALUES ($1, (now() AT TIME ZONE 'Africa/Lagos')::date, 20, 0)`, id)
		if s := e.newSet(me, paidSetOf("mathematics", 5)); s.PointsCharged == nil || *s.PointsCharged != 5 {
			t.Fatalf("spending the top-up: %v", s.PointsCharged)
		}
		if w := e.wallet(me); w.Balance != 195 {
			t.Fatalf("balance %d, want 195", w.Balance)
		}
	})

	scenario("a webhook that is not signed by our key is refused and leaves nothing", func(t *testing.T) {
		_, me := e.student()
		p := e.checkout(me, topup(500))
		e.fake.pay(p.Reference)
		body := event("charge.success", nextEventID(), p.Reference)
		good := paystack.Sign(fakePaystackKey, body)
		events := e.count(`SELECT count(*) FROM payment_events`)
		verifies := e.fake.verifies()
		tampered := bytes.Replace(body, []byte(p.Reference), []byte(p.Reference+"x"), 1)
		cases := map[string]struct {
			body      []byte
			signature string
		}{
			"no signature":                          {body, ""},
			"a signature made with another key":     {body, paystack.Sign("sk_test_ffffffffffffffffffffffffffffffffffffffff", body)},
			"a signature that is not hex":           {body, "not-a-signature"},
			"a signature cut short":                 {body, good[:64]},
			"the right signature in upper case...":  {tampered, strings.ToUpper(good)},
			"a body changed after signing":          {tampered, good},
			"a body with a byte added":              {append(append([]byte{}, body...), ' '), good},
			"the signature of an empty body":        {body, paystack.Sign(fakePaystackKey, nil)},
			"the key itself offered as a signature": {body, fakePaystackKey},
			"an HMAC-SHA256 of the body":            {body, strings.Repeat("ab", 32)},
		}
		for name, c := range cases {
			if r := e.webhook(c.body, c.signature); r.status != 401 || r.errorCode(t) != "unauthenticated" {
				t.Errorf("%s: %d %s", name, r.status, r.body)
			}
		}
		if n := e.count(`SELECT count(*) FROM payment_events`); n != events {
			t.Fatalf("forged webhooks stored %d events", n-events)
		}
		if e.fake.verifies() != verifies {
			t.Fatal("a forged webhook made the server call the provider")
		}
		if w := e.wallet(me); w.Balance != 0 || e.topups(p.Id) != 0 {
			t.Fatalf("a forged webhook credited points: %d", w.Balance)
		}
		if got := e.adminPayment(p.Id); got.Payment.Status != api.PaymentStatusPending || got.Credited {
			t.Fatalf("a forged webhook changed the payment: %+v", got.Payment)
		}
		// A signed body that is not an event is refused too, and stores nothing.
		for _, junk := range []string{`not json`, `{}`, `[]`, `{"event": ""}`} {
			if r := e.deliver([]byte(junk)); r.status != 400 && r.status != 422 {
				t.Errorf("signed junk %q: %d %s", junk, r.status, r.body)
			}
		}
		if n := e.count(`SELECT count(*) FROM payment_events`); n != events {
			t.Fatalf("junk stored %d events", n-events)
		}
	})

	scenario("the same event delivered five times, then ten at once, credits once", func(t *testing.T) {
		_, me := e.student()
		p := e.checkout(me, topup(1000))
		e.fake.pay(p.Reference)
		body := event("charge.success", nextEventID(), p.Reference)
		for i := range 5 {
			if r := e.deliver(body); r.status != 200 {
				t.Fatalf("delivery %d: %d %s", i+1, r.status, r.body)
			}
		}
		var wg sync.WaitGroup
		for range 10 {
			wg.Add(1)
			go func() {
				defer wg.Done()
				if r := e.deliver(body); r.status != 200 {
					t.Errorf("a concurrent delivery: %d %s", r.status, r.body)
				}
			}()
		}
		wg.Wait()
		// A different event about the same payment changes nothing either.
		if r := e.deliver(event("charge.success", nextEventID(), p.Reference)); r.status != 200 {
			t.Fatalf("a second event: %d", r.status)
		}
		if w := e.wallet(me); w.Balance != 1000 || e.topups(p.Id) != 1 {
			t.Fatalf("balance %d with %d top-up entries, want 1000 and 1", w.Balance, e.topups(p.Id))
		}
		if n := e.count(`SELECT count(*) FROM payment_events WHERE reference = $1`, p.Reference); n != 2 {
			t.Fatalf("%d events stored, want 2", n)
		}
	})

	scenario("a brand-new event delivered many times at once credits once", func(t *testing.T) {
		_, me := e.student()
		p := e.checkout(me, topup(500))
		e.fake.pay(p.Reference)
		body := event("charge.success", nextEventID(), p.Reference)
		var wg sync.WaitGroup
		for range 12 {
			wg.Add(1)
			go func() {
				defer wg.Done()
				if r := e.deliver(body); r.status != 200 {
					t.Errorf("a concurrent delivery: %d %s", r.status, r.body)
				}
			}()
		}
		wg.Wait()
		if w := e.wallet(me); w.Balance != 500 || e.topups(p.Id) != 1 {
			t.Fatalf("balance %d with %d top-up entries, want 500 and 1", w.Balance, e.topups(p.Id))
		}
	})

	scenario("money that does not match what was asked for credits nothing and is flagged", func(t *testing.T) {
		cases := []struct {
			name   string
			change func(tx *fakeTx)
			reason string
		}{
			{"paid less than asked", func(tx *fakeTx) { tx.AmountKobo = 100 }, "amount_mismatch"},
			{"paid more than asked", func(tx *fakeTx) { tx.AmountKobo = 5_000_000 }, "amount_mismatch"},
			{"paid in naira where kobo were asked", func(tx *fakeTx) { tx.AmountKobo = 500 }, "amount_mismatch"},
			{"paid in another currency", func(tx *fakeTx) { tx.Currency = "USD" }, "currency_mismatch"},
			{"paid in no currency", func(tx *fakeTx) { tx.Currency = "" }, "currency_mismatch"},
		}
		for _, c := range cases {
			_, me := e.student()
			p := e.checkout(me, topup(500))
			e.fake.pay(p.Reference)
			e.fake.set(p.Reference, c.change)
			if r := e.deliver(event("charge.success", nextEventID(), p.Reference)); r.status != 200 {
				t.Fatalf("%s: webhook %d %s", c.name, r.status, r.body)
			}
			got := e.adminPayment(p.Id)
			if got.Payment.Status != api.PaymentStatusFailed || !got.Payment.NeedsReview || got.Payment.ReviewReason == nil || *got.Payment.ReviewReason != c.reason || got.Credited {
				t.Errorf("%s: %+v", c.name, got.Payment)
			}
			if w := e.wallet(me); w.Balance != 0 || e.topups(p.Id) != 0 {
				t.Errorf("%s: credited %d points", c.name, w.Balance)
			}
			// Asking again, any way there is, still credits nothing.
			e.exec(`UPDATE payments SET last_checked_at = NULL WHERE id = $1`, p.Id)
			e.payment(me, p.Id)
			if r := e.call("POST", "/v1/admin/payments/"+p.Id.String()+"/reconcile", nil, e.admin); r.status != 200 {
				t.Fatalf("%s: admin reconcile %d %s", c.name, r.status, r.body)
			}
			if w := e.wallet(me); w.Balance != 0 {
				t.Errorf("%s: credited %d points on a second look", c.name, w.Balance)
			}
		}
	})

	scenario("a webhook that says success is not believed when the provider says otherwise", func(t *testing.T) {
		for _, status := range []string{"failed", "abandoned", "ongoing", "pending", "reversed", "successful", "success "} {
			_, me := e.student()
			p := e.checkout(me, topup(500))
			e.fake.set(p.Reference, func(tx *fakeTx) { tx.Status, tx.Gateway = status, "Declined" })
			if r := e.deliver(event("charge.success", nextEventID(), p.Reference)); r.status != 200 {
				t.Fatalf("provider says %q: webhook %d %s", status, r.status, r.body)
			}
			e.exec(`UPDATE payments SET last_checked_at = NULL WHERE id = $1`, p.Id)
			got := e.payment(me, p.Id)
			if got.Status == api.PaymentStatusSuccess || e.topups(p.Id) != 0 || e.wallet(me).Balance != 0 {
				t.Errorf("provider says %q: status %s, balance %d", status, got.Status, e.wallet(me).Balance)
			}
			if status == "failed" && (got.Status != api.PaymentStatusFailed || got.FailureReason == nil || *got.FailureReason != "Declined") {
				t.Errorf("a failed payment: %+v", got)
			}
		}
	})

	scenario("a webhook about a reference that is not ours is acknowledged, recorded and grants nothing", func(t *testing.T) {
		balances := e.count(`SELECT coalesce(sum(balance), 0) FROM wallets`)
		verifies := e.fake.verifies()
		for _, ref := range []string{"edm_nobodysreference0000000", "someone-elses-shop-123", ""} {
			body := event("charge.success", nextEventID(), ref)
			if r := e.deliver(body); r.status != 200 {
				t.Fatalf("reference %q: %d %s", ref, r.status, r.body)
			}
		}
		if n := e.count(`SELECT count(*) FROM payment_events WHERE reference IN ('edm_nobodysreference0000000', 'someone-elses-shop-123') AND processed_at IS NOT NULL`); n != 2 {
			t.Fatalf("%d of the two events recorded and closed", n)
		}
		if e.fake.verifies() != verifies {
			t.Fatal("the provider was asked about a payment that is not ours")
		}
		if n := e.count(`SELECT coalesce(sum(balance), 0) FROM wallets`); n != balances {
			t.Fatal("an unknown reference changed a balance")
		}
		// An event of a kind we do not act on is kept and closed too.
		if r := e.deliver(event("transfer.success", nextEventID(), "x")); r.status != 200 {
			t.Fatalf("an unrelated event: %d", r.status)
		}
	})

	scenario("a payment is its owner's: nobody else can read it, poll it or find it", func(t *testing.T) {
		_, me := e.student()
		_, other := e.student()
		mine := e.checkout(me, topup(500))
		theirs := e.checkout(other, topup(1000))
		if r := e.call("GET", "/v1/payments/"+theirs.Id.String(), nil, me); r.status != 404 || r.errorCode(t) != "not_found" {
			t.Fatalf("another student's payment: %d %s", r.status, r.body)
		}
		if r := e.call("GET", "/v1/payments/"+uuid.New().String(), nil, me); r.status != 404 {
			t.Fatalf("a payment that does not exist: %d", r.status)
		}
		var list api.PaymentList
		e.call("GET", "/v1/payments", nil, me).decode(t, &list)
		if len(list.Data) != 1 || list.Data[0].Id != mine.Id {
			t.Fatalf("my payments: %+v", list.Data)
		}
		e.call("GET", "/v1/payments?reference="+theirs.Reference, nil, me).decode(t, &list)
		if len(list.Data) != 0 {
			t.Fatalf("found another student's payment by its reference: %+v", list.Data)
		}
		e.call("GET", "/v1/payments?reference="+mine.Reference, nil, me).decode(t, &list)
		if len(list.Data) != 1 || list.Data[0].Id != mine.Id {
			t.Fatalf("my payment by its reference: %+v", list.Data)
		}
		// Paying theirs credits them, whoever is looking.
		e.fake.pay(theirs.Reference)
		e.deliver(event("charge.success", nextEventID(), theirs.Reference))
		if e.wallet(me).Balance != 0 || e.wallet(other).Balance != 1000 {
			t.Fatalf("balances: mine %d, theirs %d", e.wallet(me).Balance, e.wallet(other).Balance)
		}
	})

	scenario("the list of payments is paged, newest first", func(t *testing.T) {
		_, me := e.student()
		var made []uuid.UUID
		for _, naira := range []int{200, 300, 400} {
			made = append(made, e.checkout(me, topup(naira)).Id)
		}
		var page api.PaymentList
		e.call("GET", "/v1/payments?limit=2", nil, me).decode(t, &page)
		if len(page.Data) != 2 || page.NextCursor == nil || page.Data[0].Id != made[2] || page.Data[1].Id != made[1] {
			t.Fatalf("the first page: %+v", page)
		}
		var rest api.PaymentList
		e.call("GET", "/v1/payments?limit=2&cursor="+*page.NextCursor, nil, me).decode(t, &rest)
		if len(rest.Data) != 1 || rest.Data[0].Id != made[0] || rest.NextCursor != nil {
			t.Fatalf("the second page: %+v", rest)
		}
		if r := e.call("GET", "/v1/payments?cursor=nonsense", nil, me); r.status != 422 {
			t.Fatalf("a bad cursor: %d", r.status)
		}
	})

	scenario("the same request id opens one payment and calls the provider once", func(t *testing.T) {
		id, me := e.student()
		body := topup(500)
		before := e.fake.inits()
		first := e.checkout(me, body)
		for range 3 {
			if again := e.checkout(me, body); again.Id != first.Id || again.Reference != first.Reference || again.AuthorizationUrl == nil {
				t.Fatalf("the repeat: %+v", again)
			}
		}
		if n := e.fake.inits() - before; n != 1 {
			t.Fatalf("%d calls to initialize, want 1", n)
		}
		// The same id for another amount is refused, and changes nothing.
		other := map[string]any{"amountNaira": 5000, "clientRequestId": body["clientRequestId"]}
		if r := e.call("POST", "/v1/payments", other, me); r.status != 409 || r.errorCode(t) != "conflict" {
			t.Fatalf("the same id with another amount: %d %s", r.status, r.body)
		}
		if n := e.count(`SELECT count(*) FROM payments WHERE profile_id = $1`, id); n != 1 || e.fake.inits()-before != 1 {
			t.Fatalf("%d payments and %d calls to initialize, want 1 and 1", n, e.fake.inits()-before)
		}
		// Another student may use the same id: it is theirs.
		_, someone := e.student()
		if p := e.checkout(someone, body); p.Id == first.Id {
			t.Fatal("two students were given the same payment")
		}
		// Once paid, the repeat still answers with the same payment and credits nothing more.
		e.fake.pay(first.Reference)
		e.deliver(event("charge.success", nextEventID(), first.Reference))
		if again := e.checkout(me, body); again.Id != first.Id || again.Status != api.PaymentStatusSuccess || again.AuthorizationUrl != nil {
			t.Fatalf("the repeat after paying: %+v", again)
		}
		if r := e.call("POST", "/v1/payments", other, me); r.status != 409 {
			t.Fatalf("the same id with another amount after paying: %d", r.status)
		}
		if w := e.wallet(me); w.Balance != 500 {
			t.Fatalf("balance %d, want 500", w.Balance)
		}
	})

	scenario("the same request sent many times at once opens one payment and calls the provider once", func(t *testing.T) {
		id, me := e.student()
		body := topup(500)
		before := e.fake.inits()
		var (
			wg  sync.WaitGroup
			mu  sync.Mutex
			ids = map[uuid.UUID]bool{}
		)
		for range 8 {
			wg.Add(1)
			go func() {
				defer wg.Done()
				r := e.call("POST", "/v1/payments", body, me)
				switch {
				case r.status == 201:
					var p api.Payment
					r.decode(t, &p)
					mu.Lock()
					ids[p.Id] = true
					mu.Unlock()
				case r.status == 409 && r.errorCode(t) == "conflict":
					// A copy that arrived while the first was still talking to the provider.
				default:
					t.Errorf("a copy of the request: %d %s", r.status, r.body)
				}
			}()
		}
		wg.Wait()
		if len(ids) != 1 {
			t.Fatalf("%d different payments answered, want 1", len(ids))
		}
		if n := e.count(`SELECT count(*) FROM payments WHERE profile_id = $1`, id); n != 1 || e.fake.inits()-before != 1 {
			t.Fatalf("%d payments and %d calls to initialize, want 1 and 1", n, e.fake.inits()-before)
		}
	})

	scenario("an unfinished top-up of the same amount is handed back rather than opened twice", func(t *testing.T) {
		id, me := e.student()
		before := e.fake.inits()
		first := e.checkout(me, topup(500))
		if again := e.checkout(me, topup(500)); again.Id != first.Id {
			t.Fatal("a second transaction was opened for the same unfinished top-up")
		}
		if other := e.checkout(me, topup(700)); other.Id == first.Id {
			t.Fatal("another amount was given the first payment")
		}
		if n := e.count(`SELECT count(*) FROM payments WHERE profile_id = $1`, id); n != 2 || e.fake.inits()-before != 2 {
			t.Fatalf("%d payments and %d calls to initialize, want 2 and 2", n, e.fake.inits()-before)
		}
		// A student cannot pile up unfinished payments without end.
		for _, naira := range []int{800, 900, 1100} {
			e.checkout(me, topup(naira))
		}
		if r := e.call("POST", "/v1/payments", topup(1200), me); r.status != 429 || r.errorCode(t) != "rate_limited" {
			t.Fatalf("a sixth unfinished payment: %d %s", r.status, r.body)
		}
	})

	scenario("when the provider is down at checkout the answer is clean and nothing is left in the way", func(t *testing.T) {
		id, me := e.student()
		body := topup(500)
		for _, c := range []struct {
			status, want int
			code         string
		}{
			{500, 503, "payments_unavailable"},
			{503, 503, "payments_unavailable"},
			{429, 503, "payments_unavailable"},
			{401, 502, "payment_provider_error"},
			{404, 502, "payment_provider_error"},
			{400, 502, "payment_provider_error"},
		} {
			e.fake.down(c.status, 0)
			r := e.call("POST", "/v1/payments", body, me)
			if r.status != c.want || r.errorCode(t) != c.code {
				t.Errorf("provider answers %d: %d %s", c.status, r.status, r.body)
			}
			if strings.Contains(string(r.body), "stand-in") {
				t.Errorf("the provider's own words were passed to the client: %s", r.body)
			}
			if n := e.count(`SELECT count(*) FROM payments WHERE profile_id = $1`, id); n != 0 {
				t.Fatalf("provider answers %d: %d payments left behind", c.status, n)
			}
		}
		// The provider is back: the very same request now works.
		e.fake.down(0, 0)
		p := e.checkout(me, body)
		if p.AuthorizationUrl == nil || p.Status != api.PaymentStatusPending {
			t.Fatalf("the retry: %+v", p)
		}
		if w := e.wallet(me); w.Balance != 0 {
			t.Fatalf("balance %d", w.Balance)
		}
	})

	scenario("when the provider is down during the webhook, reconciliation settles it later, once", func(t *testing.T) {
		_, me := e.student()
		p := e.checkout(me, topup(2000))
		e.fake.pay(p.Reference)
		e.fake.down(0, 502)
		body := event("charge.success", nextEventID(), p.Reference)
		// The event is kept and the answer asks Paystack to send it again.
		if r := e.deliver(body); r.status != 503 || r.errorCode(t) != "payments_unavailable" {
			t.Fatalf("webhook with the provider down: %d %s", r.status, r.body)
		}
		if n := e.count(`SELECT count(*) FROM payment_events WHERE reference = $1 AND processed_at IS NULL`, p.Reference); n != 1 {
			t.Fatalf("%d unprocessed events kept, want 1", n)
		}
		if w := e.wallet(me); w.Balance != 0 {
			t.Fatalf("credited on the event's word alone: %d", w.Balance)
		}
		// The job runs while the provider is still down: nothing changes and nothing breaks.
		e.exec(`UPDATE payments SET created_at = now() - interval '11 minutes' WHERE id = $1`, p.Id)
		res, err := e.payments.Reconcile(context.Background(), 0)
		if err != nil || res.Errors == 0 || res.Succeeded != 0 {
			t.Fatalf("reconcile with the provider down: %+v %v", res, err)
		}
		if w := e.wallet(me); w.Balance != 0 {
			t.Fatalf("balance %d", w.Balance)
		}
		// The provider comes back and the job makes the missed webhook good.
		e.fake.down(0, 0)
		res, err = e.payments.Reconcile(context.Background(), 0)
		if err != nil || res.Succeeded < 1 {
			t.Fatalf("reconcile: %+v %v", res, err)
		}
		if w := e.wallet(me); w.Balance != 2000 || e.topups(p.Id) != 1 {
			t.Fatalf("after reconciliation: balance %d, %d top-up entries", w.Balance, e.topups(p.Id))
		}
		// Paystack's retry of the event, and another run of the job, change nothing.
		if r := e.deliver(body); r.status != 200 {
			t.Fatalf("the redelivered webhook: %d %s", r.status, r.body)
		}
		if _, err := e.payments.Reconcile(context.Background(), 0); err != nil {
			t.Fatal(err)
		}
		if w := e.wallet(me); w.Balance != 2000 || e.topups(p.Id) != 1 {
			t.Fatalf("after the retry: balance %d, %d top-up entries", w.Balance, e.topups(p.Id))
		}
		if n := e.count(`SELECT count(*) FROM payment_events WHERE reference = $1 AND processed_at IS NULL`, p.Reference); n != 0 {
			t.Fatalf("%d events still unprocessed", n)
		}
	})

	scenario("a card that worked after one that failed is found by reconciliation when its webhook is lost", func(t *testing.T) {
		_, me := e.student()
		p := e.checkout(me, topup(800))
		e.fake.set(p.Reference, func(tx *fakeTx) { tx.Status, tx.Gateway = "failed", strings.Repeat("₦", 100) })
		if r := e.deliver(event("charge.failed", nextEventID(), p.Reference)); r.status != 200 {
			t.Fatalf("webhook: %d %s", r.status, r.body)
		}
		if got := e.adminPayment(p.Id).Payment.Status; got != api.PaymentStatusFailed {
			t.Fatalf("status %s", got)
		}
		e.exec(`UPDATE payments SET created_at = now() - interval '20 minutes' WHERE id = $1`, p.Id)
		if _, err := e.payments.Reconcile(context.Background(), 0); err != nil {
			t.Fatal(err)
		}
		if w := e.wallet(me); w.Balance != 0 {
			t.Fatalf("a failed payment credited %d", w.Balance)
		}
		e.fake.pay(p.Reference)
		if _, err := e.payments.Reconcile(context.Background(), 0); err != nil {
			t.Fatal(err)
		}
		if w := e.wallet(me); w.Balance != 800 || e.topups(p.Id) != 1 {
			t.Fatalf("balance %d, %d top-up entries", w.Balance, e.topups(p.Id))
		}
	})

	scenario("nothing is closed as unpaid while the provider refuses our key", func(t *testing.T) {
		_, me := e.student()
		p := e.checkout(me, topup(900))
		e.exec(`UPDATE payments SET created_at = now() - interval '25 hours' WHERE id = $1`, p.Id)
		e.fake.pay(p.Reference)
		e.fake.down(0, 401)
		res, err := e.payments.Reconcile(context.Background(), 0)
		if err != nil || res.Errors == 0 || res.Abandoned != 0 {
			t.Fatalf("reconcile with a refused key: %+v %v", res, err)
		}
		if r := e.call("POST", "/v1/admin/payments/"+p.Id.String()+"/reconcile", nil, e.admin); r.status != 503 {
			t.Fatalf("admin reconcile with a refused key: %d %s", r.status, r.body)
		}
		if got := e.adminPayment(p.Id).Payment.Status; got != api.PaymentStatusPending {
			t.Fatalf("status %s", got)
		}
		e.fake.down(0, 0)
		if _, err := e.payments.Reconcile(context.Background(), 0); err != nil {
			t.Fatal(err)
		}
		if w := e.wallet(me); w.Balance != 900 {
			t.Fatalf("balance %d", w.Balance)
		}
	})

	scenario("reconciliation leaves fresh payments alone, closes old unpaid ones, and a late payment is still honoured", func(t *testing.T) {
		_, me := e.student()
		fresh := e.checkout(me, topup(300))
		waiting := e.checkout(me, topup(400))
		old := e.checkout(me, topup(600))
		unknown := e.checkout(me, topup(700))
		e.exec(`UPDATE payments SET created_at = now() - interval '11 minutes' WHERE id = $1`, waiting.Id)
		e.exec(`UPDATE payments SET created_at = now() - interval '25 hours' WHERE id = ANY($1)`, []uuid.UUID{old.Id, unknown.Id})
		// The provider has never heard of this one.
		e.fake.mu.Lock()
		delete(e.fake.txs, unknown.Reference)
		e.fake.mu.Unlock()

		if _, err := e.payments.Reconcile(context.Background(), 0); err != nil {
			t.Fatal(err)
		}
		status := func(id uuid.UUID) api.PaymentStatus { return e.adminPayment(id).Payment.Status }
		if status(fresh.Id) != api.PaymentStatusPending || status(waiting.Id) != api.PaymentStatusPending ||
			status(old.Id) != api.PaymentStatusAbandoned || status(unknown.Id) != api.PaymentStatusAbandoned {
			t.Fatalf("after the job: fresh %s, waiting %s, old %s, unknown %s", status(fresh.Id), status(waiting.Id), status(old.Id), status(unknown.Id))
		}
		if got := e.adminPayment(fresh.Id); got.Payment.LastCheckedAt != nil {
			t.Fatal("the job asked about a payment opened a moment ago")
		}
		if w := e.wallet(me); w.Balance != 0 {
			t.Fatalf("balance %d", w.Balance)
		}
		// An abandoned payment no longer stands in the way, and reading it costs no call.
		verifies := e.fake.verifies()
		if got := e.payment(me, old.Id); got.Status != api.PaymentStatusAbandoned || got.AuthorizationUrl != nil || e.fake.verifies() != verifies {
			t.Fatalf("the abandoned payment: %+v", got)
		}
		// The student did pay after all, a day late: the money is real, so it is honoured.
		e.fake.pay(old.Reference)
		if r := e.deliver(event("charge.success", nextEventID(), old.Reference)); r.status != 200 {
			t.Fatalf("the late webhook: %d %s", r.status, r.body)
		}
		if w := e.wallet(me); w.Balance != 600 || status(old.Id) != api.PaymentStatusSuccess || e.topups(old.Id) != 1 {
			t.Fatalf("the late payment: balance %d, status %s", w.Balance, status(old.Id))
		}
	})

	scenario("the webhook, the job, the student's poll and an admin all settling at once credit once", func(t *testing.T) {
		for round := range 5 {
			_, me := e.student()
			p := e.checkout(me, topup(500))
			e.exec(`UPDATE payments SET created_at = now() - interval '11 minutes' WHERE id = $1`, p.Id)
			e.fake.pay(p.Reference)
			body := event("charge.success", nextEventID(), p.Reference)
			other := event("charge.success", nextEventID(), p.Reference)
			var wg sync.WaitGroup
			run := func(fn func()) {
				wg.Add(1)
				go func() {
					defer wg.Done()
					fn()
				}()
			}
			for range 3 {
				run(func() {
					if r := e.deliver(body); r.status != 200 {
						t.Errorf("webhook: %d %s", r.status, r.body)
					}
				})
				run(func() {
					if r := e.deliver(other); r.status != 200 {
						t.Errorf("second webhook: %d %s", r.status, r.body)
					}
				})
				run(func() {
					if _, err := e.payments.Reconcile(context.Background(), 0); err != nil {
						t.Errorf("reconcile: %v", err)
					}
				})
				run(func() { e.payment(me, p.Id) })
				run(func() {
					if r := e.call("POST", "/v1/admin/payments/"+p.Id.String()+"/reconcile", nil, e.admin); r.status != 200 {
						t.Errorf("admin reconcile: %d %s", r.status, r.body)
					}
				})
			}
			wg.Wait()
			if w := e.wallet(me); w.Balance != 500 || e.topups(p.Id) != 1 {
				t.Fatalf("round %d: balance %d with %d top-up entries, want 500 and 1", round, w.Balance, e.topups(p.Id))
			}
		}
	})

	scenario("the student's own status check can settle a paid payment, and cannot be used to hammer the provider", func(t *testing.T) {
		_, me := e.student()
		p := e.checkout(me, topup(500))
		verifies := e.fake.verifies()
		// The provider says abandoned, then failed is not yet said: nothing is granted.
		for range 5 {
			if got := e.payment(me, p.Id); got.Status != api.PaymentStatusPending {
				t.Fatalf("status %s", got.Status)
			}
		}
		if n := e.fake.verifies() - verifies; n != 1 {
			t.Fatalf("5 polls made %d calls to the provider, want 1", n)
		}
		// No webhook ever arrives; the next allowed check finds the money.
		e.fake.pay(p.Reference)
		if got := e.payment(me, p.Id); got.Status != api.PaymentStatusPending {
			t.Fatal("a poll inside the gap asked the provider again")
		}
		e.exec(`UPDATE payments SET last_checked_at = now() - interval '11 seconds' WHERE id = $1`, p.Id)
		if got := e.payment(me, p.Id); got.Status != api.PaymentStatusSuccess {
			t.Fatalf("status %s after the provider said paid", got.Status)
		}
		if w := e.wallet(me); w.Balance != 500 || e.topups(p.Id) != 1 {
			t.Fatalf("balance %d", w.Balance)
		}
		// With the provider down the student still gets an answer.
		q := e.checkout(me, topup(300))
		e.fake.down(0, 500)
		if got := e.payment(me, q.Id); got.Status != api.PaymentStatusPending {
			t.Fatalf("status with the provider down: %s", got.Status)
		}
	})

	scenario("a change of rate never alters a payment already under way", func(t *testing.T) {
		_, me := e.student()
		before := e.checkout(me, topup(200))
		e.exec(`UPDATE pricing SET points_per_naira = 3, topup_min_naira = 100, topup_max_naira = 500`)
		defer e.exec(`UPDATE pricing SET points_per_naira = 1, topup_min_naira = 200, topup_max_naira = 20000`)
		// The limits and the rate in force now apply to new top-ups...
		if r := e.call("POST", "/v1/payments", topup(600), me); r.status != 422 {
			t.Fatalf("above the new maximum: %d %s", r.status, r.body)
		}
		after := e.checkout(me, topup(100))
		if after.Points != 300 || after.AmountKobo != 10000 {
			t.Fatalf("a top-up at the new rate: %+v", after)
		}
		// ...and a new top-up of the same amount is a new payment, because it buys something else.
		same := e.checkout(me, topup(200))
		if same.Id == before.Id || same.Points != 600 {
			t.Fatalf("a top-up of the same amount at the new rate: %+v", same)
		}
		// The old one credits what it promised.
		for _, p := range []api.Payment{before, after} {
			e.fake.pay(p.Reference)
			e.deliver(event("charge.success", nextEventID(), p.Reference))
		}
		if w := e.wallet(me); w.Balance != 200+300 {
			t.Fatalf("balance %d, want 500", w.Balance)
		}
	})

	scenario("a refund or a dispute flags the payment for an admin and takes nothing by itself", func(t *testing.T) {
		id, me := e.student()
		p := e.checkout(me, topup(1000))
		e.fake.pay(p.Reference)
		e.deliver(event("charge.success", nextEventID(), p.Reference))
		// The student spends most of it.
		e.exec(`INSERT INTO daily_usage (profile_id, day, questions_served, questions_answered) VALUES ($1, (now() AT TIME ZONE 'Africa/Lagos')::date, 20, 0)`, id)
		for range 9 {
			e.give(e.admin, id, -100)
		}
		refund, err := json.Marshal(map[string]any{"event": "refund.processed", "data": map[string]any{"id": nextEventID(), "transaction_reference": p.Reference, "amount": 100000}})
		if err != nil {
			t.Fatal(err)
		}
		if r := e.deliver(refund); r.status != 200 {
			t.Fatalf("refund event: %d %s", r.status, r.body)
		}
		got := e.adminPayment(p.Id)
		if !got.Payment.NeedsReview || got.Payment.ReviewReason == nil || *got.Payment.ReviewReason != "refund.processed" || got.Payment.Status != api.PaymentStatusSuccess || !got.Credited {
			t.Fatalf("after the refund event: %+v", got.Payment)
		}
		if len(got.Events) != 2 || got.Events[0].Type != "refund.processed" || got.Events[0].ProcessedAt == nil {
			t.Fatalf("the payment's events: %+v", got.Events)
		}
		if w := e.wallet(me); w.Balance != 100 {
			t.Fatalf("the refund took points by itself: balance %d", w.Balance)
		}
		// It shows in the admin's list of payments to look at.
		var flagged api.AdminPaymentList
		e.call("GET", "/v1/admin/payments?needsReview=true&profileId="+id.String(), nil, e.admin).decode(t, &flagged)
		if len(flagged.Data) != 1 || flagged.Data[0].Id != p.Id {
			t.Fatalf("payments to review: %+v", flagged.Data)
		}
		// The admin takes back what is left. More than that is refused: no balance goes below zero.
		r := e.call("POST", "/v1/admin/wallets/"+id.String()+"/adjust", map[string]any{"deltaPoints": -1000, "note": "Refunded in Paystack"}, e.admin)
		if r.status != 409 || r.errorCode(t) != "conflict" {
			t.Fatalf("taking back more than is left: %d %s", r.status, r.body)
		}
		if w := e.wallet(me); w.Balance != 100 {
			t.Fatalf("a refused adjustment changed the balance: %d", w.Balance)
		}
		e.give(e.admin, id, -100)
		if w := e.wallet(me); w.Balance != 0 {
			t.Fatalf("balance %d, want 0", w.Balance)
		}
		// A dispute, which names the transaction another way, is flagged too.
		q := e.checkout(me, topup(300))
		dispute, err := json.Marshal(map[string]any{"event": "charge.dispute.create", "data": map[string]any{"id": nextEventID(), "transaction": map[string]any{"reference": q.Reference}}})
		if err != nil {
			t.Fatal(err)
		}
		if r := e.deliver(dispute); r.status != 200 {
			t.Fatalf("dispute event: %d %s", r.status, r.body)
		}
		if got := e.adminPayment(q.Id); !got.Payment.NeedsReview || *got.Payment.ReviewReason != "charge.dispute.create" {
			t.Fatalf("after the dispute: %+v", got.Payment)
		}
	})

	scenario("an admin can find payments, ask the provider about one, and it is written in the audit log", func(t *testing.T) {
		id, me := e.student()
		paid := e.checkout(me, topup(500))
		open := e.checkout(me, topup(900))
		e.fake.pay(paid.Reference)

		var list api.AdminPaymentList
		r := e.call("GET", "/v1/admin/payments?profileId="+id.String(), nil, e.admin)
		r.decode(t, &list)
		if r.status != 200 || len(list.Data) != 2 || list.Data[0].Id != open.Id || list.Data[0].ProfileId == nil || *list.Data[0].ProfileId != id {
			t.Fatalf("an admin's list for one student: %d %s", r.status, r.body)
		}
		// Staff are not handed the student's checkout address.
		if strings.Contains(string(r.body), "checkout.paystack.test") || strings.Contains(string(r.body), "authorizationUrl") {
			t.Fatalf("the admin list carries checkout addresses: %s", r.body)
		}
		e.call("GET", "/v1/admin/payments?reference="+paid.Reference, nil, e.admin).decode(t, &list)
		if len(list.Data) != 1 || list.Data[0].Id != paid.Id {
			t.Fatalf("by reference: %+v", list.Data)
		}
		e.call("GET", "/v1/admin/payments?status=pending&profileId="+id.String()+"&limit=1", nil, e.admin).decode(t, &list)
		if len(list.Data) != 1 || list.NextCursor == nil {
			t.Fatalf("pending, one a page: %+v", list)
		}
		var overview api.AdminOverview
		e.call("GET", "/v1/admin/overview", nil, e.admin).decode(t, &overview)
		if overview.Payments == nil || overview.Payments.Pending < 2 {
			t.Fatalf("the overview's payment counts: %+v", overview.Payments)
		}

		// The student says they paid and has no points: no webhook came. The admin asks.
		r = e.call("POST", "/v1/admin/payments/"+paid.Id.String()+"/reconcile", nil, e.admin)
		var detail api.AdminPaymentDetail
		r.decode(t, &detail)
		if r.status != 200 || detail.Payment.Status != api.PaymentStatusSuccess || !detail.Credited {
			t.Fatalf("admin reconcile: %d %s", r.status, r.body)
		}
		if w := e.wallet(me); w.Balance != 500 {
			t.Fatalf("balance %d, want 500", w.Balance)
		}
		// Asking again, and asking about the unpaid one, grants nothing.
		e.call("POST", "/v1/admin/payments/"+paid.Id.String()+"/reconcile", nil, e.admin)
		r = e.call("POST", "/v1/admin/payments/"+open.Id.String()+"/reconcile", nil, e.admin)
		r.decode(t, &detail)
		if r.status != 200 || detail.Payment.Status != api.PaymentStatusPending || detail.Credited {
			t.Fatalf("admin reconcile of an unpaid payment: %d %s", r.status, r.body)
		}
		if w := e.wallet(me); w.Balance != 500 || e.topups(paid.Id) != 1 {
			t.Fatalf("balance %d", w.Balance)
		}
		if r := e.call("POST", "/v1/admin/payments/"+uuid.New().String()+"/reconcile", nil, e.admin); r.status != 404 {
			t.Fatalf("reconcile of nothing: %d", r.status)
		}
		e.fake.down(0, 500)
		if r := e.call("POST", "/v1/admin/payments/"+open.Id.String()+"/reconcile", nil, e.admin); r.status != 503 {
			t.Fatalf("reconcile with the provider down: %d %s", r.status, r.body)
		}
		log := e.auditLog(e.admin, "?action=payment.reconcile&entityId="+paid.Id.String())
		if len(log) != 2 || log[1].After == nil || (*log[1].After)["status"] != "success" || (*log[1].After)["credited"] != true ||
			(*log[1].Before)["status"] != "pending" || (*log[1].Before)["credited"] != false {
			t.Fatalf("the audit log of the reconcile: %+v", log)
		}
	})

	scenario("an admin can adjust a wallet up and down with a reason, never below zero, and it is audited", func(t *testing.T) {
		id, me := e.student()
		adjust := func(body any) response {
			return e.call("POST", "/v1/admin/wallets/"+id.String()+"/adjust", body, e.admin)
		}
		r := adjust(map[string]any{"deltaPoints": 300, "note": "  Paid by bank transfer, receipt 4411  "})
		var w api.AdminWallet
		r.decode(t, &w)
		if r.status != 200 || w.Balance != 300 || w.ProfileId != id || len(w.Entries) != 1 || w.Entries[0].Kind != api.Adjustment ||
			w.Entries[0].Delta != 300 || w.Entries[0].Note == nil || *w.Entries[0].Note != "Paid by bank transfer, receipt 4411" || w.Entries[0].ActorId == nil {
			t.Fatalf("adjust up: %d %s", r.status, r.body)
		}
		r = adjust(map[string]any{"deltaPoints": -120, "note": "Refunded ₦120 in Paystack"})
		r.decode(t, &w)
		if r.status != 200 || w.Balance != 180 || len(w.Entries) != 2 || w.Entries[0].Delta != -120 || w.Entries[0].BalanceAfter != 180 {
			t.Fatalf("adjust down: %d %s", r.status, r.body)
		}
		if r := adjust(map[string]any{"deltaPoints": -181, "note": "Too much"}); r.status != 409 || r.errorCode(t) != "conflict" {
			t.Fatalf("below zero: %d %s", r.status, r.body)
		}
		// Exactly to zero is allowed.
		if r := adjust(map[string]any{"deltaPoints": -180, "note": "Closing the balance"}); r.status != 200 {
			t.Fatalf("to zero: %d %s", r.status, r.body)
		}
		if r := adjust(map[string]any{"deltaPoints": -1, "note": "One more"}); r.status != 409 {
			t.Fatalf("below zero from zero: %d %s", r.status, r.body)
		}
		refused := map[string]string{
			"zero":                 `{"deltaPoints": 0, "note": "Nothing"}`,
			"more than the bound":  `{"deltaPoints": 100001, "note": "Too generous"}`,
			"less than the bound":  `{"deltaPoints": -100001, "note": "Too harsh"}`,
			"a fraction":           `{"deltaPoints": 1.5, "note": "Half a point"}`,
			"no note":              `{"deltaPoints": 5}`,
			"an empty note":        `{"deltaPoints": 5, "note": ""}`,
			"a note of spaces":     `{"deltaPoints": 5, "note": "    "}`,
			"a kind of its own":    `{"deltaPoints": 5, "note": "x", "kind": "topup"}`,
			"a balance of its own": `{"deltaPoints": 5, "note": "x", "balance": 99999}`,
		}
		for name, body := range refused {
			if r := adjust(body); r.status != 422 {
				t.Errorf("%s: %d %s", name, r.status, r.body)
			}
		}
		if r := e.call("POST", "/v1/admin/wallets/"+uuid.New().String()+"/adjust", map[string]any{"deltaPoints": 5, "note": "Nobody"}, e.admin); r.status != 404 {
			t.Fatalf("a wallet for nobody: %d %s", r.status, r.body)
		}
		if r := e.call("GET", "/v1/admin/wallets/"+uuid.New().String(), nil, e.admin); r.status != 404 {
			t.Fatalf("reading a wallet for nobody: %d", r.status)
		}
		// The bound itself is allowed.
		if r := adjust(map[string]any{"deltaPoints": 100000, "note": "The most one adjustment may give"}); r.status != 200 {
			t.Fatalf("the bound: %d %s", r.status, r.body)
		}

		r = e.call("GET", "/v1/admin/wallets/"+id.String()+"?limit=2", nil, e.admin)
		r.decode(t, &w)
		if r.status != 200 || w.Balance != 100000 || len(w.Entries) != 2 || w.NextCursor == nil || w.FirstName != "Chidi" {
			t.Fatalf("an admin reads the wallet: %d %s", r.status, r.body)
		}
		if got := e.wallet(me); got.Balance != 100000 {
			t.Fatalf("the student's balance: %d", got.Balance)
		}
		if n := e.count(`SELECT count(*) FROM wallet_entries WHERE profile_id = $1`, id); n != 4 {
			t.Fatalf("%d entries, want 4: refused adjustments must leave none", n)
		}
		log := e.auditLog(e.admin, "?action=wallet.adjust&entityId="+id.String())
		if len(log) != 4 {
			t.Fatalf("%d audit entries for 4 adjustments", len(log))
		}
		first := log[len(log)-1]
		if first.EntityType != "wallet" || first.ActorRole != "admin" || (*first.Before)["balance"] != float64(0) || (*first.After)["balance"] != float64(300) ||
			(*first.After)["deltaPoints"] != float64(300) || (*first.After)["note"] != "Paid by bank transfer, receipt 4411" {
			t.Fatalf("the audit entry: %+v", first)
		}
	})

	scenario("an adjustment sent twice, one after the other or at once, is made once", func(t *testing.T) {
		id, me := e.student()
		path := "/v1/admin/wallets/" + id.String() + "/adjust"
		body := map[string]any{"deltaPoints": 70, "note": " Bank transfer 9 ", "clientRequestId": uuid.New()}
		var wg sync.WaitGroup
		for range 8 {
			wg.Add(1)
			go func() {
				defer wg.Done()
				if r := e.call("POST", path, body, e.admin); r.status != 200 {
					t.Errorf("adjust: %d %s", r.status, r.body)
				}
			}()
		}
		wg.Wait()
		r := e.call("POST", path, body, e.admin)
		var w api.AdminWallet
		r.decode(t, &w)
		if r.status != 200 || w.Balance != 70 || len(w.Entries) != 1 {
			t.Fatalf("a repeat: %d %s", r.status, r.body)
		}
		if log := e.auditLog(e.admin, "?action=wallet.adjust&entityId="+id.String()); len(log) != 1 {
			t.Fatalf("%d audit entries, want 1", len(log))
		}
		// The same id for something else is refused; a new id is a new change.
		body["deltaPoints"] = 71
		if r := e.call("POST", path, body, e.admin); r.status != 409 {
			t.Fatalf("a used id for another change: %d %s", r.status, r.body)
		}
		body["deltaPoints"], body["clientRequestId"] = 70, uuid.New()
		if r := e.call("POST", path, body, e.admin); r.status != 200 {
			t.Fatalf("a second change: %d %s", r.status, r.body)
		}
		if got := e.wallet(me); got.Balance != 140 {
			t.Fatalf("balance %d", got.Balance)
		}
	})

	scenario("a payment that was dealt with leaves the list to check, and only something new brings it back", func(t *testing.T) {
		_, me := e.student()
		p := e.checkout(me, topup(500))
		resolve := func(reason, note string) response {
			return e.call("POST", "/v1/admin/payments/"+p.Id.String()+"/resolve-review", map[string]any{"reviewReason": reason, "note": note}, e.admin)
		}
		if r := resolve("amount_mismatch", "Nothing to do"); r.status != 409 {
			t.Fatalf("not waiting to be checked: %d %s", r.status, r.body)
		}
		e.fake.set(p.Reference, func(tx *fakeTx) { tx.Status, tx.AmountKobo = "success", 100 })
		if r := e.deliver(event("charge.success", nextEventID(), p.Reference)); r.status != 200 {
			t.Fatalf("webhook: %d %s", r.status, r.body)
		}
		if got := e.adminPayment(p.Id); !got.Payment.NeedsReview {
			t.Fatalf("not flagged: %+v", got.Payment)
		}
		if r := resolve("amount_mismatch", "   "); r.status != 422 {
			t.Fatalf("no note: %d %s", r.status, r.body)
		}
		if r := resolve("refund.processed", "Looked at something else"); r.status != 409 {
			t.Fatalf("another reason: %d %s", r.status, r.body)
		}
		r := resolve("amount_mismatch", "Refunded the ₦1 in Paystack")
		var got api.AdminPaymentDetail
		r.decode(t, &got)
		if r.status != 200 || got.Payment.NeedsReview || got.Credited || got.Payment.Status != api.PaymentStatusFailed {
			t.Fatalf("resolve: %d %s", r.status, r.body)
		}
		log := e.auditLog(e.admin, "?action=payment.resolve_review&entityId="+p.Id.String())
		if len(log) != 1 || (*log[0].After)["note"] != "Refunded the ₦1 in Paystack" || (*log[0].Before)["reviewReason"] != "amount_mismatch" {
			t.Fatalf("the audit log: %+v", log)
		}
		// The job and the admin's own check see the same mismatch again: that is not news.
		e.exec(`UPDATE payments SET created_at = now() - interval '20 minutes' WHERE id = $1`, p.Id)
		if _, err := e.payments.Reconcile(context.Background(), 0); err != nil {
			t.Fatal(err)
		}
		if r := e.call("POST", "/v1/admin/payments/"+p.Id.String()+"/reconcile", nil, e.admin); r.status != 200 {
			t.Fatalf("admin reconcile: %d %s", r.status, r.body)
		}
		if got := e.adminPayment(p.Id); got.Payment.NeedsReview {
			t.Fatalf("flagged again for the same thing: %+v", got.Payment)
		}
		// A dispute is.
		if r := e.deliver(event("charge.dispute.create", nextEventID(), p.Reference)); r.status != 200 {
			t.Fatalf("dispute: %d %s", r.status, r.body)
		}
		if got := e.adminPayment(p.Id); !got.Payment.NeedsReview || *got.Payment.ReviewReason != "charge.dispute.create" {
			t.Fatalf("a dispute after the first was dealt with: %+v", got.Payment)
		}
	})

	scenario("only an admin may touch payments and wallets: editors and reviewers are refused", func(t *testing.T) {
		id, me := e.student()
		p := e.checkout(me, topup(500))
		entries := e.count(`SELECT count(*) FROM wallet_entries`)
		for _, role := range []string{service.RoleEditor, service.RoleReviewer} {
			_, staff := e.person("Staff", role)
			routes := []struct {
				method, path string
				body         any
			}{
				{"GET", "/v1/admin/payments", nil},
				{"GET", "/v1/admin/payments/" + p.Id.String(), nil},
				{"POST", "/v1/admin/payments/" + p.Id.String() + "/reconcile", nil},
				{"POST", "/v1/admin/payments/" + p.Id.String() + "/resolve-review", map[string]any{"reviewReason": "x", "note": "y"}},
				{"GET", "/v1/admin/wallets/" + id.String(), nil},
				{"POST", "/v1/admin/wallets/" + id.String() + "/adjust", map[string]any{"deltaPoints": 50, "note": "For a friend"}},
			}
			for _, rt := range routes {
				if r := e.call(rt.method, rt.path, rt.body, staff); r.status != 403 || r.errorCode(t) != "forbidden" {
					t.Errorf("%s as %s: %d %s", rt.path, role, r.status, r.body)
				}
			}
			// Nor can staff give themselves points by any other road.
			var overview api.AdminOverview
			e.call("GET", "/v1/admin/overview", nil, staff).decode(t, &overview)
			if overview.Payments != nil {
				t.Errorf("a %s is shown the payment counts", role)
			}
		}
		// A student cannot adjust their own wallet.
		if r := e.call("POST", "/v1/admin/wallets/"+id.String()+"/adjust", map[string]any{"deltaPoints": 50, "note": "For me"}, me); r.status != 403 {
			t.Fatalf("a student adjusted a wallet: %d", r.status)
		}
		if n := e.count(`SELECT count(*) FROM wallet_entries`); n != entries {
			t.Fatal("a refused request wrote to the ledger")
		}
	})

	scenario("nothing but a verified payment, a spend or an admin's adjustment can change a balance", func(t *testing.T) {
		id, me := e.student()
		p := e.checkout(me, topup(500))
		// There is no way to write to a wallet, a ledger or a payment from outside.
		for _, try := range []struct{ method, path string }{
			{"POST", "/v1/me/wallet"}, {"PUT", "/v1/me/wallet"}, {"PATCH", "/v1/me/wallet"}, {"DELETE", "/v1/me/wallet"},
			{"POST", "/v1/me/wallet/entries"}, {"DELETE", "/v1/me/wallet/entries"},
			{"PUT", "/v1/payments/" + p.Id.String()}, {"PATCH", "/v1/payments/" + p.Id.String()}, {"DELETE", "/v1/payments/" + p.Id.String()},
			{"POST", "/v1/payments/" + p.Id.String() + "/verify"}, {"POST", "/v1/payments/" + p.Id.String() + "/confirm"},
			{"PUT", "/v1/pricing"}, {"POST", "/v1/pricing"},
		} {
			body := map[string]any{"status": "success", "balance": 99999, "points": 99999, "delta": 99999}
			if r := e.call(try.method, try.path, body, me); r.status != 404 && r.status != 400 {
				t.Errorf("%s %s: %d %s", try.method, try.path, r.status, r.body)
			}
		}
		// Query parameters on the status check are not believed either.
		e.call("GET", "/v1/payments/"+p.Id.String()+"?status=success&paid=true&reference="+p.Reference+"&trxref="+p.Reference, nil, me)
		if w := e.wallet(me); w.Balance != 0 || e.count(`SELECT count(*) FROM wallet_entries WHERE profile_id = $1`, id) != 0 {
			t.Fatalf("balance %d", w.Balance)
		}
		if got := e.payment(me, p.Id); got.Status != api.PaymentStatusPending {
			t.Fatalf("status %s", got.Status)
		}
	})

	// Last of all: everything above ran with debug logging into a buffer. The secret key and
	// what a payment response carries must not be in it, in any form.
	t.Run("the logs never hold the secret key or a card authorisation", func(t *testing.T) {
		_, me := e.student()
		// Make sure the failure paths have logged too: checkout and webhook, provider up and down.
		e.fake.down(500, 500)
		e.call("POST", "/v1/payments", topup(500), me)
		e.fake.down(0, 0)
		p := e.checkout(me, topup(500))
		e.fake.pay(p.Reference)
		body := event("charge.success", nextEventID(), p.Reference)
		e.webhook(body, "bad")
		e.fake.down(0, 500)
		e.deliver(body)
		e.exec(`UPDATE payments SET last_checked_at = NULL WHERE id = $1`, p.Id)
		e.payment(me, p.Id)
		e.fake.down(0, 0)
		e.deliver(body)

		logged := e.logs.String()
		for _, needle := range []string{"payment opened", "payment settled and points credited", p.Reference} {
			if !strings.Contains(logged, needle) {
				t.Errorf("the log does not mention %q: the test would prove nothing", needle)
			}
		}
		secrets := map[string]string{
			"the secret key":             fakePaystackKey,
			"the key without its prefix": strings.TrimPrefix(fakePaystackKey, "sk_test_"),
			"any Paystack secret key":    "sk_test_",
			"a bearer header":            "Bearer ",
			"the card authorisation":     "AUTH_secret_card_token",
			"the card's first digits":    "408408",
			"the customer code":          "CUS_private",
			"the webhook signature":      paystack.Sign(fakePaystackKey, body),
			"the student's email":        "student@example.com",
			"the checkout address":       "checkout.paystack.test",
		}
		for what, secret := range secrets {
			if strings.Contains(logged, secret) {
				at := strings.Index(logged, secret)
				t.Errorf("the log holds %s: ...%s...", what, logged[max(0, at-120):min(len(logged), at+40)])
			}
		}
		if e.fake.badAuth != 0 {
			t.Errorf("%d calls reached the provider without the key", e.fake.badAuth)
		}
		e.ledgersBalance(t)
	})
}

// TestPaymentsSwitchedOff is a deployment with no Paystack key, which is what staging is
// until the owner has an account.
func TestPaymentsSwitchedOff(t *testing.T) {
	e := newEnv(t, 1_000_000)
	e.shippedPricing()
	id, me := e.student()
	_, admin := e.person("Root", service.RoleAdmin)

	var p api.Pricing
	r := e.call("GET", "/v1/pricing", nil, nil)
	r.decode(t, &p)
	if r.status != 200 || p.Purchasable || p.TopupMinNaira != 200 {
		t.Fatalf("pricing with payments off: %d %s", r.status, r.body)
	}
	if r := e.call("POST", "/v1/payments", map[string]any{"amountNaira": 500, "clientRequestId": uuid.New()}, me); r.status != 503 || r.errorCode(t) != "payments_unavailable" {
		t.Fatalf("checkout with payments off: %d %s", r.status, r.body)
	}
	body := event("charge.success", 1, "edm_anything")
	for _, signature := range []string{"", paystack.Sign("", body), paystack.Sign(fakePaystackKey, body)} {
		headers := map[string]string{}
		if signature != "" {
			headers["X-Paystack-Signature"] = signature
		}
		if r := e.call("POST", "/v1/webhooks/paystack", string(body), headers); r.status != 503 || r.errorCode(t) != "payments_unavailable" {
			t.Fatalf("webhook with payments off: %d %s", r.status, r.body)
		}
	}
	// Opening top-ups is limited for each student: ten a minute, whatever the answer.
	_, hasty := e.student()
	for i := range 12 {
		r := e.call("POST", "/v1/payments", map[string]any{"amountNaira": 500, "clientRequestId": uuid.New()}, hasty)
		if want := map[bool]int{true: 503, false: 429}[i < 10]; r.status != want {
			t.Fatalf("top-up %d in a minute: %d, want %d", i+1, r.status, want)
		}
	}
	if r := e.call("GET", "/v1/payments", nil, hasty); r.status != 200 {
		t.Fatalf("the limit on opening top-ups stopped the student reading them: %d", r.status)
	}
	if n := e.count(`SELECT count(*) FROM payments`) + e.count(`SELECT count(*) FROM payment_events`); n != 0 {
		t.Fatalf("%d rows stored with payments off", n)
	}
	// Everything that does not need the provider still works: the free allowance, the
	// wallet, points an admin gives, and spending them.
	e.give(admin, id, 30)
	e.newSet(me, setOf("mathematics", 10))
	e.newSet(me, setOf("physics", 10))
	if s := e.newSet(me, paidSetOf("chemistry", 5)); s.PointsCharged == nil || *s.PointsCharged != 5 {
		t.Fatalf("spending with payments off: %v", s.PointsCharged)
	}
	if w := e.wallet(me); w.Balance != 25 {
		t.Fatalf("balance %d, want 25", w.Balance)
	}
	var list api.PaymentList
	if r := e.call("GET", "/v1/payments", nil, me); r.status != 200 {
		t.Fatalf("list with payments off: %d", r.status)
	} else if r.decode(t, &list); len(list.Data) != 0 {
		t.Fatalf("payments: %+v", list.Data)
	}
	if res, err := e.payments.Reconcile(context.Background(), 0); err != nil || res.Checked != 0 {
		t.Fatalf("reconcile with payments off: %+v %v", res, err)
	}
	e.ledgersBalance(t)
}
