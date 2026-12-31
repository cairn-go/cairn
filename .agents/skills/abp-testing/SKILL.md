---
name: abp-testing
description: Testing the Go code of Cairn and of applications built on it - HTTP API tests on a real PostgreSQL, testkit, seeding, fakes, naming. Use when writing or reviewing Go tests.
---

> Adapted from `.agents/skills/abp-testing/SKILL.md` in `abpframework/abp`, tag 11.0.1 (commit e273527b5f99).
> ABP docs: https://abp.io/docs/latest/testing
> For a package's exact names and signatures, read its code: abp-core says where it is.

# Testing

ABP's rule: integration tests over unit tests, real services, no mock of the code under test. Cairn runs them on a real PostgreSQL, not an in-memory database.

## Seams

| Seam | For | Where |
|---|---|---|
| 1. HTTP API of a host, in process | Every module: the default | The module's root, package `<module>_test` |
| 2. A Cairn package's public Go API | A package with no HTTP API, or what HTTP cannot show (rollback, expiry) | Next to the package, package `<name>_test` |
| 3. Dependency rules | Architecture | `make depcheck`, already there |
| 4. The whole application, in a browser | The real sign-in, session cookie, emails and storage together | An end-to-end test that the application writes, one story: a rule is tested at seam 1, a page in its package |

ABP's Domain, Application and EntityFrameworkCore test projects become seam 1: a rule is tested through the API that reaches it. The test host is made only of the modules under test and of those they use.

## With `cairn/testkit`

The set-up of a test package is in the doc comment of `cairn/testkit`; its own tests are a complete example.

- **PostgreSQL**: one `testkit.Postgres` for the package, run by `TestMain`. Its container starts at the first use. `Postgres.NewDatabase(t)` gives an empty database.
- **Host**: `testkit.NewHost(t, &postgres, modules)` gives each test a host of its own, on a database of its own, migrated and seeded by the modules' seeders. The `modules` function builds the modules, those they use included, and passes them options, clock and fakes. Tests thus share nothing and run with `t.Parallel()`.
- **An application's own host** can serve its modules instead, with the real identity and permissions: `hosting.NewForTest(app, hosting.Config{…}, testkit.Authenticator{})` on the URL of `Postgres.NewDatabase(t)`. Migrate it, and call it with `testkit.NewClient(host.Handler())`, whose `As(user)` works as below. `Config.Blobs` and `Config.Emails` take fakes.
- **Current user** (ABP's `CurrentUser.Change`): `host.As(user)` is a client whose requests are that user's; `host` itself is anonymous. Then `Do(t, method, path, body)`, and `Want(t, status, &dto)` or `WantProblem(t, status, code)` on the answer. A goroutine calls only `Do` or `Send`.
- **Permissions**: `services.Checker` grants everything to a signed-in user (`AddAlwaysAllowAuthorization`), until the test calls `host.Checker.Use(checker)` with the real one. A module with permissions also has tests with real checks: a refusal without the permission, and a success with it.
- **Data** common to several tests: a seeding helper in the test package, with named ids. Seed through the API, or through contracts and the domain with `host.Seed(t, seeders...)`, not raw SQL.

## Writing a test

- Arrange, act, assert. One behaviour each; a table when only the values change.
- The name is a sentence: `TestCreateBookRefusesATakenName`.
- Check what the caller sees: status, error code, body, and what a later request returns. Never private state, call counts or framework behaviour.
- Test the edges the user stories name, races included: `testkit.AtOnce` sends requests at the same time, `testkit.WantOneSuccess` checks that one won. When the order matters, hold a lock and wait for the others with `testkit.WaitForLocks`, never by sleeping.
- Standard `testing`; `cmp.Diff` (go-cmp) for structures; `errors.Is`/`errors.As` for errors. `t.Context()`, `t.Cleanup`, `t.Helper()` in helpers.
- Fake by hand, and only at a seam: to the outside world (email, blob storage, Zitadel, clock), or to another module, whose `contracts` the test may implement.

## Anti-patterns

- An assertion loosened, or a test skipped, to pass.
- A fake repository where PostgreSQL can answer.
- `time.Sleep` to wait: move the injected clock.
- A test that asserts a constant or repeats the implementation.

## Dropped

| ABP rule | Why |
|---|---|
| `GetRequiredService`, test base classes, test modules | Patterns (abp-core): DI container, base class inheritance |
| Shouldly | Standard `testing` with go-cmp |
| NSubstitute | Hand-written fakes at seams |
| SQLite in memory | A real PostgreSQL behaves as production does; each test still gets a fresh database |
| `Should_X_When_Y` | This repository's test names are sentences without underscores |
| `WithUnitOfWorkAsync` | Services open their own unit of work; `host.Seed` opens one for a test's data |
| Tenant tests | Multi-tenancy is out of scope |
