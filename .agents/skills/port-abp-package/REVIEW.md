# Review checklist

Two halves. The rules are in the adapted skills, read from the reviewed checkout; each line below says what to verify, under the skill holding its rule. Every line is **blocking** unless marked *(minor)*.

## ABP structure

**Sheet** (skip when the change ports no ABP package)
- Every feature the original offers has a row; check against the ABP source, not the sheet's word.
- Every kept or adapted row is implemented and tested; adapted rows cite a pattern, a rule, or what was asked for; every reason stands without a ticket; no open point is left.
- Nothing dropped is half there, and nothing is implemented without a row.
- The behaviour matches the original's source and tests, except where the sheet says otherwise.

**Layers** (abp-dependency-rules, abp-module)
- The module has the layers of its ABP counterpart, and each piece is in its layer ("Where does it go?").
- None of the "Violations to look for". `rules.go` changed only with a stated reason.
- The React package exports only `index.ts` and, if it has pages, `styles.css`, and imports no other module's package or client. Its pages follow the frontend skill.

**Domain** (abp-ddd)
- State is unexported; invariants hold in the constructor and in every method.
- Entities change only through their root; other aggregates are ids; one repository per root.
- Aggregates raise the events; no domain code reads the clock or the user, or generates an id in a constructor.
- None of the skill's anti-patterns.

**Application** (abp-application-layer, abp-authorization)
- Services orchestrate and hold no business rule; each method checks access first or says it is open.
- DTOs in and out, named by the convention, id outside update DTOs.
- Writes are inside `uow.Do`, using the `ctx` it gives.
- Every upload has a body limit; no refused value in an error.
- None of the two skills' anti-patterns.

**Persistence** (abp-ef-core)
- The ent client and transactions stay in the ent layer; soft-deleted rows are filtered in each query.
- Each uniqueness rule has its unique index; tables and index names carry the prefix; each schema change has its migration.
- Seeders can run twice. None of the skill's anti-patterns.

**Events** (abp-infrastructure)
- Handled before the commit, in the same transaction; a handler returns its errors.
- What a rollback cannot undo (blob deletion, email) runs in `OnCompleted`, nowhere inside the transaction.

**Tests** (abp-testing)
- Behaviour, through the right seam; every acceptance criterion about behaviour and every error case has one.
- None of the skill's anti-patterns.

**Names and skills**
- Names follow ABP and Cairn's glossary (`GLOSSARY.md`), in Go's casing. *(minor)* unless misleading.
- The change agrees with the decisions of `docs/adr`, or adds one that replaces them.
- The adapted skills matching the change agree with the code: signatures, folders, commands.

## Idiomatic Go

From the patterns table and the never-use list of abp-core.

- No reflection-based wiring, service locator, global mutable state or `init` side effect.
- `context.Context` first and passed on, never in a struct.
- Errors are returned, wrapped with `%w` where context helps, and become application errors with a code when a caller must react. No error swallowed, no `panic` for control flow.
- Interfaces are small, defined where they are consumed, and only at a seam: a repository, a provider, a module's contract.
- No C# habit: `I` prefix, `Async` suffix, `Get` prefix on an accessor (an application service's or repository's `Get` is ABP's name, not an accessor), `Manager` or `Base` types, embedding used as inheritance.
- Package names short, lowercase, without stutter (`uow.Do`, not `uow.UowDo`). *(minor)*
- ent and huma types never leave their layers.
- Goroutines have an owner that waits for them; resources are closed; no data race.
- Exported names have a comment that adds something. *(minor)*
- A `nolint` has a reason that holds.
