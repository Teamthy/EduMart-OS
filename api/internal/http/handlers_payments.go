package http

import (
	"context"
	"io"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/teamthy/edumart/api/internal/auth"
	"github.com/teamthy/edumart/api/internal/http/api"
	"github.com/teamthy/edumart/api/internal/service"
)

// PaymentService is what the payment handlers call.
type PaymentService interface {
	Pricing(ctx context.Context) (service.PriceList, error)
	Wallet(ctx context.Context, who auth.Identity) (service.Wallet, error)
	WalletEntries(ctx context.Context, who auth.Identity, limit int, cursor string) ([]service.WalletEntry, string, error)
	Checkout(ctx context.Context, who auth.Identity, amountNaira int, clientRequestID uuid.UUID) (service.Payment, error)
	Get(ctx context.Context, who auth.Identity, id uuid.UUID) (service.Payment, error)
	List(ctx context.Context, who auth.Identity, reference string, limit int, cursor string) ([]service.Payment, string, error)
	HandleWebhook(ctx context.Context, raw []byte, signature string) error
}

// Routes with a limit of their own, as "METHOD pattern".
const (
	webhookRoute  = "POST /v1/webhooks/paystack"
	checkoutRoute = "POST /v1/payments"
)

// Defaults for the two limits. The webhook's is per sending address and far above anything
// Paystack sends, retries included; its job is to stop a flood of forged events from reaching
// the signature check at full speed. Checkout is per student: nobody needs to open more than
// a few payments a minute, and each one is a call to the provider.
const (
	DefaultWebhookPerMin  = 600
	DefaultCheckoutPerMin = 10
)

type rawBodyKey struct{}

// captureRawBody keeps the exact bytes of the webhook's body for the signature check. The
// body is not parsed here or anywhere before that check; the size is already bounded.
func captureRawBody(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method+" "+chi.RouteContext(r.Context()).RoutePattern() != webhookRoute {
			next.ServeHTTP(w, r)
			return
		}
		raw, err := io.ReadAll(r.Body)
		if err != nil {
			writeError(w, r, &service.Error{Code: service.CodeBadRequest, Message: "The request could not be read."})
			return
		}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), rawBodyKey{}, raw)))
	})
}

func (h *handlers) ReceivePaystackWebhook(ctx context.Context, req api.ReceivePaystackWebhookRequestObject) (api.ReceivePaystackWebhookResponseObject, error) {
	raw, _ := ctx.Value(rawBodyKey{}).([]byte)
	signature := ""
	if req.Params.XPaystackSignature != nil {
		signature = *req.Params.XPaystackSignature
	}
	if err := h.payments.HandleWebhook(ctx, raw, signature); err != nil {
		return nil, err
	}
	return api.ReceivePaystackWebhook200JSONResponse{Received: true}, nil
}

func (h *handlers) GetPricing(ctx context.Context, _ api.GetPricingRequestObject) (api.GetPricingResponseObject, error) {
	p, err := h.payments.Pricing(ctx)
	if err != nil {
		return nil, err
	}
	return api.GetPricing200JSONResponse{
		Currency: api.NGN, PointsPerNaira: p.PointsPerNaira, TopupMinNaira: p.TopupMinNaira, TopupMaxNaira: p.TopupMaxNaira,
		TopupPresetsNaira: append([]int{}, p.TopupPresetsNaira...), FreeQuestionsPerDay: p.FreeQuestionsPerDay,
		FreeMockExams: p.FreeMockExams, PointsPerExtraQuestion: p.PointsPerExtraQuestion,
		PointsPerSittingMock: p.PointsPerSittingMock, PointsPerSubjectMock: p.PointsPerSubjectMock, Purchasable: p.Purchasable,
	}, nil
}

func (h *handlers) GetWallet(ctx context.Context, _ api.GetWalletRequestObject) (api.GetWalletResponseObject, error) {
	who, err := signedIn(ctx)
	if err != nil {
		return nil, err
	}
	w, err := h.payments.Wallet(ctx, who)
	if err != nil {
		return nil, err
	}
	return api.GetWallet200JSONResponse{
		Balance: w.Balance, FreeQuestionsPerDay: w.FreeQuestionsPerDay, QuestionsServedToday: w.QuestionsServedToday,
		FreeQuestionsLeftToday: w.FreeQuestionsLeftToday, FreeMocksLeft: w.FreeMocksLeft, Staff: w.Staff, ResetsAt: w.ResetsAt,
	}, nil
}

