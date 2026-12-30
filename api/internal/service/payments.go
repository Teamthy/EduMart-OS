package service

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base32"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/teamthy/edumart/api/internal/auth"
	"github.com/teamthy/edumart/api/internal/paystack"
	"github.com/teamthy/edumart/api/internal/store"
	"github.com/teamthy/edumart/api/internal/store/db"
)

// Payment statuses as the API reports them. The table calls the first one "succeeded".
const (
	PaymentPending   = "pending"
	PaymentSuccess   = "success"
	PaymentFailed    = "failed"
	PaymentAbandoned = "abandoned"
	PaymentRefunded  = "refunded"
)

const (
	paymentProvider = "paystack"
	// CurrencyNGN is the only currency a payment is accepted in.
	CurrencyNGN = "NGN"

	// ReferencePrefix starts every payment reference of ours.
	ReferencePrefix = "edm_"

	// pendingReuseWindow: a student who starts the same purchase again within this time is
	// sent back to the checkout already open.
	pendingReuseWindow = 30 * time.Minute
	// maxPendingPayments is how many unfinished payments one student may have at a time.
	maxPendingPayments = 5
	// pollVerifyGap is the least time between two questions to the provider about one
	// payment while its owner is watching it.
	pollVerifyGap = 10 * time.Second
	// reconcileMinAge is how old a pending payment is before the reconciliation job asks
	// about it: by then its webhook is overdue.
	reconcileMinAge = 10 * time.Minute
	// abandonAfter is how long a payment may stay unpaid before it is closed as abandoned.
	abandonAfter = 24 * time.Hour
	// webhookVerifyTimeout keeps the webhook answering quickly when the provider is slow.
	webhookVerifyTimeout = 8 * time.Second
	// MaxReconcileBatch bounds one run of the reconciliation job.
	MaxReconcileBatch = 200
)

// Reasons a payment is failed or flagged that come from our own checks.
const (
	reasonAmountMismatch   = "amount_mismatch"
	reasonCurrencyMismatch = "currency_mismatch"
	reasonNoAccount        = "paid_without_account"
)

// PaystackClient is the part of Paystack the service uses. Tests put a stand-in behind it.
type PaystackClient interface {
	Initialize(ctx context.Context, r paystack.InitializeRequest) (paystack.Authorization, error)
	Verify(ctx context.Context, reference string) (paystack.Transaction, error)
}

// PaymentsConfig is how payments are set up. A zero value means payments are switched off:
// prices are still shown, nothing can be bought and the webhook answers 503.
type PaymentsConfig struct {
	Client PaystackClient
	// SecretKey verifies webhook signatures. It is the same key the client sends.
	SecretKey string
	// CallbackURL is the web page the student returns to after paying.
	CallbackURL string
}

// PaymentStore is the data the payments service needs.
type PaymentStore interface {
	db.Querier
	InTx(ctx context.Context, fn func(q db.Querier) error) error
}

// Payments sells points. It decides nothing from what a browser says: a payment counts when
// Paystack, asked by this server, says the right amount was paid.
type Payments struct {
	store        PaymentStore
	profiles     ProfileResolver
	client       PaystackClient
	secret       string
	callbackURL  string
	log          *slog.Logger
	newReference func() (string, error)
	grant        grantFunc
}

// NewPayments builds the service. profiles may be nil where only reconciliation runs.
func NewPayments(s PaymentStore, p ProfileResolver, log *slog.Logger, cfg PaymentsConfig) *Payments {
	out := &Payments{store: s, profiles: p, log: log, newReference: NewPaymentReference, grant: creditTopup}
	if cfg.Client != nil && cfg.SecretKey != "" {
		out.client, out.secret, out.callbackURL = cfg.Client, cfg.SecretKey, cfg.CallbackURL
	}
	return out
}

// Enabled reports whether a payment provider is configured.
func (p *Payments) Enabled() bool { return p.client != nil }

