package validation_test

import (
	"errors"
	"maps"
	"regexp"
	"strings"
	"testing"
	"uuid"

	"github.com/cairn-go/cairn/apperror"
	"github.com/cairn-go/cairn/validation"
)

// noBreakSpace is white space outside ASCII, as text pasted from a web page has.
const noBreakSpace = "\xc2\xa0"

// checkRefused verifies that err is a validation error with this code and
// exactly these details.
func checkRefused(t *testing.T, err error, code string, details map[string]any) {
	t.Helper()
	got, ok := errors.AsType[*apperror.Error](err)
	if !ok {
		t.Fatalf("got error %v, want an application error", err)
	}
	if got.Kind() != apperror.Validation {
		t.Errorf("Kind() = %q, want %q", got.Kind(), apperror.Validation)
	}
	if got.Code() != code {
		t.Errorf("Code() = %q, want %q", got.Code(), code)
	}
	if !maps.Equal(got.Details(), details) {
		t.Errorf("Details() = %v, want %v", got.Details(), details)
	}
}

func TestRequiredReturnsTheTrimmedValue(t *testing.T) {
	tests := map[string]struct{ value, want string }{
		"as it is":                     {"Acme", "Acme"},
		"surrounded by white space":    {" \t Acme Corp" + noBreakSpace + "\n", "Acme Corp"},
		"of the maximum length":        {"0123456789", "0123456789"},
		"at the maximum once trimmed":  {"  0123456789  ", "0123456789"},
		"accented":                     {"éééééééééé", "éééééééééé"},
		"outside UTF-16's first plane": {"😀😀😀😀😀😀😀😀😀😀", "😀😀😀😀😀😀😀😀😀😀"},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			got, err := validation.Required(test.value, "name", 10)
			if err != nil {
				t.Fatalf("Required refused %q: %v", test.value, err)
			}
			if got != test.want {
				t.Errorf("Required = %q, want %q", got, test.want)
			}
		})
	}
}

func TestRequiredRefusesABlankValue(t *testing.T) {
	for _, value := range []string{"", "   ", "\t\r\n" + noBreakSpace} {
		_, err := validation.Required(value, "name", 10)
		checkRefused(t, err, "Validation:Required", map[string]any{"field": "name"})
	}
}

func TestRequiredRefusesATooLongValue(t *testing.T) {
	_, err := validation.Required("0123456789a", "name", 10)
	checkRefused(t, err, "Validation:TooLong", map[string]any{"field": "name", "maxLength": 10})
}

func TestOptionalAcceptsABlankValue(t *testing.T) {
	for _, value := range []string{"", " \t "} {
		got, err := validation.Optional(value, "displayName", 10)
		if err != nil || got != "" {
			t.Errorf("Optional(%q) = %q, %v, want an empty value", value, got, err)
		}
	}
}

func TestOptionalTrimsAndLimitsAValue(t *testing.T) {
	got, err := validation.Optional("  0123456789 ", "displayName", 10)
	if err != nil || got != "0123456789" {
		t.Errorf("Optional = %q, %v, want the trimmed value", got, err)
	}

	_, err = validation.Optional("0123456789a", "displayName", 10)
	checkRefused(t, err, "Validation:TooLong", map[string]any{"field": "displayName", "maxLength": 10})
}

func TestEmailAcceptsAnAddress(t *testing.T) {
	for _, value := range []string{
		"john.doe@domain.com",
		"john-doe1@domain.co",
		"ip@1.2.3.123",
		"pharaoh@egyptian.museum",
		"john.doe+regexbuddy@gmail.com",
		"Mike.O'Dell@ireland.com",
		"admin@localhost",
		"j@h.c",
	} {
		got, err := validation.Email(" "+value+"\n", "email", 256)
		if err != nil || got != value {
			t.Errorf("Email(%q) = %q, %v, want the trimmed address", value, got, err)
		}
	}
}

func TestEmailRefusesWhatIsNotAnAddress(t *testing.T) {
	for _, value := range []string{
		"not.a.valid.email",
		"john@aol...com",
		"john@aol@domain.com",
		"jack@domain.",
		"@domain.com",
		"John <john@domain.com>",
		"john@domain.com\r\nBcc: jack@domain.com",
	} {
		t.Run(value, func(t *testing.T) {
			_, err := validation.Email(value, "email", 256)
			checkRefused(t, err, "Validation:InvalidFormat", map[string]any{"field": "email"})
		})
	}
}

func TestEmailIsRequiredAndLimited(t *testing.T) {
	_, err := validation.Email("  ", "email", 256)
	checkRefused(t, err, "Validation:Required", map[string]any{"field": "email"})

	_, err = validation.Email("john.doe@domain.com", "email", 18)
	checkRefused(t, err, "Validation:TooLong", map[string]any{"field": "email", "maxLength": 18})
}

func TestFormatFollowsThePattern(t *testing.T) {
	isbn := regexp.MustCompile(`^\d{13}$`)

	if err := validation.Format("9780321125217", "isbn", isbn); err != nil {
		t.Errorf("Format refused a matching value: %v", err)
	}
	for _, value := range []string{"", "978-0321125217", "9780321125217\n"} {
		checkRefused(t, validation.Format(value, "isbn", isbn), "Validation:InvalidFormat", map[string]any{"field": "isbn"})
	}
}

func TestIDRefusesTheNilUUID(t *testing.T) {
	if err := validation.ID(uuid.NewV7(), "authorId"); err != nil {
		t.Errorf("ID refused an id: %v", err)
	}
	checkRefused(t, validation.ID(uuid.Nil(), "authorId"), "Validation:Required", map[string]any{"field": "authorId"})
}

func TestARefusedValueIsNotInTheError(t *testing.T) {
	const value = "s3cret"
	_, tooLong := validation.Required(value, "name", 3)
	_, notAnEmail := validation.Email(value, "email", 256)
	badFormat := validation.Format(value, "code", regexp.MustCompile(`^\d+$`))

	for _, err := range []error{tooLong, notAnEmail, badFormat} {
		if err == nil {
			t.Error("the value was accepted")
		} else if strings.Contains(err.Error(), value) {
			t.Errorf("the error holds the refused value: %v", err)
		}
	}
}
