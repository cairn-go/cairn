package main

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"ariga.io/atlas/sql/migrate"
	"entgo.io/ent/dialect"
	entsql "entgo.io/ent/dialect/sql"
	"entgo.io/ent/dialect/sql/schema"
	"entgo.io/ent/entc"
	"entgo.io/ent/entc/gen"
	"golang.org/x/mod/modfile"
	"golang.org/x/tools/imports"
)

// The folders of a module's ent layer, besides its repositories.
const (
	schemaDir     = "internal/ent/schema"     // written by hand
	generatedDir  = "internal/ent/gen"        // the ent client
	migrationsDir = "internal/ent/migrations" // the SQL files and atlas.sum
)

// features are ent's optional features, the same for every module: locking the
// rows of a query, and SQL that ent cannot express.
var features = []string{gen.FeatureLock.Name, gen.FeatureExecQuery.Name}

// A module is a module with an ent schema.
type module struct {
	dir string // as the import path of its Go package, from the repository's root
	pkg string // its Go import path
}

// findModules returns the modules with an ent schema among those in places, which
// are folders or patterns of the Go module at root. Its tests may have some too, in
// testdata, and a package with a table of its own is one like the others.
func findModules(root string, places []string) ([]module, error) {
	if len(places) == 0 {
		return nil, errors.New("say where the modules are, such as 'modules/*'")
	}
	files := os.DirFS(root)
	content, err := fs.ReadFile(files, "go.mod")
	if err != nil {
		return nil, fmt.Errorf("run it from the root of the Go module: %w", err)
	}
	var modules []module
	for _, place := range places {
		dirs, err := fs.Glob(files, path.Clean(place))
		if err != nil {
			return nil, fmt.Errorf("%s: %w", place, err)
		}
		if len(dirs) == 0 {
			return nil, fmt.Errorf("%s: there is no such folder", place)
		}
		for _, dir := range dirs {
			m := module{dir: dir, pkg: path.Join(modfile.ModulePath(content), dir)}
			// Without a schema, no path matches; nor below a file beside the modules.
			schemas, err := fs.Glob(files, path.Join(dir, schemaDir))
			if err != nil {
				return nil, err
			}
			if len(schemas) > 0 && !slices.Contains(modules, m) {
				modules = append(modules, m)
			}
		}
	}
	return modules, nil
}

// tablePrefix starts the name of every table and index of the module.
func (m module) tablePrefix() string {
	return strings.ReplaceAll(path.Base(m.dir), "-", "_") + "_"
}

// generate writes the module's ent client and the migration that its schema
// needs, if any, and returns the paths it changed. With check, it writes nothing
// and returns what it would change.
func (m module) generate(ctx context.Context, dev *sql.DB, name string, check bool) (changed []string, err error) {
	// ent reads the schema with a program that it writes in the working directory:
	// only from the module's own folder may that program import internal/.
	leave, err := enter(m.dir)
	if err != nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, leave()) }()

	// Beside the final folder; Go ignores a name with a dot.
	temporary, err := os.MkdirTemp("internal/ent", ".gen-")
	if err != nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, os.RemoveAll(temporary)) }()

	config, err := m.config(temporary)
	if err != nil {
		return nil, err
	}
	tables, err := m.generateClient(config)
	if err != nil {
		return nil, err
	}
	same, err := sameFiles(temporary, generatedDir)
	if err != nil {
		return nil, err
	}
	if !same {
		changed = append(changed, path.Join(m.dir, generatedDir))
		if !check {
			// The whole folder is replaced: what a removed entity left goes too.
			if err := replace(temporary, generatedDir); err != nil {
				return nil, err
			}
		}
	}

	migrations, err := m.migrate(ctx, dev, name, tables, check)
	return append(changed, migrations...), err
}

// config describes the ent client of the module, written in target.
func (m module) config(target string) (*gen.Config, error) {
	config := &gen.Config{Target: target, Package: path.Join(m.pkg, generatedDir)}
	for _, option := range []entc.Option{entc.Storage("sql"), entc.FeatureNames(features...)} {
		if err := option(config); err != nil {
			return nil, err
		}
	}
	return config, nil
}

// generateClient writes the ent client that config describes, and returns the tables
// of the schema. Without a table, it writes nothing.
func (m module) generateClient(config *gen.Config) ([]*schema.Table, error) {
	graph, err := entc.LoadGraph("./"+schemaDir, config)
	// ent has no type for this error: it refuses a schema without an entity.
	if err != nil && strings.Contains(err.Error(), "no schema found in") {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read the ent schema: %w", err)
	}
	tables, err := graph.Tables()
	if err != nil {
		return nil, fmt.Errorf("read the tables: %w", err)
	}
	if err := checkNames(tables, m.tablePrefix()); err != nil {
		return nil, err
	}
	if err := graph.Gen(); err != nil {
		return nil, fmt.Errorf("generate the ent client: %w", err)
	}
	if err := completeImports(config.Target); err != nil {
		return nil, fmt.Errorf("complete the imports of the ent client: %w", err)
	}
	return tables, nil
}

// completeImports adds the imports that ent may have left out. Its template of tx.go
// uses database/sql, as stdsql, without importing it, and goimports only knows that name
// from another file of the package. ent formats its files in parallel, each one written
// over: when tx.go is formatted while the others are empty, the import is missing. Here
// all of them are complete, and only one is written at a time.
func completeImports(dir string) error {
	files, err := readFiles(dir)
	if err != nil {
		return err
	}
	for _, name := range slices.Sorted(maps.Keys(files)) {
		file := filepath.Join(dir, filepath.FromSlash(name))
		content, err := imports.Process(file, files[name], nil)
		if err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
		if bytes.Equal(content, files[name]) {
			continue
		}
		if err := os.WriteFile(file, content, 0o600); err != nil {
			return err
		}
	}
	return nil
}