var (
	errPaymentsOff       = &Error{Code: CodePaymentsUnavailable, Message: "Payments are not available yet."}
	errPaymentsDown      = &Error{Code: CodePaymentsUnavailable, Message: "We could not reach the payment provider. Nothing was charged. Try again in a moment."}
	errPaymentRefused    = &Error{Code: CodePaymentProvider, Message: "The payment provider did not accept this payment. Nothing was charged. Try again."}
	errPaymentNotFound   = NotFound("That payment")
	errPaymentInProgress = &Error{Code: CodeConflict, Message: "This payment is still being set up. Try again in a moment."}
	errBadSignature      = &Error{Code: CodeUnauthenticated, Message: "The signature was not accepted."}
	errBadEvent          = &Error{Code: CodeBadRequest, Message: "The event could not be read."}
	errVerifyLater       = &Error{Code: CodePaymentsUnavailable, Message: "The event was recorded and will be processed shortly."}
)

var referenceEncoding = base32.StdEncoding.WithPadding(base32.NoPadding)

// NewPaymentReference returns a reference nobody can guess: the prefix and 24 characters of
// base32 from 15 random bytes (120 bits).
func NewPaymentReference() (string, error) {
	var raw [15]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return "", fmt.Errorf("generate payment reference: %w", err)
	}
	return ReferencePrefix + strings.ToLower(referenceEncoding.EncodeToString(raw[:])), nil
}

// ---- Pricing and wallet ----

// PriceList is the pricing as shown to anyone.
type PriceList struct {
	Pricing
	// Purchasable is false while payments are switched off.
	Purchasable bool
}

// Pricing returns the numbers the points model runs on. It is public.
func (p *Payments) Pricing(ctx context.Context) (PriceList, error) {
	pricing, err := loadPricing(ctx, p.store)
	if err != nil {
		return PriceList{}, err
	}
	return PriceList{Pricing: pricing, Purchasable: p.Enabled()}, nil
}

// Wallet returns the signed-in student's points and what is left of their free allowance.
func (p *Payments) Wallet(ctx context.Context, who auth.Identity) (Wallet, error) {
	prof, err := p.profiles.Current(ctx, who)
	if err != nil {
		return Wallet{}, err
	}
	return loadWallet(ctx, p.store, prof.ID)
}

// WalletEntries returns one page of the signed-in student's ledger, newest first.
func (p *Payments) WalletEntries(ctx context.Context, who auth.Identity, limit int, cursor string) ([]WalletEntry, string, error) {
	prof, err := p.profiles.Current(ctx, who)
	if err != nil {
		return nil, "", err
	}
	entries, next, err := listEntries(ctx, p.store, prof.ID, limit, cursor)
	for i := range entries {
		// Who adjusted a balance and their note are for staff.
		entries[i].ActorID, entries[i].Note = nil, ""
	}
	return entries, next, err
}

// ---- Payments ----

// Payment is a payment as its owner, or an admin, sees it.
type Payment struct {
	ID         uuid.UUID
	ProfileID  *uuid.UUID
	Reference  string
	AmountKobo int64
	Currency   string
	// Points is what the payment credits when it succeeds, fixed when it was opened.
	Points int64
	Status string
	// AuthorizationURL is the checkout page, present only while the payment is pending.
	AuthorizationURL string
	Channel          string
	FailureReason    string
	NeedsReview      bool
	ReviewReason     string
	CreatedAt        time.Time
	UpdatedAt        time.Time
	PaidAt           *time.Time
	LastCheckedAt    *time.Time
}

func apiStatus(dbStatus string) string {
	if dbStatus == "succeeded" {
		return PaymentSuccess
	}
	return dbStatus
}

func dbStatus(apiStatus string) string {
	if apiStatus == PaymentSuccess {
		return "succeeded"
	}
	return apiStatus
}

func toPayment(r db.Payment) Payment {
	out := Payment{
		ID: r.ID, ProfileID: r.ProfileID, Reference: r.Reference, Points: r.Points,
		AmountKobo: r.AmountKobo, Currency: r.Currency, Status: apiStatus(r.Status), Channel: r.Channel,
		FailureReason: r.FailureReason, NeedsReview: r.NeedsReview, ReviewReason: r.ReviewReason,
		CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt, PaidAt: r.PaidAt, LastCheckedAt: r.LastCheckedAt,
	}
	if r.Status == PaymentPending {
		out.AuthorizationURL = r.AuthorizationUrl
	}
	return out
}

