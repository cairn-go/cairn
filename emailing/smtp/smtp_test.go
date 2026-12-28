package smtp_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"mime/quotedprintable"
	"net"
	"net/mail"
	"net/textproto"
	"strings"
	"sync"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/cairn-go/cairn/emailing"
	"github.com/cairn-go/cairn/emailing/smtp"
)

func TestSendDeliversTheEmail(t *testing.T) {
	server := startMailpit(t, nil)
	var sender emailing.Sender = newSender(t, server.config())

	t.Run("with its sender, recipient, subject and both bodies", func(t *testing.T) {
		send(t, sender, emailing.Message{
			To:      "Zoé <zoe@example.test>",
			Subject: "Zoé, you're invited to Café & Co",
			Text:    "Join us at the café.",
			HTML:    "<p>Join us at the <b>café</b>.</p>",
		})

		got := server.receivedBy(t, "zoe@example.test")
		want := received{
			From:    address{Name: "Société Test", Address: "noreply@example.test"},
			To:      []address{{Name: "Zoé", Address: "zoe@example.test"}},
			Subject: "Zoé, you're invited to Café & Co",
			Text:    "Join us at the café.",
			HTML:    "<p>Join us at the <b>café</b>.</p>",
		}
		if diff := cmp.Diff(want, got.received); diff != "" {
			t.Errorf("received (-want +got):\n%s", diff)
		}
		if got.messageID == "" {
			t.Error("the email has no Message-ID")
		}

		// A mail program shows the last alternative it supports: HTML comes last.
		contentType, parts := parts(t, got.raw)
		if contentType != "multipart/alternative" {
			t.Errorf("the email is a %s, want multipart/alternative", contentType)
		}
		wantParts := []part{
			{ContentType: "text/plain; charset=UTF-8", Content: "Join us at the café."},
			{ContentType: "text/html; charset=UTF-8", Content: "<p>Join us at the <b>café</b>.</p>"},
		}
		if diff := cmp.Diff(wantParts, parts); diff != "" {
			t.Errorf("parts (-want +got):\n%s", diff)
		}
	})

	t.Run("with only the part it has", func(t *testing.T) {
		send(t, sender, emailing.Message{To: "text@example.test", Subject: "Text", Text: "Hello"})
		send(t, sender, emailing.Message{To: "html@example.test", Subject: "HTML", HTML: "<p>Hello</p>"})

		for to, want := range map[string]string{"text@example.test": "text/plain", "html@example.test": "text/html"} {
			if contentType, _ := parts(t, server.receivedBy(t, to).raw); contentType != want {
				t.Errorf("the email to %s is a %s, want %s", to, contentType, want)
			}
		}
	})

	t.Run("from several goroutines", func(t *testing.T) {
		var group sync.WaitGroup
		for i := range 5 {
			group.Go(func() {
				message := emailing.Message{To: fmt.Sprintf("user%d@example.test", i), Subject: "Hello", Text: "Hi"}
				if err := sender.Send(t.Context(), message); err != nil {
					t.Errorf("Send to %s: %v", message.To, err)
				}
			})
		}
		group.Wait()

		for i := range 5 {
			server.receivedBy(t, fmt.Sprintf("user%d@example.test", i))
		}
	})

	t.Run("but not an invalid one", func(t *testing.T) {
		before := server.count(t)
		for _, message := range []emailing.Message{
			{To: "bob", Subject: "Hello"},
			{To: "bob@example.test", Subject: "Hello\r\nBcc: eve@example.test"},
		} {
			if err := sender.Send(t.Context(), message); err == nil {
				t.Errorf("Send to %q with the subject %q succeeded, want an error", message.To, message.Subject)
			}
		}
		if after := server.count(t); after != before {
			t.Errorf("the server received %d emails, want none", after-before)
		}
	})

	t.Run("but not once the context is done", func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		cancel()
		err := sender.Send(ctx, emailing.Message{To: "late@example.test", Subject: "Hello", Text: "Hi"})
		if !errors.Is(err, context.Canceled) {
			t.Errorf("Send: %v, want %v", err, context.Canceled)
		}
	})

	t.Run("but not in clear when encryption is required", func(t *testing.T) {
		before := server.count(t)
		for _, security := range []smtp.Security{smtp.StartTLS, smtp.ImplicitTLS} {
			config := server.config()
			config.Security = security
			message := emailing.Message{To: "bob@example.test", Subject: "Hello", Text: "Hi"}
			if err := newSender(t, config).Send(t.Context(), message); err == nil {
				t.Errorf("Send with the security %d succeeded, want an error", security)
			}
		}
		if after := server.count(t); after != before {
			t.Errorf("the server received %d emails, want none", after-before)
		}
	})
}

