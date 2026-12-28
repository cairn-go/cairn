package uow_test

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/cairn-go/cairn/ddd"
	"github.com/cairn-go/cairn/events"
	"github.com/cairn-go/cairn/uow"
)

var errRefused = errors.New("refused")

func TestDoCommitsEverythingTogether(t *testing.T) {
	runner, _ := newRunner(t)

	err := runner.Do(t.Context(), func(ctx context.Context) error {
		if err := insertBook(ctx, t.Name()+" Emma"); err != nil {
			return err
		}
		wantBooks(ctx, t, 0)
		return insertBook(ctx, t.Name()+" Persuasion")
	})
	if err != nil {
		t.Fatalf("Do: %v", err)
	}

	wantBooks(t.Context(), t, 2)
}

func TestDoRollsBackWhenAStepFails(t *testing.T) {
	runner, _ := newRunner(t)

	err := runner.Do(t.Context(), func(ctx context.Context) error {
		if err := insertBook(ctx, t.Name()); err != nil {
			return err
		}
		return errRefused
	})

	if !errors.Is(err, errRefused) {
		t.Errorf("Do: %v, want %v", err, errRefused)
	}
	wantBooks(t.Context(), t, 0)
}

func TestDoRollsBackWhenAStepPanics(t *testing.T) {
	runner, _ := newRunner(t)

	func() {
		defer func() {
			if got := recover(); got != "bug" {
				t.Errorf("recovered %v, want the panic of the step", got)
			}
		}()
		err := runner.Do(t.Context(), func(ctx context.Context) error {
			if err := insertBook(ctx, t.Name()); err != nil {
				return err
			}
			panic("bug")
		})
		t.Errorf("Do returned %v, want a panic", err)
	}()

	wantBooks(t.Context(), t, 0)
	if open := db.Stats().InUse; open != 0 {
		t.Errorf("%d connections are still in use, want none", open)
	}
}

func TestDoFailsWhenTheCommitFails(t *testing.T) {
	runner, _ := newRunner(t)

	err := runner.Do(t.Context(), func(ctx context.Context) error {
		if err := insertBook(ctx, t.Name()); err != nil {
			return err
		}
		return insertBook(ctx, t.Name())
	})

	if err == nil {
		t.Error("Do succeeded, want the violation found by the commit")
	}
	wantBooks(t.Context(), t, 0)
}

func TestDoFailsWhenAnSQLErrorIsIgnored(t *testing.T) {
	runner, _ := newRunner(t)

	err := runner.Do(t.Context(), func(ctx context.Context) error {
		if err := insertBook(ctx, t.Name()); err != nil {
			return err
		}
		tx, _ := uow.Tx(ctx)
		if _, err := tx.ExecContext(ctx, "SELECT 1/0"); err == nil {
			t.Error("the division by zero succeeded")
		}
		return nil
	})

	if err == nil {
		t.Error("Do succeeded, though PostgreSQL rolled back")
	}
	wantBooks(t.Context(), t, 0)
}

func TestDoRollsBackWhenTheContextIsCancelled(t *testing.T) {
	runner, _ := newRunner(t)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	err := runner.Do(ctx, func(ctx context.Context) error {
		if err := insertBook(ctx, t.Name()); err != nil {
			return err
		}
		cancel()
		return nil
	})

	if !errors.Is(err, context.Canceled) {
		t.Errorf("Do: %v, want %v", err, context.Canceled)
	}
	wantBooks(t.Context(), t, 0)
}

func TestACommitThatHasBegunIsNotCancelled(t *testing.T) {
	runner, _ := newRunner(t)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	wait := duringSlowCommit(t, cancel)
	defer wait()
	var completed bool

	err := runner.Do(ctx, func(ctx context.Context) error {
		return errors.Join(
			insertBook(ctx, t.Name()+" slow"),
			uow.OnCompleted(ctx, func(context.Context) error {
				completed = true
				return nil
			}),
		)
	})
	if err != nil {
		t.Errorf("Do: %v, want the commit to end", err)
	}

	if !completed {
		t.Error("the work after the commit did not run")
	}
	wantBooks(t.Context(), t, 1)
}

