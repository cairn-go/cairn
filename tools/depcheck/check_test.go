package main

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

const (
	fixtureModule = "example.test/fixture"
	ent           = "entgo.io/ent"
	huma          = "github.com/danielgtaylor/huma/v2"
	goCmp         = "github.com/google/go-cmp"
	framework     = "example.test/framework"
)

// The layouts that the rules must hold in.
var (
	// Cairn and an application side by side, in one Go module.
	sideBySide = Layout{
		Framework: "cairn", Modules: []string{"acme/modules"}, Hosts: []string{"acme/host"},
		Tools: []string{"tools"}, TestOnly: []string{"tools/fakegithub/..."},
	}
	// An application at the root of its repository, with Cairn as a dependency.
	atTheRoot = Layout{
		Framework: framework, Modules: []string{"modules", "plugins"}, Hosts: []string{"host", "worker"}, Tools: []string{"tools"},
	}
	// Cairn at the root of its own repository.
	cairnAlone = Layout{Framework: "."}
)

// An importCase is one import in a repository that holds nothing else. Paths
// without a domain are inside the fixture's module or in the standard library.
type importCase struct {
	from, to string
}

func TestForbiddenImports(t *testing.T) {
	t.Parallel()
	checkImports(t, sideBySide, source, true, []importCase{
		// The order of layers inside a module.
		{"cairn/modules/identity/shared", "cairn/modules/identity/contracts"},
		{"cairn/modules/identity/shared", "cairn/modules/identity/internal/domain"},
		{"cairn/modules/identity/contracts", "cairn/modules/identity/internal/domain"},
		{"cairn/modules/identity/contracts", "cairn/modules/identity"},
		{"cairn/modules/identity/internal/domain", "cairn/modules/identity/contracts"},
		{"cairn/modules/identity/internal/domain", "cairn/modules/identity/internal/application"},
		{"cairn/modules/identity/internal/domain", "cairn/modules/identity/internal/ent"},
		{"cairn/modules/identity/internal/application", "cairn/modules/identity/internal/ent"},
		{"cairn/modules/identity/internal/application", "cairn/modules/identity/internal/ent/schema"},
		{"cairn/modules/identity/internal/application", "cairn/modules/identity/internal/httpapi"},
		{"cairn/modules/identity/internal/ent", "cairn/modules/identity/contracts"},
		{"cairn/modules/identity/internal/ent", "cairn/modules/identity/internal/application"},
		{"cairn/modules/identity/internal/httpapi", "cairn/modules/identity/internal/domain"},
		{"cairn/modules/identity/internal/httpapi", "cairn/modules/identity/internal/application"},
		{"cairn/modules/identity/internal/httpapi", "cairn/modules/identity/internal/ent"},

		// Infrastructure in the layers that must not know it.
		{"acme/modules/customers/shared", ent},
		{"acme/modules/customers/contracts", huma},
		{"acme/modules/customers/internal/domain", ent},
		{"acme/modules/customers/internal/domain", huma},
		{"acme/modules/customers/internal/domain", "net/http"},
		{"acme/modules/customers/internal/domain", "database/sql"},
		{"acme/modules/customers/internal/domain", "cairn/entcore"},
		{"acme/modules/customers/internal/application", ent},
		{"acme/modules/customers/internal/application", huma},
		{"acme/modules/customers/internal/application", "net/http"},
		{"acme/modules/customers/internal/application", "cairn/web"},
		{"acme/modules/customers/internal/application", "cairn/blobstoring/s3"},
		{"acme/modules/customers/internal/ent", huma},
		{"acme/modules/customers/internal/httpapi", ent},
		{"acme/modules/customers/internal/httpapi", "database/sql"},
		{"acme/modules/customers", ent},

		// Another module's descriptor; its internal layers are refused by the compiler.
		{"acme/modules/orders", "acme/modules/customers"},
		{"acme/modules/orders/internal/application", "acme/modules/customers"},
		{"acme/modules/orders/internal/domain", "acme/modules/customers/contracts"},
		{"acme/modules/orders/shared", "acme/modules/customers/contracts"},

		// Cairn knows nothing of an application, nor its packages of its modules.
		{"cairn/web", "acme/host"},
		{"cairn/web", "acme/modules/customers/shared"},
		{"cairn/modules/identity", "acme/modules/customers/contracts"},
		{"cairn/modules/identity/internal/application", "acme/modules/customers/contracts"},
		{"cairn/web", "cairn/modules/identity/contracts"},

		// The host sees descriptors only, and nothing imports the host.
		{"acme/host", "acme/modules/customers/contracts"},
		{"acme/host", "cairn/modules/identity/shared"},
		{"acme/modules/customers", "acme/host"},

		// The testkit stays in tests; the tools stay out of the product.
		{"acme/host", "cairn/testkit"},
		{"cairn/web", "cairn/testkit"},
		{"acme/host", "cairn/module/testdata/modules/books"},
		{"cairn/web", "tools/images"},
		{"cairn/web", "cairn/tools/depcheck"},
		{"acme/modules/git", "tools/fakegithub"},
		{"acme/host", "tools/fakegithub"},
		{"tools/images", "cairn/web"},
		{"cairn/tools/depcheck", "cairn/web"},
		{"cairn/tools/depcheck", "tools/images"},

		// Only the descriptor knows the providers of a module, which know its domain.
		{"acme/modules/git/internal/application", "acme/modules/git/internal/providers/github"},
		{"acme/modules/git/internal/httpapi", "acme/modules/git/internal/providers/github"},
		{"acme/modules/git/internal/providers/github", "acme/modules/git/internal/application"},
		{"acme/modules/git/internal/providers/github", "acme/modules/git/internal/ent"},
		{"acme/modules/git/internal/providers/github", ent},
		{"acme/modules/git/internal/providers/github", huma},
		{"acme/modules/git/internal/providers/github", "database/sql"},

		// Code outside the layout has no rules, so it is refused.
		{"cairn/modules/identity/helpers", "strings"},
		{"cairn/modules/identity/internal/services", "strings"},
		{"acme/common", "strings"},
		{"pkg/common", "strings"},
	})
}

