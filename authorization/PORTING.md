# Porting sheet: Volo.Abp.Authorization → `cairn/authorization`

- **Original**: `framework/src/Volo.Abp.Authorization`, `framework/src/Volo.Abp.Authorization.Abstractions`, `framework/test/Volo.Abp.Authorization.Tests`, in `abpframework/abp`, tag 11.0.1
- **Serves**: administration, which only those with a permission reach: identity and permission-management define and check permissions; permission-management answers the checks and lists the definitions; account tells the front end which ones the current user has

| ABP feature | Decision | In Cairn, or why not |
|---|---|---|
| `PermissionGroupDefinition`, `PermissionDefinition`: name, permissions, children | Adapted | The structs `PermissionGroup` and `Permission`, which came with `cairn/module`. Asked for: "Each module defines its permissions in code, grouped by module, with parents and children" |
| `IPermissionDefinitionProvider`, `PermissionDefinitionProvider`, `IPermissionDefinitionContext` (`AddGroup`, `AddPermission`, `AddChild`), `ICanAddChildPermission`, `AbpPermissionOptions.DefinitionProviders` | Adapted | Data returned by a function of the module's `contracts` and declared by its descriptor. Patterns: DI container |
| `PreDefine`, `PostDefine`, `GetGroup`, `RemoveGroup`, `DeletedPermissions`, `DeletedPermissionGroups`: a module changes the definitions of another | Dropped | No module here changes another's permissions |
| `IPermissionDefinitionManager`, `StaticPermissionDefinitionStore`: all definitions, by group and by name, names unique | Adapted | `Registry`: the host adds the groups of each module with `Add`; `Groups` lists them and `IsDefined` knows a name. The definition of one name is not returned: what Cairn asks about a name has its own method, in the next rows. Asked for: "Registry of permission definitions (groups, parent and child)" |
| `PermissionDefinition.Parent`, `GetPermissionsWithChildren` | Adapted | `Registry.Ancestors` and `Registry.Descendants`, by name. abp-authorization, Granting: granting a child grants its ancestors, revoking a parent revokes its descendants |
| `IPermissionChecker.IsGrantedAsync(name)` | Adapted | `Checker.IsGranted(ctx, name)`, for the user of the context. Patterns: ambient state |
| `IsGrantedAsync(names)`, `MultiplePermissionGrantResult` | Adapted | `Registry.IsEffective` applies the rule to grants already read, so that one read of the store answers for every permission, as the front end asks when it starts. Reading them is permission-management's |
| `IsGrantedAsync(claimsPrincipal, …)` | Dropped | `security.WithUser` gives a context with another user |
| `PermissionChecker`: an undefined permission is refused, then the value providers are asked | Adapted | The rule is `Registry.IsEffective`: the permission is defined, and it and all its ancestors are granted. abp-authorization, Granting. The implementation of `Checker` is permission-management's, which holds the grants |
| `IPermissionValueProvider`, its user and role implementations and their manager; `IPermissionStore`, `NullPermissionStore`, `PermissionGrantInfo` | Dropped | permission-management reads the grants of a user and of their roles itself, and there is no other source of grants |
| `PermissionGrantResult.Prohibited` | Dropped | A permission is granted or not: nothing here prohibits one |
| `ClientPermissionValueProvider` | Dropped | No machine client calls the API |
| `IAuthorizationService.CheckAsync(policyName)`, `ApplicationService.CheckPolicyAsync` | Adapted | `Require(ctx, checker, name)`, called by the application service. Patterns: interceptors and dynamic proxies. The checker is a parameter, since no global one exists |
| `AbpAuthorizationException` with `GivenPolicyHasNotGrantedWithPolicyName` and `PolicyName` | Adapted | A forbidden application error, `Authorization:PermissionNotGranted`, with the detail `permission`; the unauthenticated error of `security.RequireUser` for an anonymous caller. Patterns: `BusinessException` |
| `[Authorize(permission)]` on a controller, `PermissionRequirement` and its handler | Adapted | `middleware.RequirePermission(api, checker, name)`, a huma middleware for one operation or a group of them. Asked for: "an HTTP middleware can require a permission on an operation" |
| `IsGrantedAnyAsync`, `PermissionsRequirement` (any or all of several permissions) | Dropped | No operation needs it |
| `AuthorizationInterceptor` and its registrar, `MethodInvocationAuthorizationService`, `[AllowAnonymous]` | Dropped | Patterns: interceptors and dynamic proxies. An open operation has no check and says so in a comment |
| `AbpAuthorizationService`, `AbpAuthorizationPolicyProvider`, `AuthorizationOptionsExtensions`, checks of a policy or requirement on a resource, their error codes | Dropped | ASP.NET Core's policies; permissions are the only policies here |
| Resource permissions (`Permissions/Resources/`, `ResourcePermissionRequirement`, `KeyedObject…`) | Dropped | Access to a business object is a membership or ownership check: permissions only cover administration |
| `AlwaysAllowPermissionChecker` | Dropped | The checker that grants everything is the testkit's |
| `AlwaysAllowAuthorizationService`, `AlwaysAllowMethodInvocationAuthorizationService`, `AbpAuthorizationServiceCollectionExtensions` | Dropped | The services they replace do not exist here |
| `IDynamicPermissionDefinitionStore`, `StaticPermissionDefinitionChangedEvent`, the definition caches | Dropped | Definitions are in the code of one host and do not change while it runs |
| `IsEnabled`, state checkers (`RequirePermissions…`, `RequireAuthenticated…`, features) and their serializers | Dropped | No permission is disabled or depends on a state |
| `DisplayName`, `Localization/` | Dropped | The front end translates permission names |
| `Properties`, `WithProperty`, `Providers`, `WithProviders` | Dropped | Nothing reads them |
| `MultiTenancySide`, `TelemetryPermissionInfoEnricher` | Dropped | Multi-tenancy and telemetry are out of scope |
| `AbpAuthorizationModule`, `AbpAuthorizationAbstractionsModule` | Dropped | Patterns: DI container |

## Behaviour to reproduce

- Two groups or two permissions of the same name, whatever their modules and depth, stop the host at start-up (`PermissionDefinitionContext.cs`, `AddGroup`; `StaticPermissionDefinitionStore.cs`, `AddPermissionToDictionaryRecursively`).
- An undefined permission is not granted, even when the store holds a grant for it (`PermissionChecker_Tests.cs`, `IsGrantedAsync`; `PermissionChecker.cs`).
- Permission names are compared exactly, case included (`PermissionChecker.cs`, `StringComparer.Ordinal`).
- An anonymous caller of a protected method gets an authorization error (`Authorization_Tests.cs`), which HTTP answers with 401, and 403 for a signed-in one (`DefaultHttpExceptionStatusCodeFinder.cs`).

## Differences a user of ABP would not expect

- A permission counts only when all its ancestors are granted too. ABP looks at the named permission alone and links parents and children only in its permissions dialog.
- An anonymous caller is refused before the checker is asked.
- Requiring a permission that no module defines is a refusal like any other, 403; ASP.NET Core fails with a 500.
- A checker that fails refuses the call with its own error, a 500.
- The host fills the `Registry` once its modules are built, before it seeds and serves: a module may receive it empty in its constructor and must read it later.
- The middleware is in its own package, `cairn/authorization/middleware`, so that `contracts` and `application`, which import `cairn/authorization`, do not depend on huma.
- The middleware gives its error to huma, as huma does with a handler's: `cairn/web` writes both, and keeps the text of an unexpected one on the server. An API set up without `cairn/web` would show it.