func (h *handlers) ListWalletEntries(ctx context.Context, req api.ListWalletEntriesRequestObject) (api.ListWalletEntriesResponseObject, error) {
	who, err := signedIn(ctx)
	if err != nil {
		return nil, err
	}
	entries, next, err := h.payments.WalletEntries(ctx, who, intOr(req.Params.Limit, 0), strOr(req.Params.Cursor))
	if err != nil {
		return nil, err
	}
	out := api.ListWalletEntries200JSONResponse{Data: toWalletEntries(entries)}
	if next != "" {
		out.NextCursor = &next
	}
	return out, nil
}

func (h *handlers) CreatePayment(ctx context.Context, req api.CreatePaymentRequestObject) (api.CreatePaymentResponseObject, error) {
	who, err := signedIn(ctx)
	if err != nil {
		return nil, err
	}
	if req.Body == nil {
		return nil, errBodyRequired
	}
	p, err := h.payments.Checkout(ctx, who, req.Body.AmountNaira, req.Body.ClientRequestId)
	if err != nil {
		return nil, err
	}
	return api.CreatePayment201JSONResponse(toPayment(p)), nil
}

func (h *handlers) ListPayments(ctx context.Context, req api.ListPaymentsRequestObject) (api.ListPaymentsResponseObject, error) {
	who, err := signedIn(ctx)
	if err != nil {
		return nil, err
	}
	rows, next, err := h.payments.List(ctx, who, strOr(req.Params.Reference), intOr(req.Params.Limit, 0), strOr(req.Params.Cursor))
	if err != nil {
		return nil, err
	}
	out := api.ListPayments200JSONResponse{Data: make([]api.Payment, 0, len(rows))}
	for _, r := range rows {
		out.Data = append(out.Data, toPayment(r))
	}
	if next != "" {
		out.NextCursor = &next
	}
	return out, nil
}

func (h *handlers) GetPayment(ctx context.Context, req api.GetPaymentRequestObject) (api.GetPaymentResponseObject, error) {
	who, err := signedIn(ctx)
	if err != nil {
		return nil, err
	}
	p, err := h.payments.Get(ctx, who, req.PaymentId)
	if err != nil {
		return nil, err
	}
	return api.GetPayment200JSONResponse(toPayment(p)), nil
}

func toPayment(p service.Payment) api.Payment {
	return api.Payment{
		Id: p.ID, Reference: p.Reference, AmountKobo: p.AmountKobo, Currency: p.Currency, Points: p.Points,
		Status: api.PaymentStatus(p.Status), AuthorizationUrl: optional(p.AuthorizationURL), FailureReason: optional(p.FailureReason),
		CreatedAt: p.CreatedAt, PaidAt: p.PaidAt,
	}
}

func toWalletEntries(entries []service.WalletEntry) []api.WalletEntry {
	out := make([]api.WalletEntry, 0, len(entries))
	for _, e := range entries {
		out = append(out, api.WalletEntry{
			Id: e.ID, Delta: e.Delta, BalanceAfter: e.BalanceAfter, Kind: api.WalletEntryKind(e.Kind),
			PaymentId: e.PaymentID, AttemptId: e.AttemptID, ActorId: e.ActorID, Note: optional(e.Note), CreatedAt: e.CreatedAt,
		})
	}
	return out
}

func toAdminPayment(p service.Payment) api.AdminPayment {
	return api.AdminPayment{
		Id: p.ID, ProfileId: p.ProfileID, Reference: p.Reference, AmountKobo: p.AmountKobo, Currency: p.Currency, Points: p.Points,
		Status: api.PaymentStatus(p.Status), Channel: optional(p.Channel), FailureReason: optional(p.FailureReason),
		NeedsReview: p.NeedsReview, ReviewReason: optional(p.ReviewReason),
		CreatedAt: p.CreatedAt, UpdatedAt: p.UpdatedAt, PaidAt: p.PaidAt, LastCheckedAt: p.LastCheckedAt,
	}
}

