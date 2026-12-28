package apperror_test

import (
	"errors"
	"fmt"
	"maps"
	"net/http"
	"testing"

	"github.com/cairn-go/cairn/apperror"
)

func TestHTTPStatusFollowsTheKind(t *testing.T) {
	tests := map[apperror.Kind]int{
		apperror.NotFound:        http.StatusNotFound,
		apperror.Validation:      http.StatusUnprocessableEntity,
		apperror.Unauthenticated: http.StatusUnauthorized,
		apperror.Forbidden:       http.StatusForbidden,
		apperror.Conflict:        http.StatusConflict,
		apperror.Business:        http.StatusUnprocessableEntity,
	}
	for kind, want := range tests {
		t.Run(string(kind), func(t *testing.T) {
			err := apperror.New(kind, "Books:Refused", "refused")
			if got := apperror.HTTPStatus(err); got != want {
				t.Errorf("HTTPStatus = %d, want %d", got, want)
			}
			if got := apperror.HTTPStatus(fmt.Errorf("create a book: %w", err)); got != want {
				t.Errorf("HTTPStatus of the wrapped error = %d, want %d", got, want)
			}
		})
	}
}

func TestHTTPStatusOfAnyOtherErrorIs500(t *testing.T) {
	if got := apperror.HTTPStatus(errors.New("connection reset")); got != http.StatusInternalServerError {
		t.Errorf("HTTPStatus = %d, want 500", got)
	}
}

func TestNewRefusesACodeWithoutItsModule(t *testing.T) {
	for _, code := range []string{"", "NameTaken", ":NameTaken", "Books:", "Books:Name:Taken", "Books:Name taken"} {
		t.Run(code, func(t *testing.T) {
			defer func() {
				if recover() == nil {
					t.Errorf("New accepted the code %q", code)
				}
			}()
			_ = apperror.New(apperror.Business, code, "refused")
		})
	}
}

func TestNewRefusesAnEmptyMessage(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Error("New accepted an empty message")
		}
	}()
	_ = apperror.New(apperror.Business, "Books:Refused", "")
}

func TestNewRefusesAnUnknownKind(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Error("New accepted an unknown kind")
		}
	}()
	_ = apperror.New("", "Books:Refused", "refused")
}

func TestAWrappedErrorKeepsItsKindAndCode(t *testing.T) {
	nameTaken := apperror.New(apperror.Conflict, "Books:NameTaken", "the name is taken")
	tests := map[string]error{
		"unwrapped":     nameTaken,
		"wrapped twice": fmt.Errorf("request: %w", fmt.Errorf("create a book: %w", nameTaken)),
		"joined":        errors.Join(errors.New("connection reset"), nameTaken),
	}
	for name, err := range tests {
		t.Run(name, func(t *testing.T) {
			var got *apperror.Error
			if !errors.As(err, &got) {
				t.Fatalf("errors.As found no application error in %v", err)
			}
			if got.Kind() != apperror.Conflict || got.Code() != "Books:NameTaken" {
				t.Errorf("got kind %q and code %q", got.Kind(), got.Code())
			}
			if !errors.Is(err, apperror.New(apperror.Conflict, "Books:NameTaken", "another message")) {
				t.Error("errors.Is does not match the same kind and code")
			}
			if errors.Is(err, apperror.New(apperror.Conflict, "Books:Archived", "the name is taken")) {
				t.Error("errors.Is matches another code")
			}
			if errors.Is(err, apperror.New(apperror.Business, "Books:NameTaken", "the name is taken")) {
				t.Error("errors.Is matches another kind")
			}
		})
	}
}

func TestAnErrorReachesItsCauseWithoutShowingItToTheCaller(t *testing.T) {
	cause := errors.New("duplicate key value violates books_name")
	err := apperror.New(apperror.Conflict, "Books:NameTaken", "the name is taken").Wrap(cause)

	if !errors.Is(err, cause) {
		t.Error("errors.Is does not find the cause")
	}
	if want := "Books:NameTaken: the name is taken: duplicate key value violates books_name"; err.Error() != want {
		t.Errorf("Error() = %q, want %q", err.Error(), want)
	}
	if want := "the name is taken"; err.Message() != want {
		t.Errorf("Message() = %q, want %q", err.Message(), want)
	}
}

func TestTheOutermostApplicationErrorGivesTheStatus(t *testing.T) {
	cause := apperror.New(apperror.NotFound, "Authors:NotFound", "no such author")
	err := apperror.New(apperror.Business, "Books:NoAuthor", "a book needs an author").Wrap(cause)

	if got := apperror.HTTPStatus(err); got != http.StatusUnprocessableEntity {
		t.Errorf("HTTPStatus = %d, want 422", got)
	}
}

func TestDetailsTravelWithTheError(t *testing.T) {
	err := fmt.Errorf("create a book: %w", apperror.New(apperror.Validation, "Books:NameTooLong", "the name is too long").
		With("field", "title").With("maxLength", 128).With("field", "name"))

	var got *apperror.Error
	if !errors.As(err, &got) {
		t.Fatal("errors.As found no application error")
	}
	if want := map[string]any{"field": "name", "maxLength": 128}; !maps.Equal(got.Details(), want) {
		t.Errorf("Details() = %v, want %v", got.Details(), want)
	}
}

func TestASharedErrorIsNeverChanged(t *testing.T) {
	shared := apperror.New(apperror.Validation, "Books:Invalid", "the book is invalid").With("field", "name")

	_ = shared.With("field", "price")
	_ = shared.Wrap(errors.New("connection reset"))
	shared.Details()["field"] = "author"

	if want := map[string]any{"field": "name"}; !maps.Equal(shared.Details(), want) {
		t.Errorf("Details() = %v, want %v", shared.Details(), want)
	}
	if errors.Unwrap(shared) != nil {
		t.Error("Wrap changed the error it was called on")
	}
}