func TestThereIsNoTransactionOutsideDo(t *testing.T) {
	runner, _ := newRunner(t)
	var inside context.Context
	err := runner.Do(t.Context(), func(ctx context.Context) error {
		inside = ctx
		return nil
	})
	if err != nil {
		t.Fatalf("Do: %v", err)
	}

	for name, ctx := range map[string]context.Context{"before": t.Context(), "after": inside} {
		if _, ok := uow.Tx(ctx); ok {
			t.Errorf("%s Do, the context has a transaction", name)
		}
	}
}

func TestANestedDoJoinsTheRunningUnitOfWork(t *testing.T) {
	runner, _ := newRunner(t)

	err := runner.Do(t.Context(), func(ctx context.Context) error {
		outer, _ := uow.Tx(ctx)
		err := runner.Do(ctx, func(ctx context.Context) error {
			if inner, _ := uow.Tx(ctx); inner != outer {
				t.Error("the nested Do has a transaction of its own")
			}
			return insertBook(ctx, t.Name()+" Emma")
		})
		if err != nil {
			return err
		}
		wantBooks(ctx, t, 0)
		return insertBook(ctx, t.Name()+" Persuasion")
	})
	if err != nil {
		t.Fatalf("Do: %v", err)
	}

	wantBooks(t.Context(), t, 2)
}

func TestAFailureAfterANestedDoRollsItBack(t *testing.T) {
	runner, _ := newRunner(t)

	err := runner.Do(t.Context(), func(ctx context.Context) error {
		err := runner.Do(ctx, func(ctx context.Context) error {
			return insertBook(ctx, t.Name())
		})
		if err != nil {
			return err
		}
		return errRefused
	})

	if !errors.Is(err, errRefused) {
		t.Errorf("Do: %v, want %v", err, errRefused)
	}
	wantBooks(t.Context(), t, 0)
}

func TestAFailedNestedDoRollsEverythingBackEvenIfIgnored(t *testing.T) {
	tests := map[string]func(ctx context.Context, t *testing.T, runner *uow.Runner) error{
		"error": func(ctx context.Context, t *testing.T, runner *uow.Runner) error {
			return runner.Do(ctx, func(ctx context.Context) error {
				return errors.Join(insertBook(ctx, t.Name()+" Emma"), errRefused)
			})
		},
		"panic": func(ctx context.Context, t *testing.T, runner *uow.Runner) error {
			defer func() {
				if got := recover(); got != "bug" {
					t.Errorf("recovered %v, want the panic of the nested work", got)
				}
			}()
			return runner.Do(ctx, func(context.Context) error { panic("bug") })
		},
	}
	for name, nested := range tests {
		t.Run(name, func(t *testing.T) {
			runner, _ := newRunner(t)

			err := runner.Do(t.Context(), func(ctx context.Context) error {
				if err := nested(ctx, t, runner); name == "error" && !errors.Is(err, errRefused) {
					t.Errorf("nested Do: %v, want %v", err, errRefused)
				}
				return insertBook(ctx, t.Name()+" Persuasion")
			})

			if err == nil {
				t.Error("Do succeeded, want the failure of the nested one")
			}
			if name == "error" && !errors.Is(err, errRefused) {
				t.Errorf("Do: %v, want %v", err, errRefused)
			}
			wantBooks(t.Context(), t, 0)
		})
	}
}

type bookAdded struct{ name string }

// shelf is an aggregate as a module writes it.
type shelf struct{ ddd.Events }

func (s *shelf) add(names ...string) {
	for _, name := range names {
		s.Raise(bookAdded{name: name})
	}
}

