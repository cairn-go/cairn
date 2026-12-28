# Domain events are handled before the commit

The outermost unit of work dispatches the events of its aggregates before it commits, in the same transaction, until handlers raise no more; the error of a handler rolls everything back. This is ABP's behaviour. Handling them after the commit was considered first, and left out: a module that copies a name of another would disagree with it whenever a handler failed, and something of what was deleted would be left behind.

## Consequences

What a transaction cannot undo, such as sending an email or deleting a blob, does not belong in a handler's own work: it is registered with `OnCompleted` and runs after a successful commit. Its failure is logged, and undoes nothing.
