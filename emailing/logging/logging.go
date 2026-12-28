// Package logging is the emailing provider for development and tests: it logs
// emails instead of sending them.
package logging

import (
	"context"
	"log/slog"

	"github.com/cairn-go/cairn/emailing"
)

// A Sender logs each email it is given.
type Sender struct {
	logger *slog.Logger
}

// NewSender returns a sender that writes to logger.
func NewSender(logger *slog.Logger) *Sender {
	return &Sender{logger: logger}
}

// Send logs a warning that the email is not sent and, at the debug level, the
// email itself: its body may hold a secret, such as an invitation link.
func (s *Sender) Send(ctx context.Context, message emailing.Message) error {
	if err := message.Validate(); err != nil {
		return err
	}
	s.logger.WarnContext(ctx, "the logging provider is in use: an email is logged at the debug level, not sent")
	s.logger.DebugContext(ctx, "email",
		"to", message.To, "subject", message.Subject, "text", message.Text, "html", message.HTML)
	return nil
}