func TestAllowedImports(t *testing.T) {
	t.Parallel()
	checkImports(t, sideBySide, source, false, []importCase{
		{"cairn/modules/identity/contracts", "cairn/modules/identity/shared"},
		{"cairn/modules/identity/contracts", "cairn/authorization"},
		{"cairn/modules/identity/internal/domain", "cairn/modules/identity/shared"},
		{"cairn/modules/identity/internal/domain", "cairn/ddd"},
		{"cairn/modules/identity/internal/domain", "net/mail"},
		{"cairn/modules/identity/internal/application", "cairn/modules/identity/internal/domain"},
		{"cairn/modules/identity/internal/application", "cairn/modules/identity/contracts"},
		{"cairn/modules/identity/internal/application", "cairn/uow"},
		{"cairn/modules/identity/internal/ent", "cairn/modules/identity/internal/domain"},
		{"cairn/modules/identity/internal/ent", "cairn/modules/identity/internal/ent/schema"},
		{"cairn/modules/identity/internal/ent", ent},
		{"cairn/modules/identity/internal/ent", "cairn/entcore"},
		{"cairn/modules/identity/internal/httpapi", "cairn/modules/identity/contracts"},
		{"cairn/modules/identity/internal/httpapi", huma},
		{"cairn/modules/identity", "cairn/modules/identity/internal/ent"},
		{"cairn/modules/identity", "cairn/module"},
		{"acme/modules/orders/internal/application", "acme/modules/customers/contracts"},
		{"acme/modules/customers/internal/application", "cairn/modules/identity/contracts"},
		{"acme/modules/git", "acme/modules/git/internal/providers/github"},
		{"acme/modules/git/internal/providers/github", "acme/modules/git/internal/domain"},
		{"acme/modules/git/internal/providers/github", "net/http"},
		{"cairn/entcore", "cairn/uow"},
		{"cairn/entcore", ent},
		{"acme/host", "cairn/modules/identity"},
		{"acme/host", "acme/modules/customers"},
		{"acme/host", "cairn/web"},
		{"acme/host/cmd/acme", "acme/host"},
	})
}

func TestForbiddenImportsInTests(t *testing.T) {
	t.Parallel()
	for _, file := range []fileKind{internalTest, externalTest} {
		checkImports(t, sideBySide, file, true, []importCase{
			{"cairn/web", "acme/host"},
			{"cairn/modules/identity", "acme/modules/customers"},
			{"cairn/modules/identity/internal/domain", ent},
			{"cairn/modules/identity/internal/domain", "cairn/modules/identity/internal/ent"},
		})
	}
}