func TestEventsAreHandledBeforeTheCommitInTheSameTransaction(t *testing.T) {
	runner, bus := newRunner(t)
	var working *sql.Tx
	var handled int
	events.Subscribe(bus, func(ctx context.Context, event bookAdded) error {
		handled++
		if tx, _ := uow.Tx(ctx); tx != working {
			t.Error("the handler is not in the transaction of the work")
		}
		wantBooks(ctx, t, 0)
		return insertBook(ctx, event.name)
	})

	err := runner.Do(t.Context(), func(ctx context.Context) error {
		working, _ = uow.Tx(ctx)
		if err := uow.AddEvents(ctx, bookAdded{name: t.Name() + " Emma"}); err != nil {
			return err
		}
		if handled != 0 {
			t.Error("the event was handled before the end of the work")
		}
		return insertBook(ctx, t.Name()+" Persuasion")
	})
	if err != nil {
		t.Fatalf("Do: %v", err)
	}

	if handled != 1 {
		t.Errorf("the event was handled %d times, want once", handled)
	}
	wantBooks(t.Context(), t, 2)
}

func TestEventsAreHandledInOrderThoseOfHandlersLast(t *testing.T) {
	runner, bus := newRunner(t)
	var handled []string
	events.Subscribe(bus, func(ctx context.Context, event bookAdded) error {
		handled = append(handled, event.name)
		if event.name != "Emma" && event.name != "Emma's sequel" {
			return nil
		}
		// A handler works as any service does: it joins the unit of work.
		return runner.Do(ctx, func(ctx context.Context) error {
			return uow.AddEvents(ctx, bookAdded{name: event.name + "'s sequel"})
		})
	})

	err := runner.Do(t.Context(), func(ctx context.Context) error {
		var s shelf
		s.add("Emma", "Persuasion")
		return uow.AddEvents(ctx, s.TakeEvents()...)
	})
	if err != nil {
		t.Fatalf("Do: %v", err)
	}

	want := []string{"Emma", "Persuasion", "Emma's sequel", "Emma's sequel's sequel"}
	if !slices.Equal(handled, want) {
		t.Errorf("handled %q, want %q", handled, want)
	}
}

func TestAHandlerErrorRollsEverythingBackAndStopsTheEvents(t *testing.T) {
	runner, bus := newRunner(t)
	var handled []string
	events.Subscribe(bus, func(ctx context.Context, event bookAdded) error {
		handled = append(handled, event.name)
		return errors.Join(insertBook(ctx, t.Name()+" by the handler"), errRefused)
	})

	err := runner.Do(t.Context(), func(ctx context.Context) error {
		if err := uow.AddEvents(ctx, bookAdded{name: "Emma"}, bookAdded{name: "Persuasion"}); err != nil {
			return err
		}
		return insertBook(ctx, t.Name())
	})

	if !errors.Is(err, errRefused) {
		t.Errorf("Do: %v, want %v", err, errRefused)
	}
	if want := []string{"Emma"}; !slices.Equal(handled, want) {
		t.Errorf("handled %q, want %q", handled, want)
	}
	wantBooks(t.Context(), t, 0)
}

func TestEventsAreForgottenWhenTheWorkFails(t *testing.T) {
	runner, bus := newRunner(t)
	events.Subscribe(bus, func(context.Context, bookAdded) error {
		t.Error("the event of a failed work was handled")
		return nil
	})

	err := runner.Do(t.Context(), func(ctx context.Context) error {
		return errors.Join(uow.AddEvents(ctx, bookAdded{name: "Emma"}), errRefused)
	})

	if !errors.Is(err, errRefused) {
		t.Errorf("Do: %v, want %v", err, errRefused)
	}
}

