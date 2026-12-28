// Package smtp is the emailing provider that sends emails through an SMTP
// server.
package smtp

import (
	"context"
	"errors"
	"fmt"
	"net/mail"

	gomail "github.com/wneessen/go-mail"

	"github.com/cairn-go/cairn/emailing"
)

// Security says how the connection to the server is encrypted.
type Security int

const (
	// StartTLSWhenAvailable encrypts the connection if the server offers it,
	// and sends emails in clear otherwise, as to a local development server.
	StartTLSWhenAvailable Security = iota
	// StartTLS sends nothing if the server does not offer encryption.
	StartTLS
	// ImplicitTLS encrypts the connection from the start, usually on port 465.
	ImplicitTLS
)

// Config is the server and the sender of every email.
type Config struct {
	Host string
	Port int
	// Username and Password are both empty for a server without authentication.
	Username string
	Password string
	Security Security
	// FromAddress and FromName, which may be empty, are those of the sender.
	FromAddress string
	FromName    string
}

// A Sender sends each email on a connection of its own. It can be used by
// several goroutines.
type Sender struct {
	client *gomail.Client
	from   *mail.Address
}

// NewSender returns a sender for the server of config, or an error if config is
// incomplete. It does not connect to the server.
func NewSender(config Config) (*Sender, error) {
	from, err := mail.ParseAddress(config.FromAddress)
	if err != nil {
		return nil, fmt.Errorf("the sender of the emails is not a valid address: %w", err)
	}
	if from.Address != config.FromAddress {
		return nil, errors.New("the address of the sender holds more than an address: its name goes in FromName")
	}
	from.Name = config.FromName

	security, err := config.Security.option()
	if err != nil {
		return nil, err
	}
	options := []gomail.Option{gomail.WithPort(config.Port), security}
	if (config.Username == "") != (config.Password == "") {
		return nil, errors.New("the SMTP server needs both a username and a password, or neither")
	}
	if config.Username != "" {
		// The best mechanism the server offers, none that shows the password
		// on a connection in clear.
		options = append(options,
			gomail.WithSMTPAuth(gomail.SMTPAuthAutoDiscover),
			gomail.WithUsername(config.Username),
			gomail.WithPassword(config.Password),
		)
	}

	client, err := gomail.NewClient(config.Host, options...)
	if err != nil {
		return nil, fmt.Errorf("configure the SMTP client: %w", err)
	}
	return &Sender{client: client, from: from}, nil
}

// Send sends an email. It returns nil once the server has accepted it. ctx
// interrupts only the connection: after that, a server that stops answering
// holds Send up to 15 seconds at each stage (session, email, end).
func (s *Sender) Send(ctx context.Context, message emailing.Message) error {
	if err := message.Validate(); err != nil {
		return err
	}

	mime := gomail.NewMsg(gomail.WithNoDefaultUserAgent())
	mime.FromMailAddress(s.from)
	if err := mime.To(message.To); err != nil {
		return fmt.Errorf("set the recipient of the email: %w", err)
	}
	mime.Subject(message.Subject)
	switch {
	case message.HTML == "":
		mime.SetBodyString(gomail.TypeTextPlain, message.Text)
	case message.Text == "":
		mime.SetBodyString(gomail.TypeTextHTML, message.HTML)
	default:
		// A mail program shows the last alternative it supports.
		mime.SetBodyString(gomail.TypeTextPlain, message.Text)
		mime.AddAlternativeString(gomail.TypeTextHTML, message.HTML)
	}

	// Once the server has accepted the email, a failure to end the connection
	// changes nothing: reporting it could make the caller send the email twice.
	if err := s.client.DialAndSendWithContext(ctx, mime); err != nil && !mime.IsDelivered() {
		return fmt.Errorf("send the email: %w", err)
	}
	return nil
}

// option refuses a value it does not know, rather than sending in clear.
func (s Security) option() (gomail.Option, error) {
	switch s {
	case StartTLSWhenAvailable:
		return gomail.WithTLSPolicy(gomail.TLSOpportunistic), nil
	case StartTLS:
		return gomail.WithTLSPolicy(gomail.TLSMandatory), nil
	case ImplicitTLS:
		return gomail.WithSSL(), nil
	default:
		return nil, fmt.Errorf("unknown security of the SMTP connection: %d", s)
	}
}
