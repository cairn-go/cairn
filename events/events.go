// Package events is Cairn's local event bus: synchronous, in process and typed.
package events

import (
	"context"
	"errors"
	"fmt"
	"reflect"
)

// A Bus gives each published event to the handlers of its type. Handlers
// subscribe while the application is wired, before the first event: subscribing
// is not safe once events are published. Publishing is safe at any time, from
// several goroutines too.
type Bus struct {
	handlers map[reflect.Type][]func(ctx context.Context, event any) error
}

// NewBus returns a bus without handlers.
func NewBus() *Bus {
	return &Bus{handlers: make(map[reflect.Type][]func(context.Context, any) error)}
}

// Subscribe registers a handler for the events of type T, and only them: T and
// *T are two types. A handler subscribed twice runs twice. Subscribe panics if
// T is an interface, since no event has such a type and the handler would never
// run.
func Subscribe[T any](bus *Bus, handler func(ctx context.Context, event T) error) {
	eventType := reflect.TypeFor[T]()
	if eventType.Kind() == reflect.Interface {
		panic(fmt.Sprintf("events: cannot subscribe to %s: it is an interface", eventType))
	}

	bus.handlers[eventType] = append(bus.handlers[eventType], func(ctx context.Context, event any) error {
		typed, ok := event.(T)
		if !ok {
			return fmt.Errorf("events: a handler of %s received a %T", eventType, event)
		}
		return handler(ctx, typed)
	})
}

// Publish runs the handlers of the event's type, one after the other in the
// order they subscribed, with the context it is given. All of them run even if
// one fails; their errors are returned joined. An event nobody handles is not
// an error.
func (b *Bus) Publish(ctx context.Context, event any) error {
	var errs []error
	for _, handle := range b.handlers[reflect.TypeOf(event)] {
		if err := handle(ctx, event); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}
