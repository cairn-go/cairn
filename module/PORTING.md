# Porting sheet: Volo.Abp.Core → `cairn/module`

- **Original**: `framework/src/Volo.Abp.Core`, `framework/test/Volo.Abp.Core.Tests` in `abpframework/abp`, tag 11.0.1; for data seeders, `framework/src/Volo.Abp.Data/Volo/Abp/Data/DataSeeder.cs` and `IDataSeedContributor.cs`; for permission definitions, `PermissionGroupDefinition.cs` and `PermissionDefinition.cs` in `framework/src/Volo.Abp.Authorization.Abstractions`
- **Serves**: every module, of Cairn or of an application, which a host lists in order, and the hosts of the tests. The ports of the unit of work, entcore, web and authorization read what the modules declare

Paths below are relative to `framework/src/Volo.Abp.Core/Volo/Abp` unless they start with `System` or `Microsoft`.

## Module system

| ABP feature | Decision | In Cairn, or why not |
|---|---|---|
| `IAbpModule`, `AbpModule` (`Modularity`) | Adapted | The `module.Module` interface, whose only method returns a `module.Descriptor`: a struct with the module's name, permissions, migrations, routes, other HTTP handlers, event handlers and seeders. A field left empty replaces a base class method not overridden. Patterns: base class inheritance; asked for: "A small `Module` interface" |
| Module identity: the module's .NET type | Adapted | `Descriptor.Name`, required and unique in a host. Patterns: DI container (no reflection) |
| `[DependsOn]`, sorting by dependency, the startup module last (`Modularity/ModuleLoader.cs`) | Adapted | The order of the arguments of `module.Compose`. abp-core: "The host lists the modules in order, which replaces `[DependsOn]`" |
| A missing dependency is an error (`ModuleLoader.SetDependencies`) | Adapted | A module receives the contracts it uses in its configuration struct, so the host cannot build it without naming them; its constructor refuses a nil one. Patterns: DI container |
| `IModuleContainer.Modules`, `IAbpModuleDescriptor` | Adapted | `Application.Modules` returns the descriptors in order. Assemblies, instance and dependencies have no use without reflection |
| `IAbpApplication`, `AbpApplicationFactory` | Adapted | `module.Compose` returns a `module.Application`. It holds no service and no configuration. Patterns: DI container |
| `ConfigureServices` and its pre and post phases, `ServiceConfigurationContext` | Adapted | The module's constructor, called by the host. No phase is needed around it: what a module needs from another is an argument. Patterns: DI container |
| `Configure<TOptions>`, `PreConfigure`, `PostConfigure`, `Options` | Adapted | A `Config` struct passed to the module's constructor, which checks it. Patterns: `IOptions<T>` |
| `OnApplicationInitialization`, used by modules to set up routes and handlers | Adapted | `Application.RegisterRoutes`, `Application.RegisterHandlers` (for what is not the API, such as the pages of ABP's Account module that sign in) and `Application.SubscribeHandlers`, called by the host. Asked for: "the host lists the modules in order and wires them explicitly" |
| Each phase runs on every module, in order, before the next phase (`ModuleManager.InitializeModulesAsync`) | Kept | Each method of `Application` goes through every module, in the declared order |
| A failure names the phase and the module (`AbpInitializationException`) | Adapted | Only seeding can fail: its error names the module and wraps the cause. Patterns: `BusinessException` (Go returns errors) |
| `IDataSeedContributor`, `DataSeeder` (Volo.Abp.Data): contributors in order, in one unit of work, stopping at the first failure | Adapted | `module.Seeder`, `Descriptor.Seeders` and `Application.Seed(ctx)`, which the host runs in `uow.Do`. Asked for: "data seeders" |
| `DataSeedContext` (tenant, properties), seeding in separate units of work | Dropped | Multi-tenancy is out of scope; a seeder gets its settings from its module's configuration |
| `PermissionDefinitionProvider`, `PermissionGroupDefinition`, `PermissionDefinition` (Volo.Abp.Authorization.Abstractions) | Adapted | Data: `authorization.PermissionGroup` and `authorization.Permission`, with a name and children, in the package that `contracts` may import. Asked for: "Each module defines its permissions in code, grouped by module, with parents and children". Only the two types: the registry, the checks and the rest of the package are `cairn/authorization`'s sheet |
| `OnPreApplicationInitialization`, `OnPostApplicationInitialization`, `IModuleLifecycleContributor` | Dropped | The host calls the steps itself, in the order it wants |
| `OnApplicationShutdown`, in reverse order | Dropped | A module opens nothing: the application's host opens the pool and the server, passes them on and has to close them |
| Plug-in modules (`Modularity/PlugIns`) | Dropped | They load assemblies at run time; a Go host is compiled with its modules |
| `[AdditionalAssembly]`, `SkipAutoServiceRegistration` | Dropped | Patterns: DI container |

## The rest of the package

| ABP feature | Decision | In Cairn, or why not |
|---|---|---|
| `DependencyInjection`, `Microsoft/Extensions/DependencyInjection`, `Reflection`, `NamedTypeSelector`, `Collections/TypeList` | Dropped | Patterns: DI container |
| `DynamicProxy`, `Aspects` | Dropped | Patterns: interceptors and dynamic proxies |
| `BusinessException`, `UserFriendlyException`, `AbpException`, `ExceptionHandling`, `Logging/IHasLogLevel`, `IExceptionWithSelfLogging`, `Microsoft/Extensions/Logging` | Dropped | Not here: application errors are `cairn/apperror` |
| `Check`, `Validation/Dynamic*Attribute` | Dropped | Not here: validation is `cairn/validation` |
| `ISoftDelete` | Dropped | Not here: audit fields are `cairn/ddd` |
| `Content/IRemoteStreamContent`, `Http`, `IRemoteService`, `RemoteServiceAttribute`, `IntegrationServiceAttribute`, `ApplicationServiceTypes` | Dropped | Not here: HTTP is `cairn/web`, and uploads reach a service as bytes (abp-application-layer) |
| `ApplicationName`, `InstanceId`, `IAbpHostEnvironment`, `Microsoft/Extensions/Configuration` and `Hosting` | Dropped | An application's command reads its own environment and passes values; nothing shows a name or an instance |
| `Logging` before the container is built (`IInitLogger`) | Dropped | `log/slog` works from the first line |
| `Localization`, `Microsoft/Extensions/Localization` | Dropped | The front end translates error codes |
| `SimpleStateChecking`, `StaticDefinitions`, `DisableAbpFeaturesAttribute` | Dropped | They serve features and dynamic permissions, out of scope |
| `Tracing` (correlation id) | Dropped | There is one service: nothing has to follow a request from one to another |
| `Bundling`, `Studio`, `Internal/Telemetry` | Dropped | They serve ABP's own UI and tools |
| `System` extensions, `Threading`, `IO`, `Text`, `RandomHelper`, `ObjectHelper`, `KeyedObjectHelper`, `NameValue`, `NamedObject`, `NamedAction`, the other `Collections`, `IKeyedObject`, `DisposeAction`, `AsyncDisposeFunc`, `NullDisposable`, `NullAsyncDisposable` | Dropped | Go's standard library and language cover them |

## Behaviour to reproduce

- Modules keep the order of their dependencies, those used first (`Modularity/ModuleLoader_Tests.cs`): the host states it.
- A phase reaches every module, in order, before the next one starts (`Modularity/ModuleManager.cs`).
- A failure stops the phase and names the module, with its cause (`Modularity/ModuleManager.cs`).
- A module may leave out any phase (`Modularity/AbpModule.cs`: every method is empty by default).
- Seeders run in order and stop at the first error (`Volo.Abp.Data/DataSeeder.cs`).

## Differences a user of ABP would not expect

- The host lists every module, those that others use included. Nothing is loaded because another module depends on it.
- `Compose` cannot see a wrong order, nor a module that was built, given to others, and left out of the list. ABP makes both impossible; the tests through the host's HTTP API are what shows them here.
- A module listed twice is an error, where ABP loads it once.
- A module cannot run code when the host starts or stops, other than its seeders.
