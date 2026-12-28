// Package uow runs the work of a use case in one PostgreSQL transaction, carried
// by the context, with the events it raises. It is the counterpart of ABP's
// Volo.Abp.Uow.
package uow

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"sync"

	"github.com/cairn-go/cairn/events"
)

// ErrNoUnitOfWork is returned when the context carries no running unit of work.
var ErrNoUnitOfWork = errors.New("uow: no unit of work is running")

// A Runner runs work in units of work. An application makes one and gives it to
// its services. It is safe for concurrent use.
type Runner struct {
	db     *sql.DB
	bus    *events.Bus
	logger *slog.Logger
}

// New returns a runner that opens its transactions on db, gives events to bus
// and logs the failures that Do does not return.
func New(db *sql.DB, bus *events.Bus, logger *slog.Logger) *Runner {
	return &Runner{db: db, bus: bus, logger: logger}
}

// Do runs fn in a transaction, then the handlers of the events added to it,
// those that handlers add included, and commits. If any of them fails or
// panics, or if ctx is cancelled before the commit begins, everything is rolled
// back and Do returns the error. The work registered with [OnCompleted] runs
// last, once committed. Only if the connection is lost during the commit does an
// error leave open whether it was done.
//
// The transaction is in the context fn receives: work done with another context
// is outside of it. Do called with that context joins the running unit of work,
// and only the outermost Do handles the events and commits. When a nested Do
// fails, nothing is committed, even if its caller ignores the error.
func (r *Runner) Do(ctx context.Context, fn func(ctx context.Context) error) error {
	if unit, ok := current(ctx); ok {
		return unit.join(ctx, fn)
	}

	completed, err := r.commit(ctx, fn)
	if err != nil {
		return err
	}
	// The caller may be gone, but what it asked for is done: finish it.
	after := context.WithoutCancel(ctx)
	for _, work := range completed {
		if err := work(after); err != nil {
			r.logger.ErrorContext(after, "uow: work after the commit failed", "error", err)
		}
	}
	return nil
}

// commit runs fn and the event handlers in a transaction and commits it. It
// returns the work to run after the commit.
func (r *Runner) commit(ctx context.Context, fn func(ctx context.Context) error) (completed []func(ctx context.Context) error, err error) {
	// Waiting for a connection ends with ctx, but the transaction does not: a
	// commit interrupted halfway may be done or not. handle checks ctx before it.
	conn, err := r.db.Conn(ctx)
	if err != nil {
		return nil, fmt.Errorf("uow: get a connection: %w", err)
	}
	defer func() {
		if err := conn.Close(); err != nil {
			r.logger.WarnContext(ctx, "uow: giving the connection back failed", "error", err)
		}
	}()
	tx, err := conn.BeginTx(context.WithoutCancel(ctx), nil)
	if err != nil {
		return nil, fmt.Errorf("uow: begin the transaction: %w", err)
	}
	unit := &unitOfWork{tx: tx}
	defer func() {
		unit.finish()
		// PostgreSQL rolls back by itself when the connection is lost, which is
		// what cancelling ctx during a query does.
		if err := tx.Rollback(); err != nil && !errors.Is(err, sql.ErrTxDone) && ctx.Err() == nil {
			r.logger.WarnContext(ctx, "uow: rolling back failed", "error", err)
		}
	}()

	if err := r.handle(context.WithValue(ctx, contextKey{}, unit), unit, fn); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("uow: commit: %w", err)
	}
	return unit.completed, nil
}

// handle runs fn, then the event handlers until no event is left. It returns nil
// only if everything may be committed.
func (r *Runner) handle(ctx context.Context, unit *unitOfWork, fn func(ctx context.Context) error) error {
	if err := fn(ctx); err != nil {
		return err
	}
	for {
		if err := unit.failure(); err != nil {
			return fmt.Errorf("uow: not committed, a nested unit of work failed: %w", err)
		}
		if err := ctx.Err(); err != nil {
			return fmt.Errorf("uow: not committed: %w", err)
		}
		event, ok := unit.nextEvent()
		if !ok {
			return nil
		}
		if err := r.bus.Publish(ctx, event); err != nil {
			return err
		}
	}
}