func plausibleEmail(s string) bool {
	at := strings.IndexByte(s, '@')
	return at > 0 && at < len(s)-1 && len(s) <= 254 && !strings.ContainsAny(s, " \t\r\n")
}

// Checkout opens a top-up and returns where to pay it.
//
// The client sends a whole number of naira and a request id and nothing else. The limits, the
// rate and so the points come from the pricing table, the email from the verified token. The
// points are fixed on the payment now, so a later change of rate cannot alter a payment under
// way. Sending the same request id again returns the same payment; it never opens a second
// transaction.
func (p *Payments) Checkout(ctx context.Context, who auth.Identity, amountNaira int, clientRequestID uuid.UUID) (Payment, error) {
	if !p.Enabled() {
		return Payment{}, errPaymentsOff
	}
	prof, err := p.profiles.Current(ctx, who)
	if err != nil {
		return Payment{}, err
	}
	email := strings.TrimSpace(who.Email)
	if !plausibleEmail(email) {
		return Payment{}, Invalid(FieldError{Field: "email", Message: "Your account has no email address, and the payment provider needs one for your receipt. Sign in with an email address and try again."})
	}
	if clientRequestID == uuid.Nil {
		return Payment{}, Invalid(FieldError{Field: "clientRequestId", Message: "Send a new request id with each top-up."})
	}
	pricing, err := loadPricing(ctx, p.store)
	if err != nil {
		return Payment{}, err
	}
	if amountNaira < pricing.TopupMinNaira || amountNaira > pricing.TopupMaxNaira {
		return Payment{}, Invalid(FieldError{Field: "amountNaira", Message: fmt.Sprintf("Top up between ₦%d and ₦%d.", pricing.TopupMinNaira, pricing.TopupMaxNaira)})
	}
	amountKobo := int64(amountNaira) * 100
	points := int64(amountNaira) * int64(pricing.PointsPerNaira)

	var (
		id      uuid.UUID
		created bool
	)
	err = p.store.InTx(ctx, func(q db.Querier) error {
		// Everything about one student's open payments is decided under this lock.
		if _, err := q.LockProfile(ctx, prof.ID); err != nil {
			return fmt.Errorf("lock profile: %w", err)
		}
		existing, err := q.GetPaymentIDByClientRequest(ctx, db.GetPaymentIDByClientRequestParams{ProfileID: prof.ID, ClientRequestID: clientRequestID})
		if err == nil {
			id = existing
			return nil
		}
		if !store.NotFound(err) {
			return fmt.Errorf("look up repeated request: %w", err)
		}
		reusable, err := q.GetReusablePendingPaymentID(ctx, db.GetReusablePendingPaymentIDParams{
			ProfileID: prof.ID, AmountKobo: amountKobo, Points: points, MaxAgeSeconds: int32(pendingReuseWindow.Seconds()),
		})
		if err == nil {
			id = reusable
			return nil
		}
		if !store.NotFound(err) {
			return fmt.Errorf("look up open payment: %w", err)
		}
		open, err := q.CountPendingPayments(ctx, db.CountPendingPaymentsParams{ProfileID: prof.ID, MaxAgeSeconds: int32(abandonAfter.Seconds())})
		if err != nil {
			return fmt.Errorf("count open payments: %w", err)
		}
		if open >= maxPendingPayments {
			return &Error{Code: CodeRateLimited, Message: "You have several unfinished payments. Finish one of them, or try again tomorrow."}
		}
		reference, err := p.newReference()
		if err != nil {
			return err
		}
		id, err = q.InsertPayment(ctx, db.InsertPaymentParams{
			ProfileID: prof.ID, Reference: reference, AmountKobo: amountKobo, Currency: CurrencyNGN, Points: points,
			ClientRequestID: clientRequestID,
		})
		if err != nil {
			return fmt.Errorf("insert payment: %w", err)
		}
		created = true
		return nil
	})
	if err != nil {
		return Payment{}, err
	}

	view, err := p.store.GetPaymentView(ctx, id)
	if err != nil {
		return Payment{}, fmt.Errorf("get payment: %w", err)
	}
	if view.Payment.ClientRequestID != nil && *view.Payment.ClientRequestID == clientRequestID && view.Payment.AmountKobo != amountKobo {
		return Payment{}, &Error{Code: CodeConflict, Message: "That request id was already used for another amount. Send a new one."}
	}
	needsURL := view.Payment.Status == PaymentPending && view.Payment.AuthorizationUrl == ""
	switch {
	case !needsURL:
		return toPayment(view.Payment), nil
	case !created && !view.IsStale:
		// Another copy of this request is talking to the provider right now.
		return Payment{}, errPaymentInProgress
	}
	return p.open(ctx, view, email)
}

