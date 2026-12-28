package web

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"sync"

	"github.com/danielgtaylor/huma/v2"

	"github.com/cairn-go/cairn/apperror"
)

// A ProblemError is the body of every error answer, an RFC 9457 document. Its type
// is always "about:blank", which the RFC lets out: the code tells errors apart.
type ProblemError struct {
	Title   string         `json:"title" doc:"Text of the HTTP status" example:"Conflict"`
	Status  int            `json:"status" doc:"HTTP status" example:"409"`
	Detail  string         `json:"detail" doc:"Explanation for developers, in English" example:"The name is taken."`
	Code    string         `json:"code" doc:"Stable code of the error, to translate" example:"Books:NameTaken"`
	Details map[string]any `json:"details,omitempty" doc:"Values that belong to the code"`
	Errors  []InputError   `json:"errors,omitempty" doc:"What is wrong in the input, with the code Web:InvalidInput"`
}

// An InputError is one reason why an input is refused. It never holds the
// refused value.
type InputError struct {
	Location string `json:"location,omitempty" doc:"Where it is in the input" example:"body.name"`
	Message  string `json:"message" doc:"What was expected, in English" example:"expected length >= 1"`
}

const (
	codeInvalidInput  = "Web:InvalidInput"
	unexpectedMessage = "An unexpected error occurred."
)

// GetStatus is the status of the answer, for huma.
func (p *ProblemError) GetStatus() int { return p.Status }

// Error makes a ProblemError an error, as huma wants.
func (p *ProblemError) Error() string { return p.Code + ": " + p.Detail }

// ContentType is the media type of the answer, for huma.
func (p *ProblemError) ContentType(negotiated string) string {
	if negotiated == "application/json" {
		return "application/problem+json"
	}
	return negotiated
}

// WriteError answers r with err, as a route of the API does, and logs it. It is
// for middlewares around the host's handler, such as security.Middleware: they run
// before the routes, so the log cannot name one.
func WriteError(w http.ResponseWriter, r *http.Request, err error) {
	errs := []error{err}
	problem := newProblem(http.StatusInternalServerError, "", errs)
	logProblem(r.Context(), r.Method, "", problem, errs)
	w.Header().Set("Content-Type", problem.ContentType("application/json"))
	w.WriteHeader(problem.Status)
	// A failed write means the caller has gone: there is nobody left to tell.
	_ = json.NewEncoder(w).Encode(problem)
}

// useProblems makes huma answer every error with a ProblemError. huma only offers
// package variables for that, so they are set once, before the first API.
var useProblems = sync.OnceFunc(func() {
	huma.NewError = func(status int, message string, errs ...error) huma.StatusError {
		return newProblem(status, message, errs)
	}
	huma.NewErrorWithContext = func(ctx huma.Context, status int, message string, errs ...error) huma.StatusError {
		problem := newProblem(status, message, errs)
		logProblem(ctx.Context(), ctx.Method(), ctx.Operation().Path, problem, errs)
		return problem
	}
})

// newProblem describes an error that huma answers: one of its own, with its
// status and message, or what a handler returned, in errs with the status 500.
func newProblem(status int, message string, errs []error) *ProblemError {
	if appErr := applicationError(errs); appErr != nil {
		status = apperror.HTTPStatus(appErr)
		return &ProblemError{
			Title:   http.StatusText(status),
			Status:  status,
			Detail:  appErr.Message(),
			Code:    appErr.Code(),
			Details: appErr.Details(),
		}
	}
	unreadable := status == http.StatusBadRequest
	if unreadable {
		// huma's status for a missing or malformed body: a refused input too.
		status = http.StatusUnprocessableEntity
	}
	title := http.StatusText(status)
	problem := &ProblemError{Title: title, Status: status, Detail: message, Code: "Web:" + strings.ReplaceAll(title, " ", "")}
	if status == http.StatusUnprocessableEntity {
		problem.Code = codeInvalidInput
		problem.Errors = inputErrors(errs)
		if unreadable {
			// The parser's message quotes what it could not read.
			for i := range problem.Errors {
				if problem.Errors[i].Location == "body" {
					problem.Errors[i].Message = "malformed"
				}
			}
		}
	}
	if status >= http.StatusInternalServerError {
		problem.Detail = unexpectedMessage
	}
	return problem
}

// applicationError returns the first application error in errs, nil without one.
func applicationError(errs []error) *apperror.Error {
	for _, err := range errs {
		if appErr, ok := errors.AsType[*apperror.Error](err); ok {
			return appErr
		}
	}
	return nil
}

func inputErrors(errs []error) []InputError {
	var refused []InputError
	for _, err := range errs {
		// Another error is not made for the caller to read.
		var detailer huma.ErrorDetailer
		if errors.As(err, &detailer) {
			detail := detailer.ErrorDetail()
			// After ": ", huma quotes the parser's error, which holds the value.
			message, _, _ := strings.Cut(detail.Message, ": ")
			refused = append(refused, InputError{Location: detail.Location, Message: message})
		}
	}
	return refused
}

// logProblem logs an answered error, once. It leaves out what may be private:
// the URL, whose path and query are the caller's, and refused values. The route
// is empty for an error that comes before the routes.
func logProblem(ctx context.Context, method, route string, problem *ProblemError, errs []error) {
	attributes := []slog.Attr{
		slog.String("method", method),
		slog.Int("status", problem.Status),
		slog.String("code", problem.Code),
	}
	if route != "" {
		attributes = append(attributes, slog.String("route", route))
	}
	var causes []error
	for _, err := range errs {
		// The text of a refused input holds the refused value.
		var detailer huma.ErrorDetailer
		if !errors.As(err, &detailer) {
			causes = append(causes, err)
		}
	}
	if cause := errors.Join(causes...); cause != nil {
		attributes = append(attributes, slog.Any("error", cause))
	}
	level := slog.LevelInfo
	if problem.Status >= http.StatusInternalServerError {
		level = slog.LevelError
	}
	slog.LogAttrs(ctx, level, "request answered with an error", attributes...)
}
