---
name: abp-infrastructure
description: Cairn's local event bus - subscribing to and handling domain events within and across modules. Use when a module reacts to an event, or when looking for ABP's settings, features, cache, jobs or localization, which Cairn does not have.
---

> Adapted from `.agents/skills/abp-infrastructure/SKILL.md` in `abpframework/abp`, tag 11.0.1 (commit e273527b5f99).
> ABP docs: https://abp.io/docs/latest/framework/infrastructure (local event bus: https://abp.io/docs/latest/framework/infrastructure/event-bus/local)
> For a package's exact names and signatures, read its code: abp-core says where it is.

# Infrastructure: the local event bus

- `cairn/events` is synchronous, in process and typed: `events.Subscribe(bus, handler)` registers a handler for its event type, and only it (`T` and `*T` differ, an interface is refused). Subscribe while wiring, never once events are published.
- `bus.Publish(ctx, event)` runs the handlers at once, in the order they subscribed. All run even if one fails; their errors come back joined (`errors.Join`).
- Aggregates raise events (abp-ddd), the repository that saves them hands them over with `uow.AddEvents(ctx, book.TakeEvents()...)`, and the unit of work dispatches them. A service adds an event that no aggregate raised with `uow.AddEvents` too: `bus.Publish` is for the unit of work.
- A handler is a method in the subscribing module's `internal/application`, `func(ctx context.Context, event shared.BookRenamed) error`, declared by that module's descriptor. An event of another module comes from that module's `shared`.
- **Handlers run before the commit, in the same transaction**, as in ABP: the outermost `Do` of the `*uow.Runner` dispatches the collected events in the order they were added, those raised by handlers included, until none is left, then commits. So a handler
  - uses the `ctx` it receives; a `Do` inside it joins the running unit of work;
  - returns its error, which rolls everything back and reaches the caller of the outermost `Do`;
  - does only what a rollback undoes.
- **What a rollback cannot undo** (deleting a replaced blob, sending an email) is registered with `uow.OnCompleted(ctx, func(ctx context.Context) error {...})`, by a service or a handler. It runs only after a successful commit; its failure is logged and undoes nothing. Its `ctx` has no transaction and outlives the caller's cancellation: a provider that can hang has its own timeout.
- `uow.AddEvents` and `uow.OnCompleted` fail with `uow.ErrNoUnitOfWork` outside `Do`: return their error.
- An event carries ids and values, never an aggregate (ABP's local events may).

Ask or react: a module that needs an answer calls the other module's `contracts`; one that follows a change subscribes. permission-management does both with identity.

Emails go through `emailing.Sender` (`cairn/emailing`): `Send(ctx, emailing.Message{To, Subject, Text, HTML})`, the sender's address being the host's configuration. The host chooses the provider: `emailing/smtp` or `emailing/logging`, which logs the content at the debug level only. ABP's `QueueAsync` is `OnCompleted`. A text that a user wrote goes into `HTML` through `html/template`, and into `Subject` without line breaks; a link starts with the public URL of the module's configuration, never with the `Host` of the request. Tests give the module a `Sender` of their own.

Blobs go through a `blobstoring.Container` (`cairn/blobstoring`) that the host gives: `Save(ctx, name, content)`, `Get`, `Exists` and `Delete`. `Save` never replaces a blob: save each content under a new name, then delete the old blob in `OnCompleted`. A missing blob is `blobstoring.ErrNotFound` (404). The host makes one container for each use, with `filesystem.NewContainer` or `s3.NewContainer`; module tests can use the first on `t.TempDir()`. A failure in between may leave a blob that nothing names: harmless, where the opposite order would lose one.

## Dropped

Cairn has none of these; use what the second column says, without building a replacement.

| ABP service | Use here |
|---|---|
| Settings (`ISettingProvider`) | A configuration struct (patterns, abp-core: `IOptions<T>`) |
| Features (`IFeatureChecker`) | Nothing |
| Distributed cache | PostgreSQL |
| Distributed events, ETOs, outbox | The local bus: there is one process |
| Background jobs | A direct call, or `OnCompleted` |
| Localization resources | Error codes, translated by the front end |