// open asks the provider for a checkout page. If it cannot, the payment row is removed: no
// transaction the student could pay exists, and a leftover row would only get in the way of
// trying again.
func (p *Payments) open(ctx context.Context, view db.GetPaymentViewRow, email string) (Payment, error) {
	pay := view.Payment
	authz, err := p.client.Initialize(ctx, paystack.InitializeRequest{
		Email: email, AmountKobo: pay.AmountKobo, Currency: pay.Currency, Reference: pay.Reference, CallbackURL: p.callbackURL,
		Metadata: map[string]string{"payment_id": pay.ID.String()},
	})
	if err != nil {
		// The clean-up must happen even if the student has given up waiting.
		if _, delErr := p.store.DeleteUnstartedPayment(context.WithoutCancel(ctx), pay.ID); delErr != nil {
			p.log.ErrorContext(ctx, "could not remove a payment the provider never opened", "reference", pay.Reference, "error", delErr.Error())
		}
		p.log.WarnContext(ctx, "payment provider did not open a transaction", "reference", pay.Reference, "error", err.Error())
		if paystack.IsRejected(err) {
			return Payment{}, errPaymentRefused
		}
		return Payment{}, errPaymentsDown
	}
	if _, err := p.store.SetPaymentAuthorization(ctx, db.SetPaymentAuthorizationParams{ID: pay.ID, AuthorizationUrl: authz.AuthorizationURL}); err != nil {
		return Payment{}, fmt.Errorf("save checkout address: %w", err)
	}
	pay.AuthorizationUrl = authz.AuthorizationURL
	p.log.InfoContext(ctx, "payment opened", "reference", pay.Reference)
	return toPayment(pay), nil
}

// Get returns one of the caller's own payments. While it is pending the server may ask the
// provider about it, at most once every ten seconds, and settle it: that is what makes the
// page a student returns to show the truth even where no webhook or worker has run yet. The
// browser is never believed; the provider is asked.
func (p *Payments) Get(ctx context.Context, who auth.Identity, id uuid.UUID) (Payment, error) {
	prof, err := p.profiles.Current(ctx, who)
	if err != nil {
		return Payment{}, err
	}
	view, err := p.own(ctx, prof.ID, id)
	if err != nil {
		return Payment{}, err
	}
	if view.Payment.Status != PaymentPending || !p.Enabled() {
		return toPayment(view.Payment), nil
	}
	claimed, err := p.store.ClaimPaymentCheck(ctx, db.ClaimPaymentCheckParams{ID: id, MinGapSeconds: int32(pollVerifyGap.Seconds())})
	if err != nil {
		return Payment{}, fmt.Errorf("claim payment check: %w", err)
	}
	if claimed == 1 {
		if _, err := p.verifyAndSettle(ctx, view.Payment.Reference); err != nil {
			// The student still gets an answer: "pending". Reconciliation will ask again.
			p.log.WarnContext(ctx, "could not check a pending payment", "reference", view.Payment.Reference, "error", err.Error())
		}
		if view, err = p.own(ctx, prof.ID, id); err != nil {
			return Payment{}, err
		}
	}
	return toPayment(view.Payment), nil
}

func (p *Payments) own(ctx context.Context, profileID, id uuid.UUID) (db.GetPaymentViewRow, error) {
	view, err := p.store.GetPaymentView(ctx, id)
	if store.NotFound(err) {
		return view, errPaymentNotFound
	}
	if err != nil {
		return view, fmt.Errorf("get payment: %w", err)
	}
	if view.Payment.ProfileID == nil || *view.Payment.ProfileID != profileID {
		return view, errPaymentNotFound
	}
	return view, nil
}

