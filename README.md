# Cairn

A framework in Go and React for applications made of modules. It keeps the software architecture of [ABP](https://abp.io), layered modules after Domain-Driven Design, in standard Go: no dependency injection container, no reflection to wire things, explicit calls.

- **Go packages** for what every module needs: domain and audit, unit of work, events, persistence on PostgreSQL with [ent](https://entgo.io), HTTP APIs with [huma](https://huma.rocks), permissions, sessions, emails, blobs.
- **Modules** ready to use, each with its API and its pages: `identity` (users and roles), `permission-management`, and `account` (signing in at an OpenID Connect provider, [Zitadel](https://zitadel.com) by default).
- **React packages** under `@cairn-go`: components and theme, the client of the API, what puts the pages of modules together, and the three modules' pages.
- **Tools and test kits**: generation of the ent code, of the migrations and of the API clients, dependency rules between layers and modules, lint rules, tests on a real PostgreSQL.

The Go module, the React packages and the tools of a version have the same number. Below `v1`, a version may break compatibility, and its [notes](CHANGELOG.md) say how to migrate.

## Start

An application needs Go, Docker for the tools and the tests, and for its front end Bun and Node.js, at the versions that `go.mod`, `package.json` and `.node-version` give.

```sh
go get github.com/cairn-go/cairn/...
go get -tool github.com/cairn-go/cairn/tools/entgen github.com/cairn-go/cairn/tools/depcheck github.com/cairn-go/cairn/tools/zitadelapp
bun add --exact @cairn-go/client @cairn-go/module @cairn-go/ui @cairn-go/account @cairn-go/identity @cairn-go/permission-management
bun add --exact --dev @cairn-go/testkit @cairn-go/frontlint @cairn-go/clientgen
```

Then:

1. Write a module: its layers, its descriptor and its tests. [`module/testdata/modules/books`](module/testdata/modules/books) is a small one, with its page, and [`modules/identity`](modules/identity) a complete one.
2. Write a host, which lists the modules in order with `module.Compose`: see [below](#write-a-host).
3. Give the tools the places of your modules and hosts: `go tool entgen 'modules/*'`, `go tool depcheck -framework github.com/cairn-go/cairn -modules modules -host host`, `configuration(…)` of `@cairn-go/frontlint` in `eslint.config.js` and `clients(…)` of `@cairn-go/clientgen` in `orval.config.js`.
4. Register the application in a local Zitadel with `go tool zitadelapp`, whose [package comment](tools/zitadelapp/main.go) lists its environment.
5. Import the styles in the application's style sheet: `@cairn-go/ui/styles.css`, then `styles.css` of each module's package.

[`tools/testdata/shop`](tools/testdata/shop) is a small application, with a host, an app and a module that has a table: the tests run each Go tool on it, and `make trial` installs Cairn in it as you would.

### Write a host

Cairn gives the parts of a host, and no host: what follows is the application's to write, and to test. The package comments of [`module`](module/module.go) and [`session`](session/session.go) show the calls, and [`testkit`](testkit/host.go) puts a host together for the tests of modules, without what only a real one needs.

- **The database**: `entcore.Open`, then `entcore.Migrate` and `entcore.Seed`, from a command of its own that a deployment runs before the new version, or at start-up. Cairn ships no such command.
- **The routes**: `web.RegisterModules` for the API, behind `security.Middleware` with the sessions, and `RegisterHandlers` for the addresses of the sign-in, outside of it.
- **Requests from other sites: refuse them.** The session is a cookie, which the browser adds by itself, and no package of Cairn looks at where a request comes from. The cookie is `SameSite=Lax`, which leaves out the forms and calls of other sites, but not those of another subdomain of the same site. Without this protection, a page there can change data, or sign out, in the name of a user who only visits it. Put the standard library's protection around the whole handler, with the address that browsers use as a trusted origin, since a proxy may change the header `Host`, with which the origin is compared:

  ```go
  protection := http.NewCrossOriginProtection()
  if err := protection.AddTrustedOrigin("https://app.example.com"); err != nil {
  	return err
  }
  server.Handler = protection.Handler(handler)
  ```

  It lets every GET, HEAD and OPTIONS through: such a route must change nothing that a user decides.
- **The server**: its timeouts, its shutdown, its health check, and the settings that it reads from its environment.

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
| `modules/<module>` | The modules, such as `modules/identity`, with their React package in `ui` |
| `frontend/<package>` | The shared React packages |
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
