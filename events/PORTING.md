# Porting sheet: Volo.Abp.EventBus → `cairn/events`

- **Original**: `framework/src/Volo.Abp.EventBus`, `framework/src/Volo.Abp.EventBus.Abstractions`, `framework/test/Volo.Abp.EventBus.Tests` in `abpframework/abp`, tag 11.0.1
- **Serves**: modules following each other's changes: what one renames or deletes, the others rename or delete with it. The unit of work dispatches the events of aggregates through the bus

| ABP feature | Decision | In Cairn, or why not |
|---|---|---|
| `ILocalEventBus`, `LocalEventBus` | Adapted | `events.Bus`, a struct made by `NewBus` and passed by the host; no interface, there is one implementation. Patterns: DI container |
| `Subscribe<TEvent>(Func<TEvent, Task>)`, `ActionEventHandler` | Adapted | `Subscribe[T](bus, handler)`, the handler being `func(ctx context.Context, event T) error`. Asked for: "a synchronous, in-process, typed event bus (`Subscribe[T]`)" |
| `ILocalEventHandler<TEvent>`, `Subscribe(handler)` | Adapted | A method with the same signature, passed as a function. abp-infrastructure: a handler is a method in `internal/application` |
| `PublishAsync<TEvent>`, `PublishAsync(Type, object)` | Adapted | One `Bus.Publish(ctx, event any) error`: the event carries its type, and the unit of work holds events of any type. Returns once every handler has run. Asked for: "synchronous" |
| An event without a handler is not an error | Kept | `Bus.Publish` returns nil |
| Every handler runs even if one fails; the errors are then thrown, together when there are several | Adapted | `Bus.Publish` returns them with `errors.Join`. Asked for: "A handler error is returned to the publisher" |
| Handler order, `[LocalEventHandlerOrder]` | Adapted | The order of subscription, which is ABP's among handlers of equal order. The host lists the modules in order (abp-core: module class), so no order number is needed |
| Handlers of a base type receive derived events; `IEventDataWithInheritableGenericArgument` | Dropped | Asked for: handlers "receive only that type". Patterns: base class inheritance |
| `onUnitOfWorkComplete` (queue in the current unit of work), `UnitOfWorkEventPublisher` | Dropped | Collecting and dispatching events belongs to the unit of work, `cairn/uow`. `Bus.Publish` always runs the handlers at once, which is what ABP does with `false` or without a unit of work |
| `Unsubscribe`, `UnsubscribeAll`, the `IDisposable` of `Subscribe`, subscribing while publishing | Dropped | Modules subscribe once, while the host wires them; nothing unsubscribes |
| A second subscription of the same handler to the same event is ignored (`IsInFactories`) | Dropped | Go functions cannot be compared, and each module declares its handlers once: subscribed twice, a handler runs twice |
| Handler factories (transient, single instance, IoC), `EventHandlerInvoker`, `AbpLocalEventBusOptions`, automatic registration, `GetEventHandlerFactories` | Dropped | Patterns: DI container. They create and find handlers by reflection |
| Events by name: `DynamicEventData`, `[EventName]`, `[GenericEventName]` | Dropped | Events are Go types; no module publishes one by name |
| `NullLocalEventBus` | Dropped | A bus without handlers does the same |
| Tenant of the event (`IEventDataMayHaveTenantId`, `CurrentTenant.Change`) | Dropped | Multi-tenancy is out of scope |
| Distributed event bus, ETOs, inbox, outbox, their background workers and providers | Dropped | Distributed events are out of scope: there is one process |

## Behaviour to reproduce

- Each published event reaches the handler, with its data (`Local/ActionBasedEventHandlerTest.cs`).
- One failing handler: the publisher gets its error. Several: it gets all of them, in the order of the handlers (`Local/EventBus_Exception_Test.cs`).
- The handlers after a failing one still run (`EventBusBase.cs`, `TriggerHandlersAsync`).
- Handlers of equal order run in the order they subscribed (`LocalEventBus.cs`, `GetHandlerFactories`: a stable sort).
- Several publications can run at the same time (`Local/EventBus_Concurrency_Test.cs`, without its subscriptions).

## Differences a user of ABP would not expect

- `Publish` never waits for the end of the unit of work, where ABP does by default.
- Subscribing is not safe while events are published.
- A handler subscribed twice runs twice; ABP ignores the second subscription of a same handler object or type.
- An event type is a concrete type, and `T` and `*T` are two types. Subscribing to an interface could never receive anything, so it panics when the host starts, as `http.ServeMux` does for an invalid pattern.
