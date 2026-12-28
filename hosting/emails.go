package hosting

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/mail"
	"strconv"

	"github.com/cairn-go/cairn/emailing"
	"github.com/cairn-go/cairn/emailing/smtp"
)

// Emails returns what sends the emails of the application, under its title. An application
// whose modules ask for it has these settings:
//
//   - SMTP_ADDRESS, the host and the port of the mail server, and EMAIL_FROM, the address
//     of the sender, both required to serve;
//   - SMTP_USERNAME and SMTP_PASSWORD, set together, to sign in to the server;
//   - SMTP_SECURITY, how the connection is encrypted: starttls-when-available, the default,
//     starttls, which sends nothing without encryption, or tls, from the start, usually on
//     port 465.
//
// In a host that does not serve, sending an email fails.
func (s Services) Emails() (emailing.Sender, error) {
	if s.emails != nil {
		return s.emails, nil
	}
	if s.Settings.lookup == nil {
		return noEmails{}, nil
	}
	config, err := readEmails(s.Settings)
	if err != nil {
		return nil, err
	}
	config.FromName = s.title
	sender, err := smtp.NewSender(config)
	if err != nil {
		return nil, fmt.Errorf("read the settings of the emails, SMTP_ADDRESS and those after: %w", err)
	}
	return sender, nil
}

func readEmails(settings Settings) (smtp.Config, error) {
	address, err := settings.Require("SMTP_ADDRESS")
	if err != nil {
		return smtp.Config{}, err
	}
	from, err := settings.Require("EMAIL_FROM")
	if err != nil {
		return smtp.Config{}, err
	}
	if parsed, err := mail.ParseAddress(from); err != nil || parsed.Address != from {
		return smtp.Config{}, errors.New("EMAIL_FROM is not an email address alone")
	}
	// Without quoting it: somebody may have given a URL, with a password.
	errAddress := errors.New("SMTP_ADDRESS is not a host and a port, such as mail.example.com:587")
	name, service, err := net.SplitHostPort(address)
	if err != nil || name == "" {
		return smtp.Config{}, errAddress
	}
	port, err := strconv.ParseUint(service, 10, 16)
	if err != nil {
		return smtp.Config{}, errAddress
	}
	username, password := settings.Get("SMTP_USERNAME"), settings.Get("SMTP_PASSWORD")
	if username != "" && password == "" {
		return smtp.Config{}, errors.New("SMTP_USERNAME is set without SMTP_PASSWORD")
	}
	if username == "" && password != "" {
		return smtp.Config{}, errors.New("SMTP_PASSWORD is set without SMTP_USERNAME")
	}
	security, err := readSecurity(settings)
	return smtp.Config{
		Host: name, Port: int(port), Username: username, Password: password, Security: security, FromAddress: from,
	}, err
}

func readSecurity(settings Settings) (smtp.Security, error) {
	switch settings.Get("SMTP_SECURITY") {
	case "", "starttls-when-available":
		return smtp.StartTLSWhenAvailable, nil
	case "starttls":
		return smtp.StartTLS, nil
	case "tls":
		return smtp.ImplicitTLS, nil
	default:
		return 0, errors.New("SMTP_SECURITY is none of starttls-when-available, starttls and tls")
	}
}

var errNoEmails = errors.New("hosting: this host has no settings for the emails")

type noEmails struct{}

func (noEmails) Send(context.Context, emailing.Message) error { return errNoEmails }
