---
name: abp-development-flow
description: Step-by-step, test-first flow to add an aggregate or a feature to a Cairn module, from the HTTP API test to the routes and pages. Use when adding a feature, an entity or an endpoint to a module.
---

> Adapted from `.agents/skills/abp-development-flow/SKILL.md` in `abpframework/abp`, tag 11.0.1 (commit e273527b5f99).
> ABP docs: https://abp.io/docs/latest/tutorials
> For a package's exact names and signatures, read its code: abp-core says where it is.

# Development flow

ABP's flow, reordered test-first. Each step names the skill holding its rules; skip a step the feature does not touch.

1. **HTTP API tests**, from the user stories, at the module's root (abp-testing). Done when they compile and fail for the missing behaviour. To compile, they need only the routes and JSON, not the layers.
2. **`shared`**: limits, enums, error codes, events other modules handle.
3. **`internal/domain`**: the aggregate with its constructor and methods; a domain service if a rule spans aggregates (abp-ddd).
4. **Repository interface**, in `internal/domain`: the methods these use cases need.
5. **`internal/ent`**: schema, `make generate NAME=…`, repository (abp-ef-core). Read the migration's SQL.
6. **`contracts`**: DTOs with their huma tags, service interface (abp-application-layer).
7. **Permissions**, if any, in `contracts` (abp-authorization): the service needs their names.
8. **`internal/application`**: conversions, then the service with its access checks and unit of work.
9. **`internal/httpapi`**: the routes; then the module descriptor wires what is new. Done when the tests of step 1 pass.
10. **`ui`**, if the module has pages: `make generate`, then pages and their tests (frontend).
11. `make check`, clean.

A Cairn package has no layers: start from failing tests of its public API, then implement.

## Dropped

| ABP rule | Why |
|---|---|
| Localization step | The front end translates error codes |
| Mapper class and its registration | Patterns (abp-core): object mapping, DI container |
| Repository interface only for custom queries | Patterns (abp-core): generic repository; every aggregate root has its interface |
| `DbMigrator` project | The command of the application with `migrate`, from `cairn/hosting` (abp-ef-core) |
