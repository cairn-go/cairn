package entcore

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/cairn-go/cairn/uow"
)

// RequireUnitOfWork fails with [uow.ErrNoUnitOfWork] when no unit of work is running.
// A repository method that locks rows (ForUpdate, ForShare) starts with it: outside of
// a unit of work, the lock would end at once, without an error.
func RequireUnitOfWork(ctx context.Context) error {
	if _, running := uow.Tx(ctx); !running {
		return uow.ErrNoUnitOfWork
	}
	return nil
}

// LockKey waits until no other unit of work holds the key, and holds it until this one
// ends. It is for what has no row to lock yet. The database has one set of keys: start
// them with the name of a table of the module, as in "identity_users:…". The client is
// the module's generated one.
func LockKey(ctx context.Context, client interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
}, key string,
) error {
	if err := RequireUnitOfWork(ctx); err != nil {
		return err
	}
	if _, err := client.ExecContext(ctx, "SELECT pg_advisory_xact_lock(hashtextextended($1::text, 0))", key); err != nil {
		return fmt.Errorf("entcore: lock a key: %w", err)
	}
	return nil
}
