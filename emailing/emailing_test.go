package emailing_test

import (
	"testing"

	"github.com/cairn-go/cairn/emailing"
)

func TestValidateAcceptsOneRecipient(t *testing.T) {
	for _, to := range []string{"bob@example.test", "Bob <bob@example.test>"} {
		if err := (emailing.Message{To: to, Subject: "Hello", Text: "Hi"}).Validate(); err != nil {
			t.Errorf("Validate with the recipient %q: %v", to, err)
		}
	}
}

func TestValidateRefusesWhatCannotBeSent(t *testing.T) {
	tests := map[string]emailing.Message{
		"no recipient":               {Subject: "Hello"},
		"not an address":             {To: "bob", Subject: "Hello"},
		"several recipients":         {To: "bob@example.test, eve@example.test", Subject: "Hello"},
		"a header in the recipient":  {To: "bob@example.test\r\nBcc: eve@example.test", Subject: "Hello"},
		"a header after the subject": {To: "bob@example.test", Subject: "Hello\r\nBcc: eve@example.test"},
		"a line feed in the subject": {To: "bob@example.test", Subject: "Hello\nBob"},
	}
	for name, message := range tests {
		t.Run(name, func(t *testing.T) {
			if err := message.Validate(); err == nil {
				t.Error("Validate succeeded, want an error")
			}
		})
	}
}
