# Porting sheet: ABP's Identity module → `cairn/modules/identity`

- **Original**: `modules/identity/src/Volo.Abp.Identity.{Domain.Shared,Domain,Application.Contracts,Application,EntityFrameworkCore,HttpApi,Web}`, `modules/identity/test` in `abpframework/abp`, tag 11.0.1
- **Serves**: administrators, who list users with their roles, manage roles and assign them, only with the matching permission. account creates and updates the local user at each sign-in and gives the first administrator their role; permission-management asks for a user's roles

| ABP feature | Decision | In Cairn, or why not |
|---|---|---|
| `IdentityRole`: name, `IsStatic` | Adapted | Aggregate `Role`, with `ddd.Audit` for ABP's creation time. The name is trimmed. Patterns: base class inheritance |
| `NormalizedName`, `ILookupNormalizer`: two names that differ by case are the same | Adapted | `Role.NormalizedName`, in upper case. ASP.NET Core also applies Unicode's normalization (NFC): here an accented letter typed as one character or as two makes two names |
| `IdentityRoleManager`: a unique name, checked by a validator before the write | Adapted | A unique index on the normalized name, whose violation is the conflict `Identity:RoleNameTaken`. ABP's index is not unique. abp-ddd: "back it with a unique index" |
| A static role is neither renamed nor deleted (`StaticRoleRenaming`, `StaticRoleDeletion`) | Kept | Methods of `Role` |
| `IdentityRole.IsDefault`, `IsPublic` | Dropped | New users have no role, which an administrator gives them |
| `IdentityRoleNameChangedEvent` and its ETO | Dropped | Its one use is to rename the grants of a role, which ABP keys by name. Cairn's grants are keyed by the role's id |
| `EntityDeletedEto<IdentityRoleEto>`, on which permission-management deletes the role's grants | Adapted | `shared.RoleDeleted`, raised by `Role.Delete` and handled in the same transaction by permission-management |
| `IdentityUser`: name, email, roles; `AddRole`, `IsInRole` | Adapted | Aggregate `User`, keyed by `subject`, Zitadel's `sub`. The email is optional and not unique, since the account is Zitadel's and may have none. Asked for: "The local user is keyed by Zitadel's `sub`" |
| `IdentityUserManager.CreateAsync`, `UpdateAsync`, the external login's creation of a local user | Adapted | `contracts.UserIntegrationService.CreateOrUpdate`, called by account at each sign-in. No route: an administrator creates no user. Asked for: "through identity's contracts only" |
| `IIdentityUserIntegrationService`: `GetRoleNamesAsync` | Adapted | `contracts.UserIntegrationService.GetRoleIDs`: ids, since grants are keyed by them |
| `IIdentityUserIntegrationService`: finding, searching and counting users and roles | Adapted | `contracts.UserIntegrationService` and `RoleIntegrationService`, `Get` and `GetList`, for permission-management, which lets an administrator choose a role or a user. `RoleIntegrationService.Lock` is Cairn's: it keeps a role while another module saves something about it |
| `IIdentityUserIntegrationService.SearchByIdsAsync` | Adapted | `contracts.UserIntegrationService.GetLookup`: the names and emails of several users in one query, without their roles, for a module that shows who did what. It fails with `Identity:UserNotFound` when one of them does not exist, where ABP returns those it finds: the ids come from data that refer to users, who are never deleted |
| `IIdentityUserLookupAppService`, `IUserRoleFinder` | Dropped | The contracts above are enough |
| `IIdentityUserAppService.GetListAsync`: filter, sorting, paging | Adapted | `GET /api/identity/users`, with the roles of each user, where ABP asks for them user by user. The filter looks in the name and the email |
| `GetRolesAsync`, `GetAsync` and the `FindBy…` methods of users | Dropped | The list has what the page shows |
| `UpdateRolesAsync`: replaces the roles of a user | Adapted | `PUT /api/identity/users/{id}/roles`, with role ids, protected by `Identity.Users.ManageRoles` where ABP asks for `Users.Update`. Nobody edits a user here, so there is no `Update` |
| `FilterRolesByCurrentUserAsync`: who has not the admin role only changes roles they hold | Adapted | The same rule, in `User.ChangeRoles`, but a change it forbids is refused with `Identity:RoleNotHeld` (403) instead of being left out of a successful answer. The caller must know that nothing was done |
| `GetAssignableRolesAsync` | Kept | `GET /api/identity/users/assignable-roles`, protected by `Identity.Users.ManageRoles`, which alone makes it useful |
| `UserContextRequiredForRoleAssignment` | Adapted | The permission check already refuses an anonymous caller (401). abp-authorization: explicit check |
| `IIdentityRoleAppService`: `GetAllListAsync`, `CreateAsync`, `UpdateAsync`, `DeleteAsync` | Kept | `GET` and `POST /api/identity/roles`, `PUT` and `DELETE /api/identity/roles/{id}`. The whole list, sorted by name |
| `IIdentityRoleAppService`: `GetAsync`, the paged list and its filter, `GetListWithUserCountAsync` | Dropped | Roles are few: the page shows them all, and searches them by name in the browser |
| `IdentityPermissions` and their definitions | Adapted | `contracts`: `Identity.Users`, `Identity.Roles` and their children. No `Create`, `Update`, `Delete` or `ManagePermissions` |
| `IdentityDataSeeder`: the static role `admin` | Adapted | The seeder of the module creates the role only. The first administrator is an account of Zitadel, to which `UserIntegrationService.AssignAdminRole` gives the role at sign-in, outside the guard: nobody holds the role yet |
| `PermissionDataSeedContributor` finds the admin role by its name | Adapted | `contracts.RoleIntegrationService.GetAdminRole`, for permission-management, whose grants need its id |
| `IdentityRoleConsts`, `IdentityUserConsts` | Kept | Constants of `shared`, 256 for names and emails |
| `AbpIdentityDbProperties`, the model builder extensions, the EF Core repositories | Adapted | The ent layer, with the prefix `identity_`. Patterns: generic repository |
| Pages of users and roles, their modals, the menu contributor | Adapted | `ui`, in React. frontend |
| The action "Permissions" of a user and of a role, which opens the modal of permission-management | Adapted | A slot in the rows, `IdentityPagesSlots`, which `@cairn-go/shell` fills with the button and the dialog of permission-management for who may grant. The page holds the dialog, out of the rows: a row may go while the dialog is open |
| Deletion of users, `UserSelfDeletion`, `UserDeletedEventHandler`, `IsActive`, `Leaved` | Dropped | Accounts are closed in Zitadel |
| Passwords and their history, passkeys, two factors, token providers, lockout, email and phone confirmation, external logins and their providers, sign-in manager, `IdentityOptions` and settings | Dropped | Zitadel's. Asked for: "Registration, passwords, email verification and password reset are Zitadel's" |
| Sessions, dynamic claims and their cache, the claims principal factory | Dropped | `cairn/session` keeps sessions; the current user has no claims, and roles are read from the database |
| User and role claims, claim types | Dropped | Nothing here uses them |
| Organization units, security logs, link users, user delegation | Dropped | Nothing here uses them |
| Concurrency stamps, `EntityVersion` | Adapted | For a user's roles, `previousRoleIds`: the roles that the caller read. If they changed since, the answer is the conflict `Identity:UserRolesChanged` (409). The user's row is locked meanwhile (abp-ef-core). A role has only its name: the last renaming wins |
| `IdentityUser.LastSignInTime`, `UpdateLastSignInTimeAsync` | Dropped | No page shows it |
| `IdentityUserEmailChangedEto`, `IdentityUserUserNameChangedEto` | Dropped | No module keeps a copy of a user's name or email |
| `IdentityUserManager.UpdateRoleAsync`: moves the users of a role to another | Dropped | Nothing here uses them |
| Tenants, extra properties, localization, MongoDB, `HttpApi.Client`, Blazor, the installer | Dropped | Out of scope (abp-module) |
| `Volo.Abp.PermissionManagement.Domain.Identity` | Dropped | The grants of roles and users are permission-management's |

## Behaviour to reproduce

- Role names are unique whatever their case; a role may change the case of its own name (`IdentityRoleManager.cs`, `RoleManager` of ASP.NET Core).
- Saving a static role under its current name is not a renaming (`SetRoleNameAsync`).
- Deleting an unknown role succeeds (`IdentityRoleAppService.DeleteAsync`). Users lose a deleted role (cascade of the EF Core model).
- Who holds `admin` assigns and removes any role; anybody else only roles they hold, for themselves as for others (`IdentityUserAppService_Tests.cs`, `UpdateRolesAsync_*`).
- A user may remove their own roles, `admin` included (`UpdateRolesAsync_Self_Can_Remove_Own_Roles`).
- Seeding twice creates the role once (`IdentityDataSeeder.SeedAsync`).

## Differences a user of ABP would not expect

- A forbidden change of roles fails as a whole, where ABP applies the permitted part and answers a success.
- Replacing the roles of a user needs the roles that they had when read, in place of a concurrency stamp.
- `UserIntegrationService` and `RoleIntegrationService` check no permission: they work for the application itself, and have no route.
- Nothing prevents the last administrator from removing their own role, as in ABP.
