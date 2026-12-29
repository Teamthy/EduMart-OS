// Package service holds the use cases. Handlers translate HTTP to these calls and back; the
// rules themselves, and every authorisation decision, live here.
package service

import (
	"fmt"
	"time"
)

// Code is a stable, client-visible error category.
type Code string

// The error codes the API can return. They match the enum in openapi.yaml.
const (
	CodeBadRequest       Code = "bad_request"
	CodeValidation       Code = "validation_failed"
	CodeUnauthenticated  Code = "unauthenticated"
	CodeForbidden        Code = "forbidden"
	CodeAccountSuspended Code = "account_suspended"
	CodeNotFound         Code = "not_found"
	CodeConflict         Code = "conflict"
	CodeMockRunning      Code = "mock_running"
	CodeRateLimited      Code = "rate_limited"
	CodeInternal         Code = "internal"
	// CodeDailyLimit: today's free questions are used up. The error says when more come.
	CodeDailyLimit Code = "daily_limit_reached"
	// CodePointsRequired: this costs points and the request did not say to spend them.
	CodePointsRequired Code = "points_required"
	// CodeInsufficientPoints: the request said to spend points and the wallet has too few.
	CodeInsufficientPoints Code = "insufficient_points"
	// CodePaymentsUnavailable: payments are switched off here, or the provider cannot be reached.
	CodePaymentsUnavailable Code = "payments_unavailable"
	// CodePaymentProvider: the provider answered and refused.
	CodePaymentProvider Code = "payment_provider_error"
	// CodeDeletionUnavailable: the account could not be deleted here or just now. Nothing was removed.
	CodeDeletionUnavailable Code = "deletion_unavailable"
)

// FieldError says what is wrong with one input field.
type FieldError struct {
	Field   string
	Message string
}

// Error is a failure the caller is allowed to see.
type Error struct {
	Code    Code
	Message string
	Fields  []FieldError
	// ResetsAt is set on daily_limit_reached: when the next day's questions start.
	ResetsAt *time.Time
	// CostPoints and BalancePoints are set on the three errors about points: what the request
	// would cost, and what the student has.
	CostPoints, BalancePoints *int64
}

func (e *Error) Error() string { return fmt.Sprintf("%s: %s", e.Code, e.Message) }

// NotFound builds a not_found error.
func NotFound(what string) *Error {
	return &Error{Code: CodeNotFound, Message: what + " was not found."}
}

// Invalid builds a validation_failed error.
func Invalid(fields ...FieldError) *Error {
	return &Error{Code: CodeValidation, Message: "Some of the details sent are not valid.", Fields: fields}
}
