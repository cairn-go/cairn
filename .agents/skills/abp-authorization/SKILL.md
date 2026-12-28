---
name: abp-authorization
description: Cairn permissions and access checks - permission definitions, explicit checks, current user, ownership. Use when defining or checking a permission, reading the current user, or reviewing who may call an application service.
---

> Adapted from `.agents/skills/abp-authorization/SKILL.md` in `abpframework/abp`, tag 11.0.1 (commit e273527b5f99).
> ABP docs: https://abp.io/docs/latest/framework/fundamentals/authorization
> For a package's exact names and signatures, read its code: abp-core says where it is.

# Authorization

## Defining permissions

In the module's `contracts`, with `cairn/authorization`: a `PermissionGroup` per module, holding `Permission`s with `Children`, declared to the host by the module descriptor (`Permissions`). The host adds those of every module to an `authorization.Registry`, which refuses a group or permission name used twice. It does so before it seeds, so a new permission is granted to `admin` at the next migration, whatever the order of the modules.

- Names are constants: `Module.Resource` and `Module.Resource.Action`, such as `Identity.Roles` and `Identity.Roles.Create` (Go: `PermissionRoles`, `PermissionRolesCreate`).
- A child is an action on its parent's resource.

## Granting

- **Differs from ABP, which checks the named permission alone:** a permission is effective only when it and all its ancestors are granted, to the user or to any of their roles, combined. The rule is `Registry.IsEffective`.
- Granting a child also grants its ancestors; revoking a parent also revokes its descendants (`Registry.Ancestors`, `Registry.Descendants`). The server does it, not the page.
- ABP's guards stay: nobody assigns a role or grants a permission they do not hold themselves. A holder of `admin` is exempt: they assign any role and grant any permission. The system gives the first administrator's role through identity's contracts, outside the guard. A forbidden change is refused as a whole, where ABP drops it silently. The static `admin` role is neither renamed nor deleted. Each seeding (`entcore.Seed`) gives `admin` every permission again.

## Checking access

- **Explicit, in the application service**, as the first statement, or right after `security.RequireUser` when the method needs the user: `authorization.Require(ctx, s.checker, name)` returns a forbidden application error when the permission is missing, and the unauthenticated one for an anonymous caller. It replaces `[Authorize]` and `CheckPolicyAsync`.
- To branch without failing (`IsGrantedAsync`), ask the `authorization.Checker` interface: `IsGranted(ctx, name)`. For all that a user may do, permission-management's contract has `PermissionIntegrationService.GetGrantedNames`. permission-management implements the checker; the testkit has one that grants everything. identity is built before its implementation, which needs identity: the host gives it a checker of its own, which passes each question on to the implementation once that is built.
- A middleware may also require a permission on an operation, or a group of them, before its input is read: `middleware.RequirePermission(api, checker, name)`, of `cairn/authorization/middleware`, for `internal/httpapi`. No module needs it today. The application service still checks: other modules call it without HTTP.
- An operation open to anonymous users says so in its interface comment and at its route (`[AllowAnonymous]`). The rest requires a user. Example: reading an invitation, for whoever has its token.
- A secret that gives access, such as that token, is random (`rand.Text`), stored as its hash only, and never returned by the API nor logged.
- A short code that people type, such as a code to join a group, can be guessed: it gives no access by itself, each user has a limited number of attempts, all counted, and a wrong code gets one answer whatever is wrong with it.
- Permissions cover the administration of the application. Access to a business object is a membership or ownership check, also in the application service.

## Current user

- `security.RequireUser(ctx)` returns the user (`ID`, `Name`, `Email`) or an unauthenticated error, to return as is; `security.CurrentUser(ctx)` returns the user and false for an anonymous caller, where that is allowed. In application services and the layers above: the domain receives an id.
- `security.Middleware`, which the host puts around the API, sets it from the request, once. `security.WithUser(ctx, user)` replaces it in a derived context (`ICurrentPrincipalAccessor.Change`).
- An application's host gives it the sessions, `session.Store` (`cairn/session`), as its `Authenticator`. Only the account module (`cairn/modules/account`) creates and revokes them, when a user signs in and out; the name and email of the current user are those of the last sign-in.
- **Each host must refuse what a page of another origin sends**: Cairn does not. The session is a cookie, which the browser adds by itself: without this protection, a page of another subdomain of the same site, which `SameSite=Lax` lets through, acts for whoever is signed in. The host puts the standard library's `http.NewCrossOriginProtection` around its whole handler, with the public address as a trusted origin (`AddTrustedOrigin`): see "Write a host" in Cairn's README. When reviewing a host, look for it.
- That protection lets GET, HEAD and OPTIONS through, so a GET route changes nothing that a user decides. One exception: the callback of the sign-in, protected by the `state` of OpenID Connect. A read that brings up to date what a service outside has changed, once the access is checked, keeps to the rule: whoever makes a browser send it decides nothing of what is saved, and the audit keeps no change by the user.
- The user holds no roles: only the `Checker` reads them.
- Identity comes from the context only, never from a DTO, a query parameter or a header.

## Ownership

Load the object, compare its owner or its members with the current user, return a forbidden error, then act. When others must not learn that the object exists, as for a private group, the error is the not found one of an unknown id, in every operation. Whoever changes the members of a group locks it first, so that they stay the same until the end of the unit of work; what was read before the lock is read again. A module whose data belong to a group asks the module of the groups, through its contracts: a plain read to show something, one that locks in the unit of work that saves something, before it locks or changes any row of its own. A list is filtered by the current user in the repository query, through a method that takes their id.

## Anti-patterns

- A check of a role's name instead of a permission.
- An application service method with no access check and no comment saying it is open, or that it is an integration service.
- A check made only by the front end, the handler or the middleware.
- A permission name written as a literal.

## Dropped

| ABP rule | Why |
|---|---|
| `[Authorize]`, `[AllowAnonymous]` attributes | Patterns: interceptors and dynamic proxies |
| Localized permission names | The front end translates permission names |
| `MultiTenancySides` | Multi-tenancy is out of scope |
| `RequireFeatures` | Features are out of scope |
| `IPermissionManager` for any module | Granting belongs to the permission-management module's API |
