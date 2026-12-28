package entcore_test

import (
	"context"
	"database/sql"
	"errors"
	"log/slog"
	"testing"
	"time"
	"uuid"

	"github.com/google/go-cmp/cmp"

	"github.com/cairn-go/cairn/apperror"
	"github.com/cairn-go/cairn/ddd"
	"github.com/cairn-go/cairn/entcore"
	"github.com/cairn-go/cairn/entcore/testdata/modules/books"
	bookscontracts "github.com/cairn-go/cairn/entcore/testdata/modules/books/contracts"
	booksshared "github.com/cairn-go/cairn/entcore/testdata/modules/books/shared"
	"github.com/cairn-go/cairn/entcore/testdata/modules/loans"
	loanscontracts "github.com/cairn-go/cairn/entcore/testdata/modules/loans/contracts"
	"github.com/cairn-go/cairn/events"
	"github.com/cairn-go/cairn/module"
	"github.com/cairn-go/cairn/uow"
)

var (
	errStop = errors.New("stop")
	alice   = uuid.MustParse("0197a000-0000-7000-8000-00000000000a")
)

// An app is what a host makes of the two modules of testdata.
type app struct {
	db    *sql.DB
	bus   *events.Bus
	uow   *uow.Runner
	books bookscontracts.BookAppService
	loans loanscontracts.LoanAppService
	now   time.Time // moved by the tests
}

func newApp(t *testing.T) *app {
	t.Helper()
	db, bus := newDatabase(t), events.NewBus()
	a := &app{
		db: db, bus: bus, uow: uow.New(db, bus, slog.New(slog.DiscardHandler)),
		now: time.Date(2026, 12, 22, 10, 0, 0, 0, time.FixedZone("Paris", 3600)),
	}
	now := func() time.Time { return a.now }
	booksModule, err := books.New(books.Config{DB: db, UnitOfWork: a.uow, Now: now, FirstBook: "The first book"})
	if err != nil {
		t.Fatal(err)
	}
	loansModule, err := loans.New(loans.Config{DB: db, UnitOfWork: a.uow, Now: now})
	if err != nil {
		t.Fatal(err)
	}
	composed, err := module.Compose(booksModule, loansModule)
	if err != nil {
		t.Fatal(err)
	}
	if err := entcore.Migrate(t.Context(), db, composed, slog.New(slog.DiscardHandler)); err != nil {
		t.Fatalf("Migrate: %v", err)
	}
	a.books, a.loans = booksModule.Books(), loansModule.Loans()
	return a
}

func (a *app) create(ctx context.Context, t *testing.T, name string) uuid.UUID {
	t.Helper()
	id, err := a.books.Create(ctx, name, alice)
	if err != nil {
		t.Fatalf("create the book %s: %v", name, err)
	}
	return id
}

func (a *app) names(ctx context.Context, t *testing.T, sorting string, skipCount, maxResultCount int) (names []string, total int64) {
	t.Helper()
	page, err := a.books.GetList(ctx, ddd.PagedAndSortedResultRequestDto{
		SkipCount: skipCount, MaxResultCount: maxResultCount, Sorting: sorting,
	})
	if err != nil {
		t.Fatalf("list the books: %v", err)
	}
	names = []string{}
	for i := range page.Items {
		names = append(names, page.Items[i].Name)
	}
	return names, page.TotalCount
}

func wantError(t *testing.T, err error, kind apperror.Kind, code string) {
	t.Helper()
	appErr, ok := errors.AsType[*apperror.Error](err)
	if !ok || appErr.Kind() != kind || appErr.Code() != code {
		t.Errorf("the error is %v, want a %s error with the code %s", err, kind, code)
	}
}

