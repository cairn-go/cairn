package ddd_test

import (
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/cairn-go/cairn/ddd"
)

// book is an aggregate as a module writes it.
type book struct {
	ddd.Audit
	ddd.Events

	name string
}

type (
	bookRenamed   struct{ Name string }
	bookPublished struct{}
)

func (b *book) rename(name string) {
	b.name = name
	b.Raise(bookRenamed{Name: name})
}

func (b *book) publish() {
	b.Raise(bookPublished{})
}

func TestAggregateGivesItsEventsOnceInTheOrderRaised(t *testing.T) {
	var b book
	b.rename("Emma")
	b.publish()
	b.rename("Persuasion")

	want := []any{bookRenamed{Name: "Emma"}, bookPublished{}, bookRenamed{Name: "Persuasion"}}
	if diff := cmp.Diff(want, b.TakeEvents()); diff != "" {
		t.Errorf("pending events (-want +got):\n%s", diff)
	}
	if again := b.TakeEvents(); len(again) != 0 {
		t.Errorf("taken a second time, the events are %v, want none", again)
	}
}

func TestEventsRaisedAfterATakeArePendingAgain(t *testing.T) {
	var b book
	b.rename("Emma")
	taken := b.TakeEvents()
	b.publish()

	if diff := cmp.Diff([]any{bookPublished{}}, b.TakeEvents()); diff != "" {
		t.Errorf("pending events (-want +got):\n%s", diff)
	}
	if diff := cmp.Diff([]any{bookRenamed{Name: "Emma"}}, taken); diff != "" {
		t.Errorf("events taken before (-want +got):\n%s", diff)
	}
}
