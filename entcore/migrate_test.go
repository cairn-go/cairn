package entcore_test

import (
	"database/sql"
	"io/fs"
	"log/slog"
	"strings"
	"sync"
	"testing"
	"testing/fstest"

	"ariga.io/atlas/sql/migrate"

	"github.com/cairn-go/cairn/entcore"
	"github.com/cairn-go/cairn/module"
)

type fakeModule module.Descriptor

func (m fakeModule) Descriptor() module.Descriptor { return module.Descriptor(m) }

func sqlFile(name, content string) migrate.File { return migrate.NewLocalFile(name, []byte(content)) }

// sqlModule returns a module with these migrations and their atlas.sum.
func sqlModule(t *testing.T, name string, files ...migrate.File) module.Module {
	t.Helper()
	sum, err := migrate.NewHashFile(files)
	if err != nil {
		t.Fatal(err)
	}
	listed, err := sum.MarshalText()
	if err != nil {
		t.Fatal(err)
	}
	migrations := fstest.MapFS{migrate.HashFileName: {Data: listed}}
	for _, file := range files {
		migrations[file.Name()] = &fstest.MapFile{Data: file.Bytes()}
	}
	return fakeModule{Name: name, Migrations: migrations}
}

func apply(t *testing.T, db *sql.DB, modules ...module.Module) error {
	t.Helper()
	app, err := module.Compose(modules...)
	if err != nil {
		t.Fatal(err)
	}
	return entcore.Migrate(t.Context(), db, app, slog.New(slog.DiscardHandler))
}

func mustApply(t *testing.T, db *sql.DB, modules ...module.Module) {
	t.Helper()
	if err := apply(t, db, modules...); err != nil {
		t.Fatalf("Migrate: %v", err)
	}
}

func wantFailure(t *testing.T, err error, texts ...string) {
	t.Helper()
	if err == nil {
		t.Fatal("Migrate succeeded")
	}
	for _, text := range texts {
		if !strings.Contains(err.Error(), text) {
			t.Errorf("the error does not say %q: %v", text, err)
		}
	}
}

func hasTable(t *testing.T, db *sql.DB, name string) bool {
	t.Helper()
	var found bool
	if err := db.QueryRowContext(t.Context(), "SELECT to_regclass($1) IS NOT NULL", name).Scan(&found); err != nil {
		t.Fatal(err)
	}
	return found
}

const createA, createB = "CREATE TABLE a (id int PRIMARY KEY);", "CREATE TABLE b (id int REFERENCES a);"

func TestMigrationsApplyInModuleOrder(t *testing.T) {
	t.Parallel()
	// b needs a, though its name and version come first.
	a, b := sqlModule(t, "z", sqlFile("2_a.sql", createA)), sqlModule(t, "y", sqlFile("1_b.sql", createB))

	db := newDatabase(t)
	mustApply(t, db, a, fakeModule{Name: "without"}, b)
	if !hasTable(t, db, "a") || !hasTable(t, db, "b") {
		t.Error("a table is missing")
	}
	wantFailure(t, apply(t, newDatabase(t), b, a), "1_b.sql", "module y")
}

// Its migrations are missing, or their folder is empty: it only has no table.
func TestAModuleWithoutATableHasNothingToMigrate(t *testing.T) {
	t.Parallel()
	db := newDatabase(t)
	missing, err := fs.Sub(fstest.MapFS{}, "migrations")
	if err != nil {
		t.Fatal(err)
	}
	for range 2 {
		mustApply(t, db, fakeModule{Name: "none"}, fakeModule{Name: "empty", Migrations: fstest.MapFS{}},
			fakeModule{Name: "missing", Migrations: missing}, sqlModule(t, "listed"), sqlModule(t, "a", sqlFile("1_a.sql", createA)))
	}
	if !hasTable(t, db, "a") {
		t.Error("the module after them was not migrated")
	}
}