func toAdminPaymentDetail(p service.AdminPayment) api.AdminPaymentDetail {
	out := api.AdminPaymentDetail{Payment: toAdminPayment(p.Payment), Credited: p.Credited, Events: make([]api.PaymentEvent, 0, len(p.Events))}
	for _, e := range p.Events {
		out.Events = append(out.Events, api.PaymentEvent{Id: e.ID, Type: e.Type, ReceivedAt: e.ReceivedAt, ProcessedAt: e.ProcessedAt})
	}
	return out
}

func toAdminWallet(w service.AdminWallet) api.AdminWallet {
	return api.AdminWallet{ProfileId: w.ProfileID, FirstName: w.FirstName, Balance: w.Balance, Entries: toWalletEntries(w.Entries), NextCursor: optional(w.NextCursor)}
}

func (h *handlers) ListAdminPayments(ctx context.Context, req api.ListAdminPaymentsRequestObject) (api.ListAdminPaymentsResponseObject, error) {
	who, err := signedIn(ctx)
	if err != nil {
		return nil, err
	}
	f := service.PaymentFilter{
		ProfileID: req.Params.ProfileId, Reference: strOr(req.Params.Reference), NeedsReview: req.Params.NeedsReview,
		Limit: intOr(req.Params.Limit, 0), Cursor: strOr(req.Params.Cursor),
	}
	if req.Params.Status != nil {
		f.Status = string(*req.Params.Status)
	}
	rows, next, err := h.admin.ListPayments(ctx, who, f)
	if err != nil {
		return nil, err
	}
	out := api.ListAdminPayments200JSONResponse{Data: make([]api.AdminPayment, 0, len(rows)), NextCursor: optional(next)}
	for _, r := range rows {
		out.Data = append(out.Data, toAdminPayment(r))
	}
	return out, nil
}

func (h *handlers) GetAdminPayment(ctx context.Context, req api.GetAdminPaymentRequestObject) (api.GetAdminPaymentResponseObject, error) {
	who, err := signedIn(ctx)
	if err != nil {
		return nil, err
	}
	p, err := h.admin.GetPayment(ctx, who, req.PaymentId)
	if err != nil {
		return nil, err
	}
	return api.GetAdminPayment200JSONResponse(toAdminPaymentDetail(p)), nil
}

func (h *handlers) ReconcileAdminPayment(ctx context.Context, req api.ReconcileAdminPaymentRequestObject) (api.ReconcileAdminPaymentResponseObject, error) {
	who, err := signedIn(ctx)
	if err != nil {
		return nil, err
	}
	p, err := h.admin.ReconcilePayment(ctx, who, req.PaymentId)
	if err != nil {
		return nil, err
	}
	return api.ReconcileAdminPayment200JSONResponse(toAdminPaymentDetail(p)), nil
}

func (h *handlers) ResolveAdminPaymentReview(ctx context.Context, req api.ResolveAdminPaymentReviewRequestObject) (api.ResolveAdminPaymentReviewResponseObject, error) {
	who, err := signedIn(ctx)
	if err != nil {
		return nil, err
	}
	if req.Body == nil {
		return nil, errBodyRequired
	}
	p, err := h.admin.ResolveReview(ctx, who, req.PaymentId, req.Body.ReviewReason, req.Body.Note)
	if err != nil {
		return nil, err
	}
	return api.ResolveAdminPaymentReview200JSONResponse(toAdminPaymentDetail(p)), nil
}

func (h *handlers) GetAdminWallet(ctx context.Context, req api.GetAdminWalletRequestObject) (api.GetAdminWalletResponseObject, error) {
	who, err := signedIn(ctx)
	if err != nil {
		return nil, err
	}
	w, err := h.admin.GetWallet(ctx, who, req.ProfileId, intOr(req.Params.Limit, 0), strOr(req.Params.Cursor))
	if err != nil {
		return nil, err
	}
	return api.GetAdminWallet200JSONResponse(toAdminWallet(w)), nil
}

func (h *handlers) AdjustAdminWallet(ctx context.Context, req api.AdjustAdminWalletRequestObject) (api.AdjustAdminWalletResponseObject, error) {
	who, err := signedIn(ctx)
	if err != nil {
		return nil, err
	}
	if req.Body == nil {
		return nil, errBodyRequired
	}
	w, err := h.admin.AdjustWallet(ctx, who, req.ProfileId, req.Body.DeltaPoints, req.Body.Note, req.Body.ClientRequestId)
	if err != nil {
		return nil, err
	}
	return api.AdjustAdminWallet200JSONResponse(toAdminWallet(w)), nil
}
