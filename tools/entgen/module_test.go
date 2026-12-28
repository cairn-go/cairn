package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ariga.io/atlas/sql/migrate"
	"entgo.io/ent/dialect/sql/schema"
	"entgo.io/ent/entc/gen"
	"entgo.io/ent/schema/field"
)

// ent formats its files in parallel, and whether tx.go gets its import depends on the
// moment. A hook takes the import out once ent is done, as when that goes wrong.
func TestTheClientHasTheImportsThatEntLeavesOut(t *testing.T) {
	t.Chdir("../../session") // where a schema is read from, as generate does
	const imported = "\tstdsql \"database/sql\"\n"
	target := t.TempDir()
	m := module{dir: "session", pkg: "github.com/cairn-go/cairn/session"}
	config, err := m.config(target)
	if err != nil {
		t.Fatal(err)
	}
	config.Hooks = append(config.Hooks, func(next gen.Generator) gen.Generator {
		return gen.GenerateFunc(func(graph *gen.Graph) error {
			if err := next.Generate(graph); err != nil {
				return err
			}
			file := filepath.Join(target, "tx.go")
			content, err := os.ReadFile(file) //nolint:gosec // in the folder of the test
			if err != nil {
				return err
			}
			return os.WriteFile(file, []byte(strings.Replace(string(content), imported, "", 1)), 0o600) //nolint:gosec // the same
		})
	})

	if _, err := m.generateClient(config); err != nil {
		t.Fatal(err)
	}
	same, err := sameFiles(target, generatedDir)
	if err != nil {
		t.Fatal(err)
	}
	if !same {
		t.Error("the client is not the one that is committed: an import is missing")
	}
}

func TestNamesStartWithTheModule(t *testing.T) {
	t.Parallel()
	prefix := module{dir: "cairn/modules/permission-management"}.tablePrefix()
	if prefix != "permission_management_" {
		t.Errorf("the prefix is %q", prefix)
	}

	column := &schema.Column{Name: "name", Type: field.TypeString}
	table := func(name, index string) *schema.Table {
		return schema.NewTable(name).AddColumn(column).AddIndex(index, true, []string{"name"})
	}
	if err := checkNames([]*schema.Table{table(prefix+"grants", prefix+"grants_name")}, prefix); err != nil {
		t.Errorf("good names are refused: %v", err)
	}
	err := checkNames([]*schema.Table{table("grants", "grant_name")}, prefix)
	if err == nil || !strings.Contains(err.Error(), "table grants") || !strings.Contains(err.Error(), "index grant_name") {
		t.Errorf("the error does not name the table and the index: %v", err)
	}
}

func TestOnlyNewMigrationsJoinTheSum(t *testing.T) {
	t.Parallel()
	listed := func(t *testing.T, files map[string]string) []byte {
		t.Helper()
		sum, err := memDir(t, files).Checksum()
		if err != nil {
			t.Fatal(err)
		}
		text, err := sum.MarshalText()
		if err != nil {
			t.Fatal(err)
		}
		return text
	}
	before := map[string]string{"2_a.sql": "SELECT 1;"}
	tests := map[string]struct {
		files map[string]string
		ok    bool
	}{
		"unchanged":       {before, true},
		"written by hand": {map[string]string{"2_a.sql": "SELECT 1;", "3_b.sql": "SELECT 2;"}, true},
		"edited":          {map[string]string{"2_a.sql": "SELECT 3;"}, false},
		"removed":         {map[string]string{}, false},
		"older":           {map[string]string{"1_b.sql": "SELECT 2;", "2_a.sql": "SELECT 1;"}, false},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			dir := memDir(t, test.files)
			err := addToSum(dir, listed(t, before))
			if (err == nil) != test.ok {
				t.Fatalf("addToSum returned %v", err)
			}
			if !test.ok {
				return
			}
			if err := migrate.Validate(dir); err != nil {
				t.Errorf("atlas.sum is not that of the files: %v", err)
			}
		})
	}
}

func memDir(t *testing.T, files map[string]string) *migrate.MemDir {
	t.Helper()
	dir := &migrate.MemDir{}
	for name, content := range files {
		if err := dir.WriteFile(name, []byte(content)); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}
