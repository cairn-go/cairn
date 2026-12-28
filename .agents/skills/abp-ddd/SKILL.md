---
name: abp-ddd
description: DDD in Cairn - aggregates, entities, repository interfaces, domain services, domain events. Use when writing or reviewing a module's internal/domain or shared package.
---

> Adapted from `.agents/skills/abp-ddd/SKILL.md` in `abpframework/abp`, tag 11.0.1 (commit e273527b5f99).
> ABP docs: https://abp.io/docs/latest/framework/architecture/domain-driven-design
> For a package's exact names and signatures, read its code: abp-core says where it is.

# Domain layer

## Aggregates

ABP's rule: a rich model. An aggregate holds its data and guards its invariants; everything else changes it through its methods.

~~~go
package domain

// A Book is an aggregate root.
type Book struct {
	ddd.Audit  // created, updated, deleted: by whom and when
	ddd.Events // pending domain events

	id       uuid.UUID
	name     string
	authorID uuid.UUID // another aggregate: its id, never the struct
	reviews  []Review  // child entities: reached through Book only
}

// NewBook takes its id from the caller and refuses to build an invalid book.
func NewBook(id uuid.UUID, name string, authorID uuid.UUID) (*Book, error)

// Name is an accessor: no Get prefix.
func (b *Book) Name() string

// Rename guards the rule and records the event.
func (b *Book) Rename(name string) error
~~~

- Unexported fields, accessors where a reader needs one, methods named for the business action (`Rename`, `Approve`), not `SetName`.
- The constructor enforces every invariant, with `cairn/validation` for the plain checks and an application error for the rest. `name, err := validation.Required(name, "name", shared.MaxNameLength)` returns the trimmed name to keep, as `Optional` and `Email` do; `Format` and `ID` return only an error. The field is named as in the API. Limits and error codes are constants in `shared`.
- Accessors return copies of slices, so that nobody edits children behind the root.
- ABP's protected constructor for the ORM → `RestoreBook(...)`, which rebuilds a stored aggregate without raising events, its audit with `ddd.RestoreAudit`. Only `internal/ent` calls it.
- Methods needing the time or the user take them as values.
- ABP's audit property setter → `MarkCreated`, `MarkUpdated` and `MarkDeleted`, promoted from `ddd.Audit` and called by the application service (abp-application-layer). A zero time means never, a nil id nobody.

## Repositories

- The interface is in `internal/domain`, its implementation in `internal/ent`. One per aggregate root, none for a child entity.
- Explicit methods with concrete types, only those a use case needs. No generic repository, no query builder in a signature.

~~~go
type BookRepository interface {
	// Get fails with a not found application error.
	Get(ctx context.Context, id uuid.UUID) (*Book, error)
	// FindByName tells whether there is one: absence is a normal answer.
	FindByName(ctx context.Context, name string) (*Book, bool, error)
	Insert(ctx context.Context, book *Book) error
	Update(ctx context.Context, book *Book) error
}
~~~

- ABP's `includeDetails` → a method returning one aggregate loads its children; a list method does not, unless the list shows them (a user's roles). Its comment says which.
- Repositories return aggregates, not projections or DTOs.

## Domain services

- Only for a rule that spans aggregates or needs a query, such as a unique name. A rule about one aggregate is a method of it.
- A small struct or a function taking the repository interfaces it needs. Named for what it does, without ABP's `Manager` suffix; no interface for it.
- Takes and returns domain values, never DTOs, never the current user: the application service passes the user's id.
- A check before a write can lose a race: back it with a unique index, whose violation becomes a conflict error (abp-ef-core).

## Domain events

- The aggregate raises an event from the method that changed it (ABP's `AddLocalEvent`) with `b.Raise(...)`, promoted from `ddd.Events` and called from nowhere else. It is named in the past (`BookRenamed`), carrying ids and values, never the aggregate. The exception is an event that asks the other modules whether they accept the change, such as `BookDeleting`: named in the present, its comment says that the error of a handler refuses the change, which the rollback then undoes.
- An event handled only in its module is defined in `internal/domain`; one that another module handles is defined in `shared`, the only place both may import (as ABP puts its ETOs in Domain.Shared).
- Events are handled before the commit, in the same transaction, as in ABP. Handling them: abp-infrastructure.

## Anti-patterns

- An anemic struct with exported fields, its rules in a service.
- A repository for a child entity.
- An id or a time generated inside a constructor.
- A pointer to another aggregate.
- A domain service reading the current user.
- `RestoreBook` used to skip a check.

## Dropped

| ABP rule | Why |
|---|---|
| `Entity`, `AggregateRoot`, `DomainService` base classes | Patterns: base class inheritance |
| `IRepository<T>`, `AddDefaultRepositories` | Patterns: generic repository |
| Virtual members for ORM proxies | ent builds no proxies of the domain |
| Collections initialized in the constructor | A nil slice is ready to use |
| `AddDistributedEvent` | Distributed events are out of scope |
| Specifications | Until a feature needs them: repositories have explicit methods |
