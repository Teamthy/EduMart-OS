package service

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/teamthy/edumart/api/internal/auth"
	"github.com/teamthy/edumart/api/internal/paystack"
	"github.com/teamthy/edumart/api/internal/store"
	"github.com/teamthy/edumart/api/internal/store/db"
)

// UsePayments gives the admin tooling the payments service, which it needs to ask the
// provider about a payment. Without it that one action answers payments_unavailable.
func (a *Admin) UsePayments(p *Payments) { a.payments = p }

// PaymentEvent is one event the provider sent about a payment. The payload is not shown.
type PaymentEvent struct {
	ID          int64
	Type        string
	ReceivedAt  time.Time
	ProcessedAt *time.Time
}

// AdminPayment is a payment with everything staff need to follow it up.
type AdminPayment struct {
	Payment
	Events []PaymentEvent
	// Credited is true when the payment's points are in the wallet's ledger.
	Credited bool
}

// PaymentFilter narrows the admin list of payments. Empty fields match everything.
type PaymentFilter struct {
	Status      string
	ProfileID   *uuid.UUID
	Reference   string
	NeedsReview *bool
	Limit       int
	Cursor      string
}

// PaymentCounts is the payments work waiting for an admin.
type PaymentCounts struct {
	Pending, NeedsReview int
}

// MaxWalletAdjustment bounds one adjustment by an admin, either way.
const MaxWalletAdjustment = 100_000

// ListPayments returns one page of payments, newest first. Admins only.
func (a *Admin) ListPayments(ctx context.Context, who auth.Identity, f PaymentFilter) ([]Payment, string, error) {
	if _, _, err := a.staff(ctx, who, RoleAdmin); err != nil {
		return nil, "", err
	}
	limit := pageLimit(f.Limit, 20, 50)
	arg := db.AdminListPaymentsParams{ProfileID: f.ProfileID, NeedsReview: f.NeedsReview, MaxRows: int32(limit + 1)} //nolint:gosec // limit is at most 50
	if f.Status != "" {
		s := dbStatus(f.Status)
		arg.Status = &s
	}
	if f.Reference != "" {
		arg.Reference = &f.Reference
	}
	if f.Cursor != "" {
		at, id, err := decodeCursor(f.Cursor)
		if err != nil {
			return nil, "", errBadCursor
		}
		arg.BeforeCreatedAt, arg.BeforeID = &at, &id
	}
	rows, err := a.store.AdminListPayments(ctx, arg)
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
		p := toPayment(r)
		// Staff are never shown the checkout address: it is the student's to use.
		p.AuthorizationURL = ""
		out = append(out, p)
	}
	return out, next, nil
}

// GetPayment returns one payment with the provider's events. Admins only.
func (a *Admin) GetPayment(ctx context.Context, who auth.Identity, id uuid.UUID) (AdminPayment, error) {
	if _, _, err := a.staff(ctx, who, RoleAdmin); err != nil {
		return AdminPayment{}, err
	}
	return a.loadPayment(ctx, a.store, id)
}

func (a *Admin) loadPayment(ctx context.Context, q db.Querier, id uuid.UUID) (AdminPayment, error) {
	view, err := q.GetPaymentView(ctx, id)
	if store.NotFound(err) {
		return AdminPayment{}, errPaymentNotFound
	}
	if err != nil {
		return AdminPayment{}, fmt.Errorf("get payment: %w", err)
	}
	out := AdminPayment{Payment: toPayment(view.Payment), Events: []PaymentEvent{}}
	out.AuthorizationURL = ""
	events, err := q.ListPaymentEventsByReference(ctx, view.Payment.Reference)
	if err != nil {
		return AdminPayment{}, fmt.Errorf("list payment events: %w", err)
	}
	for _, e := range events {
		out.Events = append(out.Events, PaymentEvent{ID: e.ID, Type: e.EventType, ReceivedAt: e.ReceivedAt, ProcessedAt: e.ProcessedAt})
	}
	if _, err := q.GetTopupEntryIDForPayment(ctx, id); err == nil {
		out.Credited = true
	} else if !store.NotFound(err) {
		return AdminPayment{}, fmt.Errorf("get ledger entry of payment: %w", err)
	}
	return out, nil
}