func TestOnlyPendingMigrationsApply(t *testing.T) {
	t.Parallel()
	db := newDatabase(t)
	first := []migrate.File{sqlFile("1_a.sql", createA)}
	mustApply(t, db, sqlModule(t, "m", first...))
	mustApply(t, db, sqlModule(t, "m", first...))
	mustApply(t, db, sqlModule(t, "m", append(first, sqlFile("2_b.sql", createB+" INSERT INTO a VALUES (1); INSERT INTO b VALUES (1);"))...))

	var rows int
	if err := db.QueryRowContext(t.Context(), "SELECT count(*) FROM b").Scan(&rows); err != nil || rows != 1 {
		t.Errorf("b has %d rows, %v, want 1", rows, err)
	}
	// An older version of the host may start again on a newer database.
	mustApply(t, db, sqlModule(t, "m", first...))
}

func TestAFailedMigrationLeavesTheDatabaseAsItWas(t *testing.T) {
	t.Parallel()
	db := newDatabase(t)
	a := sqlModule(t, "a", sqlFile("1_a.sql", createA))
	wantFailure(t, apply(t, db, a, sqlModule(t, "b", sqlFile("1_b.sql", createB+" SELECT nothing;"))), "1_b.sql", "module b")
	if hasTable(t, db, "a") {
		t.Error("the migration of the first module was kept")
	}
	mustApply(t, db, a, sqlModule(t, "b", sqlFile("1_b.sql", createB)))
}

func TestMigrateRefusesARewrittenHistory(t *testing.T) {
	t.Parallel()
	db := newDatabase(t)
	mustApply(t, db, sqlModule(t, "m", sqlFile("2_a.sql", createA)))

	changed := sqlModule(t, "m", sqlFile("2_a.sql", createA+" -- changed"))
	wantFailure(t, apply(t, db, changed), "2_a.sql", "changed")
	older := sqlModule(t, "m", sqlFile("1_b.sql", "SELECT 1;"), sqlFile("2_a.sql", createA))
	wantFailure(t, apply(t, db, older), "1_b.sql", "older")
}

func TestMigrateRefusesFilesThatTheirSumDoesNotList(t *testing.T) {
	t.Parallel()
	db := newDatabase(t)
	unlisted := fakeModule{Name: "m", Migrations: fstest.MapFS{"1_a.sql": {Data: []byte(createA)}}}
	wantFailure(t, apply(t, db, unlisted), "module m", "checksum")
	if hasTable(t, db, "a") {
		t.Error("the migration was applied")
	}
}

func TestTwoHostsMigrateAtTheSameTime(t *testing.T) {
	t.Parallel()
	db := newDatabase(t)
	m := sqlModule(t, "m", sqlFile("1_a.sql", createA+" SELECT pg_sleep(0.2);"))
	var hosts sync.WaitGroup
	for range 4 {
		hosts.Go(func() {
			if err := apply(t, db, m); err != nil {
				t.Errorf("Migrate: %v", err)
			}
		})
	}
	hosts.Wait()
}

func TestOpenRefusesABadURLWithoutShowingItsPassword(t *testing.T) {
	t.Parallel()
	for _, url := range []string{"", "postgres://admin:secret@host:port/db"} {
		db, err := entcore.Open(url)
		if err == nil {
			t.Fatalf("Open(%q) succeeded", url)
		}
		if db != nil || strings.Contains(err.Error(), "secret") {
			t.Errorf("Open(%q) returned %v, %v", url, db, err)
		}
	}
}

// The semicolons inside a body do not end its statement.
func TestAMigrationMayDefineFunctions(t *testing.T) {
	t.Parallel()
	db := newDatabase(t)
	mustApply(t, db, sqlModule(t, "m", sqlFile("1_a.sql", `CREATE TABLE a (id int);
		CREATE FUNCTION add_two() RETURNS void LANGUAGE sql
		BEGIN ATOMIC
			INSERT INTO a VALUES (1);
			INSERT INTO a VALUES (2);
		END;
		SELECT add_two();
		DO $$ BEGIN INSERT INTO a VALUES (3); INSERT INTO a VALUES (4); END $$;`)))
	var rows int
	if err := db.QueryRowContext(t.Context(), "SELECT count(*) FROM a").Scan(&rows); err != nil || rows != 4 {
		t.Errorf("a has %d rows, %v, want 4", rows, err)
	}
}