// enter changes the working directory, and leave changes it back.
func enter(dir string) (leave func() error, err error) {
	before, err := os.Getwd()
	if err != nil {
		return nil, err
	}
	return func() error { return os.Chdir(before) }, os.Chdir(dir)
}

// replace puts the folder from in the place of the folder to.
func replace(from, to string) error {
	if err := os.RemoveAll(to); err != nil {
		return err
	}
	return os.Rename(from, to)
}

// checkNames refuses a table or an index whose name does not start with the
// prefix of its module: index names are unique in a PostgreSQL schema, which all
// the modules share, and errors are recognised by them.
func checkNames(tables []*schema.Table, prefix string) error {
	var errs []error
	for _, table := range tables {
		if !strings.HasPrefix(table.Name, prefix) {
			errs = append(errs, fmt.Errorf("the table %s must start with %s: use entsql.Annotation{Table: …}", table.Name, prefix))
		}
		for _, index := range table.Indexes {
			if !strings.HasPrefix(index.Name, prefix) {
				errs = append(errs, fmt.Errorf("the index %s of %s must start with %s: use StorageKey", index.Name, table.Name, prefix))
			}
		}
	}
	return errors.Join(errs...)
}

// migrate adds the migration that leads from the module's existing ones to tables.
func (m module) migrate(ctx context.Context, dev *sql.DB, name string, tables []*schema.Table, check bool) (changed []string, err error) {
	before, err := readFiles(migrationsDir)
	if err != nil {
		return nil, err
	}
	migrations := &migrate.MemDir{}
	for file, content := range before {
		if err := migrations.WriteFile(file, content); err != nil {
			return nil, err
		}
	}
	if err := addToSum(migrations, before[migrate.HashFileName]); err != nil {
		return nil, err
	}

	// ent only drops columns and indexes when told to, and never tables.
	atlas, err := schema.NewMigrate(entsql.OpenDB(dialect.Postgres, dev),
		schema.WithDir(migrations),
		schema.WithMigrationMode(schema.ModeReplay),
		schema.WithDialect(dialect.Postgres),
		schema.WithFormatter(migrate.DefaultFormatter),
		schema.WithDropColumn(true),
		schema.WithDropIndex(true),
	)
	if err != nil {
		return nil, err
	}
	if err := atlas.NamedDiff(ctx, name, tables...); err != nil {
		return nil, fmt.Errorf("compare the migrations with the schema: %w", err)
	}

	after, err := contents(migrations)
	if err != nil {
		return nil, err
	}
	for _, file := range slices.Sorted(maps.Keys(after)) {
		content := after[file]
		if old, ok := before[file]; ok && bytes.Equal(old, content) {
			continue
		}
		changed = append(changed, path.Join(m.dir, migrationsDir, file))
		if check {
			continue
		}
		if err := errors.Join(os.MkdirAll(migrationsDir, 0o750), os.WriteFile(filepath.Join(migrationsDir, file), content, 0o600)); err != nil {
			return nil, err
		}
	}
	return changed, nil
}

// contents returns the migrations and atlas.sum by file name.
func contents(migrations *migrate.MemDir) (map[string][]byte, error) {
	files, err := migrations.Files()
	if err != nil || len(files) == 0 {
		return nil, err
	}
	sum, err := migrate.NewHashFile(files)
	if err != nil {
		return nil, err
	}
	listed, err := sum.MarshalText()
	if err != nil {
		return nil, err
	}
	found := map[string][]byte{migrate.HashFileName: listed}
	for _, file := range files {
		found[file.Name()] = file.Bytes()
	}
	return found, nil
}

// addToSum adds to atlas.sum the migrations written by hand after the last one it
// lists, and refuses any other difference: a migration never changes.
func addToSum(migrations *migrate.MemDir, content []byte) error {
	actual, err := migrations.Checksum()
	if err != nil {
		return err
	}
	var listed migrate.HashFile
	if len(content) > 0 {
		if err := listed.UnmarshalText(content); err != nil {
			return fmt.Errorf("read atlas.sum: %w", err)
		}
	}
	// Each hash also covers the files before it.
	if len(actual) < len(listed) || !slices.Equal(actual[:len(listed)], listed) {
		return errors.New("a migration listed in atlas.sum changed, or was removed, or another one was added before it: " +
			"restore it, and give the new one a later version")
	}
	if len(actual) == 0 {
		return nil
	}
	return migrate.WriteSumFile(migrations, actual)
}

// sameFiles tells whether two folders hold the same files.
func sameFiles(a, b string) (bool, error) {
	inA, err := readFiles(a)
	if err != nil {
		return false, err
	}
	inB, err := readFiles(b)
	if err != nil || len(inA) != len(inB) {
		return false, err
	}
	for name, content := range inA {
		if other, ok := inB[name]; !ok || !bytes.Equal(content, other) {
			return false, nil
		}
	}
	return true, nil
}

// readFiles returns the files below a folder by their path in it, none if there
// is no such folder.
func readFiles(dir string) (map[string][]byte, error) {
	files := make(map[string][]byte)
	root := os.DirFS(dir)
	err := fs.WalkDir(root, ".", func(name string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		files[name], err = fs.ReadFile(root, name)
		return err
	})
	if errors.Is(err, fs.ErrNotExist) {
		return files, nil
	}
	return files, err
}
