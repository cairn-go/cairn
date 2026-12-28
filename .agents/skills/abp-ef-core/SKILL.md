---
name: abp-ef-core
description: Persistence in Cairn with ent, the counterpart of ABP's EF Core layer - schema, mixins, table prefix, repositories, migrations, data seeding. Use when writing or reviewing a module's internal/ent, a migration or a seeder.
---

> Adapted from `.agents/skills/abp-ef-core/SKILL.md` in `abpframework/abp`, tag 11.0.1 (commit e273527b5f99).
> ABP docs: https://abp.io/docs/latest/framework/data/entity-framework-core
> For a package's exact names and signatures, read its code: abp-core says where it is.

# ent layer

`internal/ent` is the only place that knows ent. `cairn/entcore` is its framework, the counterpart of `Volo.Abp.EntityFrameworkCore`. The example to copy is `testdata/modules/books/internal/ent`, in its folder:

~~~
internal/ent/
├── ent.go          package ent: Migrations(), NewClient(db)
├── books.go        the repository of one aggregate, one file each
├── schema/         ent schema, written by hand
├── gen/            ent client, written by make generate
└── migrations/     SQL files and atlas.sum, written by make generate
~~~

- `NewClient(db)` returns `gen.NewClient(gen.Driver(entcore.NewDriver(db)))`. The module's constructor calls it once, with the `*sql.DB` of its configuration, and gives the client to the repositories.
- `make generate NAME=add_role_description` writes `gen/` and the migrations of every module (`cairn/tools/entgen`); it needs Docker. `make generated`, part of `make check`, fails when they do not follow the schemas. An optional ent feature is added in `cairn/tools/entgen`, for every module: today row locks (`ForUpdate`) and hand-written SQL.

- A Cairn package with a table of its own does the same without being a module: `cairn/session` has an `internal/ent`, the prefix `session_`, and a descriptor that the host lists first.

## Schema

- One ent generation per module, aggregates and their children together. Never ent's own command: it does not compile next to huma.
- **`ConfigureByConvention`** → the mixins `entcore.Audit{}` on every aggregate that embeds `ddd.Audit`, and `entcore.SoftDelete{}` when its deletion keeps the row. Mixins only add columns.
- **`DbTablePrefix`** → the module's folder name with underscores (`permission_management_`), a constant of the schema, on every table through `entsql.Annotation{Table: …}` (`identity_users`). Two modules never share a table.
- Limits come from the constants in `shared` (`MaxRuneLen(shared.MaxNameLength)`), as in the aggregate. `MaxLen` counts bytes, where huma's `maxLength` counts characters.
- An index for each frequent filter, a unique index behind each uniqueness rule. "Unique among live rows" is a partial index on `deleted_at IS NULL`.
- Edges only inside an aggregate. Another aggregate is an id field, with no edge, within the module as across modules.
- **Every index has a `StorageKey` starting with the table prefix** (`identity_roles_name`): ent's default names collide between modules, and errors are recognised by this name. `make generate` refuses a table or an index without the prefix.
- Ids are UUID v7, already in the aggregate: no default in the schema. Ids are `field.UUID("id", entcore.ID{}).Immutable()`; repositories convert, `entcore.ID(book.ID())` and `uuid.UUID(row.ID)`, and only the ent layer and entcore see that type.

## Repositories

- One per aggregate root, implementing the interface in `internal/domain`, with the same name.
- The module's client runs each statement in the unit of work of its `ctx`: a repository never begins, commits or stores a transaction, `client.Tx` included. Outside a unit of work it only reads; a write fails with `uow.ErrNoUnitOfWork`.
- `entcore.SetAudit(builder.Mutation(), &book.Audit)` writes the audit on each insert and update, `entcore.SetSoftDelete` the deletion.
- Saving an aggregate ends with `return uow.AddEvents(ctx, book.TakeEvents()...)`, ABP's collection of events in `SaveChangesAsync`. It fails outside a unit of work.
- Every query of a soft-deleted table states `deleted_at IS NULL`; deleting saves the audit that the service marked with `MarkDeleted`.
- Conversions both ways are unexported functions here: they call the domain's `Restore…` to rebuild the aggregate, its accessors to save it. In `ddd.Audit`, NULL is the zero time or the nil id. No ent type in an exported signature.
- Children are loaded with `With…`, not in a loop. Saving a root saves its children.
- A use case that loads an aggregate, decides and saves it can undo a concurrent one. Where that matters, load it with a `Lock` method (`ForUpdate`), as identity does for a user's roles. Such a method starts with `entcore.RequireUnitOfWork(ctx)`: outside of one, the lock would end at once, without an error. What has no row yet is locked by a key, `entcore.LockKey(ctx, r.client, "identity_users:"+subject)`. A deletion that locks something else still gets through: save only the children that changed since loading, as ent tracks nothing, never the whole list.
- Lists use `entcore.Sort[book.OrderOption](sorting, "name", columns)`, where `columns` maps the fields a caller may sort by to theirs, then `entcore.Page(ctx, query, skipCount, maxResultCount)`, which also returns the total.
- SQL that ent cannot express stays in a repository method, through the client's `ExecContext` and `QueryContext`, on the same transaction.
- `gen.IsNotFound(err)` becomes the module's not found error. entcore already turns unique and foreign key violations into conflict errors, and a deadlock into one that says to try again (`entcore.CodeConcurrency`); when the user must know which rule failed, the repository recognises it with `entcore.Violates(err, "books_books_name")` and wraps it in the module's own. The violation aborts the PostgreSQL transaction: return the error, do not query on.

## Migrations

- Versioned SQL generated from the schema by ent, with Atlas as a library, embedded in the module and declared by its descriptor. Never edit or reorder one already on `main`: `make generate` and `entcore.Migrate` refuse it.
- Run `make generate` after each schema change, read the SQL, and commit schema, generated code and migration together. ent sees a renamed column as one dropped and one added, and never drops a table.
- For what ent cannot write, such as moving data, add `<UTC time as 20261222101500>_<name>.sql` after the last one and run `make generate`, which lists it in `atlas.sum`. Write a quote in a text as `''`: Atlas does not know `E'\''`.
- When another branch brought a later migration first, delete yours, restore `atlas.sum` from `main` and generate again.
- `entcore.Migrate` applies the pending ones of every module, in module order and in one transaction. The application's host calls it, then `entcore.Seed`, which runs the seeders in one unit of work: Cairn has no command for it. A host does so with a command of its own, which a deployment runs, or at start-up, in development.

## Data seeding

`IDataSeedContributor` → a seeder declared by the module descriptor, going through the domain and repositories, not the application services, whose access checks are for users. It runs each time the host migrates: it first looks for what it would create.

## Anti-patterns

- The ent client, or a transaction, outside this layer.
- ent hooks or interceptors for filtering or business rules.
- A repository for a child entity.
- A query of live rows without `deleted_at IS NULL`.
- A schema change without its migration.

## Dropped

| ABP rule | Why |
|---|---|
| `DbContext`, `AddAbpDbContext`, `IDbContextProvider` | ent's generated client, wired by constructors |
| `AsNoTracking`, `autoSave` | ent tracks no changes: every write is explicit |
| `IncludeDetails` extensions, `GetQueryableAsync` | Patterns (abp-core): generic repository |
| `[ConnectionStringName]`, `DbSchema` | One database, one schema |
| Query splitting | ent already loads each edge with its own query |
| `dotnet ef` commands | `make generate` replaces them |
