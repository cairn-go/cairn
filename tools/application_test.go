// Package tools_test runs Cairn's Go tools as an application does: from another Go
// module, with its modules, its host and its tools at its root.
package tools_test

import (
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"golang.org/x/mod/modfile"
)

const (
	cairn    = "github.com/cairn-go/cairn"
	shop     = "example.test/shop"
	orders   = "modules/orders"
	schema   = orders + "/internal/ent/schema/schema.go"
	migrated = orders + "/internal/ent/migrations"
)

func TestAnApplicationGeneratesTheEntCodeOfItsModules(t *testing.T) {
	t.Parallel()
	app := newApplication(t)

	// Nothing is generated yet.
	app.refuses(t, []string{orders + "/internal/ent/gen", migrated}, []string{"tool", "entgen", "-check", "modules/*"})
	if app.exists(migrated) {
		t.Error("the check wrote the migrations")
	}
	app.accepts(t, "tool", "entgen", "-name", "init", "modules/*")
	app.accepts(t, "tool", "entgen", "-check", "modules/*")
	app.accepts(t, "vet", "./...")
	for _, module := range []string{"modules/greetings", "modules/drafts"} {
		if app.exists(module+"/internal/ent/gen") || app.exists(module+"/internal/ent/migrations") {
			t.Errorf("%s has no table, and got generated files", module)
		}
	}

	// The schema changes, and the generated files do not follow.
	app.replace(t, schema, "MaxRuneLen(shared.MaxReferenceLength)", "MaxRuneLen(shared.MaxReferenceLength).Unique().StorageKey(\"ref\")")
	app.refuses(t, []string{orders + "/internal/ent/gen", migrated}, []string{"tool", "entgen", "-check", "modules/*"})
}

func TestAnApplicationOfModulesWithoutTables(t *testing.T) {
	t.Parallel()
	app := newApplication(t)
	// No database is needed for them, so none is looked for.
	app.environment = append(app.environment, "DOCKER_HOST=tcp://127.0.0.1:1")
	app.accepts(t, "tool", "entgen", "modules/greetings")
	app.accepts(t, "tool", "entgen", "-check", "modules/greetings")
}

func TestAPlaceWithoutModulesIsRefused(t *testing.T) {
	t.Parallel()
	app := newApplication(t)
	app.refuses(t, []string{"module/*"}, []string{"tool", "entgen", "-check", "modules/*", "module/*"})
	app.refuses(t, []string{"where the modules are"}, []string{"tool", "entgen", "-check"})
}

func TestAnApplicationChecksItsDependencies(t *testing.T) {
	t.Parallel()
	app := newApplication(t)
	depcheck := []string{"tool", "depcheck", "-framework", cairn, "-modules", "modules", "-host", "host", "-tools", "tools"}
	app.accepts(t, "tool", "entgen", "modules/*")
	app.accepts(t, depcheck...)

	app.write(t, orders+"/internal/domain/clock.go", "package domain\n\nimport _ \""+cairn+"/entcore\"\n")
	app.refuses(t, []string{orders + "/internal/domain imports " + cairn + "/entcore"}, depcheck)
}

func TestAnApplicationWritesTheDocumentsOfItsModules(t *testing.T) {
	t.Parallel()
	app := newApplication(t)
	app.accepts(t, "tool", "entgen", "modules/*")
	app.write(t, "modules/greetings/ui/package.json", "{}")

	app.accepts(t, "run", "./host/cmd/openapi", "modules/greetings/ui")
	document, err := app.files.ReadFile("modules/greetings/ui/openapi.json")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(document), "\"/greetings\"") {
		t.Errorf("the document does not have the route of the module: %s", document)
	}
}

func TestAnApplicationIsToldWhatItsRegistrationLacks(t *testing.T) {
	t.Parallel()
	app := newApplication(t)
	app.environment = append(app.environment, "ZITADEL_URL=http://127.0.0.1:1", "ZITADEL_PROJECT_ID=shop", "ZITADEL_APPLICATION_ID=")
	app.refuses(t, []string{"ZITADEL_SYSTEM_USER_KEY", "ZITADEL_APPLICATION_ID", "ZITADEL_APPLICATION_NAME", "OIDC_CLIENT_FILE"}, []string{"tool", "zitadelapp"})
}