// wantCounts checks what is committed, unless ctx has a unit of work.
func wantCounts(ctx context.Context, t *testing.T, a *app, wantBooks int64, wantLoans int) {
	t.Helper()
	_, gotBooks := a.names(ctx, t, "", 0, 10)
	gotLoans, err := a.loans.Count(ctx, "Bob")
	if err != nil {
		t.Fatal(err)
	}
	if gotBooks != wantBooks || gotLoans != wantLoans {
		t.Errorf("there are %d books and %d loans, want %d and %d", gotBooks, gotLoans, wantBooks, wantLoans)
	}
}

func TestTwoModulesCommitTogether(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	err := a.uow.Do(t.Context(), func(ctx context.Context) error {
		return a.loans.Lend(ctx, a.create(ctx, t, "Dune"), "Bob")
	})
	if err != nil {
		t.Fatalf("Do: %v", err)
	}
	wantCounts(t.Context(), t, a, 1, 1)
}

func TestTwoModulesRollBackTogether(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	outside := t.Context()
	err := a.uow.Do(outside, func(ctx context.Context) error {
		if err := a.loans.Lend(ctx, a.create(ctx, t, "Dune"), "Bob"); err != nil {
			return err
		}
		// Each sees what the other module's transaction wrote, nobody else does.
		if lent, err := a.loans.Count(ctx, "Bob"); lent != 1 || err != nil {
			t.Errorf("the unit of work sees %d loans, %v, want 1", lent, err)
		}
		wantCounts(outside, t, a, 0, 0)
		return errStop
	})
	if !errors.Is(err, errStop) {
		t.Fatalf("Do returned %v, want %v", err, errStop)
	}
	wantCounts(t.Context(), t, a, 0, 0)
}

func TestHandWrittenSQLIsInTheUnitOfWork(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	if err := a.loans.Lend(t.Context(), uuid.NewV7(), "Bob"); err != nil {
		t.Fatal(err)
	}
	err := a.uow.Do(t.Context(), func(ctx context.Context) error {
		if err := a.loans.RenameBorrower(ctx, "Bob", "Carol", alice); err != nil {
			return err
		}
		if renamed, err := a.loans.Count(ctx, "Carol"); renamed != 1 || err != nil {
			t.Errorf("%d loans were renamed, %v, want 1", renamed, err)
		}
		tx, _ := uow.Tx(ctx)
		var by uuid.UUID
		if err := tx.QueryRowContext(ctx, "SELECT updated_by FROM loans_loans").Scan(&by); err != nil || by != alice {
			t.Errorf("the loan was updated by %v, %v, want %v", by, err, alice)
		}
		return errStop
	})
	if !errors.Is(err, errStop) {
		t.Fatalf("Do returned %v, want %v", err, errStop)
	}
	wantCounts(t.Context(), t, a, 0, 1)
}

func TestTheEventsOfASavedAggregateAreHandled(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	var renamed []string
	events.Subscribe(a.bus, func(_ context.Context, event booksshared.BookRenamed) error {
		renamed = append(renamed, event.Name)
		return nil
	})
	if err := a.books.Rename(t.Context(), a.create(t.Context(), t, "Dune"), "Dune Messiah", alice); err != nil {
		t.Fatalf("Rename: %v", err)
	}
	if want := []string{"Dune Messiah"}; !cmp.Equal(renamed, want) {
		t.Errorf("the events were %q, want %q", renamed, want)
	}
}

func TestAnAggregateIsReadAsItWasSaved(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ctx := t.Context()
	id := a.create(ctx, t, "Dune")
	created := a.now
	want := bookscontracts.BookDto{ID: id, Name: "Dune", Reviews: []string{}, CreatedAt: created.UTC(), CreatedBy: alice}
	wantBook(t, a, want)

	a.now = created.Add(time.Hour)
	for _, text := range []string{"Long", "Good"} {
		if err := a.books.Review(ctx, id, text, alice); err != nil {
			t.Fatalf("Review: %v", err)
		}
	}
	want.Reviews, want.UpdatedAt, want.UpdatedBy = []string{"Long", "Good"}, a.now.UTC(), alice
	wantBook(t, a, want)

	// The application itself: nobody.
	if err := a.books.Rename(ctx, id, "Dune Messiah", uuid.Nil()); err != nil {
		t.Fatalf("Rename: %v", err)
	}
	want.Name, want.UpdatedBy = "Dune Messiah", uuid.Nil()
	wantBook(t, a, want)
}

