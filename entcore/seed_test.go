package entcore_test

import (
	"context"
	"database/sql"
	"errors"
	"log/slog"
	"testing"
	"time"

	"github.com/cairn-go/cairn/ddd"
	"github.com/cairn-go/cairn/entcore"
	"github.com/cairn-go/cairn/entcore/testdata/modules/books"
	"github.com/cairn-go/cairn/events"
	"github.com/cairn-go/cairn/module"
	"github.com/cairn-go/cairn/testkit"
	"github.com/cairn-go/cairn/uow"
)

// newSeeded returns the sample module books, migrated on db, and what seeds it with
// the other modules. The module looks for its first book before it creates it.
func newSeeded(t *testing.T, db *sql.DB, others ...module.Module) (catalogue *books.Module, seed func() error) {
	t.Helper()
	runner := uow.New(db, events.NewBus(), slog.New(slog.DiscardHandler))
	catalogue, err := books.New(books.Config{DB: db, UnitOfWork: runner, Now: time.Now, FirstBook: "The first book"})
	if err != nil {
		t.Fatal(err)
	}
	app, err := module.Compose(append([]module.Module{catalogue}, others...)...)
	if err != nil {
		t.Fatal(err)
	}
	if err := entcore.Migrate(t.Context(), db, app, slog.New(slog.DiscardHandler)); err != nil {
		t.Fatalf("Migrate: %v", err)
	}
	return catalogue, func() error { return entcore.Seed(t.Context(), runner, app) }
}

func wantBooks(t *testing.T, catalogue *books.Module, want int64) {
	t.Helper()
	page, err := catalogue.Books().GetList(t.Context(), ddd.PagedAndSortedResultRequestDto{MaxResultCount: 10})
	if err != nil {
		t.Fatalf("list the books: %v", err)
	}
	if page.TotalCount != want {
		t.Errorf("there are %d books, want %d", page.TotalCount, want)
	}
}

func TestAFailedSeederLeavesNoData(t *testing.T) {
	t.Parallel()
	failing := fakeModule{Name: "failing", Seeders: []module.Seeder{func(context.Context) error { return errStop }}}
	catalogue, seed := newSeeded(t, newDatabase(t), failing)
	if err := seed(); !errors.Is(err, errStop) {
		t.Fatalf("Seed returned %v, want %v", err, errStop)
	}
	wantBooks(t, catalogue, 0)
}

// The first host is still seeding when the second one starts: the book of the first is
// there, but not committed.
func TestHostsThatStartTogetherSeedOnce(t *testing.T) {
	t.Parallel()
	db := newDatabase(t)
	seeding, finish := make(chan struct{}), make(chan struct{})
	slow := fakeModule{Name: "slow", Seeders: []module.Seeder{func(context.Context) error {
		close(seeding)
		<-finish
		return nil
	}}}
	catalogue, seedFirst := newSeeded(t, db, slow)
	_, seedSecond := newSeeded(t, db)

	first, second := make(chan error, 1), make(chan error, 1)
	go func() { first <- seedFirst() }()
	select {
	case <-seeding:
	case err := <-first:
		t.Fatalf("Seed of the first host ended before its last seeder: %v", err)
	}
	go func() { second <- seedSecond() }()
	testkit.WaitForLocks(t, db, 1, "pg_advisory_xact_lock")
	close(finish)

	if err := errors.Join(<-first, <-second); err != nil {
		t.Errorf("Seed: %v", err)
	}
	wantBooks(t, catalogue, 1)
}