// ReconcilePayment asks the provider about one payment now and applies the answer, exactly as
// the reconciliation job would. It is for a student who says they paid and has no points.
// Admins only; recorded in the audit log.
func (a *Admin) ReconcilePayment(ctx context.Context, who auth.Identity, id uuid.UUID) (AdminPayment, error) {
	actor, role, err := a.staff(ctx, who, RoleAdmin)
	if err != nil {
		return AdminPayment{}, err
	}
	if a.payments == nil || !a.payments.Enabled() {
		return AdminPayment{}, errPaymentsOff
	}
	before, err := a.loadPayment(ctx, a.store, id)
	if err != nil {
		return AdminPayment{}, err
	}
	answer := "checked"
	if _, err := a.payments.verifyAndSettle(ctx, before.Reference); err != nil {
		if !paystack.IsUnknown(err) {
			a.payments.log.WarnContext(ctx, "admin reconcile got no answer from the provider", "reference", before.Reference, "error", err.Error())
			return AdminPayment{}, errPaymentsDown
		}
		// The provider has no transaction with this reference: nothing was paid.
		answer = "unknown_to_provider"
	}
	var after AdminPayment
	err = a.store.InTx(ctx, func(q db.Querier) error {
		if after, err = a.loadPayment(ctx, q, id); err != nil {
			return err
		}
		return audit(ctx, q, auditEntry{
			Actor: &actor.ID, Role: role, Action: "payment.reconcile", EntityType: "payment", EntityID: id.String(),
			Before: map[string]any{"status": before.Status, "credited": before.Credited},
			After:  map[string]any{"status": after.Status, "credited": after.Credited, "provider": answer},
		})
	})
	return after, err
}

// ResolveReview takes a payment off the list of those to check, once a person has dealt with
// it. reason is the one the admin was looking at: if something new has happened to the payment
// since, the request is refused so that it is not waved away unseen. It changes no money and
// no points. Admins only; the note is kept in the audit log.
func (a *Admin) ResolveReview(ctx context.Context, who auth.Identity, id uuid.UUID, reason, note string) (AdminPayment, error) {
	actor, role, err := a.staff(ctx, who, RoleAdmin)
	if err != nil {
		return AdminPayment{}, err
	}
	note = strings.TrimSpace(note)
	if note == "" || utf8.RuneCountInString(note) > 500 {
		return AdminPayment{}, Invalid(FieldError{Field: "note", Message: "Say what was done, in up to 500 characters. It is kept in the audit log."})
	}
	var out AdminPayment
	err = a.store.InTx(ctx, func(q db.Querier) error {
		n, err := q.ResolvePaymentReview(ctx, db.ResolvePaymentReviewParams{ID: id, ReviewReason: reason})
		if err != nil {
			return fmt.Errorf("resolve payment review: %w", err)
		}
		if out, err = a.loadPayment(ctx, q, id); err != nil {
			return err
		}
		if n == 0 {
			if out.NeedsReview {
				return &Error{Code: CodeConflict, Message: "Something new has happened to this payment. Load it again and look at it first."}
			}
			return &Error{Code: CodeConflict, Message: "This payment is not waiting to be checked."}
		}
		return audit(ctx, q, auditEntry{
			Actor: &actor.ID, Role: role, Action: "payment.resolve_review", EntityType: "payment", EntityID: id.String(),
			Before: map[string]any{"needsReview": true, "reviewReason": reason},
			After:  map[string]any{"needsReview": false, "note": note},
		})
	})
	if err != nil {
		return AdminPayment{}, err
	}
	return out, nil
}

// AdminWallet is a person's wallet as an admin sees it.
type AdminWallet struct {
	ProfileID uuid.UUID
	FirstName string
	Balance   int64
	// Entries is the most recent part of the ledger, newest first.
	Entries    []WalletEntry
	NextCursor string
}

// GetWallet returns a person's balance and one page of their ledger. Admins only.
func (a *Admin) GetWallet(ctx context.Context, who auth.Identity, profileID uuid.UUID, limit int, cursor string) (AdminWallet, error) {
	if _, _, err := a.staff(ctx, who, RoleAdmin); err != nil {
		return AdminWallet{}, err
	}
	return a.loadAdminWallet(ctx, a.store, profileID, limit, cursor)
}