// wantBook also compares the locations of the times, which must be UTC.
func wantBook(t *testing.T, a *app, want bookscontracts.BookDto) {
	t.Helper()
	got, err := a.books.Get(t.Context(), want.ID)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	sameTime := cmp.Comparer(func(x, y time.Time) bool { return x.Equal(y) && x.Location() == y.Location() })
	if diff := cmp.Diff(want, got, sameTime); diff != "" {
		t.Errorf("the book differs (-want +got):\n%s", diff)
	}
}

func TestASoftDeletedAggregateIsKeptButNotFound(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ctx := t.Context()
	id := a.create(ctx, t, "Dune")
	if err := a.books.Delete(ctx, id, alice); err != nil {
		t.Fatalf("Delete: %v", err)
	}

	_, err := a.books.Get(ctx, id)
	wantError(t, err, apperror.NotFound, booksshared.CodeBookNotFound)
	var at time.Time
	var by uuid.UUID
	if err := a.db.QueryRowContext(ctx, "SELECT deleted_at, deleted_by FROM books_books WHERE id = $1", id).Scan(&at, &by); err != nil {
		t.Fatalf("read the row: %v", err)
	}
	if !at.Equal(a.now) || by != alice {
		t.Errorf("deleted at %v by %v, want %v by %v", at, by, a.now, alice)
	}
	a.create(ctx, t, "Dune") // its name is free again
}

func TestPagesAreSortedAndCounted(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	for _, name := range []string{"B", "C", "A"} {
		a.create(t.Context(), t, name)
		a.now = a.now.Add(time.Minute)
	}
	tests := map[string]struct {
		sorting             string
		skipCount, maxCount int
		want                []string
	}{
		"by default":     {"", 0, 10, []string{"A", "B", "C"}},
		"descending":     {"name desc", 0, 10, []string{"C", "B", "A"}},
		"by a date":      {"createdAt", 0, 10, []string{"B", "C", "A"}},
		"by two fields":  {" createdAt DESC , name ASC ", 0, 10, []string{"A", "C", "B"}},
		"the first page": {"", 0, 2, []string{"A", "B"}},
		"the last page":  {"", 2, 2, []string{"C"}},
		"after the end":  {"", 5, 2, []string{}},
		"only the total": {"", 0, 0, []string{}},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			got, total := a.names(t.Context(), t, test.sorting, test.skipCount, test.maxCount)
			if !cmp.Equal(got, test.want) || total != 3 {
				t.Errorf("got %q of %d, want %q of 3", got, total, test.want)
			}
		})
	}
}

// Books created at the same time keep one order, or pages would repeat some.
func TestEqualRowsAreSortedByID(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	for _, name := range []string{"C", "B", "A"} {
		a.create(t.Context(), t, name)
	}
	if got, _ := a.names(t.Context(), t, "createdAt DESC", 0, 10); !cmp.Equal(got, []string{"C", "B", "A"}) {
		t.Errorf("got %q, want them by id", got)
	}
}

func TestSortingRefusesWhatTheRepositoryDoesNotName(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	for _, sorting := range []string{"deleted_by", "Name", "name up", "name,,createdAt", "name DESC DESC", "lower(name)", "name; DROP TABLE books_books", ","} {
		_, err := a.books.GetList(t.Context(), ddd.PagedAndSortedResultRequestDto{MaxResultCount: 10, Sorting: sorting})
		wantError(t, err, apperror.Validation, entcore.CodeInvalidSorting)
	}
}
