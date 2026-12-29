package hosting_test

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"

	"github.com/cairn-go/cairn/hosting"
	"github.com/cairn-go/cairn/module"
	"github.com/cairn-go/cairn/module/testdata/modules/books"
	"github.com/cairn-go/cairn/testkit"
)

// secret is in every setting that holds one: no error may quote it.
const secret = "s3cr3t"

// demanding uses everything that a host offers, and a setting of its own.
var demanding = hosting.Application{Title: "Demanding", Modules: func(services hosting.Services) ([]module.Module, error) {
	if _, err := services.Settings.Require("PAYMENT_KEY"); err != nil {
		return nil, err
	}
	if _, err := services.Blobs("pictures"); err != nil {
		return nil, err
	}
	_, err := services.Emails()
	return nil, err
}}

// settings are complete for an application that asks for nothing.
func settings(t *testing.T, database string) map[string]string {
	t.Helper()
	return map[string]string{
		"DATABASE_URL": database, "PUBLIC_URL": "http://localhost:8080", "OIDC_ISSUER": "http://localhost:8081",
		"OIDC_CLIENT_FILE": clientFile(t, `{"clientId": "host", "clientSecret": "`+secret+`"}`),
	}
}

// demandingSettings are complete for the application demanding.
func demandingSettings(t *testing.T) map[string]string {
	t.Helper()
	environment := settings(t, noDatabase)
	maps.Copy(environment, map[string]string{
		"PAYMENT_KEY": secret,
		"S3_ENDPOINT": "http://localhost:3900", "S3_REGION": "garage", "S3_BUCKET": "demanding",
		"S3_ACCESS_KEY_ID": "a key", "S3_SECRET_ACCESS_KEY": secret,
		"SMTP_ADDRESS": "localhost:1025", "EMAIL_FROM": "noreply@example.com",
		"SMTP_USERNAME": "noreply@example.com", "SMTP_PASSWORD": secret,
	})
	return environment
}

func clientFile(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "client.json")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatalf("write the client file: %v", err)
	}
	return path
}

func run(ctx context.Context, app hosting.Application, environment map[string]string, args ...string) error {
	return hosting.Run(ctx, app, args, func(name string) string { return environment[name] })
}