func (a *Admin) loadAdminWallet(ctx context.Context, q db.Querier, profileID uuid.UUID, limit int, cursor string) (AdminWallet, error) {
	name, err := q.GetProfileName(ctx, profileID)
	if store.NotFound(err) {
		return AdminWallet{}, NotFound("That person")
	}
	if err != nil {
		return AdminWallet{}, fmt.Errorf("get profile %s: %w", profileID, err)
	}
	out := AdminWallet{ProfileID: profileID, FirstName: name}
	if out.Balance, err = q.GetWalletBalance(ctx, profileID); err != nil {
		return AdminWallet{}, fmt.Errorf("get wallet balance: %w", err)
	}
	out.Entries, out.NextCursor, err = listEntries(ctx, q, profileID, limit, cursor)
	return out, err
}

// AdjustWallet adds points to a person's wallet or takes them away: to make good a payment
// that went wrong, or to take back points after a refund made in Paystack. The note is
// required and kept. It never takes a balance below zero. Admins only; recorded in the audit
// log as well as in the ledger. requestID, chosen by the browser, makes a repeat safe: the
// change is made once and the repeat is answered with the wallet as it is.
func (a *Admin) AdjustWallet(ctx context.Context, who auth.Identity, profileID uuid.UUID, delta int64, note string, requestID *uuid.UUID) (AdminWallet, error) {
	actor, role, err := a.staff(ctx, who, RoleAdmin)
	if err != nil {
		return AdminWallet{}, err
	}
	note = strings.TrimSpace(note)
	if note == "" || utf8.RuneCountInString(note) > 500 {
		return AdminWallet{}, Invalid(FieldError{Field: "note", Message: "Say why, in up to 500 characters. It is kept in the ledger and the audit log."})
	}
	if delta == 0 || delta > MaxWalletAdjustment || delta < -MaxWalletAdjustment {
		return AdminWallet{}, Invalid(FieldError{Field: "deltaPoints", Message: fmt.Sprintf("Give a number of points other than zero, at most %d either way.", MaxWalletAdjustment)})
	}
	var out AdminWallet
	err = a.store.InTx(ctx, func(q db.Querier) error {
		if _, err := q.GetProfileName(ctx, profileID); store.NotFound(err) {
			return NotFound("That person")
		} else if err != nil {
			return fmt.Errorf("get profile %s: %w", profileID, err)
		}
		if requestID != nil {
			// The wallet is locked first, so two copies of one request go one after the other.
			if _, err := q.LockWallet(ctx, profileID); err != nil {
				return fmt.Errorf("lock wallet: %w", err)
			}
			switch made, err := q.GetWalletEntryByRequest(ctx, db.GetWalletEntryByRequestParams{ProfileID: profileID, ClientRequestID: *requestID}); {
			case store.NotFound(err):
			case err != nil:
				return fmt.Errorf("find repeated adjustment: %w", err)
			case made.Delta != delta || made.Note != note:
				return &Error{Code: CodeConflict, Message: "This request was already used for a different change. Load the wallet again."}
			default:
				out, err = a.loadAdminWallet(ctx, q, profileID, 20, "")
				return err
			}
		}
		after, err := moveWallet(ctx, q, walletMove{ProfileID: profileID, Delta: delta, Kind: EntryAdjustment, ActorID: &actor.ID, Note: note, RequestID: requestID})
		if errors.Is(err, errNegativeBalance) {
			return &Error{Code: CodeConflict, Message: fmt.Sprintf("This wallet holds %d points. A balance cannot go below zero.", after)}
		}
		if err != nil {
			return err
		}
		if out, err = a.loadAdminWallet(ctx, q, profileID, 20, ""); err != nil {
			return err
		}
		return audit(ctx, q, auditEntry{
			Actor: &actor.ID, Role: role, Action: "wallet.adjust", EntityType: "wallet", EntityID: profileID.String(),
			Before: map[string]any{"balance": after - delta},
			After:  map[string]any{"balance": after, "deltaPoints": delta, "note": note},
		})
	})
	return out, err
}
