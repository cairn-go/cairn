package ddd

// Events holds the domain events an aggregate has raised and nobody has
// collected yet. An aggregate embeds it; its zero value is ready to use.
type Events struct {
	pending []any
}

// Raise adds a domain event, a struct named in the past that carries ids and
// values. Only the aggregate's own methods call it.
func (e *Events) Raise(event any) {
	e.pending = append(e.pending, event)
}

// TakeEvents returns the pending events in the order they were raised, and
// forgets them: each event is given once. Whoever saves the aggregate must
// dispatch them.
func (e *Events) TakeEvents() []any {
	taken := e.pending
	e.pending = nil
	return taken
}
