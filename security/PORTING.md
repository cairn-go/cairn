# Porting sheet: Volo.Abp.Security → `cairn/security`

- **Original**: `framework/src/Volo.Abp.Security`, `framework/test/Volo.Abp.Security.Tests`, and the request's side of it in `framework/src/Volo.Abp.AspNetCore/Volo/Abp/AspNetCore/Security/Claims`, in `abpframework/abp`, tag 11.0.1
- **Serves**: knowing who calls, in every application service: checks of membership and of permission, the endpoint of the current user, and who created or changed a row. `cairn/session` says who the user of a request is; `cairn/testkit` sets a fake one

| ABP feature | Decision | In Cairn, or why not |
|---|---|---|
| `ICurrentUser`, `CurrentUser` | Adapted | `CurrentUser(ctx) (User, bool)`. Patterns: ambient state |
| `ICurrentUser.IsAuthenticated`: the user has an id | Adapted | The boolean of `CurrentUser`: false for a `User` without an id. Patterns: ambient state |
| `Id`, `Name`, `Email` | Adapted | Fields of the `User` struct instead of claims looked up by name. A user has an email and a name |
| `CurrentUserExtensions.GetId`: the id, where a user is required | Adapted | `RequireUser(ctx) (User, error)` returns an unauthenticated application error instead of failing on a null. Asked for: "requiring one fails with an application error" |
| `AbpAuthorizationException` for an anonymous caller | Adapted | The same error, `Security:Unauthenticated`, answered with 401. Patterns: `BusinessException` |
| `ICurrentPrincipalAccessor.Principal`, `CurrentPrincipalAccessorBase` | Adapted | The `User` held by the context. Patterns: ambient state |
| `ICurrentPrincipalAccessor.Change`, `CurrentPrincipalAccessorExtensions` | Adapted | `WithUser(ctx, user)` returns a derived context; there is nothing to dispose. Patterns: ambient state |
| `HttpContextCurrentPrincipalAccessor`: the principal is that of the request | Adapted | `Middleware(authenticator, fail)` puts the user that an `Authenticator` finds in the request's context. Asked for: "a middleware sets the current user from an authenticated principal (its source is an interface, filled by the session later)" |
| `ThreadCurrentPrincipalAccessor` | Dropped | Patterns: ambient state. A context without a user is anonymous |
| `Roles`, `IsInRole` | Dropped | abp-authorization, anti-patterns: check a permission, not a role. The permission checker reads the user's roles where they are stored, so a change applies at once |
| `UserName`, `SurName`, `PhoneNumber`, `PhoneNumberVerified`, `EmailVerified` | Dropped | The local user has an email and a name, and nothing uses the others here. Email verification is the provider's, seen at sign-in |
| `FindClaim`, `FindClaims`, `GetAllClaims`, `FindClaimValue`, `AbpClaimTypes`, `AbpClaimsIdentityExtensions` | Dropped | No claims: `User` has typed fields |
| `SessionId`, `RememberMe` | Dropped | They belong to the session, `cairn/session` |
| `IAbpClaimsPrincipalFactory` and its contributors, `AbpClaimsMapMiddleware`, `AbpClaimsTransformation` | Dropped | The `Authenticator` builds the `User` itself: there are no claims to add or rename |
| Dynamic claims: `IAbpDynamicClaimsPrincipalContributor`, `AbpDynamicClaimsMiddleware`, the remote contributors and their cache | Dropped | They refresh the claims kept in a cookie or token. The session is on the server and is read at each request |
| `ICurrentClient`, `ClientId` | Dropped | No machine client calls the API |
| `TenantId`, `EditionId`, impersonation | Dropped | Multi-tenancy and impersonation are out of scope |
| `AbpRoleConsts.AdminRoleName` | Dropped | The admin role belongs to the identity module |
| `IStringEncryptionService` | Dropped | Nothing encrypts text |
| `ISecurityLogManager`, `ISecurityLogStore`, `AbpSecurityLogOptions` | Dropped | Nothing reads a security log |
| `AbpSecurityModule` | Dropped | Patterns: DI container |

## Behaviour to reproduce

- Without a principal, the current user is anonymous, not an error (`Claims/CurrentPrincipalAccessor_Tests.cs`, `Should_Get_Changed_Principal_If`).
- A changed user holds within its scope, scopes nest, and the outer user is back after them (same test).
- A principal without an id is not authenticated, whatever else it says (`Users/CurrentUser.cs`, `IsAuthenticated`).

## Differences a user of ABP would not expect

- The all-zero id is no id; ABP takes `Guid.Empty` for a user.
- When the `Authenticator` fails (the session store is down), the request stops there and `fail` answers it: going on as anonymous would send signed-in users to the sign-in page.
- The user is found once, before the handler runs; ABP reads `HttpContext.User` at each access. Code that signs someone in and then needs them as the current user in the same request calls `WithUser`.
- The middleware always replaces the user the request's context held, by nobody when the request is anonymous.