// An application is a copy of the sample one, in a folder of its own.
type application struct {
	files       *os.Root
	environment []string
}

// newApplication copies the shop, and gives it a go.mod: its dependencies are those
// of Cairn, at the same versions, and Cairn is the one of this repository.
func newApplication(t *testing.T) *application {
	t.Helper()
	readCairn(t)
	dir := t.TempDir()
	if err := os.CopyFS(dir, os.DirFS("testdata/shop")); err != nil {
		t.Fatal(err)
	}
	files, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := files.Close(); err != nil {
			t.Error(err)
		}
	})
	app := &application{files: files, environment: append(os.Environ(), "GOWORK=off")}

	out, err := exec.CommandContext(t.Context(), "go", "env", "GOMOD").Output()
	if err != nil {
		t.Fatal(err)
	}
	path := strings.TrimSpace(string(out))
	repository := os.DirFS(filepath.Dir(path))
	content, err := fs.ReadFile(repository, "go.mod")
	if err != nil {
		t.Fatal(err)
	}
	mod, err := modfile.Parse(path, content, nil)
	if err != nil {
		t.Fatal(err)
	}
	root := mod.Module.Mod.Path
	const version = "v0.0.0"
	add := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	add(mod.AddModuleStmt(shop))
	add(mod.AddRequire(root, version))
	add(mod.AddReplace(root, version, filepath.Dir(path), ""))
	add(mod.AddTool(cairn + "/tools/entgen"))
	add(mod.AddTool(cairn + "/tools/depcheck"))
	add(mod.AddTool(cairn + "/tools/zitadelapp"))
	formatted, err := mod.Format()
	add(err)
	app.write(t, "go.mod", string(formatted))

	sum, err := fs.ReadFile(repository, "go.sum")
	add(err)
	app.write(t, "go.sum", string(sum))
	return app
}

// readCairn makes Go run these tests again when Cairn changes: it only remembers the
// files that a test opens itself, not those of the commands that the test starts.
func readCairn(t *testing.T) {
	t.Helper()
	err := filepath.WalkDir("..", func(_ string, entry fs.DirEntry, err error) error {
		if err == nil && entry.Name() == "node_modules" {
			return filepath.SkipDir
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
}

// accepts runs a go command that must succeed.
func (a *application) accepts(t *testing.T, args ...string) {
	t.Helper()
	if out, err := a.run(t, args); err != nil {
		t.Fatalf("go %s: %v\n%s", strings.Join(args, " "), err, out)
	}
}

// refuses runs a go command that must fail and name each of these.
func (a *application) refuses(t *testing.T, names, args []string) {
	t.Helper()
	out, err := a.run(t, args)
	if err == nil {
		t.Errorf("go %s succeeded:\n%s", strings.Join(args, " "), out)
	}
	for _, name := range names {
		if !strings.Contains(out, name) {
			t.Errorf("go %s does not name %s:\n%s", strings.Join(args, " "), name, out)
		}
	}
}

func (a *application) run(t *testing.T, args []string) (string, error) {
	t.Helper()
	command := exec.CommandContext(t.Context(), "go", args...) //nolint:gosec // the arguments are those of the tests
	command.Dir = a.files.Name()
	command.Env = slices.Clone(a.environment)
	out, err := command.CombinedOutput()
	return string(out), err
}

func (a *application) exists(path string) bool {
	_, err := a.files.Stat(path)
	return err == nil
}

func (a *application) write(t *testing.T, path, content string) {
	t.Helper()
	if err := a.files.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := a.files.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func (a *application) replace(t *testing.T, path, old, next string) {
	t.Helper()
	content, err := a.files.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(content), old) {
		t.Fatalf("%s does not contain %s", path, old)
	}
	a.write(t, path, strings.Replace(string(content), old, next, 1))
}