func TestHandlersThatNeverStopRaisingEventsStopWithTheContext(t *testing.T) {
	runner, bus := newRunner(t)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	var handled int
	events.Subscribe(bus, func(ctx context.Context, event bookAdded) error {
		handled++
		if handled == 3 {
			cancel()
		}
		return uow.AddEvents(ctx, event)
	})

	err := runner.Do(ctx, func(ctx context.Context) error {
		return uow.AddEvents(ctx, bookAdded{name: "Emma"})
	})

	if !errors.Is(err, context.Canceled) {
		t.Errorf("Do: %v, want %v", err, context.Canceled)
	}
	if handled != 3 {
		t.Errorf("handled %d events, want 3", handled)
	}
}

func TestWorkAfterTheCommitRunsInOrderOnceCommitted(t *testing.T) {
	runner, bus := newRunner(t)
	var ran []string
	after := func(ctx context.Context, name string) error {
		return uow.OnCompleted(ctx, func(ctx context.Context) error {
			wantBooks(ctx, t, 1)
			ran = append(ran, name)
			return nil
		})
	}
	events.Subscribe(bus, func(ctx context.Context, _ bookAdded) error {
		return after(ctx, "handler")
	})

	err := runner.Do(t.Context(), func(ctx context.Context) error {
		err := runner.Do(ctx, func(ctx context.Context) error { return after(ctx, "nested") })
		if err != nil {
			return err
		}
		if err := after(ctx, "work"); err != nil {
			return err
		}
		if err := uow.AddEvents(ctx, bookAdded{name: "Emma"}); err != nil {
			return err
		}
		return insertBook(ctx, t.Name())
	})
	if err != nil {
		t.Fatalf("Do: %v", err)
	}

	if want := []string{"nested", "work", "handler"}; !slices.Equal(ran, want) {
		t.Errorf("ran %q, want %q", ran, want)
	}
}

func TestWorkAfterTheCommitNeverRunsWhenNothingIsCommitted(t *testing.T) {
	tests := map[string]func(ctx context.Context, runner *uow.Runner, name string) error{
		"the work fails": func(context.Context, *uow.Runner, string) error {
			return errRefused
		},
		"a nested Do fails": func(ctx context.Context, runner *uow.Runner, _ string) error {
			if err := runner.Do(ctx, func(context.Context) error { return errRefused }); err == nil {
				return errors.New("the nested Do succeeded")
			}
			return nil
		},
		"a handler fails": func(ctx context.Context, _ *uow.Runner, _ string) error {
			return uow.AddEvents(ctx, bookAdded{name: "Emma"})
		},
		"the commit fails": func(ctx context.Context, _ *uow.Runner, name string) error {
			return errors.Join(insertBook(ctx, name), insertBook(ctx, name))
		},
	}
	for name, work := range tests {
		t.Run(name, func(t *testing.T) {
			runner, bus := newRunner(t)
			events.Subscribe(bus, func(context.Context, bookAdded) error { return errRefused })

			err := runner.Do(t.Context(), func(ctx context.Context) error {
				err := uow.OnCompleted(ctx, func(context.Context) error {
					t.Error("the work registered for after the commit ran")
					return nil
				})
				if err != nil {
					return err
				}
				return work(ctx, runner, t.Name())
			})

			if err == nil {
				t.Error("Do succeeded, want an error")
			}
			wantBooks(t.Context(), t, 0)
		})
	}
}

func TestAFailureAfterTheCommitIsLoggedAndUndoesNothing(t *testing.T) {
	var logs bytes.Buffer
	runner := newLoggingRunner(t, events.NewBus(), slog.New(slog.NewTextHandler(&logs, nil)))
	var followed bool

	err := runner.Do(t.Context(), func(ctx context.Context) error {
		return errors.Join(
			insertBook(ctx, t.Name()),
			uow.OnCompleted(ctx, func(context.Context) error { return errRefused }),
			uow.OnCompleted(ctx, func(context.Context) error {
				followed = true
				return nil
			}),
		)
	})
	if err != nil {
		t.Errorf("Do: %v, want no error: the work is committed", err)
	}

	if !followed {
		t.Error("the work registered after the failing one did not run")
	}
	if !strings.Contains(logs.String(), errRefused.Error()) {
		t.Errorf("the logs do not hold the failure: %q", logs.String())
	}
	wantBooks(t.Context(), t, 1)
}

