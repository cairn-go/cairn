# Porting sheet: Volo.Abp.TestBase → `cairn/testkit`

- **Original**: `framework/src/Volo.Abp.TestBase`, with what ABP's tests add to it: `framework/src/Volo.Abp.AspNetCore.TestBase`, `Permissions/AlwaysAllowPermissionChecker.cs` of `Volo.Abp.Authorization.Abstractions`, the `TestBase` project of `templates/app` and that of the identity module, and the fake authentication of `framework/test/Volo.Abp.AspNetCore.Mvc.Tests`, in `abpframework/abp`, tag 11.0.1
- **Serves**: integration tests on a real PostgreSQL, written first and through the HTTP API, of Cairn's packages and modules. The modules of an application use the database, the client and the fake user, with their own host if they prefer

| ABP feature | Decision | In Cairn, or why not |
|---|---|---|
| `AbpIntegratedTest<TStartupModule>`, `AbpAsyncIntegratedTest`: an application made of the modules under test, started before the test and shut down after it | Adapted | `NewHost(t, postgres, modules)`: a function builds the modules, the host is closed by `t.Cleanup`. Patterns: base class inheritance |
| Their hooks (`BeforeAddApplication`, `AfterAddApplication`, `SetAbpApplicationCreationOptions`, `AfterInitialize`), used to replace a service with a fake | Adapted | The same function passes the modules what the test wants: options, fakes, other modules' contracts. Patterns: DI container |
| `GetRequiredService` and its variants (`AbpTestBaseWithServiceProvider`) | Dropped | Patterns: DI container. A test calls the HTTP API, or keeps the module it built |
| `AbpWebApplicationFactoryIntegratedTest`: the HTTP API in process, with a client that follows no redirect | Adapted | `Client`, which calls an `http.Handler` directly. Asked for: "runs a host made only of the modules under test in process" |
| `GetResponseAsync`, `GetResponseAsObjectAsync<T>` (`AbpAspNetCoreTestBase`): the expected status, then the body | Adapted | `Response.Want`, and `Response.WantProblem` for the RFC 9457 errors. abp-testing: "Check what the caller sees" |
| The obsolete `AbpAspNetCoreIntegratedTestBase` and its asynchronous form, `TestStartup`, the no-op host lifetimes, `ITestServerAccessor`, `UseAbpTestServer`, `RunAbpModuleAsync`, `GetWebProjectContentRootPathHelper` | Dropped | Workings of ASP.NET Core's test server; a Go handler needs none |
| `GetUrl<TController>` | Dropped | Patterns: auto API controllers. Routes are visible |
| `AspNetCoreTestProxyHttpClientFactory` | Dropped | Modules call each other's contracts, not HTTP proxies |
| SQLite in memory, one database for each test (template's `EntityFrameworkCoreTestModule`) | Adapted | `Postgres`: one server for each test binary, and an empty database for each test, migrated for the modules of its host. Asked for: "starts PostgreSQL 18 with testcontainers-go v0.45.0 and applies the modules' migrations" |
| `SeedTestData` (`TestBaseModule`): the modules' seeders run when the application starts | Kept | `NewHost` runs them after the migrations |
| `TestDataSeedContributor`, `AbpIdentityTestDataBuilder`; `WithUnitOfWorkAsync` | Adapted | `Host.Seed` runs a test's own seeders in one unit of work. Asked for: "helpers to seed data" |
| `AddAlwaysAllowAuthorization`, `AlwaysAllowPermissionChecker` | Adapted | `Checker`, which grants everything until the test gives it the real one. Asked for: "switches between granting everything and real checks" |
| `FakeCurrentPrincipalAccessor`, `FakeUserClaims`, `FakeAuthenticationScheme`, `CurrentUser.Change` | Adapted | `Client.As(user)`: a client whose requests are that user's, through the `Authenticator` of the testkit. Patterns: ambient state |
| None | Added | `AtOnce`, `WantOneSuccess` and `WaitForLocks`, for what happens when several requests come at the same moment, which tests of the HTTP API cover too |
| Background jobs turned off in tests (`IsJobExecutionEnabled`, template's `TestBaseModule`) | Dropped | Cairn has no background jobs |
| `ITestCounter`, `TestCounter` | Dropped | abp-testing: a test never checks call counts |
| `AbpTestBaseModule`, `AbpAspNetCoreTestBaseModule` | Dropped | Patterns: DI container |

## Behaviour to reproduce

- The application is ready when the test begins, its data seeded, and nothing of it is left after the test (`AbpIntegratedTest.cs`, `MyProjectNameTestBaseModule.cs`).
- Tests share no data (abp-testing of ABP: "Each test gets a fresh database instance").
- Without a fake user, the caller is anonymous (`AuthTestController_Tests.cs`, `Should_Call_Anonymous_Method_Without_Authentication`); with one, permissions still have to be granted.
- An answer with another status than the expected one fails the test (`AbpAspNetCoreTestBase.cs`).

## Differences a user of ABP would not expect

- The checker that grants everything still grants nothing to an anonymous caller, who gets 401.
- The user is set for each request, not for the test: several users can call at the same time.
- A seeder has no current user unless it sets one with `security.WithUser`.
