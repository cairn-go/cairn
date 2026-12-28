// Package apperror gives the failures of every layer one shape: an application
// error has a kind, a code namespaced by module and details, and maps to an HTTP
// status. Any other error is unexpected, and its text stays on the server.
package apperror

import (
	"errors"
	"fmt"
	"maps"
	"net/http"
	"strings"
)

// Kind says why a request failed. It decides the HTTP status.
type Kind string

const (
	// NotFound is for something that does not exist, or that the caller may not
	// know exists.
	NotFound Kind = "not found"
	// Validation is for input that is malformed whatever the state of the system.
	Validation Kind = "validation"
	// Unauthenticated is for an anonymous caller where a user is required.
	Unauthenticated Kind = "unauthenticated"
	// Forbidden is for a user who lacks the right to do this.
	Forbidden Kind = "forbidden"
	// Conflict is for a clash with existing data or with a concurrent request.
	Conflict Kind = "conflict"
	// Business is for a domain rule that refuses the operation.
	Business Kind = "business"
)

// Error is an application error. It never changes once made, so it can be shared.
type Error struct {
	kind    Kind
	code    string
	message string
	details map[string]any
	cause   error
}

// New returns an application error. The code is a constant "Module:Reason", such
// as "Books:NameTaken", which the front end translates; message is for
// developers, in English, and is shown when no translation exists.
//
// New panics when kind is not one of this package's, code has another form or
// message is empty: all are written in the source, so that is a programming
// mistake.
func New(kind Kind, code, message string) *Error {
	if _, known := status(kind); !known {
		panic(fmt.Sprintf("apperror: unknown kind %q", kind))
	}
	module, reason, found := strings.Cut(code, ":")
	if !found || module == "" || reason == "" || strings.Contains(reason, ":") || strings.ContainsAny(code, " \t\r\n") {
		panic(fmt.Sprintf("apperror: code %q is not of the form Module:Reason", code))
	}
	if message == "" {
		panic(fmt.Sprintf("apperror: %s has no message", code))
	}
	return &Error{kind: kind, code: code, message: message}
}

// Kind returns why the request failed.
func (e *Error) Kind() Kind { return e.kind }

// Code returns the code, "Module:Reason".
func (e *Error) Code() string { return e.code }

// Message returns the message alone, which the caller may see.
func (e *Error) Message() string { return e.message }

// Details returns a copy of the details, which the caller may see.
func (e *Error) Details() map[string]any { return maps.Clone(e.details) }

// With returns a copy of e with one more detail, replacing the one of the same
// name. The caller sees the details: never put a refused value or a secret there.
// A value must not be modified once given, since copies of the error share it.
func (e *Error) With(name string, value any) *Error {
	detailed := *e
	detailed.details = make(map[string]any, len(e.details)+1)
	maps.Copy(detailed.details, e.details)
	detailed.details[name] = value
	return &detailed
}

// Wrap returns a copy of e caused by cause, which [errors.Is] and [errors.As]
// then reach.
func (e *Error) Wrap(cause error) *Error {
	wrapped := *e
	wrapped.cause = cause
	return &wrapped
}

// Unwrap returns the cause, nil when there is none.
func (e *Error) Unwrap() error { return e.cause }

// Error returns the code, the message and the cause, for the logs only: the
// cause may hold what the caller must not see.
func (e *Error) Error() string {
	text := e.code + ": " + e.message
	if e.cause != nil {
		text += ": " + e.cause.Error()
	}
	return text
}

// Is makes [errors.Is] match any application error of the same kind and code,
// whatever its message, details and cause.
func (e *Error) Is(target error) bool {
	other, ok := target.(*Error)
	return ok && e.kind == other.kind && e.code == other.code
}

// HTTPStatus returns the status that answers err: that of the outermost
// application error it holds, however wrapped, or 500 when it holds none.
func HTTPStatus(err error) int {
	if appErr, ok := errors.AsType[*Error](err); ok {
		code, _ := status(appErr.kind)
		return code
	}
	return http.StatusInternalServerError
}

// status returns the HTTP status of a kind, and whether the kind is known.
func status(kind Kind) (code int, known bool) {
	switch kind {
	case NotFound:
		return http.StatusNotFound, true
	case Unauthenticated:
		return http.StatusUnauthorized, true
	case Forbidden:
		return http.StatusForbidden, true
	case Conflict:
		return http.StatusConflict, true
	case Validation, Business:
		return http.StatusUnprocessableEntity, true
	default:
		return http.StatusInternalServerError, false
	}
}