func TestWorkAfterTheCommitUsesTheDatabaseInANewUnitOfWork(t *testing.T) {
	runner, _ := newRunner(t)
	write := func(ctx context.Context, title string) {
		err := runner.Do(ctx, func(ctx context.Context) error { return insertBook(ctx, t.Name()+title) })
		if err != nil {
			t.Errorf("Do after the commit: %v", err)
		}
	}

	err := runner.Do(t.Context(), func(finished context.Context) error {
		return uow.OnCompleted(finished, func(after context.Context) error {
			write(after, " Emma")
			write(finished, " Persuasion")
			return nil
		})
	})
	if err != nil {
		t.Fatalf("Do: %v", err)
	}

	wantBooks(t.Context(), t, 2)
}

func TestWorkAfterTheCommitOutlivesTheCallersCancellation(t *testing.T) {
	runner, _ := newRunner(t)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	err := runner.Do(ctx, func(ctx context.Context) error {
		return uow.OnCompleted(ctx, func(ctx context.Context) error {
			cancel()
			if err := ctx.Err(); err != nil {
				t.Errorf("the context of the work after the commit: %v", err)
			}
			return nil
		})
	})
	if err != nil {
		t.Errorf("Do: %v", err)
	}
}

func TestEventsAndWorkAfterTheCommitNeedARunningUnitOfWork(t *testing.T) {
	runner, _ := newRunner(t)
	var inside context.Context
	err := runner.Do(t.Context(), func(ctx context.Context) error {
		inside = ctx
		return nil
	})
	if err != nil {
		t.Fatalf("Do: %v", err)
	}

	for name, ctx := range map[string]context.Context{"before": t.Context(), "after": inside} {
		if err := uow.AddEvents(ctx, bookAdded{name: "Emma"}); !errors.Is(err, uow.ErrNoUnitOfWork) {
			t.Errorf("AddEvents %s Do: %v, want %v", name, err, uow.ErrNoUnitOfWork)
		}
		err := uow.OnCompleted(ctx, func(context.Context) error { return nil })
		if !errors.Is(err, uow.ErrNoUnitOfWork) {
			t.Errorf("OnCompleted %s Do: %v, want %v", name, err, uow.ErrNoUnitOfWork)
		}
	}
}

func TestRunnersAndUnitsOfWorkAreUsedConcurrently(t *testing.T) {
	const parallel, steps = 4, 25
	runner, bus := newRunner(t)
	var handled, completed atomic.Int64
	events.Subscribe(bus, func(context.Context, bookAdded) error {
		handled.Add(1)
		return nil
	})
	work := func(ctx context.Context) error {
		var group sync.WaitGroup
		errs := make([]error, steps)
		for i := range steps {
			group.Go(func() {
				errs[i] = runner.Do(ctx, func(ctx context.Context) error {
					return errors.Join(
						uow.AddEvents(ctx, bookAdded{name: "Emma"}),
						uow.OnCompleted(ctx, func(context.Context) error {
							completed.Add(1)
							return nil
						}),
					)
				})
			})
		}
		group.Wait()
		return errors.Join(errs...)
	}

	var callers sync.WaitGroup
	for range parallel {
		callers.Go(func() {
			if err := runner.Do(t.Context(), work); err != nil {
				t.Errorf("Do: %v", err)
			}
		})
	}
	callers.Wait()

	if handled.Load() != parallel*steps || completed.Load() != parallel*steps {
		t.Errorf("%d events handled and %d works run after the commit, want %d of each",
			handled.Load(), completed.Load(), parallel*steps)
	}
}
