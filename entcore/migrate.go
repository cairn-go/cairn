package entcore

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"

	"ariga.io/atlas/sql/migrate"
	"ariga.io/atlas/sql/postgres"

	"github.com/cairn-go/cairn/module"
	"github.com/cairn-go/cairn/uow"
)

// migrationLock is the PostgreSQL advisory lock that Migrate and Seed hold: "cairn"
// in ASCII, as a number.
const migrationLock = 0x636169726e

// Migrate applies the migrations of the modules of app that db does not have yet,
// module after module in the order of the host. All of them are applied or, if
// one fails, none. When several hosts start together, one applies them and the
// others wait for it.
//
// The table cairn_migrations remembers what was applied, by module and version.
// Migrate refuses an applied migration whose file changed since, and one older
// than the last applied, which the other databases may already have passed.
func Migrate(ctx context.Context, db *sql.DB, app *module.Application, logger *slog.Logger) (err error) {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("entcore: begin the migrations: %w", err)
	}
	defer func() {
		if rollbackErr := tx.Rollback(); err == nil && !errors.Is(rollbackErr, sql.ErrTxDone) {
			err = rollbackErr
		}
	}()

	if err := lockMigrations(ctx, tx); err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS cairn_migrations (
		module text, version text, hash text NOT NULL, applied_at timestamptz NOT NULL DEFAULT now(),
		PRIMARY KEY (module, version))`)
	if err != nil {
		return fmt.Errorf("entcore: create the table of the migrations: %w", err)
	}

	applied := 0
	for _, m := range app.Modules() {
		if m.Migrations == nil {
			continue
		}
		count, err := migrateModule(ctx, tx, m.Name, m.Migrations)
		if err != nil {
			return fmt.Errorf("entcore: migrate the module %s: %w", m.Name, err)
		}
		applied += count
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("entcore: commit the migrations: %w", err)
	}
	logger.InfoContext(ctx, "the database is up to date", "migrationsApplied", applied)
	return nil
}

// Seed runs the seeders of the modules of app in one unit of work. The host calls
// it after [Migrate]. When several hosts start together, they seed one after the
// other, so that a seeder which first looks for its data finds that of the others.
func Seed(ctx context.Context, runner *uow.Runner, app *module.Application) error {
	return runner.Do(ctx, func(ctx context.Context) error {
		tx, ok := uow.Tx(ctx)
		if !ok {
			return uow.ErrNoUnitOfWork
		}
		if err := lockMigrations(ctx, tx); err != nil {
			return err
		}
		return app.Seed(ctx)
	})
}

// lockMigrations waits until no other host migrates or seeds. The lock lasts
// until the end of the transaction.
func lockMigrations(ctx context.Context, tx *sql.Tx) error {
	if _, err := tx.ExecContext(ctx, "SELECT pg_advisory_xact_lock($1)", int64(migrationLock)); err != nil {
		return fmt.Errorf("entcore: wait for another host that migrates or seeds: %w", err)
	}
	return nil
}

// migrateModule applies the pending migrations of a module and returns their number.
func migrateModule(ctx context.Context, tx *sql.Tx, name string, migrations fs.FS) (count int, err error) {
	files, sum, err := readMigrations(migrations)
	if err != nil {
		return 0, err
	}
	hashes, last, err := appliedMigrations(ctx, tx, name)
	if err != nil {
		return 0, err
	}
	for _, file := range files {
		hash, err := sum.SumByName(file.Name())
		if err != nil {
			return 0, fmt.Errorf("%s: %w", file.Name(), err)
		}
		if applied, ok := hashes[file.Version()]; ok {
			if applied != hash {
				return 0, fmt.Errorf("%s, or one before it, changed after it was applied", file.Name())
			}
			continue
		}
		if file.Version() < last {
			return 0, fmt.Errorf("%s is older than the last one applied, %s: generate it again", file.Name(), last)
		}
		if err := applyMigration(ctx, tx, file); err != nil {
			return 0, fmt.Errorf("apply %s: %w", file.Name(), err)
		}
		_, err = tx.ExecContext(ctx, "INSERT INTO cairn_migrations (module, version, hash) VALUES ($1, $2, $3)",
			name, file.Version(), hash)
		if err != nil {
			return 0, fmt.Errorf("record %s: %w", file.Name(), err)
		}
		count++
	}
	return count, nil
}

func applyMigration(ctx context.Context, tx *sql.Tx, file migrate.File) error {
	// Cut as "make generate" does. Atlas does not know the escapes of E'…': write a
	// quote as ''.
	statements, err := (&postgres.Driver{}).ScanStmts(string(file.Bytes()))
	if err != nil {
		return err
	}
	for _, statement := range statements {
		if _, err := tx.ExecContext(ctx, statement.Text); err != nil {
			return err
		}
	}
	return nil
}

// readMigrations returns the SQL files in the order of their versions, and their
// hashes, once it has checked them against atlas.sum.
func readMigrations(migrations fs.FS) ([]migrate.File, migrate.HashFile, error) {
	names, err := fs.Glob(migrations, "*.sql")
	if err != nil {
		return nil, nil, err
	}
	if len(names) == 0 {
		return nil, nil, nil
	}
	dir := &migrate.MemDir{}
	for _, name := range append(names, migrate.HashFileName) {
		content, err := fs.ReadFile(migrations, name)
		if errors.Is(err, fs.ErrNotExist) {
			continue // Validate says that atlas.sum is missing
		}
		if err != nil {
			return nil, nil, err
		}
		if err := dir.WriteFile(name, content); err != nil {
			return nil, nil, err
		}
	}
	if err := migrate.Validate(dir); err != nil {
		return nil, nil, err
	}
	files, err := dir.Files()
	if err != nil {
		return nil, nil, err
	}
	sum, err := dir.Checksum()
	return files, sum, err
}

// appliedMigrations returns the hash of each version that the module has in the
// database, and the last of these versions.
func appliedMigrations(ctx context.Context, tx *sql.Tx, name string) (hashes map[string]string, last string, err error) {
	rows, err := tx.QueryContext(ctx, "SELECT version, hash FROM cairn_migrations WHERE module = $1", name)
	if err != nil {
		return nil, "", fmt.Errorf("read the applied migrations: %w", err)
	}
	defer func() { err = errors.Join(err, rows.Close()) }()
	hashes = make(map[string]string)
	for rows.Next() {
		var version, hash string
		if err := rows.Scan(&version, &hash); err != nil {
			return nil, "", fmt.Errorf("read the applied migrations: %w", err)
		}
		hashes[version] = hash
		last = max(last, version)
	}
	return hashes, last, rows.Err()
}
