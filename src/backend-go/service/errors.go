// Package service holds the business rules. Services ported from the
// retired Python API keep its order of checks, because that decides which
// error a caller sees.
package service

import (
	"errors"

	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/model"
)

// ValueError and PermissionError are the Python services' ValueError and
// PermissionError. The HTTP layer maps them per route exactly as the Python
// routes do (usually 404 and 403), so services report the condition, not
// the status code.
type ValueError struct{ Msg string }

func (e *ValueError) Error() string { return e.Msg }

type PermissionError struct{ Msg string }

func (e *PermissionError) Error() string { return e.Msg }

// ConflictError is for cases the Python backend let fail as an unhandled
// database error (a 500), and for requests that conflict with an
// account's current state (approving an active user, suspending the last
// admin, running setup twice); see the README's list of differences.
type ConflictError struct{ Msg string }

func (e *ConflictError) Error() string { return e.Msg }

func valueErr(msg string) error      { return &ValueError{Msg: msg} }
func permissionErr(msg string) error { return &PermissionError{Msg: msg} }

func IsValueError(err error) (*ValueError, bool) {
	var e *ValueError
	ok := errors.As(err, &e)
	return e, ok
}

func IsPermissionError(err error) (*PermissionError, bool) {
	var e *PermissionError
	ok := errors.As(err, &e)
	return e, ok
}

func conflictErr(msg string) error { return &ConflictError{Msg: msg} }

func IsConflictError(err error) (*ConflictError, bool) {
	var e *ConflictError
	ok := errors.As(err, &e)
	return e, ok
}

// UnavailableError is a request that could not finish because a service it
// needs (object storage) failed; the client may try again (503).
type UnavailableError struct{ Msg string }

func (e *UnavailableError) Error() string { return e.Msg }

func unavailableErr(msg string) error { return &UnavailableError{Msg: msg} }

// AccountStatusError is a sign-in (or a request with a still-valid token)
// by an account that is not ACTIVE. The HTTP layer answers 403 with the
// code, which the web app uses to show the matching status page.
type AccountStatusError struct{ Status model.UserStatus }

func (e *AccountStatusError) Error() string { return e.Message() }

func (e *AccountStatusError) Code() string { return "account_" + e.Status.APIValue() }

func (e *AccountStatusError) Message() string {
	switch e.Status {
	case model.StatusPending:
		return "Your account is waiting for admin approval."
	case model.StatusRejected:
		return "Your account request was not approved."
	case model.StatusSuspended:
		return "Your account has been suspended."
	}
	return "Your account is not active."
}

func IsAccountStatusError(err error) (*AccountStatusError, bool) {
	var e *AccountStatusError
	ok := errors.As(err, &e)
	return e, ok
}

// MsgTaken is a field whose value another account already has (PRD AS-1).
const MsgTaken = "Already used by another account"

// FieldError is a refused value of one request field, which the HTTP
// layer answers as a 422 validation error at body.<Field>, so the form
// shows it under that field.
type FieldError struct {
	Field string
	Msg   string
}

// FieldErrors are one or more refused fields, in form order.
type FieldErrors []FieldError

func (e FieldErrors) Error() string {
	if len(e) == 0 {
		return ""
	}
	return e[0].Field + ": " + e[0].Msg
}

func IsFieldErrors(err error) (FieldErrors, bool) {
	var e FieldErrors
	ok := errors.As(err, &e)
	return e, ok
}
