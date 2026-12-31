---
name: abp-core
description: Cairn conventions shared by every layer - ABP patterns table, explicit wiring, module descriptor, context, clock, ids, application errors, never-use list. Use when writing or reviewing any Go in Cairn or in an application built on it, or when unsure which abp-* skill applies.
---

> Adapted from `.agents/skills/abp-core/SKILL.md` in `abpframework/abp`, tag 11.0.1 (commit e273527b5f99).
> ABP docs: https://abp.io/docs/latest
> For a package's exact names and signatures, read its code: see [Where things are](#where-things-are).

# ABP core conventions in Cairn

Cairn keeps ABP's architecture and replaces its .NET mechanisms with plain Go.

## Where things are

- **`cairn/uow`** is a Go package by the end of its import path, `github.com/cairn-go/cairn/uow`. Cairn's own repository has it in `uow/`; elsewhere, `go list -f '{{.Dir}}' <import path>` gives its folder. Its `PORTING.md`, beside its code, says what it keeps of ABP.
- **`modules/<module>`**, **`host`** and **`app`** are the modules, the host and the React app of the application at hand. A repository may place them elsewhere: its `Makefile`, `eslint.config.js` and `orval.config.js` tell Cairn's tools where.
- **`make …`**: these skills name the commands of Cairn's own `Makefile`, which an application gives to its own. `make generate` runs `entgen`, writes the OpenAPI documents and runs Orval; `make generated` checks what it wrote; `make depcheck` runs `depcheck`; `make frontend` checks the React packages; `make check` runs them all, with the tests and the linters.

## Patterns table

The authority on what each ABP mechanism becomes. Cite a row by its first column.

| ABP | In Cairn | Why |
|---|---|---|
| DI container, conventional registration | Explicit wiring: constructors called in order | No reflection, a readable dependency graph |
| Interceptors and dynamic proxies (`[UnitOfWork]`, `[Authorize]`, auditing, validation) | Explicit calls in application services, or HTTP middlewares | No hidden behaviour |
| Base class inheritance | Composition with embedded structs | Go has no inheritance |
| Generic `IRepository<T>` with LINQ | One repository interface per aggregate, with explicit methods | No typed LINQ in Go |
| `BusinessException` | Error values with a kind and a code, checked with `errors.Is`/`errors.As` | Go returns errors |
| Auto API controllers | Routes declared per module with huma | Routes stay visible |
| Object mapping | Hand-written conversion functions | Plain, readable Go |
| `IOptions<T>` | Configuration structs passed to constructors | No indirection |
| Global data filters | `deleted_at IS NULL` written in each repository query | No hidden filtering |
| Project references between a module's projects | Go's `internal/` | The compiler enforces what other modules see |
| `IClock`, `IGuidGenerator` | An injected `func() time.Time`; `uuid.NewV7()` | An interface for one function is not idiomatic |
| Ambient state (`AsyncLocal`) | `context.Context` | The Go way |
| Unit of work | `uow.Do(ctx, fn)`, `uow` being the service's `*uow.Runner`: the transaction travels in the context | Explicit at the call site |

## Rules

- **Module class** → the module descriptor, at the module's root: a type implementing `module.Module` (`cairn/module`), which declares a name, permission definitions, migrations (`fs.FS`), routes, event handlers and data seeders. The host lists the modules in order, those used by others first, which replaces `[DependsOn]`: an application gives its own to `cairn/hosting`, which puts them after those of Cairn. Middleware for the whole HTTP server is set up by the host only; a module may put one on its own operations.
- **Injected services** → constructor parameters kept in unexported fields. The descriptor builds its module's layers; the host passes it configuration and other modules' contracts.
- **Base class properties** → the current user and the transaction come from `ctx`; the clock, the checker and the `*slog.Logger` from the constructor.
- **Async all the way, `CancellationToken`** → `ctx context.Context` is the first parameter of everything that does I/O, is passed on, and is never stored in a struct.
- **`IClock`** → a `now func() time.Time` field in application services, given by the descriptor; domain methods receive a `time.Time`.
- **`IGuidGenerator`** → the standard library's `uuid` everywhere, never `google/uuid`: `uuid.NewV7()`, called by the application or a domain service, never inside an aggregate's constructor.
- **`BusinessException("MyModule:Code")`** → an application error, `apperror.New(apperror.Business, shared.CodeNameTaken, "the name is taken")`, with a kind (not found, validation, unauthenticated, forbidden, conflict, business), a code `Module:Reason` (`New` panics on another form) and a non-empty message in English for developers. `.With("maxLength", 128)` adds a detail, which the caller sees; `.Wrap(err)` keeps the cause, which only the logs show. The codes are constants in the module's `shared`; a Cairn package uses its own name and constants (`Validation:Required`). Wrap with `%w` so that kind and code survive.

## Never use

| Never | Instead |
|---|---|
| An HTTP handler outside `internal/httpapi` | A huma route calling a `contracts` interface |
| A mediator or command bus | Application services |
| The ent client outside `internal/ent` | The aggregate's repository interface |
| `time.Now()` in domain or application code | The injected clock |
| A transaction outside the unit of work | `uow.Do(ctx, fn)` |
| Hardcoded role checks | A permission check (abp-authorization) |
| Business logic in handlers | The aggregate or a domain service |
| Hand-written HTTP calls from the front end | The module's client generated by Orval |
| Package-level mutable state, `init` side effects, a service locator | Constructors |
| `panic` for control flow | A returned error |

## Dropped

| ABP rule | Why |
|---|---|
| Marker interfaces, `[ExposeServices]`, `LazyServiceProvider` | Patterns: DI container |
| `Async` suffix | C# naming; Go calls are synchronous |
| Localization (`L`, resources, `MapCodeNamespace`) | The front end translates error codes |
| `CurrentTenant`, `FeatureChecker` | Multi-tenancy and features are out of scope |
| `DataFilter` | Patterns: global data filters |