func TestACommandSaysWhichSettingIsWrongWithoutQuotingASecret(t *testing.T) {
	t.Parallel()
	const unset = "" // as good as absent
	for name, test := range map[string]struct {
		setting, value string
		want           []string
	}{
		"no database":              {"DATABASE_URL", unset, []string{"DATABASE_URL is not set"}},
		"not a database":           {"DATABASE_URL", "postgres://user:" + secret + "/x@localhost/db", []string{"DATABASE_URL"}},
		"a database in words":      {"DATABASE_URL", "host=localhost password = " + secret + " port=x", []string{"DATABASE_URL"}},
		"not a boolean":            {"MIGRATE_AT_STARTUP", "perhaps", []string{"MIGRATE_AT_STARTUP", "true"}},
		"not a port":               {"PORT", "http", []string{"PORT"}},
		"no such port":             {"PORT", "65536", []string{"PORT"}},
		"no public URL":            {"PUBLIC_URL", unset, []string{"PUBLIC_URL is not set"}},
		"public URL no scheme":     {"PUBLIC_URL", "app.example.com", []string{"PUBLIC_URL"}},
		"public URL with a path":   {"PUBLIC_URL", "https://app.example.com/", []string{"PUBLIC_URL"}},
		"no identity provider":     {"OIDC_ISSUER", unset, []string{"OIDC_ISSUER is not set"}},
		"identity provider no URL": {"OIDC_ISSUER", "id.example.com", []string{"OIDC_ISSUER"}},
		"no client file":           {"OIDC_CLIENT_FILE", unset, []string{"OIDC_CLIENT_FILE is not set"}},
		"missing client file":      {"OIDC_CLIENT_FILE", filepath.Join(t.TempDir(), "none"), []string{"OIDC_CLIENT_FILE", "no such file"}},
		"client, not its file":     {"OIDC_CLIENT_FILE", `{"clientSecret": "` + secret + `"}`, []string{"OIDC_CLIENT_FILE", "no such file"}},
		"client without id":        {"OIDC_CLIENT_FILE", clientFile(t, `{"clientSecret": "`+secret+`"}`), []string{"OIDC_CLIENT_FILE", "clientId"}},
		"client not in JSON":       {"OIDC_CLIENT_FILE", clientFile(t, secret), []string{"OIDC_CLIENT_FILE", "JSON"}},
		"administrator no email":   {"FIRST_ADMIN_EMAIL", secret, []string{"FIRST_ADMIN_EMAIL"}},
		"administrator too long":   {"FIRST_ADMIN_EMAIL", secret + strings.Repeat("a", 256) + "@example.com", []string{"FIRST_ADMIN_EMAIL"}},

		"no setting of its own": {"PAYMENT_KEY", unset, []string{"PAYMENT_KEY is not set"}},

		"no file storage":     {"S3_ENDPOINT", unset, []string{"S3_ENDPOINT is not set"}},
		"storage no URL":      {"S3_ENDPOINT", "localhost", []string{"S3_ENDPOINT"}},
		"no storage region":   {"S3_REGION", unset, []string{"S3_REGION is not set"}},
		"no bucket":           {"S3_BUCKET", unset, []string{"S3_BUCKET is not set"}},
		"no storage key":      {"S3_ACCESS_KEY_ID", unset, []string{"S3_ACCESS_KEY_ID is not set"}},
		"no storage secret":   {"S3_SECRET_ACCESS_KEY", unset, []string{"S3_SECRET_ACCESS_KEY is not set"}},
		"no email server":     {"SMTP_ADDRESS", unset, []string{"SMTP_ADDRESS is not set"}},
		"email server a URL":  {"SMTP_ADDRESS", "smtp://user:" + secret + "@localhost:25", []string{"SMTP_ADDRESS"}},
		"email server, port":  {"SMTP_ADDRESS", "localhost:smtp", []string{"SMTP_ADDRESS"}},
		"no email sender":     {"EMAIL_FROM", unset, []string{"EMAIL_FROM is not set"}},
		"sender, no email":    {"EMAIL_FROM", "Demanding", []string{"EMAIL_FROM"}},
		"sender with a name":  {"EMAIL_FROM", "Shop <shop@example.com>", []string{"EMAIL_FROM"}},
		"email user alone":    {"SMTP_PASSWORD", unset, []string{"SMTP_USERNAME is set without SMTP_PASSWORD"}},
		"email password only": {"SMTP_USERNAME", unset, []string{"SMTP_PASSWORD is set without SMTP_USERNAME"}},
		"email encryption":    {"SMTP_SECURITY", "ssl", []string{"SMTP_SECURITY", "starttls-when-available", "tls"}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			environment := demandingSettings(t)
			environment[test.setting] = test.value
			err := run(t.Context(), demanding, environment)
			if err == nil {
				t.Fatal("the host started")
			}
			for _, want := range test.want {
				if !strings.Contains(err.Error(), want) {
					t.Errorf("the error is %q, want %q in it", err, want)
				}
			}
			if strings.Contains(err.Error(), secret) {
				t.Errorf("the error quotes a secret: %v", err)
			}
		})
	}
}

// Migrating is the first thing that needs the database: whoever gets there has every setting.
func TestACommandStartsWithItsSettings(t *testing.T) {
	t.Parallel()
	const migrating = "begin the migrations"
	for name, test := range map[string]struct {
		app         hosting.Application
		environment map[string]string
	}{
		"an application that uses neither files nor emails": {hosting.Application{Title: "Plain"}, settings(t, noDatabase)},
		"one that uses both": {demanding, demandingSettings(t)},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			test.environment["MIGRATE_AT_STARTUP"], test.environment["PORT"] = "true", "0"
			err := run(t.Context(), test.app, test.environment)
			if err == nil || !strings.Contains(err.Error(), migrating) {
				t.Errorf("the command returned %v, want an error of the database", err)
			}
		})
	}
}