// List returns the caller's payments, newest first. reference narrows it to one payment, which
// is how the page a student returns to finds the payment Paystack sent them back for.
func (p *Payments) List(ctx context.Context, who auth.Identity, reference string, limit int, cursor string) ([]Payment, string, error) {
	prof, err := p.profiles.Current(ctx, who)
	if err != nil {
		return nil, "", err
	}
	limit = pageLimit(limit, 20, 50)
	arg := db.ListPaymentsForProfileParams{ProfileID: prof.ID, MaxRows: int32(limit + 1)} //nolint:gosec // limit is at most 50
	if reference != "" {
		arg.Reference = &reference
	}
	if cursor != "" {
		at, id, err := decodeCursor(cursor)
		if err != nil {
			return nil, "", errBadCursor
		}
		arg.BeforeCreatedAt, arg.BeforeID = &at, &id
	}
	rows, err := p.store.ListPaymentsForProfile(ctx, arg)
	if err != nil {
		return nil, "", fmt.Errorf("list payments: %w", err)
	}
	next := ""
	if len(rows) > limit {
		rows = rows[:limit]
		last := rows[len(rows)-1]
		next = encodeCursor(last.CreatedAt, last.ID)
	}
	out := make([]Payment, 0, len(rows))
	for _, r := range rows {
		out = append(out, toPayment(r))
	}
	return out, next, nil
}

// ---- Settling ----

// settlement is what settle did to a payment.
type settlement struct {
	// Known is false when no payment has the reference.
	Known  bool
	Status string // the payment's status afterwards, as the table spells it
	// Granted is true when this call, and no earlier one, credited the points.
	Granted bool
	// Flagged is why this call put the payment on an admin's list, or empty.
	Flagged string
}

// verifyAndSettle asks the provider about a reference and applies the answer.
func (p *Payments) verifyAndSettle(ctx context.Context, reference string) (settlement, error) {
	verified, err := p.client.Verify(ctx, reference)
	if err != nil {
		return settlement{}, err
	}
	return p.settle(ctx, reference, verified)
}

// settle applies what the provider said about a payment, in one transaction. It is the only
// code that marks a payment paid or credits points for one, and the webhook, the
// status check and the reconciliation job all end here.
func (p *Payments) settle(ctx context.Context, reference string, verified paystack.Transaction) (settlement, error) {
	var out settlement
	err := p.store.InTx(ctx, func(q db.Querier) error {
		var err error
		out, err = settleTx(ctx, q, reference, verified, p.grant)
		return err
	})
	if err != nil {
		return settlement{}, err
	}
	p.logSettlement(ctx, reference, out)
	return out, nil
}

func (p *Payments) logSettlement(ctx context.Context, reference string, s settlement) {
	if s.Flagged != "" {
		p.log.ErrorContext(ctx, "payment flagged for an admin", "reference", reference, "reason", s.Flagged)
	}
	if s.Granted {
		p.log.InfoContext(ctx, "payment settled and points credited", "reference", reference)
	} else if s.Known && s.Status == PaymentFailed {
		p.log.InfoContext(ctx, "payment settled as failed", "reference", reference)
	}
}

// grantFunc gives a student what a payment that has just been confirmed paid for. It runs
// inside settle's transaction, with the payment row locked, exactly once per payment. It
// returns whether something was given; a non-empty reviewReason means nothing could be given
// and the payment must be flagged for an admin. It is the only part of settling that knows
// what is being sold.
type grantFunc func(ctx context.Context, q db.Querier, pay db.Payment) (granted bool, reviewReason string, err error)

// creditTopup is the grant for a top-up: the points fixed on the payment go into the payer's
// wallet. The ledger allows one top-up entry per payment, so even a bug above this line could
// not credit a payment twice.
func creditTopup(ctx context.Context, q db.Querier, pay db.Payment) (bool, string, error) {
	if pay.ProfileID == nil {
		// The account was deleted after the payment was opened.
		return false, reasonNoAccount, nil
	}
	if pay.Points <= 0 {
		return false, "paid_without_points", nil
	}
	if _, err := moveWallet(ctx, q, walletMove{ProfileID: *pay.ProfileID, Delta: pay.Points, Kind: EntryTopup, PaymentID: &pay.ID}); err != nil {
		return false, "", fmt.Errorf("credit top-up: %w", err)
	}
	return true, "", nil
}

