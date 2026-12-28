# Porting sheet: ABP's PermissionManagement module → `cairn/modules/permission-management`

- **Original**: `modules/permission-management/src/Volo.Abp.PermissionManagement.{Domain.Shared,Domain,Application.Contracts,Application,EntityFrameworkCore,HttpApi,Web}`, `modules/permission-management/test`, and `modules/identity/src/Volo.Abp.PermissionManagement.Domain.Identity`, in `abpframework/abp`, tag 11.0.1
- **Serves**: administrators, who grant and revoke permissions to a role or a user, grouped by module; only those with a permission administer: this module answers the checks of every other. account gives the front end the permissions of the current user

| ABP feature | Decision | In Cairn, or why not |
|---|---|---|
| `PermissionGrant`: name, provider name (`R` or `U`), provider key; a row is a grant | Adapted | A row of the aggregate `Grants`, all the permissions granted to one role or user, since a change concerns several of them at once. ABP wonders about it too ("To aggregate root?"). No audit columns, as in ABP. abp-ddd: "a rich model" |
| The provider key of a role is its name | Adapted | Its id, so that a renamed role keeps its grants. identity's sheet: "Cairn's grants are keyed by the role's id" |
| `RoleUpdateEventHandler`, `UpdateProviderKeyAsync` | Dropped | A role's id never changes |
| `RoleDeletedEventHandler`, `IPermissionManager.DeleteAsync` | Adapted | A handler of identity's `shared.RoleDeleted`, in the transaction of the deletion. abp-infrastructure |
| `UserDeletedEventHandler` | Dropped | identity deletes no user |
| `PermissionStore`, `IPermissionManager.GetAsync`, the providers `UserPermissionManagementProvider` and `RolePermissionManagementProvider`: a user's permissions are theirs and those of their roles | Adapted | `Checker`, which implements `authorization.Checker` by the rule of `Registry.IsEffective`: a permission needs its ancestors too. abp-authorization, Granting |
| `IPermissionManagementProvider`, `PermissionManagementOptions.ManagementProviders`: other kinds of holders | Dropped | Only roles and users hold permissions |
| `PermissionManagementOptions.ProviderPolicies`: a policy for each provider | Adapted | One permission, `PermissionManagement.Grant`, for both. Asked for: that one name |
| `IPermissionAppService.GetAsync(providerName, providerKey)`: the definitions by group, with `parentName`, `isGranted`, `grantedProviders`, `isEditable` and the holder's name | Adapted | `GET /api/permission-management/permissions?providerName=&providerKey=`. `isGranted` tells of the holder's own grants, and `grantedByRoles` names the roles from which a user also has the permission: ABP mixes both in `isGranted`, and its page cannot grant to a user what a role gives them. An unknown role or user is an error (404) |
| `UpdateAsync(providerName, providerKey, permissions)`: a list of names, each granted or not | Adapted | `PUT` on the same path, with the names granted from now on and those that the caller had read, as identity does for a user's roles (its sheet, concurrency stamps) |
| `permission-management-modal.js`: ticking a child ticks its ancestors, unticking a parent unticks its descendants | Adapted | On the server, in `Grants.Change`; the page shows the same at once. abp-authorization, Granting |
| `FilterInputPermissionsByCurrentUserAsync`: who has not the role `admin` only grants and revokes permissions they hold | Adapted | The same rule, but a change it forbids is refused as a whole, `PermissionManagement:PermissionNotHeld` (403), instead of being left out. It also counts the ancestors and descendants that change. abp-authorization, Granting |
| `SetAsync` ignores undefined permissions | Adapted | Refused, `PermissionManagement:UnknownPermission` (422), as other invalid input (abp-application-layer, Errors): ABP allows for definitions that another service removes, and there is none here |
| `IPermissionManager` (`GetAllAsync`, `SetAsync`) for any module, `UserPermissionManagerExtensions`, `RolePermissionManagerExtensions` | Dropped | abp-authorization, Dropped: "Granting belongs to the permission-management module's API" |
| `PermissionDataSeedContributor`: `admin` gets every permission it lacks | Kept | The module's seeder, at each migration, from the definitions of every module of the host. Decided: "Start-up seeding gives admin every permission again" |
| `IPermissionDataSeeder.SeedAsync(providerName, providerKey, permissions)`: seeds any holder | Dropped | The one holder to seed is `admin` |
| `IPermissionIntegrationService`, `PermissionFinder`: which of these permissions a user has | Adapted | `contracts.PermissionIntegrationService.GetGrantedNames`: all those that a user effectively has, for account. No route: the "current user" endpoint is account's, which the front end reads when it starts |
| `SearchResourceProviderKeyAsync` and its lookup services, which find a role or a user; the pages of Identity open the modal | Adapted | `GET /api/permission-management/roles` and `/users`, answered through identity's contracts, for the page of this module. The rows of identity's pages open the same dialog in place: the app puts it, with its button, in their slot (`IdentityPagesSlots`), since modules do not import each other. frontend: "Another module's data comes from this module's own API" |
| `PermissionManagementModal`: tabs by group, indentation by depth, permissions from another provider shown as such | Adapted | `ui`, in React: the page of roles and users, and a dialog with a section for each group, which opens and closes. A permission that a user has from a role names it, is counted apart and can still be granted to them, where ABP locks it: they then keep it if they lose the role |
| In the modal: search, "select all", the count of granted permissions of each tab | Adapted | The search finds a permission by its label, its technical name or its group, and keeps its ancestors in sight. "Select all", for the dialog or a group, acts on what the search finds, never on ancestors shown only to say where it is, and leaves out what would touch a permission that the caller may not change. The counts are about the holder's own grants, the only ones that the dialog changes |
| In the modal: the warning before saving nothing | Dropped | Saving without a change closes the dialog: there is nothing to warn about |
| In the modal: groups sorted by display name | Adapted | In the order of the host's modules, as the registry lists them (abp-authorization, Defining permissions) |
| The page reloads when the current user's permissions change; `CurrentApplicationConfigurationCacheResetEventData`, after a save | Dropped | The app loads the permissions once, from account's endpoint: they show at the next load |
| `GetByGroupAsync` | Dropped | The page shows every group |
| `PermissionGrantConsts`, `PermissionDefinitionRecordConsts` | Adapted | `shared.MaxPermissionNameLength`, 128, for the column and the aggregate (abp-ef-core, limits). The key is a UUID |
| `AbpPermissionManagementDbProperties`, the model builder, the EF Core repository | Adapted | The ent layer, with the prefix `permission_management_`. Patterns: generic repository |
| Two concurrent changes: the last one wins, permission by permission | Adapted | The conflict `PermissionManagement:GrantsChanged` (409) when the grants are no longer those that the caller read, as for a user's roles (identity's sheet, concurrency stamps) |
| `PermissionGrantCacheItem` and its invalidation | Dropped | No distributed cache (abp-infrastructure): each check reads the database |
| Definitions saved in the database: `PermissionDefinitionRecord`, `PermissionGroupDefinitionRecord`, `StaticPermissionSaver`, `DynamicPermissionDefinitionStore`, their serializer, events and options | Dropped | They share definitions between services. Here one host has them all in its `authorization.Registry` |
| Resource permissions: `ResourcePermissionGrant`, its manager, store, providers, routes and modals | Dropped | Access to a business object is a membership or ownership check: permissions only cover administration |
| `IsEnabled`, state checkers, `AllowedProviders`, multi-tenancy sides, display names and their localization | Dropped | The definitions of `cairn/authorization` have none of them |
| `HttpApi.Client`, Blazor, MongoDB, the installer, tenants, extra properties | Dropped | Out of scope (abp-module) |

