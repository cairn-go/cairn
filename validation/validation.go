// Package validation holds the plain checks of domain code: a failed one is an
// application error of kind validation that names the field and the reason.
//
// The field is the name the API gives it, such as "name", so that the front end
// can show the error next to it. Text checks return the value to keep:
//
//	name, err := validation.Required(name, "name", shared.MaxNameLength)
package validation

import (
	"fmt"
	"regexp"
	"strings"
	"unicode/utf8"
	"uuid"

	"github.com/cairn-go/cairn/apperror"
)

// The codes of the errors, which say why a value is refused. Every error has the
// detail "field".
const (
	// CodeRequired is for a missing value.
	CodeRequired = "Validation:Required"
	// CodeTooLong is for a text over its limit, given by the detail "maxLength".
	CodeTooLong = "Validation:TooLong"
	// CodeInvalidFormat is for a text that has not the expected form.
	CodeInvalidFormat = "Validation:InvalidFormat"
)

// emailPattern is ABP's, which is the HTML standard's:
// https://html.spec.whatwg.org/#valid-e-mail-address
var emailPattern = regexp.MustCompile("^[a-zA-Z0-9.!#$%&'*+/=?^_`{|}~-]+" +
	"@[a-zA-Z0-9](?:[a-zA-Z0-9-]{0,61}[a-zA-Z0-9])?" +
	"(?:[.][a-zA-Z0-9](?:[a-zA-Z0-9-]{0,61}[a-zA-Z0-9])?)*$")

// Required returns value without the white space around it. It refuses a value
// that is then empty or has more than maxLength characters.
func Required(value, field string, maxLength int) (string, error) {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return "", required(field)
	}
	return Optional(trimmed, field, maxLength)
}

// Optional returns value without the white space around it, possibly empty. It
// refuses a value that then has more than maxLength characters.
func Optional(value, field string, maxLength int) (string, error) {
	trimmed := strings.TrimSpace(value)
	if utf8.RuneCountInString(trimmed) > maxLength {
		message := fmt.Sprintf("%s must have at most %d characters", field, maxLength)
		return "", refused(CodeTooLong, message, field).With("maxLength", maxLength)
	}
	return trimmed, nil
}

// Email is [Required] for an email address alone, without a display name. It
// keeps the case of the address.
func Email(value, field string, maxLength int) (string, error) {
	email, err := Required(value, field, maxLength)
	if err != nil {
		return "", err
	}
	if err := Format(email, field, emailPattern); err != nil {
		return "", err
	}
	return email, nil
}

// Format refuses a value that pattern does not match. Anchor the pattern with ^
// and $ to check the whole value.
func Format(value, field string, pattern *regexp.Regexp) error {
	if !pattern.MatchString(value) {
		return refused(CodeInvalidFormat, field+" has an invalid format", field)
	}
	return nil
}

// ID refuses the nil UUID, the value of an id that was never given.
func ID(id uuid.UUID, field string) error {
	if id == uuid.Nil() {
		return required(field)
	}
	return nil
}

func required(field string) *apperror.Error {
	return refused(CodeRequired, field+" is required", field)
}

func refused(code, message, field string) *apperror.Error {
	return apperror.New(apperror.Validation, code, message).With("field", field)
}
