package entcore_test

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"sync"
	"testing"
	"uuid"

	entsql "entgo.io/ent/dialect/sql"

	"github.com/cairn-go/cairn/apperror"
	"github.com/cairn-go/cairn/entcore"
	booksshared "github.com/cairn-go/cairn/entcore/testdata/modules/books/shared"
	"github.com/cairn-go/cairn/events"
	"github.com/cairn-go/cairn/testkit"
	"github.com/cairn-go/cairn/uow"
)

func TestAUniqueViolationIsAConflict(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	book := uuid.NewV7()
	if err := a.loans.Lend(t.Context(), book, "Bob"); err != nil {
		t.Fatal(err)
	}
	err := a.loans.Lend(t.Context(), book, "Carol")
	wantError(t, err, apperror.Conflict, entcore.CodeDuplicate)
	if got := apperror.HTTPStatus(err); got != http.StatusConflict {
		t.Errorf("the status is %d, want 409", got)
	}
	if !entcore.Violates(err, "loans_loans_book_id") || entcore.Violates(err, "loans_loans_pkey") {
		t.Errorf("Violates does not tell which index refused: %v", err)
	}
}

func TestARepositoryGivesAViolationItsOwnCode(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	a.create(t.Context(), t, "Dune")
	other := a.create(t.Context(), t, "Emma")

	_, err := a.books.Create(t.Context(), "Dune", alice)
	wantError(t, err, apperror.Conflict, booksshared.CodeNameTaken)
	err = a.books.Rename(t.Context(), other, "Dune", alice)
	wantError(t, err, apperror.Conflict, booksshared.CodeNameTaken)
}

func TestOfTwoSimultaneousWritesOneIsAConflict(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	results := make(chan error, 2)
	for range 2 {
		go func() {
			_, err := a.books.Create(t.Context(), "Dune", alice)
			results <- err
		}()
	}
	first, second := <-results, <-results
	if first == nil {
		first, second = second, first
	}
	wantError(t, first, apperror.Conflict, booksshared.CodeNameTaken)
	if second != nil {
		t.Errorf("both failed: %v", second)
	}
}

func TestAForeignKeyViolationIsAConflict(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	driver := entcore.NewDriver(a.db)
	err := a.uow.Do(t.Context(), func(ctx context.Context) error {
		return driver.Exec(ctx, "INSERT INTO books_reviews (id, book_id, text) VALUES ($1, $2, 'Lost')",
			[]any{entcore.ID(uuid.NewV7()), entcore.ID(uuid.NewV7())}, nil)
	})
	wantError(t, err, apperror.Conflict, entcore.CodeReference)
	if !entcore.Violates(err, "books_reviews_books_books_reviews") {
		t.Errorf("Violates does not recognise the foreign key: %v", err)
	}
}

func TestDeletingWhatIsReferredToIsAConflict(t *testing.T) {
	t.Parallel()
	for _, action := range []string{"NO ACTION", "RESTRICT"} {
		t.Run(action, func(t *testing.T) {
			t.Parallel()
			db := newDatabase(t)
			mustApply(t, db, sqlModule(t, "m", sqlFile("1_a.sql", `CREATE TABLE a (id int PRIMARY KEY);
				CREATE TABLE b (id int CONSTRAINT b_a REFERENCES a ON DELETE `+action+`);
				INSERT INTO a VALUES (1); INSERT INTO b VALUES (1);`)))
			err := uow.New(db, events.NewBus(), slog.New(slog.DiscardHandler)).Do(t.Context(), func(ctx context.Context) error {
				return entcore.NewDriver(db).Exec(ctx, "DELETE FROM a", []any{}, nil)
			})
			wantError(t, err, apperror.Conflict, entcore.CodeReference)
			if !entcore.Violates(err, "b_a") {
				t.Errorf("Violates does not recognise the foreign key: %v", err)
			}
		})
	}
}

func TestAViolationInAStatementOfManyRowsIsAConflict(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	driver := entcore.NewDriver(a.db)
	err := a.uow.Do(t.Context(), func(ctx context.Context) error {
		var rows entsql.Rows
		return driver.Query(ctx, `INSERT INTO books_books (id, created_at, name)
			SELECT uuidv7(), now(), 'Book ' || n % 500 FROM generate_series(1, 501) n RETURNING id`, []any{}, &rows)
	})
	wantError(t, err, apperror.Conflict, entcore.CodeDuplicate)
}