## Behaviour to reproduce

- Granting what is granted, or revoking what is not, changes nothing (`PermissionManager_Tests.cs`, `Multiple_SetAsync_Should_Not_Write_Unchanged_Permissions`).
- Grants and revocations of one request are applied together, or not at all (`Update_Should_Apply_Grants_And_Revokes_Together`).
- Who does not hold a permission sees it, but neither grants nor revokes it; a holder of `admin` may, even without the permission (`PermissionAppService_Tests.cs`, `Update_Should_Not_*`, `Update_Should_Allow_Admin_*`, `Get_Should_Mark_*`).
- An undefined permission is not granted, even with a row in the database; an anonymous caller has none (`PermissionChecker_Basic_Tests.cs`, `PermissionChecker_User_Tests.cs`).
- Seeding adds the missing grants of `admin` and removes none (`PermissionDataSeeder.cs`): a permission taken from `admin` comes back at the next migration.

## Differences a user of ABP would not expect

- A child without its parent gives nothing, whoever grants it. When one request grants a child and revokes its parent, the revocation wins.
- A forbidden change fails as a whole, where ABP applies the permitted part and answers a success. Revoking a parent is forbidden to who lacks one of its granted children.
- A new version may put a parent above a permission already granted: the grant counts again once someone grants the parent, even someone who does not hold the child. The guard looks at the permissions that change, as in ABP.
- A change needs the grants that the caller had read.
- `isGranted` leaves out what a user has from their roles.
- As in ABP, an administrator may take `PermissionManagement.Grant` from `admin`: if nobody else has it, nobody grants anything until the next migration.
