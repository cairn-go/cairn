# Porting sheet: Volo.Abp.Ddd.Domain, Volo.Abp.Auditing (audit fields), Volo.Abp.Ddd.Application.Contracts → `cairn/ddd`

- **Original**: `framework/src/Volo.Abp.Ddd.Domain`, `framework/src/Volo.Abp.Ddd.Domain.Shared`, `framework/src/Volo.Abp.Auditing`, `framework/src/Volo.Abp.Auditing.Contracts`, `framework/src/Volo.Abp.Ddd.Application.Contracts`, and `ISoftDelete` in `framework/src/Volo.Abp.Core`, in `abpframework/abp`, tag 11.0.1
- **Serves**: every aggregate of the modules (who created, changed or deleted it, and the domain events that keep modules in step), and the lists that the APIs return

## Aggregates

| ABP feature | Decision | In Cairn, or why not |
|---|---|---|
| `CreationAudited…`, `Audited…`, `FullAuditedAggregateRoot` and `…Entity`, and their interfaces (`IHasCreationTime`, `IMayHaveCreator`, `IMustHaveCreator`, `IFullAuditedObject`…) | Adapted | One embedded struct, `Audit`, holding all six values, read through accessors. Patterns: base class inheritance |
| `ISoftDelete.IsDeleted`, a stored flag | Dropped | `Audit.DeletedAt` says it. Queries leave deleted rows out, so no code meets a deleted aggregate. Patterns: global data filters (`deleted_at IS NULL`) |
| `AuditPropertySetter`: the rules that fill the values | Adapted | `Audit.MarkCreated`, `MarkUpdated`, `MarkDeleted`, with the same rules, given the time and the user. Patterns: interceptors and dynamic proxies, `IClock`; abp-ddd: "Methods needing the time or the user take them as values" |
| Values filled by the ORM when an entity is loaded | Adapted | `RestoreAudit`, for the module's `Restore…` functions. abp-ddd: Aggregates |
| `BasicAggregateRoot.AddLocalEvent` | Adapted | `Events.Raise`, on the embedded struct. Patterns: base class inheritance |
| `GetLocalEvents` and `ClearLocalEvents` (`IGeneratesDomainEvents`) | Adapted | One call, `Events.TakeEvents`: returns the pending events and forgets them. Asked for: "exposes its pending events once" |
| `DomainEventRecord.EventOrder`, a process-wide counter ordering events across aggregates | Dropped | Global mutable state (abp-core: never use). An aggregate's events keep their order; across aggregates, the order is that of their collection |
| `AddDistributedEvent`, ETOs, `EntitySynchronizer` | Dropped | Distributed events are out of scope |
| `Entity`, `IEntity`, `AggregateRoot`, `EntityHelper`, `EntityEquals`, `GetKeys`, `DisableIdGeneration` | Dropped | Patterns: base class inheritance. An aggregate has its own `id` field, given by its caller |
| `ConcurrencyStamp`, `IHasEntityVersion` | Dropped | No module needs them: unique indexes and row locks settle the races |
| `ExtraProperties` and `AggregateRoot.Validate` | Dropped | Object extensions: no module needs them |
| `…WithUser` classes (navigation to the user) | Dropped | Other aggregates are referenced by id (abp-ddd) |
| `ValueObject` | Dropped | Go compares structs with `==` |
| `IRepository` and its family, repository registration, DbContext registration and replacement (`ReplaceDbContextAttribute`, `MultiTenantDbContextType`), change tracking, hard deletion | Dropped | Patterns: generic repository, DI container. ent tracks no changes |
| `DomainService` | Dropped | Patterns: base class inheritance |
| A change to a child entity also updates its root's audit (`UpdateAggregateRootWhenNavigationChanges`, on by default) | Adapted | The service calls `MarkUpdated` on the root for a change to any part of the aggregate. Patterns: interceptors and dynamic proxies |
| The options around it: `AbpEntityChangeOptions`' switches and ignore selectors, `EntityChangeUnitOfWorkExtensions` | Dropped | Nothing is automatic, so there is nothing to switch off |
| Automatic entity created, updated and deleted events | Dropped | Aggregates raise the events other code needs (abp-ddd) |
| Entity cache, telemetry, tenant ids | Dropped | Out of scope: distributed cache, ABP's own telemetry, multi-tenancy |
| Audit logging: the rest of Volo.Abp.Auditing (`AuditingManager`, interceptor, stores, entity history, `[Audited]`, `[DisableAuditing]`) | Dropped | Out of scope: only the audit columns are kept |

