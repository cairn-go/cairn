package entcore

import (
	"context"
	"database/sql"
	"strings"

	"entgo.io/ent/dialect"
	entsql "entgo.io/ent/dialect/sql"

	"github.com/cairn-go/cairn/uow"
)

// A Driver runs the statements of an ent client in the unit of work of the
// context of each call. A module makes one client on it, for the whole life of
// the application:
//
//	client := gen.NewClient(gen.Driver(entcore.NewDriver(db)))
//
// Several clients called with the same context thus share one transaction, which
// only the unit of work commits or rolls back. Outside of a unit of work, a
// SELECT reads what is committed, and anything else fails with
// [uow.ErrNoUnitOfWork].
//
// It returns PostgreSQL's violations, and the changes that it gives up because of
// another one, as application errors: see [Violates] and [CodeConcurrency].
type Driver struct {
	db *sql.DB
}

var _ dialect.Driver = (*Driver)(nil)

// NewDriver returns a driver on the database of the application's units of work.
func NewDriver(db *sql.DB) *Driver { return &Driver{db: db} }

// Exec implements [dialect.ExecQuerier].
func (d *Driver) Exec(ctx context.Context, query string, args, v any) error {
	conn, err := d.conn(ctx, query)
	if err != nil {
		return err
	}
	return translate(entsql.Conn{ExecQuerier: conn}.Exec(ctx, query, args, v))
}

// Query implements [dialect.ExecQuerier]. PostgreSQL ends a statement that writes
// before it sends the first of its rows, so no violation comes later than here. One
// that locks rows may fail after some of them.
func (d *Driver) Query(ctx context.Context, query string, args, v any) error {
	conn, err := d.conn(ctx, query)
	if err != nil {
		return err
	}
	if err := (entsql.Conn{ExecQuerier: conn}).Query(ctx, query, args, v); err != nil {
		return translate(err)
	}
	if rows, ok := v.(*entsql.Rows); ok {
		rows.ColumnScanner = translatedRows{rows.ColumnScanner}
	}
	return nil
}

// translatedRows translates the error that ends the rows too early.
type translatedRows struct{ entsql.ColumnScanner }

func (r translatedRows) Err() error { return translate(r.ColumnScanner.Err()) }

// ExecContext runs a statement written by hand, through the method of the same
// name of the generated client.
func (d *Driver) ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error) {
	conn, err := d.conn(ctx, query)
	if err != nil {
		return nil, err
	}
	result, err := conn.ExecContext(ctx, query, args...)
	return result, translate(err)
}

// QueryContext runs a query written by hand, through the method of the same name
// of the generated client. An error that comes after the first row is PostgreSQL's
// own: only [Driver.Query] translates it.
func (d *Driver) QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error) {
	conn, err := d.conn(ctx, query)
	if err != nil {
		return nil, err
	}
	rows, err := conn.QueryContext(ctx, query, args...)
	return rows, translate(err)
}

// Tx implements [dialect.Driver] for ent, which wants a transaction around the
// statements of one save. That of the unit of work already is: committing or
// rolling back what Tx returns does nothing.
func (d *Driver) Tx(ctx context.Context) (dialect.Tx, error) {
	if _, ok := uow.Tx(ctx); !ok {
		return nil, uow.ErrNoUnitOfWork
	}
	return dialect.NopTx(d), nil
}

// Close does nothing: whoever opened the database closes it.
func (d *Driver) Close() error { return nil }

// Dialect implements [dialect.Driver].
func (d *Driver) Dialect() string { return dialect.Postgres }

// conn returns what runs the query: the transaction of ctx or, to read, the
// database.
func (d *Driver) conn(ctx context.Context, query string) (entsql.ExecQuerier, error) {
	if tx, ok := uow.Tx(ctx); ok {
		return tx, nil
	}
	if !strings.HasPrefix(strings.TrimSpace(query), "SELECT") {
		return nil, uow.ErrNoUnitOfWork
	}
	return d.db, nil
}