func TestAnUnknownArgumentIsRefused(t *testing.T) {
	t.Parallel()
	for _, args := range [][]string{{"migrat"}, {"migrate", "now"}} {
		if err := run(t.Context(), hosting.Application{Title: "Test"}, nil, args...); err == nil || !strings.Contains(err.Error(), "unknown arguments") {
			t.Errorf("with %q, the command returned %v", args, err)
		}
	}
}

func TestMigratingNeedsOnlyTheDatabase(t *testing.T) {
	t.Parallel()
	url := postgres.NewDatabase(t)
	if err := run(t.Context(), demanding, map[string]string{"DATABASE_URL": url}, "migrate"); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	if got, want := column(t, testkit.Open(t, url), "SELECT name FROM identity_roles"), []string{"admin"}; !cmp.Equal(got, want) {
		t.Errorf("the roles are %q, want %q", got, want)
	}
}

func TestACommandServesUntilItIsStopped(t *testing.T) {
	t.Parallel()
	listener := listen(t) // for a port that is free
	_, port, err := net.SplitHostPort(listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	if err := listener.Close(); err != nil {
		t.Fatal(err)
	}
	environment := settings(t, postgres.NewDatabase(t))
	environment["PORT"], environment["COMMIT"] = port, "abc123"
	ctx, stop := context.WithCancel(t.Context())
	served := make(chan error, 1)
	go func() { served <- run(ctx, library, environment) }()

	var body string
	for deadline := time.Now().Add(10 * time.Second); time.Now().Before(deadline); time.Sleep(10 * time.Millisecond) {
		if _, body, err = get(t.Context(), "http://localhost:"+port+"/health"); err == nil {
			break
		}
	}
	if want := `{"status":"healthy","commit":"abc123"}`; err != nil || body != want {
		t.Errorf("the health check answered %q, %v, want %q", body, err, want)
	}
	stop()
	wantStopped(t, served)
}

// The documents are written on the machine of a developer, where nothing runs and nothing
// is set.
func TestWritingTheDocumentsNeedsNoService(t *testing.T) {
	t.Parallel()
	app := hosting.Application{Title: "Library", Modules: func(services hosting.Services) ([]module.Module, error) {
		if _, err := demanding.Modules(services); err != nil {
			return nil, err
		}
		catalogue, err := books.New(books.Config{FirstTitles: []string{"Emma"}})
		return []module.Module{catalogue}, err
	}}
	for name, path := range map[string]string{"books": "/books/titles", "identity": "/identity/users"} {
		folder := filepath.Join(t.TempDir(), name, "ui")
		if err := os.MkdirAll(folder, 0o750); err != nil {
			t.Fatal(err)
		}
		if err := hosting.WriteDocuments(app, folder); err != nil {
			t.Fatalf("WriteDocuments: %v", err)
		}
		content, err := os.ReadFile(filepath.Join(folder, "openapi.json")) //nolint:gosec // a folder of the test
		if err != nil {
			t.Fatal(err)
		}
		var document struct{ Paths map[string]any }
		if err := json.Unmarshal(content, &document); err != nil {
			t.Fatal(err)
		}
		if _, found := document.Paths[path]; !found {
			t.Errorf("the document of %s does not have %s: %v", name, path, document.Paths)
		}
	}
	if err := hosting.WriteDocuments(app, "modules/none/ui"); err == nil {
		t.Error("a document was written for a module that the application does not have")
	}
}

func ExampleRun() {
	app := hosting.Application{Title: "Shop"}
	err := hosting.Run(context.Background(), app, nil, func(string) string { return "" })
	fmt.Println(err)
	// Output: DATABASE_URL is not set
}
