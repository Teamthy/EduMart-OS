// Package service holds the use cases. Handlers translate HTTP to these calls and back; the
// rules themselves, and every authorisation decision, live here.
package service

import "fmt"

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
	CodeRateLimited      Code = "rate_limited"
	CodeInternal         Code = "internal"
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
