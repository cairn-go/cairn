---
name: abp-dependency-rules
description: Which layer, module and part of the repository may import which, in Go and in React packages. Use when adding a package or an import, when make depcheck fails, or when reviewing where a piece of code belongs.
---

> Adapted from `.agents/skills/abp-dependency-rules/SKILL.md` in `abpframework/abp`, tag 11.0.1 (commit e273527b5f99).
> ABP docs: https://abp.io/docs/latest/framework/architecture/best-practices/module-architecture (the original skill has no link)
> For a package's exact names and signatures, read its code: abp-core says where it is.

# Dependency rules

ABP's principles hold: the domain never depends on infrastructure, layers depend on abstractions, data is reached through repositories. `rules.go` of `cairn/tools/depcheck` is the authority, run by `make depcheck`; a module's folders are described in abp-module.

## Inside a module

| Layer | Imports, of its module | Notable refusals |
|---|---|---|
| `shared` (Domain.Shared) | Nothing | Infrastructure |
| `contracts` (Application.Contracts) | `shared` | Infrastructure, huma |
| `internal/domain` (Domain) | `shared` | Infrastructure, `contracts`, `cairn/uow`, `cairn/security` |
| `internal/application` (Application) | `domain`, `contracts`, `shared` | Infrastructure, `internal/ent`, providers |
| `internal/ent` (EntityFrameworkCore) | `domain`, `shared` | huma, `cairn/web` |
| `internal/providers/<name>` (none in ABP) | `domain`, `shared` | huma, `cairn/web`, ent, pgx, `database/sql` |
| `internal/httpapi` (HttpApi) | `contracts`, `shared` | `application`, `domain`, ent, pgx, `database/sql` |
| Module descriptor (root) | Every layer | The ent and Atlas libraries |

"Infrastructure" is every third-party Go module, and what reaches the outside world in the standard library: `database/sql`, `net` and its protocols, `os`, `syscall`. The first four layers may import only the Cairn packages listed for them in `rules.go`: a new Cairn package that they need is added there, in the change of Cairn that brings it.

## Between modules

- A module imports only another module's `contracts` and `shared`; Go's `internal/` refuses the rest. The host imports only module descriptors.
- **Differs from ABP's "use events or domain":** to ask another module something, call its `contracts` interface; to react to what happened there, subscribe to its event (abp-infrastructure).
- Cairn never imports an application, tests included. Cairn's packages import no module, but for `cairn/hosting` and the commands of `cairn/cmd`: they put its modules together, and the check treats them as a host. Only the hosts of applications, and the tests at a module's root, import `cairn/hosting`.
- Tests at a module's root may also import other modules' descriptors, `cairn/testkit`, the host, and the packages that the check is told only tests may import (`-test-only`), such as a fake of a service outside.
- The samples of Cairn's tests, below its `testdata` folders, are for Cairn's own tests. An application's tests use its real modules, or a small one written in the test.

## React packages

- A module's package (`ui/`) is reached only through the entries of its `exports` field: `index.ts` and, for a module of Cairn with pages, `styles.css`, which tells Tailwind where its class names are. An application's own style sheet names the folders of its modules instead. Everything else is under `src/internal/`.
- It imports Cairn's shared front-end packages and its own generated client, never another module's package or client. Data of another module comes from its own module's API.
- `@cairn-go/shell` is no shared package: only the app imports it. It puts Cairn's own modules together, and imports their packages for that, by their entries too.
- Cairn's front-end packages and module packages never import a package of an application. Only the app imports every module's package, and no package imports a sample one, tests included.
- The `exports` field, eslint-plugin-boundaries and `no-restricted-imports` (for deep imports) enforce this; the rules are those of `@cairn-go/frontlint`, run by `make frontend`. `eslint.config.js` tells them where the packages are, and `orval.config.js` tells the generation of the clients where the modules are.

## Where does it go?

| Piece | Layer |
|---|---|
| Constant, enum, error code, event another module handles, pure rule that another module applies too | `shared` |
| Aggregate, domain service, repository interface, other domain event | `internal/domain` |
| DTO, service interface, permission definition | `contracts` |
| Service implementation, conversion, event handler | `internal/application` |
| ent schema, generated code, migration, repository implementation | `internal/ent` |
| Client of a service outside, such as a payment provider, behind an interface of the domain | `internal/providers/<name>` |
| Route, huma resolver | `internal/httpapi` |
| Page, component, generated client | `ui/src/internal/` |

## Violations to look for

| Violation | Fix |
|---|---|
| The ent client or SQL in `application` | A repository method |
| An aggregate or ent type in a DTO | A conversion |
| An ent query or predicate in a repository interface | Concrete parameters and results |
| `httpapi` holding the `application` struct | The `contracts` interface |
| Code behind a build tag | None: the check would not read it |

When the check fails, move the code. The rules are not settings: changing `rules.go`, in Cairn, is a change of architecture, whose pull request says why.

## Dropped

| ABP rule | Why |
|---|---|
| Separate Admin and Public applications | One host, one API |
| MongoDB projects, `HttpApi.Client` | Not used; the front end's client is generated |
