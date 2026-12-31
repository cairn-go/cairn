# Cairn

A framework in Go and React for applications made of modules. It keeps the software architecture of [ABP](https://abp.io), layered modules after Domain-Driven Design, in standard Go: no dependency injection container, no reflection to wire things, explicit calls.

- **Go packages** for what every module needs: domain and audit, unit of work, events, persistence on PostgreSQL with [ent](https://entgo.io), HTTP APIs with [huma](https://huma.rocks), permissions, sessions, emails, blobs.
- **What every host does**, for yours to start from: opening the database, putting the modules together, migrating, signing users in and serving.
- **Modules** ready to use, each with its API and its pages: `identity` (users and roles), `permission-management`, and `account` (signing in at an OpenID Connect provider, [Zitadel](https://zitadel.com) by default).
- **React packages** under `@cairn-go`: components and theme, the client of the API, the three modules' pages, and `shell`, which every app starts with: the current user, the menu and the frame around the pages of its modules.
- **Tools and test kits**: generation of the ent code, of the migrations and of the API clients, dependency rules between layers and modules, lint rules, tests on a real PostgreSQL.

The Go module, the React packages and the tools of a version have the same number. Below `v1`, a version may break compatibility, and its [notes](CHANGELOG.md) say how to migrate.

## Start

An application needs Go, Docker for the tools and the tests, and for its front end Bun and Node.js, at the versions that `go.mod`, `package.json` and `.node-version` give.

```sh
go get github.com/cairn-go/cairn/...
go get -tool github.com/cairn-go/cairn/tools/entgen github.com/cairn-go/cairn/tools/depcheck github.com/cairn-go/cairn/tools/zitadelapp
bun add --exact @cairn-go/client @cairn-go/module @cairn-go/ui @cairn-go/shell @cairn-go/account @cairn-go/identity @cairn-go/permission-management
bun add --exact --dev @cairn-go/testkit @cairn-go/frontlint @cairn-go/clientgen
```

Then:

1. Write a module: its layers, its descriptor and its tests. [`module/testdata/modules/books`](module/testdata/modules/books) is a small one, with its page, and [`modules/identity`](modules/identity) a complete one.
2. Write a host, which gives the modules in order to `hosting`: see [below](#write-a-host).
3. Give the tools the places of your modules and hosts: `go tool entgen 'modules/*'`, `go tool depcheck -framework github.com/cairn-go/cairn -modules modules -host host`, `configuration(…)` of `@cairn-go/frontlint` in `eslint.config.js` and `clients(…)` of `@cairn-go/clientgen` in `orval.config.js`.
4. Register the application in a local Zitadel with `go tool zitadelapp`, whose [package comment](tools/zitadelapp/main.go) lists its environment.
5. Start the app with `start(…)` of [`@cairn-go/shell`](frontend/shell/README.md), which gets its modules, its title and its icon, and import the styles in its style sheet: `@cairn-go/ui/styles.css`, then `styles.css` of `@cairn-go/shell` and of each module's package.

[`tools/testdata/shop`](tools/testdata/shop) is a small application, with a host, an app and a module that has a table: the tests run each Go tool on it, and `make trial` installs Cairn in it as you would.

### Write a host

[`hosting`](hosting/hosting.go) does what every host does. An application gives it a title, and its modules in order; those of Cairn come first by themselves:

```go
func Application() hosting.Application {
	return hosting.Application{Title: "Shop", Modules: modules}
}

func modules(services hosting.Services) ([]module.Module, error) {
	orders, err := orders.New(orders.Config{DB: services.DB, UnitOfWork: services.UnitOfWork, Checker: services.Checker})
	return []module.Module{orders}, err
}
```

- **Its command** is `hosting.Main(host.Application())`. Without argument, it serves; with `migrate`, it brings the database up to date and ends, which a deployment runs before the new version. The comment of [`Main`](hosting/command.go) lists the settings, which are environment variables.
- **The files and the emails** have settings too, which only an application whose modules call `services.Blobs` or `services.Emails` has to give. It reads those of its own with `services.Settings`.
- **Requests from other sites are refused**: the session is a cookie, which the browser adds by itself, also to what a page of another subdomain of the same site sends. `PUBLIC_URL` is the address that browsers use, whatever a proxy changes. Every GET, HEAD and OPTIONS goes through: such a route must change nothing that a user decides.
- **The pages** are served beside the API when `PAGES` gives the folder of the app, as Vite builds it: one image is then enough, and Go compiles without the front end. Any address that is not of the API, of the sign-in (`/auth`) or of the files in `assets` answers with the app's page. Browsers keep these files, and ask again for the page each time. In development, without `PAGES`, Vite serves the pages.
- **`GET /health`** tells that the host runs, and the commit that it was built from.
- **The OpenAPI documents** of the modules come from a small command that calls `hosting.WriteDocuments`, with no service running.
- **Tests** of the application's modules use `hosting.NewForTest`, whose users are those that the test wants, or `testkit.NewHost`, without the modules of Cairn.

## Checks

| Command | Checks |
|---|---|
| `make build` | Everything compiles |
| `make test` | The Go tests; many start a PostgreSQL and need Docker |
| `make lint` | golangci-lint, formatting included, and a tidy `go.mod` |
| `make depcheck` | The dependency rules between layers and modules |
| `make names` | No file holds the number of a private ticket or story, nor a name that the check is told to refuse |
| `make generated` | The ent code and the migrations follow the schemas, and the OpenAPI documents and the API clients the Go code; `make generate` writes them all. Needs Docker |
| `make frontend` | The React packages: types, lint, formatting, tests, and that they can be packed |
| `make check` | All of the above |
| `make trial` | Cairn as a version would hold it, installed in a small application outside of this repository: it compiles, its tests pass, each tool runs, and its pages show in a browser with their styles. Needs Docker, and room in `TMPDIR` |

`make format` formats the code, and `make generate NAME=add_cover` names the migrations that a change of schema needs. `make pack VERSION=0.1.0` writes what npm would serve: in this repository a package exports its sources, so that nothing has to be compiled first. `make trial PUBLISHED=1 VERSION=0.1.0` tries a version that the public registries already have.

## Publish a version

1. In `CHANGELOG.md`, write what changes under the number, as `## 0.2.0`. What breaks goes under `### Breaking`, with how to migrate. Merge it.
2. Run the workflow **Release** on the main branch, with the number: `gh workflow run release.yml --field version=0.2.0`. For a pre-release, give `0.2.0-rc.1`: its notes are those of `0.2.0`, and npm has it under the tag `next`, so that it is not installed by default. The exception is what has no other version yet: Go and npm then install the pre-release by default, until the version comes.

The workflow runs every check and the trial, makes sure that npm will take each package, and only then creates the tag. It publishes the archives that were tried, with their provenance, then the notes. At last, it tries the version again, from the public registries.

A number means one content for ever, since a Go version exists as soon as its tag is public, and npm never takes a number twice. When the workflow fails:

| Where | What to do |
|---|---|
| Before the job `publish`, or in it with "nothing was published by this run" | If the tag does not exist, correct, and run the workflow again with the same number |
| In `publish`, once the tag exists | In the same run, **Re-run failed jobs**: it publishes what is missing, from the same archives. Another run is refused if the main branch has moved, or if it packs anything else. If it cannot succeed, take the next number |
| In `published` | The registries may be late: re-run the failed job. If the version does not work, correct it under the next number, and say so in the notes |

A new package has to exist on npm before its first version, with this repository, the workflow `release.yml` and the environment `npm` as its [trusted publisher](https://docs.npmjs.com/trusted-publishers). npm forgets a trusted publisher that has published nothing within two days.

## Layout

| Path | Holds |
|---|---|
| `<package>` | The Go packages, such as `uow`. The `PORTING.md` of each says what it keeps of ABP, and why |
| `hosting` | What the host of every application does. It alone puts modules together, with `cmd` |
| `modules/<module>` | The modules, such as `modules/identity`, with their React package in `ui` |
| `frontend/<package>` | The React packages: those that modules share, and `shell`, which only an app imports |
| `cmd/openapi` | Writes the OpenAPI documents of these modules |
| `tools/entgen`, `tools/depcheck`, `tools/zitadelapp` | The tools of an application, in Go |
| `tools/frontlint`, `tools/clientgen` | Those in JavaScript, on npm |
| `tools/names`, `tools/pack`, `tools/trial`, `tools/release` | The repository's own tools |
| `docs/adr` | Why the main choices were made |
| `.agents/skills` | How to write code on Cairn, for agents and people |

Every module has the same layers. Other modules see only its `contracts` and `shared`, and the host only its descriptor. The skill [abp-module](.agents/skills/abp-module/SKILL.md) describes them, and [abp-dependency-rules](.agents/skills/abp-dependency-rules/SKILL.md) says which may import which. The words are in [GLOSSARY.md](GLOSSARY.md).

## Licence

Cairn is under the GNU Lesser General Public License, version 3 only (`LGPL-3.0-only`): [LICENSE](LICENSE), which adds to the GNU General Public License, [COPYING](COPYING). An application built on Cairn may have a licence of its own, under the conditions of section 4.

Copyright (C) 2026 the authors of Cairn.

It is ported from [ABP Framework](https://github.com/abpframework/abp), version 11.0.1, by Volosoft and its contributors, under the same licence. The components of `@cairn-go/ui` are adapted from [shadcn/ui](https://ui.shadcn.com), under the MIT licence. [NOTICE](NOTICE) has the details.
