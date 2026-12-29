package http

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/teamthy/edumart/api/internal/http/api"
	"github.com/teamthy/edumart/api/internal/service"
)

var statusByCode = map[service.Code]int{
	service.CodeBadRequest:       http.StatusBadRequest,
	service.CodeValidation:       http.StatusUnprocessableEntity,
	service.CodeUnauthenticated:  http.StatusUnauthorized,
	service.CodeForbidden:        http.StatusForbidden,
	service.CodeAccountSuspended: http.StatusForbidden,
	service.CodeNotFound:         http.StatusNotFound,
	service.CodeConflict:         http.StatusConflict,
	service.CodeMockRunning:      http.StatusConflict,
	service.CodeRateLimited:      http.StatusTooManyRequests,
	service.CodeInternal:         http.StatusInternalServerError,

	service.CodeDailyLimit:          http.StatusForbidden,
	service.CodePointsRequired:      http.StatusForbidden,
	service.CodeInsufficientPoints:  http.StatusForbidden,
	service.CodePaymentsUnavailable: http.StatusServiceUnavailable,
	service.CodeDeletionUnavailable: http.StatusServiceUnavailable,
	service.CodePaymentProvider:     http.StatusBadGateway,
}

// envelope converts any error to the one error shape the API returns. Anything that is not a
// service.Error is an internal failure, and its text is never shown to the client.
func envelope(r *http.Request, err error) (int, api.ErrorResponse) {
	var se *service.Error
	if !errors.As(err, &se) {
		se = &service.Error{Code: service.CodeInternal, Message: "Something went wrong on our side."}
	}
	var body api.ErrorResponse
	body.Error.Code = api.ErrorResponseErrorCode(se.Code)
	body.Error.Message = se.Message
	body.Error.RequestId = RequestID(r.Context())
	body.Error.ResetsAt = se.ResetsAt
	body.Error.CostPoints, body.Error.BalancePoints = se.CostPoints, se.BalancePoints
	if len(se.Fields) > 0 {
		fields := make([]struct {
			Field   string `json:"field"`
			Message string `json:"message"`
		}, 0, len(se.Fields))
		for _, f := range se.Fields {
			fields = append(fields, struct {
				Field   string `json:"field"`
				Message string `json:"message"`
			}{f.Field, f.Message})
		}
		body.Error.Fields = &fields
	}
	status, ok := statusByCode[se.Code]
	if !ok {
		status = http.StatusInternalServerError
	}
	return status, body
}

func writeError(w http.ResponseWriter, r *http.Request, err error) {
	status, body := envelope(r, err)
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}
