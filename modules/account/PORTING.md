# Porting sheet: ABP's Account module → `cairn/modules/account`

- **Original**: `modules/account/src/Volo.Abp.Account.{Application.Contracts,Application,HttpApi,Web,Web.OpenIddict}` and `modules/account/test`; `framework/src/Volo.Abp.AspNetCore.Authentication.OpenIdConnect`; for the current user, `CurrentUserDto.cs`, `ApplicationAuthConfigurationDto.cs` and `AbpApplicationConfigurationAppService.cs` in `framework/src/Volo.Abp.AspNetCore.Mvc{.Contracts,}/Volo/Abp/AspNetCore/Mvc/ApplicationConfigurations`, in `abpframework/abp`, tag 11.0.1
- **Serves**: signing in and out through an OpenID Connect provider, Zitadel by default; the first administrator; and what the front end shows to the current user

The module has no table, hence no ent layer and no migration: users are identity's, sessions `cairn/session`'s.

| ABP feature | Decision | In Cairn, or why not |
|---|---|---|
| `Pages/Account/Login` with a single external provider and local login disabled (`IsExternalLoginOnly`): goes straight to the provider | Adapted | `GET /auth/login` always does. Asked for: "Zitadel is the identity provider" |
| Login with a password, "remember me", lockout, two factors, `CheckPassword`, `AbpLoginResult`, `EnableLocalLogin`, the list of external providers, Windows authentication (`AbpAccountOptions`) | Dropped | Passwords are Zitadel's |
| `AddAbpOpenIdConnect`: the code flow, with `state`, `nonce` and PKCE from ASP.NET Core | Adapted | `internal/httpapi`, with zitadel/oidc. The three values wait in a cookie of the browser until the callback. Asked for: "a confidential OIDC client running the authorization code flow with PKCE" |
| In `AddAbpOpenIdConnect`: the tenant, the culture, pushed authorization, dynamic claims | Dropped | Multi-tenancy and server-side localization are out of scope; the rest is not needed to sign in and out |
| `OnGetExternalLoginCallbackAsync` | Adapted | `GET /auth/callback`, then `AccountAppService.SignIn`. Patterns: auto API controllers |
| The callback looks for the user by login, then by email, and links the account to the user of that email | Adapted | By the subject alone: an email never leads to somebody's user. Asked for: "The local user is keyed by Zitadel's `sub`" |
| An unknown user is sent to `Register` to confirm a user name and an email | Adapted | The user is created at once, through identity's contract. Their account already exists: it was created on Zitadel's page |
| `OpenIdLocalUserCreationClient`: creates or updates the local user when a token is validated, and logs a failure without stopping the sign-in | Adapted | `UserIntegrationService.CreateOrUpdate` at each sign-in, in the process. A failure stops the sign-in: a session needs its user, and shows the name and email of the account as they are now |
| A user who is not allowed to sign in is refused (`RequireConfirmedEmail` among the reasons) | Adapted | An account whose email is not verified is refused, `Account:EmailNotVerified`; one without an email signs in: whoever types somebody else's address must not act under it. No lockout, deactivation or forced password change here |
| An error of the callback goes back to `Login`, or to the error page; a user who refuses at the provider goes to `/` (`AccessDeniedPath` in `AddAbpOpenIdConnect`) | Adapted | All to the page `/account/error` of the React package, which translates the code. Going back to `Login` would loop, since Zitadel signs the same account in again. frontend: errors |
| `RedirectSafelyAsync`, `IsLocalUrl`: `returnUrl` only leads to this site | Adapted | Paths only, whatever `AppUrlOptions.RedirectAllowedUrls` allows in ABP. `returnUrlHash` is part of `returnUrl` |
| `Logout` (`GET`), `LoggedOut`, its iframe of the other applications | Adapted | `POST /auth/logout` ends the session, then the browser goes to Zitadel's end of session and comes back to `/`. A link or an image of any site can send a `GET`. The `POST` relies on the host's cross-origin protection, which `cairn/hosting` puts around every request (sheet of `cairn/web`) |
| `AbpAccountUserMenuContributor`: "Log out" and "My account" | Adapted | `UserMenu`, with the name and "Sign out", for the foot of a sidebar or the header of a page. There is no "My account" page |
| `ApplicationConfigurationDto.CurrentUser` and `Auth.GrantedPolicies` | Adapted | `GET /api/account/current-user`: id, name, email and names of the permissions. An anonymous caller gets a 401, which sends them to sign in, where ABP answers `isAuthenticated: false`. The front end hides what the user may not do |
| The rest of `CurrentUserDto` (roles, tenant, impersonator, phone, session) and of the application configuration | Dropped | Nothing shows it. The front end decides on permissions, never on roles (abp-authorization) |
| First administrator: `IdentityDataSeeder` creates the user `admin` with a password | Adapted | `SignInConfig.FirstAdminEmail`: this account gets the role `admin` at its first sign-in: there is no password to seed |
| `IAccountAppService`: `RegisterAsync`, password reset and its emails; `IsSelfRegistrationEnabled` | Dropped | Zitadel's pages |
| `IProfileAppService`, `Manage`, the profile page contributors | Dropped | Name, email and password are changed in Zitadel; the next sign-in brings them |
| `IDynamicClaimsAppService` | Dropped | `cairn/security` holds no claims: permissions are read at each check |
| `IdentitySecurityLogManager`: a log of sign-ins and sign-outs | Dropped | Audit logging is out of scope |
| `Pages/Account/AccessDenied` | Dropped | The app hides what is not allowed, and the API answers 403 |
| `Web.OpenIddict`, `Web.IdentityServer` (login, consent, error pages) | Dropped | No OIDC server of our own |
| Account linking, tenants, extra properties, localization, `HttpApi.Client`, Blazor, the installer | Dropped | Out of scope (abp-module) |

## Behaviour to reproduce

- A refused user gets no session (`ExternalLoginSecurityLog_Tests.cs`, `Callback_Should_Record_Terminal_Failure_Without_Signing_In`).
- A callback without a valid answer of the provider signs nobody in (`Callback_Should_Not_Record_A_Login_Without_An_External_Ticket`).
- The user who signs in is the account's, whoever was signed in before (`Callback_Should_Log_The_Target_Account_When_Another_User_Is_Signed_In`).

## Differences a user of ABP would not expect

- The name is the account's display name or, failing that, its user name, its email or its subject, cut at 256 characters.
- The role `admin` is only given at the first sign-in. Someone who signed in before their email was configured does not get it, and someone who lost it does not get it back.
- Zitadel accepts several accounts with one verified email: each of them, held by whoever reads that mailbox, is the first administrator at its first sign-in.
- The user is saved before the session is created. If the session fails, the user stays, and signing in again is enough.
- Signing out of here signs out of Zitadel, hence of every application that relies on that session.
- The browser gets no token when a user signs in. At sign-out, the id token goes through it once, in the address of Zitadel's end of session (`id_token_hint`), as OpenID Connect provides: the browser has to go there itself, with Zitadel's cookie.
- A browser with five sign-ins left unfinished forgets them when it begins another one.
