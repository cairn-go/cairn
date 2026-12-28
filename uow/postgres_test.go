package uow_test

import (
	"context"
	"database/sql"
	"fmt"
	"log/slog"
	"os"
	"testing"

	"github.com/cairn-go/cairn/events"
	"github.com/cairn-go/cairn/testkit"
	"github.com/cairn-go/cairn/uow"
)

var postgres testkit.Postgres

func TestMain(m *testing.M) { os.Exit(postgres.Run(m)) }

// db is the database of the running test: those of this package run one by one.
var db *sql.DB

// newRunner returns a runner on a new database, with a bus of its own.
func newRunner(t *testing.T) (*uow.Runner, *events.Bus) {
	t.Helper()
	bus := events.NewBus()
	return newLoggingRunner(t, bus, slog.New(slog.DiscardHandler)), bus
}

func newLoggingRunner(t *testing.T, bus *events.Bus, logger *slog.Logger) *uow.Runner {
	t.Helper()
	db = testkit.Open(t, postgres.NewDatabase(t))
	for _, statement := range []string{
		// The names are checked at the commit, to see a commit fail.
		"CREATE TABLE books (name text UNIQUE DEFERRABLE INITIALLY DEFERRED)",
		// Committing a "slow" book waits for an advisory lock, to act during a commit.
		`CREATE FUNCTION wait_for_lock() RETURNS trigger LANGUAGE plpgsql AS
			$$ BEGIN PERFORM pg_advisory_xact_lock(1); RETURN NULL; END $$`,
		`CREATE CONSTRAINT TRIGGER slow_commit AFTER INSERT ON books DEFERRABLE INITIALLY DEFERRED
			FOR EACH ROW WHEN (NEW.name LIKE '% slow') EXECUTE FUNCTION wait_for_lock()`,
	} {
		if _, err := db.ExecContext(t.Context(), statement); err != nil {
			t.Fatalf("prepare the database: %v", err)
		}
	}
	return uow.New(db, bus, logger)
}

// duringSlowCommit calls act while the commit of a "slow" book is waiting, then
// lets it end. The function it returns is for once Do has returned.
func duringSlowCommit(t *testing.T, act func()) (ended func()) {
	t.Helper()
	ctx := t.Context()
	lock, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := lock.ExecContext(ctx, "SELECT pg_advisory_xact_lock(1)"); err != nil {
		t.Fatal(err)
	}

	stop, done := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(done)
		defer func() {
			if err := lock.Rollback(); err != nil {
				t.Errorf("release the lock: %v", err)
			}
		}()
		for committing := false; !committing; {
			select {
			case <-stop:
				t.Error("no commit waited for the lock")
				return
			default:
			}
			err := lock.QueryRowContext(ctx,
				"SELECT EXISTS (SELECT FROM pg_locks WHERE locktype = 'advisory' AND NOT granted)").Scan(&committing)
			if err != nil {
				t.Errorf("wait for the commit: %v", err)
				return
			}
		}
		act()
	}()
	return func() {
		close(stop)
		<-done
	}
}

// insertBook writes a book as a repository does, in the transaction of ctx.
func insertBook(ctx context.Context, name string) error {
	tx, ok := uow.Tx(ctx)
	if !ok {
		return fmt.Errorf("insert %q: the context has no transaction", name)
	}
	_, err := tx.ExecContext(ctx, "INSERT INTO books (name) VALUES ($1)", name)
	return err
}

// wantBooks checks how many books starting with the test's name are committed:
// it reads them outside of the transaction ctx may carry.
func wantBooks(ctx context.Context, t *testing.T, want int) {
	t.Helper()
	var got int
	err := db.QueryRowContext(ctx,
		"SELECT count(*) FROM books WHERE starts_with(name, $1)", t.Name()).Scan(&got)
	if err != nil {
		t.Fatalf("count the books: %v", err)
	}
	if got != want {
		t.Errorf("%d books are committed, want %d", got, want)
	}
}