// settleTx is settle's body. It locks the payment row, so two callers settling the same
// payment go one after the other and the second finds the work done.
//
// The rules:
//   - a payment already paid (or refunded) is left exactly as it is;
//   - "success" counts only if the currency is ours and the amount is exactly the amount this
//     server asked for; anything else marks the payment failed and flags it for a person,
//     because money has moved that does not match;
//   - "failed" marks a pending payment failed;
//   - any other answer (abandoned, still in progress) changes nothing.
//
// A payment that was marked failed or abandoned and is later really paid is still honoured.
func settleTx(ctx context.Context, q db.Querier, reference string, v paystack.Transaction, grant grantFunc) (settlement, error) {
	pay, err := q.LockPaymentByReference(ctx, reference)
	if store.NotFound(err) {
		return settlement{}, nil
	}
	if err != nil {
		return settlement{}, fmt.Errorf("lock payment: %w", err)
	}
	out := settlement{Known: true, Status: pay.Status}
	if pay.Status == "succeeded" || pay.Status == PaymentRefunded {
		return out, nil
	}
	if v.Reference != pay.Reference {
		return out, fmt.Errorf("settle %s: the provider's answer is for another reference", reference)
	}
	payload := v.Raw
	if len(payload) == 0 {
		payload = json.RawMessage(`{}`)
	}
	fail := func(reason string, flag bool) (settlement, error) {
		// The same mismatch seen again is not news: an admin may have dealt with it already.
		flag = flag && (pay.Status != PaymentFailed || pay.FailureReason != reason)
		if err := q.MarkPaymentFailed(ctx, db.MarkPaymentFailedParams{ID: pay.ID, FailureReason: reason, ProviderPayload: payload}); err != nil {
			return out, fmt.Errorf("mark payment failed: %w", err)
		}
		if flag {
			if err := q.FlagPaymentForReview(ctx, db.FlagPaymentForReviewParams{ID: pay.ID, ReviewReason: reason}); err != nil {
				return out, fmt.Errorf("flag payment: %w", err)
			}
			out.Flagged = reason
		}
		out.Status = PaymentFailed
		return out, nil
	}

	switch v.Status {
	case paystack.StatusSuccess:
		switch {
		case v.Currency != pay.Currency || pay.Currency != CurrencyNGN:
			return fail(reasonCurrencyMismatch, true)
		case v.AmountKobo != pay.AmountKobo:
			return fail(reasonAmountMismatch, true)
		}
		if err := q.MarkPaymentSucceeded(ctx, db.MarkPaymentSucceededParams{ID: pay.ID, Channel: clipText(v.Channel, 40), PaidAt: v.PaidAt, ProviderPayload: payload}); err != nil {
			return out, fmt.Errorf("mark payment paid: %w", err)
		}
		out.Status = "succeeded"
		// The money is in. What it buys is one separate step; if that step cannot be done
		// (it says why) a person has to decide what happens next.
		granted, flag, err := grant(ctx, q, pay)
		if err != nil {
			return out, err
		}
		out.Granted = granted
		if flag != "" {
			if err := q.FlagPaymentForReview(ctx, db.FlagPaymentForReviewParams{ID: pay.ID, ReviewReason: flag}); err != nil {
				return out, fmt.Errorf("flag payment: %w", err)
			}
			out.Flagged = flag
		} else if pay.NeedsReview && (pay.ReviewReason == reasonAmountMismatch || pay.ReviewReason == reasonCurrencyMismatch) {
			// An earlier answer did not match and this one does; the flag no longer applies.
			if err := q.ClearPaymentReview(ctx, pay.ID); err != nil {
				return out, fmt.Errorf("clear payment flag: %w", err)
			}
		}
		return out, nil
	case paystack.StatusFailed:
		if pay.Status != PaymentPending {
			break
		}
		reason := clipText(v.GatewayResponse, 200)
		if reason == "" {
			reason = "declined"
		}
		return fail(reason, false)
	case paystack.StatusReversed:
		// The provider took the money back before we ever counted it.
		if pay.Status != PaymentPending {
			return out, nil
		}
		return fail("reversed", true)
	}
	if err := q.TouchPaymentChecked(ctx, pay.ID); err != nil {
		return out, fmt.Errorf("record payment check: %w", err)
	}
	return out, nil
}

