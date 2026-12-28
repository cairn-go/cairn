package events_test

import (
	"context"
	"errors"
	"slices"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/cairn-go/cairn/events"
)

type bookRenamed struct{ name string }

type bookDeleted struct{ name string }

func TestPublishGivesEachEventToItsHandlers(t *testing.T) {
	bus := events.NewBus()
	var names []string
	events.Subscribe(bus, func(_ context.Context, event bookRenamed) error {
		names = append(names, event.name)
		return nil
	})

	for _, name := range []string{"Emma", "Persuasion"} {
		if err := bus.Publish(t.Context(), bookRenamed{name: name}); err != nil {
			t.Fatalf("Publish: %v", err)
		}
	}

	if want := []string{"Emma", "Persuasion"}; !slices.Equal(names, want) {
		t.Errorf("handled %q, want %q", names, want)
	}
}

func TestHandlersReceiveOnlyTheirEventType(t *testing.T) {
	bus := events.NewBus()
	var renamed, deleted, pointers int
	events.Subscribe(bus, func(context.Context, bookRenamed) error {
		renamed++
		return nil
	})
	events.Subscribe(bus, func(context.Context, bookDeleted) error {
		deleted++
		return nil
	})
	events.Subscribe(bus, func(context.Context, *bookRenamed) error {
		pointers++
		return nil
	})

	if err := bus.Publish(t.Context(), bookRenamed{name: "Emma"}); err != nil {
		t.Fatalf("Publish: %v", err)
	}

	if renamed != 1 || deleted != 0 || pointers != 0 {
		t.Errorf("renamed, deleted and pointer handlers ran %d, %d and %d times, want 1, 0 and 0", renamed, deleted, pointers)
	}
}

func TestPublishWithoutHandlerSucceeds(t *testing.T) {
	if err := events.NewBus().Publish(t.Context(), bookRenamed{}); err != nil {
		t.Errorf("Publish: %v, want no error", err)
	}
}

func TestHandlersRunInTheOrderTheySubscribed(t *testing.T) {
	bus := events.NewBus()
	var order []int
	for i := range 3 {
		events.Subscribe(bus, func(context.Context, bookRenamed) error {
			order = append(order, i)
			return nil
		})
	}

	if err := bus.Publish(t.Context(), bookRenamed{}); err != nil {
		t.Fatalf("Publish: %v", err)
	}

	if want := []int{0, 1, 2}; !slices.Equal(order, want) {
		t.Errorf("handlers ran in order %v, want %v", order, want)
	}
}

func TestPublishReturnsAHandlerErrorAfterRunningTheOthers(t *testing.T) {
	bus := events.NewBus()
	errTaken := errors.New("name taken")
	var ran bool
	events.Subscribe(bus, func(context.Context, bookRenamed) error { return errTaken })
	events.Subscribe(bus, func(context.Context, bookRenamed) error {
		ran = true
		return nil
	})

	err := bus.Publish(t.Context(), bookRenamed{})

	if !errors.Is(err, errTaken) {
		t.Errorf("Publish: %v, want %v", err, errTaken)
	}
	if !ran {
		t.Error("the handler after the failing one did not run")
	}
}

func TestPublishReturnsEveryHandlerErrorInOrder(t *testing.T) {
	bus := events.NewBus()
	errFirst, errSecond := errors.New("first"), errors.New("second")
	events.Subscribe(bus, func(context.Context, bookRenamed) error { return errFirst })
	events.Subscribe(bus, func(context.Context, bookRenamed) error { return errSecond })

	err := bus.Publish(t.Context(), bookRenamed{})

	if !errors.Is(err, errFirst) || !errors.Is(err, errSecond) {
		t.Fatalf("Publish: %v, want both errors", err)
	}
	if want := "first\nsecond"; err.Error() != want {
		t.Errorf("Publish: %q, want %q", err, want)
	}
}

func TestAHandlerPublishesWithTheContextItReceives(t *testing.T) {
	type contextKey struct{}
	bus := events.NewBus()
	errDeleted := errors.New("cannot delete")
	var value any
	events.Subscribe(bus, func(ctx context.Context, event bookRenamed) error {
		return bus.Publish(ctx, bookDeleted(event))
	})
	events.Subscribe(bus, func(ctx context.Context, _ bookDeleted) error {
		value = ctx.Value(contextKey{})
		return errDeleted
	})

	err := bus.Publish(context.WithValue(t.Context(), contextKey{}, "transaction"), bookRenamed{})

	if !errors.Is(err, errDeleted) {
		t.Errorf("Publish: %v, want %v", err, errDeleted)
	}
	if value != "transaction" {
		t.Errorf("the second handler read %v from its context, want the publisher's value", value)
	}
}

func TestEventsArePublishedConcurrently(t *testing.T) {
	bus := events.NewBus()
	var handled atomic.Int64
	events.Subscribe(bus, func(context.Context, bookRenamed) error {
		handled.Add(1)
		return nil
	})

	var publishers sync.WaitGroup
	for range 50 {
		publishers.Go(func() {
			if err := bus.Publish(t.Context(), bookRenamed{}); err != nil {
				t.Errorf("Publish: %v", err)
			}
		})
	}
	publishers.Wait()

	if got := handled.Load(); got != 50 {
		t.Errorf("handled %d events, want 50", got)
	}
}

func TestSubscribeRefusesAnInterface(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Error("Subscribe accepted an interface, whose handler would never run")
		}
	}()
	events.Subscribe(events.NewBus(), func(context.Context, error) error { return nil })
}
