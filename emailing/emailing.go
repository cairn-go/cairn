// Package emailing lets modules send emails without knowing how. The host
// chooses the provider: cairn/emailing/smtp, which sends them, or
// cairn/emailing/logging, which only logs them.
package emailing

import (
	"context"
	"errors"
	"fmt"
	"net/mail"
	"strings"
)

// A Sender sends emails. An email cannot be rolled back: send it once the unit
// of work is committed.
type Sender interface {
	Send(ctx context.Context, message Message) error
}

// A Message is an email to one recipient, sent from the address the host
// configured. With both a text and an HTML part, the reader's mail program
// shows the one it prefers.
type Message struct {
	// To is an address, alone or with a name: "Bob <bob@example.test>".
	To      string
	Subject string
	Text    string
	HTML    string
}

// Validate reports a recipient that is not one valid address, or a subject on
// several lines. Every provider calls it before anything else.
func (m Message) Validate() error {
	if _, err := mail.ParseAddress(m.To); err != nil {
		return fmt.Errorf("the recipient of the email is not a valid address: %w", err)
	}
	if strings.ContainsAny(m.Subject, "\r\n") {
		return errors.New("the subject of the email has a line break")
	}
	return nil
}