// clipText bounds text from the provider to n bytes. What comes back is always text Postgres
// accepts: a character cut in half, or a NUL, would make it refuse the whole row.
func clipText(s string, n int) string {
	if len(s) > n {
		s = s[:n]
	}
	return strings.ReplaceAll(strings.ToValidUTF8(s, ""), "\x00", "")
}

// ---- Webhook ----

type webhookEvent struct {
	Event string `json:"event"`
	Data  struct {
		ID                   json.Number `json:"id"`
		Reference            string      `json:"reference"`
		TransactionReference string      `json:"transaction_reference"`
		Transaction          struct {
			Reference string `json:"reference"`
		} `json:"transaction"`
	} `json:"data"`
}

func (e webhookEvent) reference() string {
	for _, r := range []string{e.Data.Reference, e.Data.TransactionReference, e.Data.Transaction.Reference} {
		if r != "" {
			return clipText(r, 200)
		}
	}
	return ""
}

// eventKey identifies an event so that a repeat is recognised: the provider's id for the
// thing the event is about, with the event's type; or, where there is no id, a hash of the
// whole body.
func eventKey(e webhookEvent, raw []byte) string {
	if id := e.Data.ID.String(); id != "" && len(id) <= 40 {
		return clipText(e.Event, 80) + ":" + id
	}
	sum := sha256.Sum256(raw)
	return "sha256:" + hex.EncodeToString(sum[:])
}

// HandleWebhook takes one event from Paystack: the exact bytes of the request body and the
// signature header.
//
// Nothing is read from the body until the signature over those bytes has been checked. A
// valid event is recorded once; a repeat of an event already processed does nothing. A
// payment is never marked paid on the event's word alone: the provider is asked, and the
// answer goes through settle.
//
// A nil error means "answer 200". If the provider cannot be asked right now the event stays
// recorded but unprocessed and the error makes the handler answer 503, so that Paystack sends
// it again; the status check and the reconciliation job would also catch it.
func (p *Payments) HandleWebhook(ctx context.Context, raw []byte, signature string) error {
	if !p.Enabled() {
		return errPaymentsOff
	}
	if !paystack.VerifySignature(p.secret, raw, signature) {
		return errBadSignature
	}
	var ev webhookEvent
	if err := json.Unmarshal(raw, &ev); err != nil || ev.Event == "" {
		return errBadEvent
	}
	reference := ev.reference()
	key := eventKey(ev, raw)
	eventType := clipText(ev.Event, 80)

	eventID, err := p.store.InsertPaymentEvent(ctx, db.InsertPaymentEventParams{
		Provider: paymentProvider, EventKey: key, EventType: eventType, Reference: reference, Payload: paystack.Redact(raw),
	})
	if store.NotFound(err) {
		seen, err := p.store.GetPaymentEvent(ctx, db.GetPaymentEventParams{Provider: paymentProvider, EventKey: key})
		if err != nil {
			return fmt.Errorf("get recorded event: %w", err)
		}
		if seen.ProcessedAt != nil {
			return nil
		}
		eventID = seen.ID
	} else if err != nil {
		return fmt.Errorf("record event: %w", err)
	}

	switch {
	case eventType == "charge.success" || eventType == "charge.failed":
		if reference == "" {
			break
		}
		if _, err := p.store.GetPaymentIDByReference(ctx, reference); store.NotFound(err) {
			p.log.WarnContext(ctx, "webhook for a reference that is not ours", "event", eventType)
			break
		} else if err != nil {
			return fmt.Errorf("look up payment: %w", err)
		}
		verifyCtx, cancel := context.WithTimeout(ctx, webhookVerifyTimeout)
		verified, err := p.client.Verify(verifyCtx, reference)
		cancel()
		if err != nil {
			p.log.WarnContext(ctx, "could not confirm a webhook with the provider; it stays unprocessed", "reference", reference, "error", err.Error())
			return errVerifyLater
		}
		var done settlement
		err = p.store.InTx(ctx, func(q db.Querier) error {
			var err error
			if done, err = settleTx(ctx, q, reference, verified, p.grant); err != nil {
				return err
			}
			return q.MarkPaymentEventProcessed(ctx, eventID)
		})
		if err != nil {
			return fmt.Errorf("settle from webhook: %w", err)
		}
		p.logSettlement(ctx, reference, done)
		return nil
	case strings.HasPrefix(eventType, "refund.") || strings.HasPrefix(eventType, "charge.dispute."):
		// Money is going back, or a bank is asking for it. Nobody's access is taken away by a
		// machine: the payment is flagged and an admin decides.
		if reference != "" {
			n, err := p.store.FlagPaymentForReviewByReference(ctx, db.FlagPaymentForReviewByReferenceParams{Reference: reference, ReviewReason: eventType})
			if err != nil {
				return fmt.Errorf("flag payment: %w", err)
			}
			if n > 0 {
				p.log.ErrorContext(ctx, "payment flagged for an admin", "reference", reference, "event", eventType)
			}
		}
	}
	if err := p.store.MarkPaymentEventProcessed(ctx, eventID); err != nil {
		return fmt.Errorf("mark event processed: %w", err)
	}
	return nil
}