## DTOs

| ABP feature | Decision | In Cairn, or why not |
|---|---|---|
| `ListResultDto<T>` | Adapted | `ListResultDto[T]`: same fields, but its constructor, `NewListResultDto`, keeps the items from being null, not a property. Patterns: base class inheritance |
| `PagedResultDto<T>` | Adapted | `PagedResultDto[T]`: the same, built by `NewPagedResultDto`, with its own `Items` field. Patterns: base class inheritance |
| `LimitedResultRequestDto`, `PagedResultRequestDto`, `PagedAndSortedResultRequestDto` | Adapted | One struct, `PagedAndSortedResultRequestDto`, embedded by a module's list input. Patterns: base class inheritance |
| `[Range]` attributes, the default and the upper limit of `MaxResultCount` | Adapted | huma tags. abp-application-layer: Validation |
| `DefaultMaxResultCount`, `MaxMaxResultCount` as static settable properties | Dropped | Global mutable state: 10 and 1000 are fixed |
| Interfaces `IListResult`, `IPagedResult`, `IHasTotalCount`, `ILimitedResultRequest`, `IPagedResultRequest`, `ISortedResultRequest`… | Dropped | The structs are enough: an interface only at a seam |
| `EntityDto`, `AuditedEntityDto` and their variants | Dropped | A DTO declares the fields its page shows |
| `Extensible…` DTOs | Dropped | Object extensions: no module needs them |
| `IApplicationService`, `ICrudAppService` and its parts | Dropped | Patterns: auto API controllers, base class inheritance. Each module declares its own interface |
| Localized messages | Dropped | The front end translates error codes |

## Behaviour to reproduce

- Creation time and creator are each set only when empty (`AuditPropertySetter.SetCreationTime`, `SetCreatorId`; `AuditPropertySetter_CreationAudit_Tests`).
- A modification always overwrites; with nobody signed in, the last modifier is cleared (`SetLastModifierId`; `AuditPropertySetter_ModificationAudit_Tests`).
- Deletion time and deleter are each set only when empty (`SetDeletionTime`, `SetDeleterId`). Deleting does not count as a modification (`AbpDbContext.ApplyAbpConceptsForDeletedEntity`).
- Events come out in the order they were raised, and are cleared once collected (`BasicAggregateRoot`; `AbpDbContext.CreateEventReport`).
- `Items` is never null (`ListResultDto.Items`).
- `MaxResultCount` is 10 when absent, and refused below 1 or above 1000, not capped; `SkipCount` is 0 when absent, and refused below 0 (`LimitedResultRequestDto`, `PagedResultRequestDto`).
- `Sorting` is optional: field names with an optional ASC or DESC, separated by commas (`ISortedResultRequest`).

## Differences a user of ABP would not expect

- Nothing fills the audit values on save: the application service calls `Mark…` before it saves, `MarkUpdated` on the root included when only a child changed.
- "Nobody" and "never" are zero values (`uuid.Nil()`, the zero `time.Time`), not nulls. The ent layer turns them into NULL.
- `Raise` is exported, since the aggregate is in another package, where ABP's `AddLocalEvent` is protected. Only the aggregate's own methods call it.
- The default page size and the limits are applied to HTTP requests. Go code that builds the input itself sets `MaxResultCount`, since the zero value is not 10.
- huma ignores a struct embedded under an unexported type name: a module's list input must be exported, as the naming convention has it, or its paging is silently lost.
- An empty list comes from the constructors: a zero `ListResultDto` has nil items, which JSON writes as null.