func TestAllowedImportsInTests(t *testing.T) {
	t.Parallel()
	for _, file := range []fileKind{internalTest, externalTest} {
		checkImports(t, sideBySide, file, false, []importCase{
			{"cairn/web", "cairn/testkit"},
			{"cairn/modules/identity/internal/domain", goCmp},
			// A test host made of the modules under test.
			{"cairn/modules/permissionmanagement", "cairn/modules/identity"},
			{"acme/modules/customers", "cairn/modules/identity"},
			{"acme/modules/customers", "acme/host"},
			// The fake of a service outside.
			{"acme/modules/git", "tools/fakegithub"},
		})
	}
}

func TestTheSamplesOfCairnAreForItsOwnTests(t *testing.T) {
	t.Parallel()
	const books = "entcore/testdata/modules/books"
	for _, file := range []fileKind{source, internalTest, externalTest} {
		checkImports(t, sideBySide, file, true, []importCase{
			{"acme/host", "cairn/" + books},
			{"acme/host", "cairn/" + books + "/shared"},
			{"acme/modules/customers", "cairn/module/testdata/modules/books"},
		})
		checkImports(t, atTheRoot, file, true, []importCase{
			{"host", framework + "/" + books},
			{"modules/orders", framework + "/" + books},
		})
	}
	checkImports(t, sideBySide, source, true, []importCase{{"cairn/web", "cairn/" + books}})
	checkImports(t, cairnAlone, source, true, []importCase{{"web", books}})
	checkImports(t, sideBySide, externalTest, false, []importCase{
		{"cairn/entcore", "cairn/" + books},
		{"cairn/testkit", "cairn/" + books + "/contracts"},
		{"cairn/modules/identity", "cairn/" + books},
	})
	checkImports(t, cairnAlone, externalTest, false, []importCase{{"entcore", books}, {"modules/identity", books}})
}

func TestImportsInAnApplicationAtTheRoot(t *testing.T) {
	t.Parallel()
	checkImports(t, atTheRoot, source, true, []importCase{
		{"modules/orders/internal/domain", "modules/orders/internal/ent"},
		{"modules/orders/internal/domain", framework + "/web"},
		{"modules/orders/internal/application", framework + "/entcore"},
		{"modules/orders/internal/application", framework + "/modules/identity"},
		{"modules/orders/internal/application", ent},
		{"modules/orders", "modules/customers"},
		{"modules/orders", "plugins/orders"},
		{"modules/orders", "host"},
		{"modules/orders", framework + "/testkit"},
		{"modules/orders", framework + "/hosting"},
		{"host", framework + "/modules/identity/contracts"},
		{"worker", "modules/orders/contracts"},
		{"host", "tools/seed"},
		{"host", framework + "/tools/depcheck"},
		{"tools/seed", "modules/orders/shared"},
		{"common", "strings"},
	})
	checkImports(t, atTheRoot, source, false, []importCase{
		{"modules/orders/internal/domain", framework + "/ddd"},
		{"modules/orders/internal/application", framework + "/modules/identity/contracts"},
		{"modules/orders/internal/application", "plugins/customers/contracts"},
		{"modules/orders/internal/ent", framework + "/entcore"},
		{"modules/orders", framework + "/module"},
		{"host", framework + "/modules/identity"},
		{"host", "plugins/orders"},
		{"worker", "modules/orders"},
		{"tools/seed", framework + "/tools/zitadel"},
		{"host", framework + "/hosting"},
	})
	checkImports(t, atTheRoot, externalTest, false, []importCase{
		{"modules/orders", framework + "/testkit"},
		{"modules/orders", framework + "/hosting"},
		{"modules/orders", "host"},
	})
}