// ---- Reconciliation ----

// ReconcileResult counts what one run of the reconciliation job did.
type ReconcileResult struct {
	Checked, Succeeded, Failed, Abandoned, Errors int
}

// Reconcile asks the provider about payments that have been pending for ten minutes or more,
// which is how a missed webhook is made good. A payment still unpaid a day after it was
// opened is closed as abandoned. A payment whose last attempt failed is asked about for that
// first day too, because the student can try another card on the same checkout page. One
// payment's failure does not stop the rest.
func (p *Payments) Reconcile(ctx context.Context, limit int) (ReconcileResult, error) {
	var res ReconcileResult
	if !p.Enabled() {
		return res, nil
	}
	if limit < 1 || limit > MaxReconcileBatch {
		limit = MaxReconcileBatch
	}
	rows, err := p.store.ListPaymentsToReconcile(ctx, db.ListPaymentsToReconcileParams{
		MinAgeSeconds: int32(reconcileMinAge.Seconds()), AbandonAfterSeconds: int32(abandonAfter.Seconds()), MaxRows: int32(limit), //nolint:gosec // bounded above
	})
	if err != nil {
		return res, fmt.Errorf("list payments to reconcile: %w", err)
	}
	for _, r := range rows {
		if ctx.Err() != nil {
			return res, ctx.Err()
		}
		res.Checked++
		status, err := p.reconcileOne(ctx, r)
		if err != nil {
			res.Errors++
			p.log.WarnContext(ctx, "could not reconcile a payment", "reference", r.Reference, "error", err.Error())
			continue
		}
		switch status {
		case "succeeded":
			res.Succeeded++
		case PaymentFailed:
			if r.Status == PaymentPending {
				res.Failed++
			}
		case PaymentAbandoned:
			res.Abandoned++
		}
	}
	return res, nil
}

func (p *Payments) reconcileOne(ctx context.Context, r db.ListPaymentsToReconcileRow) (string, error) {
	status := r.Status
	done, err := p.verifyAndSettle(ctx, r.Reference)
	switch {
	case err == nil:
		status = done.Status
	case paystack.IsUnknown(err):
		// The provider has no such transaction, so nothing was paid.
		if terr := p.store.TouchPaymentChecked(ctx, r.ID); terr != nil {
			return "", fmt.Errorf("record payment check: %w", terr)
		}
	default:
		// Unreachable, or our key was refused: leave it for the next run, and do not abandon
		// what could not be checked.
		if terr := p.store.TouchPaymentChecked(ctx, r.ID); terr != nil {
			return "", fmt.Errorf("record payment check: %w", terr)
		}
		return "", err
	}
	if status == PaymentPending && r.IsStale {
		n, err := p.store.MarkPaymentAbandoned(ctx, db.MarkPaymentAbandonedParams{ID: r.ID, MinAgeSeconds: int32(abandonAfter.Seconds())})
		if err != nil {
			return "", fmt.Errorf("mark payment abandoned: %w", err)
		}
		if n == 1 {
			status = PaymentAbandoned
		}
	}
	return status, nil
}