func TestSendEncryptsAndAuthenticates(t *testing.T) {
	server := startMailpit(t, withCertificate(map[string]string{
		"MP_SMTP_REQUIRE_STARTTLS": "true",
		"MP_SMTP_AUTH":             "platform:correct",
	}))

	for name, security := range map[string]smtp.Security{
		"when available": smtp.StartTLSWhenAvailable,
		"always":         smtp.StartTLS,
	} {
		t.Run(name, func(t *testing.T) {
			config := server.config()
			config.Security = security
			config.Username, config.Password = "platform", "correct"
			to := fmt.Sprintf("bob%d@example.test", security)

			send(t, newSender(t, config), emailing.Message{To: to, Subject: "Hello", Text: "Hi"})

			server.receivedBy(t, to)
		})
	}

	t.Run("with a wrong password", func(t *testing.T) {
		config := server.config()
		config.Username, config.Password = "platform", "a-mistaken-secret"
		message := emailing.Message{To: "eve@example.test", Subject: "Hello", Text: "Hi"}
		err := newSender(t, config).Send(t.Context(), message)
		if err == nil {
			t.Fatal("Send succeeded, want an error")
		}
		if strings.Contains(err.Error(), config.Password) {
			t.Error("the error shows the password")
		}
	})
}

func TestSendAuthenticatesOnAConnectionEncryptedFromTheStart(t *testing.T) {
	server := startMailpit(t, withCertificate(map[string]string{
		"MP_SMTP_REQUIRE_TLS": "true",
		"MP_SMTP_AUTH":        "platform:correct",
	}))
	config := server.config()
	config.Security = smtp.ImplicitTLS
	config.Username, config.Password = "platform", "correct"

	send(t, newSender(t, config), emailing.Message{To: "bob@example.test", Subject: "Hello", Text: "Hi"})

	server.receivedBy(t, "bob@example.test")
}

func TestSendFailsWhenTheServerRefusesTheRecipient(t *testing.T) {
	server := startMailpit(t, map[string]string{"MP_SMTP_ALLOWED_RECIPIENTS": "@example\\.test$"})
	sender := newSender(t, server.config())

	if err := sender.Send(t.Context(), emailing.Message{To: "eve@elsewhere.test", Subject: "Hello"}); err == nil {
		t.Error("Send to a refused recipient succeeded, want an error")
	}
	send(t, sender, emailing.Message{To: "bob@example.test", Subject: "Hello"})

	if count := server.count(t); count != 1 {
		t.Errorf("the server received %d emails, want the accepted one only", count)
	}
}

func TestSendNeverShowsThePasswordOnAConnectionInClear(t *testing.T) {
	server := startMailpit(t, map[string]string{
		"MP_SMTP_AUTH":                "platform:correct",
		"MP_SMTP_AUTH_ALLOW_INSECURE": "true",
	})
	config := server.config()
	config.Username, config.Password = "platform", "correct"

	// The server would accept the password in clear: only the sender refuses.
	err := newSender(t, config).Send(t.Context(), emailing.Message{To: "bob@example.test", Subject: "Hello"})
	if err == nil {
		t.Error("Send succeeded, want an error")
	}
	if count := server.count(t); count != 0 {
		t.Errorf("the server received %d emails, want none", count)
	}
}

func TestSendSucceedsWhenTheServerLeavesAfterAcceptingTheEmail(t *testing.T) {
	config := validConfig()
	config.Host = "127.0.0.1"
	config.Port = startServerThatLeaves(t)

	send(t, newSender(t, config), emailing.Message{To: "bob@example.test", Subject: "Hello", Text: "Hi"})
}