func TestImportsInCairnAtTheRoot(t *testing.T) {
	t.Parallel()
	checkImports(t, cairnAlone, source, true, []importCase{
		{"web", "modules/identity/contracts"},
		{"web", "testkit"},
		{"web", "tools/depcheck"},
		{"modules/identity/internal/domain", "entcore"},
		{"modules/identity/internal/domain", "net/http"},
		{"cmd/openapi", "modules/identity/contracts"},
		{"hosting", "modules/identity/contracts"},
		{"hosting", "testkit"},
		{"web", "hosting"},
		{"modules/identity", "hosting"},
		{"modules/identity/helpers", "strings"},
	})
	checkImports(t, cairnAlone, source, false, []importCase{
		{"web", "module"},
		{"web", "net/http"},
		{"modules/identity/internal/domain", "ddd"},
		{"cmd/openapi", "modules/identity"},
		{"cmd/openapi", "hosting"},
		{"hosting", "modules/identity"},
		{"hosting", "web"},
	})
	checkImports(t, cairnAlone, externalTest, false, []importCase{{"hosting", "testkit"}, {"hosting", "entcore/testdata/modules/books"}})
}

func TestThePlaceOfTheFrameworkIsRequired(t *testing.T) {
	t.Parallel()
	dir := writeFixture(t, source, importCase{from: "host", to: "strings"})
	if _, err := Check(dir, Layout{Hosts: []string{"host"}}); err == nil {
		t.Error("the rules were checked without knowing the framework")
	}
}

func TestUnreadablePackageIsAnError(t *testing.T) {
	t.Parallel()
	dir := writeFixture(t, source, importCase{from: "cairn/web", to: "strings"})
	writeFile(t, filepath.Join(dir, "cairn", "web", "broken.go"), "package")

	if _, err := Check(dir, sideBySide); err == nil {
		t.Error("a package that cannot be read passed the check")
	}
}

type fileKind struct {
	name, clause string
}

var (
	source       = fileKind{"file.go", "package p"}
	internalTest = fileKind{"file_test.go", "package p"}
	externalTest = fileKind{"file_test.go", "package p_test"}
)

func checkImports(t *testing.T, layout Layout, file fileKind, forbidden bool, cases []importCase) {
	t.Helper()
	for _, c := range cases {
		t.Run(fmt.Sprintf("%s in %s imports %s", file.clause, c.from, c.to), func(t *testing.T) {
			t.Parallel()
			violations, err := Check(writeFixture(t, file, c), layout)
			if err != nil {
				t.Fatalf("check the fixture: %v", err)
			}
			switch {
			case !forbidden && len(violations) > 0:
				t.Errorf("allowed import refused: %v", violations)
			case forbidden && len(violations) != 1:
				t.Errorf("got %d violations, want 1: %v", len(violations), violations)
			case forbidden && violations[0].Package != c.from:
				t.Errorf("violation reported on %s, want %s", violations[0].Package, c.from)
			}
		})
	}
}

// writeFixture writes a Go module whose only import is c. Third-party modules
// are replaced by empty ones, so that the fixture needs no network.
func writeFixture(t *testing.T, file fileKind, c importCase) string {
	t.Helper()
	dir := t.TempDir()
	goMod := "module " + fixtureModule + "\n\ngo 1.27\n"
	for i, module := range []struct{ path, version string }{{ent, "v0.1.0"}, {huma, "v2.0.0"}, {goCmp, "v0.1.0"}, {framework, "v0.1.0"}} {
		stub := fmt.Sprintf("stubs/%d", i)
		goMod += fmt.Sprintf("\nrequire %s %s\nreplace %s => ./%s\n", module.path, module.version, module.path, stub)
		writeFile(t, filepath.Join(dir, stub, "go.mod"), "module "+module.path+"\n")
		writeFile(t, filepath.Join(dir, stub, "stub.go"), "package p\n")
	}
	writeFile(t, filepath.Join(dir, "go.mod"), goMod)

	imported := c.to
	inFramework, ok := strings.CutPrefix(c.to, framework+"/")
	switch {
	case ok:
		writeFile(t, filepath.Join(dir, "stubs", "3", inFramework, "p.go"), "package p\n")
	case slices.Contains([]string{ent, huma, goCmp, "strings", "net/http", "net/mail", "database/sql"}, c.to):
	default:
		imported = fixtureModule + "/" + c.to
		writeFile(t, filepath.Join(dir, c.to, "p.go"), "package p\n")
	}
	writeFile(t, filepath.Join(dir, c.from, "p.go"), "package p\n")
	writeFile(t, filepath.Join(dir, c.from, file.name), fmt.Sprintf("%s\n\nimport _ %q\n", file.clause, imported))
	return dir
}

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		t.Fatalf("create the fixture: %v", err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatalf("write the fixture: %v", err)
	}
}