// Each renames its book to a name that the other has just given up, so each waits for
// the other: PostgreSQL ends one of them.
func TestADeadlockIsAConflict(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	dune, emma := a.create(t.Context(), t, "Dune"), a.create(t.Context(), t, "Emma")
	var both sync.WaitGroup
	both.Add(2)
	swap := func(book uuid.UUID, wanted string) error {
		return a.uow.Do(t.Context(), func(ctx context.Context) error {
			err := a.books.Rename(ctx, book, "Not "+wanted, alice)
			both.Done()
			both.Wait()
			if err != nil {
				return err
			}
			return a.books.Rename(ctx, book, wanted, alice)
		})
	}
	other := make(chan error, 1)
	go func() { other <- swap(emma, "Dune") }()
	ended, survivor := swap(dune, "Emma"), <-other
	if code, _ := errors.AsType[*apperror.Error](ended); code == nil || code.Code() != entcore.CodeConcurrency {
		ended, survivor = survivor, ended
	}
	wantError(t, ended, apperror.Conflict, entcore.CodeConcurrency)
	// The one that was ended keeps its book's name.
	wantError(t, survivor, apperror.Conflict, booksshared.CodeNameTaken)
}

// PostgreSQL sends the first row before it waits for the second.
func TestADeadlockAfterTheFirstRowIsAConflict(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	for _, name := range []string{"Dune", "Emma"} {
		a.create(t.Context(), t, name)
	}
	driver := entcore.NewDriver(a.db)
	holder, err := a.db.BeginTx(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	// The other one looks for the deadlock first.
	for _, statement := range []string{"SET LOCAL deadlock_timeout = '1min'", "UPDATE books_books SET name = name WHERE name = 'Emma'"} {
		if _, err := holder.ExecContext(t.Context(), statement); err != nil {
			t.Fatal(err)
		}
	}
	reader := make(chan error, 1)
	go func() {
		reader <- a.uow.Do(t.Context(), func(ctx context.Context) error {
			var rows entsql.Rows
			if err := driver.Query(ctx, "SELECT name FROM books_books ORDER BY name FOR UPDATE", []any{}, &rows); err != nil {
				return err
			}
			var names []string
			return errors.Join(entsql.ScanSlice(rows, &names), rows.Close())
		})
	}()
	testkit.WaitForLocks(t, a.db, 1, "books_books")
	if _, err := holder.ExecContext(t.Context(), "UPDATE books_books SET name = name WHERE name = 'Dune'"); err != nil {
		t.Errorf("lock the other book: %v", err)
	}
	if err := holder.Rollback(); err != nil {
		t.Error(err)
	}
	wantError(t, <-reader, apperror.Conflict, entcore.CodeConcurrency)
}

func TestASerializationFailureIsAConflict(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	id := a.create(t.Context(), t, "Dune")
	outside := t.Context()
	err := a.uow.Do(outside, func(ctx context.Context) error {
		tx, _ := uow.Tx(ctx)
		if _, err := tx.ExecContext(ctx, "SET TRANSACTION ISOLATION LEVEL REPEATABLE READ"); err != nil {
			return err
		}
		if _, err := a.books.Get(ctx, id); err != nil {
			return err
		}
		if err := a.books.Rename(outside, id, "Emma", alice); err != nil {
			return err
		}
		return a.books.Rename(ctx, id, "Persuasion", alice)
	})
	wantError(t, err, apperror.Conflict, entcore.CodeConcurrency)
}

func TestTextThatPostgreSQLCannotStoreIsAValidationError(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	for _, name := range []string{"Du\x00ne", "Du\xffne"} {
		_, err := a.books.Create(t.Context(), name, alice)
		wantError(t, err, apperror.Validation, entcore.CodeInvalidText)
	}
}

func TestOtherErrorsAreLeftAlone(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	var rows entsql.Rows
	err := entcore.NewDriver(a.db).Query(t.Context(), "SELECT * FROM nothing", []any{}, &rows)
	if err == nil || apperror.HTTPStatus(err) != http.StatusInternalServerError || entcore.Violates(err, "") {
		t.Errorf("a missing table gave %v", err)
	}
}

func TestWritingOutsideAUnitOfWorkFails(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	driver := entcore.NewDriver(a.db)
	const insert = "INSERT INTO books_books (id, created_at, name) VALUES (uuidv7(), now(), 'Dune') RETURNING id"

	if err := driver.Exec(t.Context(), insert, []any{}, nil); !errors.Is(err, uow.ErrNoUnitOfWork) {
		t.Errorf("Exec returned %v, want %v", err, uow.ErrNoUnitOfWork)
	}
	var rows entsql.Rows
	if err := driver.Query(t.Context(), insert, []any{}, &rows); !errors.Is(err, uow.ErrNoUnitOfWork) {
		t.Errorf("Query returned %v, want %v", err, uow.ErrNoUnitOfWork)
	}
	if _, err := driver.Tx(t.Context()); !errors.Is(err, uow.ErrNoUnitOfWork) {
		t.Errorf("Tx returned %v, want %v", err, uow.ErrNoUnitOfWork)
	}
	wantCounts(t.Context(), t, a, 0, 0)
}