// startServerThatLeaves starts an SMTP server that closes the connection as soon
// as it has accepted an email, and returns its port. Mailpit cannot do that.
func startServerThatLeaves(t *testing.T) int {
	t.Helper()
	listener, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	var served sync.WaitGroup
	t.Cleanup(func() {
		_ = listener.Close()
		served.Wait()
	})

	served.Go(func() {
		connection, err := listener.Accept()
		if err != nil {
			return // the test ended without connecting
		}
		defer func() { _ = connection.Close() }()
		conversation := textproto.NewConn(connection)
		_ = conversation.PrintfLine("220 ready")
		for {
			line, err := conversation.ReadLine()
			if err != nil {
				return
			}
			if line != "DATA" {
				_ = conversation.PrintfLine("250 OK")
				continue
			}
			_ = conversation.PrintfLine("354 go ahead")
			_, _ = conversation.ReadDotBytes()
			_ = conversation.PrintfLine("250 accepted")
			return
		}
	})

	address, ok := listener.Addr().(*net.TCPAddr)
	if !ok {
		t.Fatalf("the server listens on %v, want a TCP address", listener.Addr())
	}
	return address.Port
}

func TestSendFailsWithoutAServer(t *testing.T) {
	config := validConfig()
	config.Port = 1 // nothing listens there

	err := newSender(t, config).Send(t.Context(), emailing.Message{To: "bob@example.test", Subject: "Hello"})
	if err == nil {
		t.Error("Send succeeded, want an error")
	}
}

func TestNewSenderRefusesAnIncompleteConfiguration(t *testing.T) {
	tests := map[string]func(*smtp.Config){
		"no host":                      func(c *smtp.Config) { c.Host = "" },
		"no port":                      func(c *smtp.Config) { c.Port = 0 },
		"a port out of range":          func(c *smtp.Config) { c.Port = 65536 },
		"no sender":                    func(c *smtp.Config) { c.FromAddress = "" },
		"an invalid sender":            func(c *smtp.Config) { c.FromAddress = "noreply" },
		"a name in the sender address": func(c *smtp.Config) { c.FromAddress = "Test <noreply@example.test>" },
		"a username without password":  func(c *smtp.Config) { c.Username = "platform" },
		"a password without username":  func(c *smtp.Config) { c.Password = "secret" },
		"an unknown security":          func(c *smtp.Config) { c.Security = 3 },
	}
	for name, change := range tests {
		t.Run(name, func(t *testing.T) {
			config := validConfig()
			change(&config)
			if _, err := smtp.NewSender(config); err == nil {
				t.Error("NewSender succeeded, want an error")
			}
		})
	}
}

func validConfig() smtp.Config {
	return smtp.Config{Host: "localhost", Port: 25, FromAddress: "noreply@example.test", FromName: "Société Test"}
}

func newSender(t *testing.T, config smtp.Config) *smtp.Sender {
	t.Helper()
	sender, err := smtp.NewSender(config)
	if err != nil {
		t.Fatalf("NewSender: %v", err)
	}
	return sender
}

func send(t *testing.T, sender emailing.Sender, message emailing.Message) {
	t.Helper()
	if err := sender.Send(t.Context(), message); err != nil {
		t.Fatalf("Send: %v", err)
	}
}

type part struct{ ContentType, Content string }

// parts reads the media type of an email and, if it has several, its parts.
func parts(t *testing.T, raw string) (mediaType string, found []part) {
	t.Helper()
	message, err := mail.ReadMessage(strings.NewReader(raw))
	if err != nil {
		t.Fatalf("read the email: %v", err)
	}
	mediaType, params, err := mime.ParseMediaType(message.Header.Get("Content-Type"))
	if err != nil {
		t.Fatalf("read the content type: %v", err)
	}
	if params["boundary"] == "" {
		return mediaType, nil
	}

	for reader := multipart.NewReader(message.Body, params["boundary"]); ; {
		next, err := reader.NextRawPart()
		if errors.Is(err, io.EOF) {
			return mediaType, found
		}
		if err != nil {
			t.Fatalf("read a part: %v", err)
		}
		content, err := io.ReadAll(quotedprintable.NewReader(next))
		if err != nil {
			t.Fatalf("read the content of a part: %v", err)
		}
		found = append(found, part{ContentType: next.Header.Get("Content-Type"), Content: string(content)})
	}
}
