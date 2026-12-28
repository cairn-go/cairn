package hosting_test

import (
	"bufio"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"net"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/cairn-go/cairn/blobstoring"
	"github.com/cairn-go/cairn/blobstoring/filesystem"
	"github.com/cairn-go/cairn/emailing"
	"github.com/cairn-go/cairn/hosting"
)

// servicesOf returns the services that a host with this configuration gives.
func servicesOf(t *testing.T, config hosting.Config) hosting.Services {
	t.Helper()
	var services hosting.Services
	config.DatabaseURL = noDatabase
	newHost(t, capture(application(), &services), config)
	return services
}

type mailbox struct{ messages []emailing.Message }

func (m *mailbox) Send(_ context.Context, message emailing.Message) error {
	m.messages = append(m.messages, message)
	return nil
}

func TestATestGivesItsOwnFilesAndEmails(t *testing.T) {
	t.Parallel()
	folder := t.TempDir()
	emails := new(mailbox)
	services := servicesOf(t, hosting.Config{
		SignIn: signInAt("https://app.example.com"), Emails: emails,
		Blobs: func(container string) (blobstoring.Container, error) {
			return filesystem.NewContainer(filesystem.Config{BasePath: folder}, container)
		},
	})

	pictures, err := services.Blobs("pictures")
	if err != nil {
		t.Fatalf("Blobs: %v", err)
	}
	if err := pictures.Save(t.Context(), "cat", []byte("a cat")); err != nil {
		t.Errorf("Save: %v", err)
	}
	if content, err := pictures.Get(t.Context(), "cat"); err != nil || string(content) != "a cat" {
		t.Errorf("Get returned %q, %v", content, err)
	}
	sender, err := services.Emails()
	if err != nil {
		t.Fatalf("Emails: %v", err)
	}
	message := emailing.Message{To: "bob@example.com", Subject: "Welcome", Text: services.PublicURL + "/welcome"}
	if err := sender.Send(t.Context(), message); err != nil {
		t.Errorf("Send: %v", err)
	}
	if len(emails.messages) != 1 || emails.messages[0].Text != "https://app.example.com/welcome" {
		t.Errorf("the emails are %+v, want one with a link to the public address", emails.messages)
	}
}

func TestWithoutSettingsTheFilesAndTheEmailsFailWhenUsed(t *testing.T) {
	t.Parallel()
	services := servicesOf(t, hosting.Config{})
	pictures, err := services.Blobs("pictures")
	if err != nil {
		t.Fatalf("Blobs: %v", err)
	}
	if _, err := pictures.Get(t.Context(), "cat"); err == nil || errors.Is(err, blobstoring.ErrNotFound) {
		t.Errorf("Get returned %v, want an error about the settings", err)
	}
	if _, err := pictures.Exists(t.Context(), "cat"); err == nil || pictures.Save(t.Context(), "cat", nil) == nil || pictures.Delete(t.Context(), "cat") == nil {
		t.Error("a store without settings pretends to work")
	}
	sender, err := services.Emails()
	if err != nil {
		t.Fatalf("Emails: %v", err)
	}
	if err := sender.Send(t.Context(), emailing.Message{To: "bob@example.com", Subject: "Welcome", Text: "Hi"}); err == nil {
		t.Error("an email was sent without settings")
	}
}

// The user, the password, the challenge and its answer are the example of RFC 2195.
const (
	mailUser      = "tim"
	mailPassword  = "tanstaaftanstaaf" //nolint:gosec // the example of a public document
	mailChallenge = "<1896.697170952@postoffice.reston.mci.net>"
	mailAnswer    = "tim b913a602c7eda7a495b4e6e7334d3890"
)

func TestEmailsLeaveAsTheSettingsSay(t *testing.T) {
	t.Parallel()
	for name, test := range map[string]struct {
		username, password, security string

		wantSent, wantSignedIn, wantTLSFirst bool
	}{
		"none":                                {wantSent: true},
		"a user":                              {username: mailUser, password: mailPassword, wantSent: true, wantSignedIn: true},
		"encryption when available":           {security: "starttls-when-available", wantSent: true},
		"encryption the server does not have": {security: "starttls"},
		"encryption from the start":           {security: "tls", wantTLSFirst: true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			address, heard := startMailServer(t)
			environment := map[string]string{
				"SMTP_ADDRESS": address, "EMAIL_FROM": "noreply@example.com",
				"SMTP_USERNAME": test.username, "SMTP_PASSWORD": test.password, "SMTP_SECURITY": test.security,
			}
			services := servicesOf(t, hosting.Config{Settings: hosting.NewSettings(func(name string) string { return environment[name] })})
			sender, err := services.Emails()
			if err != nil {
				t.Fatalf("Emails: %v", err)
			}

			err = sender.Send(t.Context(), emailing.Message{To: "ada@example.com", Subject: "Hello", Text: "Hi"})

			if sent := err == nil; sent != test.wantSent {
				t.Errorf("Send returned %v, want the email sent: %t", err, test.wantSent)
			}
			lines := <-heard
			if from := `From: "Test" <noreply@example.com>`; test.wantSent && !slices.Contains(lines, from) {
				t.Errorf("the email does not have the line %s: %q", from, lines)
			}
			answer := base64.StdEncoding.EncodeToString([]byte(mailAnswer))
			if signedIn := slices.Contains(lines, answer); signedIn != test.wantSignedIn {
				t.Errorf("the host signed in: %t, want %t", signedIn, test.wantSignedIn)
			}
			// A TLS connection starts with a handshake record, of type 22.
			if tlsFirst := len(lines) > 0 && strings.HasPrefix(lines[0], "\x16"); tlsFirst != test.wantTLSFirst {
				t.Errorf("the host encrypted from the start: %t, want %t", tlsFirst, test.wantTLSFirst)
			}
		})
	}
}

// startMailServer starts an SMTP server without encryption, for one connection. It
// returns its address, and the lines that it received once the connection has ended.
func startMailServer(t *testing.T) (address string, heard <-chan []string) {
	t.Helper()
	listener, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	t.Cleanup(func() { _ = listener.Close() })

	received := make(chan []string, 1)
	go func() {
		var lines []string
		defer func() { received <- lines }()
		connection, err := listener.Accept()
		if err != nil {
			return
		}
		defer func() { _ = connection.Close() }()
		_ = connection.SetDeadline(time.Now().Add(10 * time.Second))
		answer := func(line string) { _, _ = fmt.Fprintf(connection, "%s\r\n", line) }

		answer("220 ready")
		inEmail := false
		for scanner := bufio.NewScanner(connection); scanner.Scan(); {
			line := scanner.Text()
			lines = append(lines, line)
			verb, _, _ := strings.Cut(line, " ")
			switch {
			case strings.HasPrefix(line, "\x16"):
				return
			case inEmail:
				if line == "." {
					inEmail = false
					answer("250 accepted")
				}
			case verb == "EHLO":
				answer("250-hello")
				answer("250 AUTH CRAM-MD5")
			case verb == "AUTH":
				answer("334 " + base64.StdEncoding.EncodeToString([]byte(mailChallenge)))
			case line == base64.StdEncoding.EncodeToString([]byte(mailAnswer)):
				answer("235 signed in")
			case verb == "DATA":
				inEmail = true
				answer("354 go ahead")
			case verb == "QUIT":
				answer("221 bye")
				return
			default:
				answer("250 OK")
			}
		}
	}()
	return listener.Addr().String(), received
}
