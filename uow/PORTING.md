# Porting sheet: Volo.Abp.Uow → `cairn/uow`

- **Original**: `framework/src/Volo.Abp.Uow`, `framework/test/Volo.Abp.Uow.Tests` in `abpframework/abp`, tag 11.0.1. Read with them, for what the package only declares: `UnitOfWorkEventPublisher.cs` in Volo.Abp.EventBus, `EfCoreTransactionApi.cs` and `UnitOfWorkDbContextProvider.cs` in Volo.Abp.EntityFrameworkCore, `DomainEvents_Tests.cs` and `Uow_Completed_Tests.cs` in Volo.Abp.TestApp
- **Serves**: every use case that writes. What other modules change in answer to an event is in the same transaction; replaced files are deleted, and emails sent, once it is committed

| ABP feature | Decision | In Cairn, or why not |
|---|---|---|
| `IUnitOfWorkManager.Begin` with `CompleteAsync` and `Dispose`; `[UnitOfWork]`, `IUnitOfWorkEnabled`, the interceptor, its registrar and scope, `UnitOfWorkHelper` | Adapted | `Runner.Do(ctx, fn)`: begins, runs `fn`, commits if it returns nil, rolls back otherwise, on a panic too. A `Runner` is made by `New` and passed to the services. Patterns: unit of work, interceptors and dynamic proxies, DI container |
| `Current`, `AmbientUnitOfWork` and the accessors | Adapted | The running unit of work travels in the context `fn` receives. Patterns: ambient state |
| `ITransactionApi`, `IDatabaseApi`, their containers, `ISupportsRollback`: any number of databases, joined on first use | Adapted | One PostgreSQL transaction, a `*sql.Tx`, begun by the outermost `Do` and read with `uow.Tx(ctx)` by `cairn/entcore`, which binds every module's client to it. Asked for: "entcore builds every client on the unit of work's SQL transaction" |
| A nested `Begin` joins the running unit of work (`ChildUnitOfWork`) | Kept | A nested `Do` runs `fn` in the running unit of work; only the outermost commits |
| `RollbackAsync`, on a child too: the whole unit of work is rolled back and completing it does nothing | Adapted | Returning an error is the way to roll back. A nested `Do` that fails condemns the whole unit of work, even if its caller ignores the error, which the outermost `Do` then returns. Asked for: "a failing step rolls everything back" |
| `AddOrReplaceLocalEvent`, `UnitOfWorkEventRecord` | Adapted | `uow.AddEvents(ctx, events...)`, which takes what `TakeEvents` returns. Events are plain values: their Go type is their type |
| `CompleteAsync` publishes the local events before the commit, in a loop until none is left; `IUnitOfWorkEventPublisher` | Adapted | The outermost `Do` publishes them through the `*events.Bus` given to `New`; no interface, there is one bus. Patterns: DI container |
| `OnCompleted(handler)` | Adapted | `uow.OnCompleted(ctx, fn)`. A failure is logged and the following functions still run, where ABP throws from `CompleteAsync` and stops. A panic still stops them and reaches the caller, as anywhere in Go. abp-infrastructure: "its failure is logged and undoes nothing" |
| Cancellation token of `CompleteAsync` | Adapted | The context given to `Do`: cancelled before the commit begins, everything is rolled back. The commit itself is not cancelled, where ABP passes its token to it: an interrupted commit may be done or not, and its after-commit work would be lost. That work runs once the commit succeeded |
| `requiresNew`, `Outer` | Dropped | Nothing needs a transaction inside another. What must be kept whatever follows, such as a counted attempt, takes its own `Do` before the next one |
| `AddOrReplace…` with a replacement selector, `EventOrder`, `EventOrderGenerator` | Dropped | They merge and order ABP's automatic entity events, which Cairn does not have (`cairn/ddd`). Events are dispatched in the order they were added |
| `AddOrReplaceDistributedEvent`, the outbox flag | Dropped | Distributed events are out of scope |
| `SaveChangesAsync`, `ISupportsSavingChanges` | Dropped | ent tracks no changes: every write is explicit (abp-ef-core) |
| Units of work without a transaction: `IsTransactional`, `UnitOfWorkTransactionBehavior`, its provider, `AlwaysDisableTransactionsUnitOfWorkManager` | Dropped | They spare a transaction to reads and to databases without them. A Cairn service that only reads opens no unit of work |
| `IsolationLevel`, `Timeout`, `AbpUnitOfWorkDefaultOptions` | Dropped | No module needs them: PostgreSQL's default level, with unique indexes and row locks, settles the races, and a deadline belongs to the context |
| Reserved units of work (`Reserve`, `BeginReserved`) | Dropped | They let the ASP.NET Core middleware open one for a whole request; in Cairn the service opens it |
| `Failed` and `Disposed` events | Dropped | The caller of `Do` has its error, and nothing outlives `Do` |
| `Items` and its extensions, `Id` | Dropped | A free-form bag shared by the framework's packages; nothing here needs one |
| `HasActiveChildUnitOfWorks` | Dropped | `fn` waits for the goroutines it starts, as any Go function |

## Behaviour to reproduce

- Completing commits; leaving without completing, or with an exception, rolls back and runs no completed handler (`UnitOfWork_Events_Tests.cs`).
- A handler registered by a child runs only once the outermost unit of work is committed (`UnitOfWork_Events_Tests.cs`, `Should_Trigger_Complete_On_Success_In_Child_Uow`).
- A completed handler can use the database: the finished unit of work is no longer the current one, so it works in a new one (`Uow_Completed_Tests.cs`; `AmbientUnitOfWork.GetCurrentByChecking`). The same holds for code that outlives the unit of work (`UnitOfWork_Ambient_Scope_Tests.cs`).
- Events are published in the order they were added, after the work and before the commit; those raised by handlers follow, until none is left (`UnitOfWork.CompleteAsync`; `DomainEvents_Tests.cs`, `Should_Publish_Events_In_Order`, `Should_Trigger_Event_That_Publish_In_Event_Handler`).
- An event whose publication fails stops the following ones, rolls everything back, and its error reaches the caller (`UnitOfWorkEventPublisher.cs`; `Should_Rollback_Uow_If_Event_Handler_Throws_Exception`).
- A cancelled context prevents the commit (`UnitOfWork_CancellationToken_Tests.cs` in Volo.Abp.EntityFrameworkCore.Tests).

## Differences a user of ABP would not expect

- ABP lets the caller of a failed child catch its exception and commit the rest, unless `RollbackAsync` was called. Cairn never commits then: the failed step may have written half of its work.
- `AddEvents` and `OnCompleted` outside a unit of work fail with `ErrNoUnitOfWork`. ABP publishes such an event at once.
- The transaction is begun by `Do` itself, not by the first query, so a `Do` holds a connection even if it never queries.
- The commit and the after-commit work are out of reach of the caller's cancellation: the work receives a context that is not cancelled. A client that goes away does not leave an orphaned blob or an unsent email. A provider that can hang sets its own timeout.