// Tx returns the transaction of the unit of work running in ctx, if there is
// one. It is for cairn/entcore, which binds the modules' ent clients to it: only
// Do commits it or rolls it back.
func Tx(ctx context.Context) (*sql.Tx, bool) {
	unit, ok := current(ctx)
	if !ok {
		return nil, false
	}
	return unit.tx, true
}

// AddEvents hands domain events over to the unit of work running in ctx, which
// has them handled before it commits, in the order they were added. Whoever
// saves an aggregate gives it what the aggregate's TakeEvents returns. It fails
// with [ErrNoUnitOfWork] if none is running.
func AddEvents(ctx context.Context, domainEvents ...any) error {
	return update(ctx, func(unit *unitOfWork) { unit.events = append(unit.events, domainEvents...) })
}

// OnCompleted registers work to run once the unit of work running in ctx is
// committed, and never if it is rolled back. It is for what a rollback cannot
// undo, such as deleting a blob or sending an email. The work runs before the
// outermost Do returns, in the order of registration, with a context that has no
// transaction and is not cancelled with the caller's. An error is logged,
// undoes nothing and does not stop the following work; a panic does, and reaches
// the caller of Do. OnCompleted fails with [ErrNoUnitOfWork] if none is running.
func OnCompleted(ctx context.Context, work func(ctx context.Context) error) error {
	return update(ctx, func(unit *unitOfWork) { unit.completed = append(unit.completed, work) })
}

type contextKey struct{}

// A unitOfWork is what the context carries. The mutex lets the work use several
// goroutines.
type unitOfWork struct {
	tx *sql.Tx

	mu        sync.Mutex
	finished  bool
	failed    error                             // why a nested Do failed, if one did
	events    []any                             // still to be handled
	completed []func(ctx context.Context) error // to run after the commit
}

// current returns the unit of work of ctx, unless it is finished: a context may
// outlive the Do that made it.
func current(ctx context.Context) (*unitOfWork, bool) {
	unit, ok := ctx.Value(contextKey{}).(*unitOfWork)
	if !ok {
		return nil, false
	}
	unit.mu.Lock()
	defer unit.mu.Unlock()
	return unit, !unit.finished
}

// update changes the running unit of work of ctx.
func update(ctx context.Context, change func(unit *unitOfWork)) error {
	unit, ok := ctx.Value(contextKey{}).(*unitOfWork)
	if !ok {
		return ErrNoUnitOfWork
	}
	unit.mu.Lock()
	defer unit.mu.Unlock()
	if unit.finished {
		return ErrNoUnitOfWork
	}
	change(unit)
	return nil
}

var errPanicked = errors.New("it panicked")

// join runs the function of a nested Do.
func (u *unitOfWork) join(ctx context.Context, fn func(ctx context.Context) error) error {
	err := errPanicked // unless fn returns
	defer func() { u.fail(err) }()
	err = fn(ctx)
	return err
}

// fail records the outcome of a nested Do, keeping the first failure: the failed
// work may be half done, so nothing may be committed any more.
func (u *unitOfWork) fail(err error) {
	u.mu.Lock()
	defer u.mu.Unlock()
	if u.failed == nil {
		u.failed = err
	}
}

func (u *unitOfWork) failure() error {
	u.mu.Lock()
	defer u.mu.Unlock()
	return u.failed
}

// nextEvent takes the oldest event not handled yet.
func (u *unitOfWork) nextEvent() (event any, ok bool) {
	u.mu.Lock()
	defer u.mu.Unlock()
	if len(u.events) == 0 {
		return nil, false
	}
	event, u.events = u.events[0], u.events[1:]
	return event, true
}

func (u *unitOfWork) finish() {
	u.mu.Lock()
	defer u.mu.Unlock()
	u.finished = true
}
