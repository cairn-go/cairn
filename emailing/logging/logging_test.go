package logging_test

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/cairn-go/cairn/emailing"
	"github.com/cairn-go/cairn/emailing/logging"
)

var invitation = emailing.Message{
	To:      "Bob <bob@example.test>",
	Subject: "You're invited",
	Text:    "Join: https://example.test/join?token=secret",
	HTML:    `<a href="https://example.test/join?token=secret">Join</a>`,
}

func TestSendRecordsTheEmail(t *testing.T) {
	var output bytes.Buffer
	var sender emailing.Sender = logging.NewSender(newLogger(&output, slog.LevelDebug))

	if err := sender.Send(t.Context(), invitation); err != nil {
		t.Fatalf("Send: %v", err)
	}

	records := decode(t, &output)
	if len(records) != 2 {
		t.Fatalf("Send logged %d records, want a warning and the email: %v", len(records), records)
	}
	if level := records[0]["level"]; level != "WARN" {
		t.Errorf("the first record is at the level %v, want WARN", level)
	}
	want := map[string]any{
		"level": "DEBUG", "msg": "email",
		"to": invitation.To, "subject": invitation.Subject, "text": invitation.Text, "html": invitation.HTML,
	}
	if diff := cmp.Diff(want, records[1]); diff != "" {
		t.Errorf("record of the email (-want +got):\n%s", diff)
	}
}

func TestSendKeepsTheContentOutOfNormalLogs(t *testing.T) {
	var output bytes.Buffer
	sender := logging.NewSender(newLogger(&output, slog.LevelInfo))

	if err := sender.Send(t.Context(), invitation); err != nil {
		t.Fatalf("Send: %v", err)
	}

	if logged := output.String(); !strings.Contains(logged, "WARN") || strings.Contains(logged, "secret") {
		t.Errorf("logged %s, want a warning without the content of the email", logged)
	}
}

func TestSendRefusesAnInvalidEmail(t *testing.T) {
	var output bytes.Buffer
	sender := logging.NewSender(newLogger(&output, slog.LevelDebug))

	if err := sender.Send(t.Context(), emailing.Message{To: "bob", Subject: "Hello"}); err == nil {
		t.Error("Send succeeded, want an error")
	}
	if output.Len() > 0 {
		t.Errorf("logged %s, want nothing", output.String())
	}
}

// newLogger returns a logger of JSON lines without their time.
func newLogger(output *bytes.Buffer, level slog.Level) *slog.Logger {
	return slog.New(slog.NewJSONHandler(output, &slog.HandlerOptions{
		Level: level,
		ReplaceAttr: func(_ []string, attr slog.Attr) slog.Attr {
			if attr.Key == slog.TimeKey {
				return slog.Attr{}
			}
			return attr
		},
	}))
}

func decode(t *testing.T, output *bytes.Buffer) []map[string]any {
	t.Helper()
	var records []map[string]any
	for decoder := json.NewDecoder(output); decoder.More(); {
		var record map[string]any
		if err := decoder.Decode(&record); err != nil {
			t.Fatalf("decode the logs: %v", err)
		}
		records = append(records, record)
	}
	return records
}
