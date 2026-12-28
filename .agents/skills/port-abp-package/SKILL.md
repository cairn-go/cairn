---
name: port-abp-package
description: Port an ABP package or application module to Go in Cairn, from reading the original to the reviewed pull request. Use when a ticket of Cairn says "Port Volo.Abp.X" or asks for the Go counterpart of an ABP package or module.
---

# Port an ABP package

A port reproduces the behaviour that the ticket asks for, not the ABP package. It is done in Cairn's repository, where the paths below start. Six steps, in order.

**Who delivers.** On your own, you open the pull request. When your task says an orchestrator merges the branches, it names a **report** file instead: write there whatever these steps put in the pull request, open none, and follow the task's own rules for branches and commits. The rest is identical.

**Loading a skill.** Read `.agents/skills/<name>/SKILL.md` in your checkout. In a worktree, a skill tool may serve another checkout's version.

## 1. Read the original

Everything comes from `abpframework/abp` at tag **11.0.1**, never from memory or another tag. Use the clone your task names, or make one outside the repository:

~~~sh
git clone --depth 1 --branch 11.0.1 --filter=blob:none --sparse https://github.com/abpframework/abp "$ABP"
git -C "$ABP" sparse-checkout add .agents framework/src/Volo.Abp.Uow framework/test/Volo.Abp.Uow.Tests
~~~

A clone you were given may be shared and partial: leave its checkout as it is. List what it lacks with `git -C "$ABP" ls-tree -r --name-only HEAD <path>` and read it with `git -C "$ABP" show HEAD:<path>`.

Skim the whole package to list its features. Then read closely what the ticket and its spec need:

- the source, in `framework/src/<package>` or `modules/<module>/src`, and what it calls in the packages it depends on (abstractions often have a package of their own; `Check`, for Validation, is in `Volo.Abp.Core/Volo/Abp/Check.cs`);
- its tests, in `framework/test/<package>.Tests` or `modules/<module>/test`: they state the behaviour, edge cases included. Code found in another package has its tests with that package;
- the adapted skills that match, and for each its original, `.agents/skills/<same name>/SKILL.md` in ABP:

| Port | Adapted skills |
|---|---|
| Any | abp-core, abp-dependency-rules, abp-testing |
| An application module | All ten, and frontend when it has pages |
| Core (module system) | + abp-module |
| Ddd, Auditing, Validation | + abp-ddd, abp-application-layer |
| ExceptionHandling, AspNetCore.Mvc | + abp-application-layer |
| Security, Authorization | + abp-authorization |
| EventBus, Uow | + abp-infrastructure, abp-ddd |
| EntityFrameworkCore | + abp-ef-core, abp-ddd |
| BlobStoring, Emailing, TestBase | None more |

Done when you can list every feature of the package, with the file that shows each one.

## 2. Write the porting sheet

Before any Go. Copy [SHEET.md](SHEET.md) to `PORTING.md` in the package's or module's own folder (`uow/PORTING.md`, `modules/identity/PORTING.md`), fill it in and commit it.

- Every feature listed in step 1 has a row. *Kept*: the same behaviour, written in Go. *Adapted*: its behaviour or its shape changes, citing the row of the patterns table (in abp-core), the rule of the adapted skill or, failing both, what was asked for, in words: the sheet is read without the ticket, so it holds the reason and never a ticket's number (`make names` refuses one). *Dropped*: with the reason. Group what is dropped for one reason in one row.
- Keep only what an acceptance criterion, a module or another package uses. ABP having it is not a reason.
- When a Cairn package you need is not there yet, build no stand-in for it: narrow the sheet, or report the missing dependency.
- The sheet is the port's scope. To go beyond it, change the sheet first.

Done when every feature has a row and every acceptance criterion about behaviour is covered by a kept or adapted one.

## 3. Implement test-first

Follow abp-development-flow, its order included.

- **A module**: write the HTTP API tests of what the ticket asks for and see them fail, then go layer by layer until they pass. The React package comes last, with its generated client and its tests.
- **A Cairn package with no HTTP API**: the same with tests of its public Go API.

Done when each acceptance criterion about behaviour has a test that failed before the code and passes now.

## 4. Pass the guardrails

1. **Checks**: `make check` with no warning. Fix the code, not the rule. A `nolint` names its linter and its reason.
2. **Reviewer**: do step 5 first and commit, then launch the `port-reviewer` agent. Give it absolute paths: the checkout, the sheet, the ABP clone, the ticket and the spec, and two files kept outside the repository, `git diff <base>...HEAD` and the output of `make check`. If that agent type is not available, launch a read-only agent told to follow `.claude/agents/port-reviewer.md` of the checkout. If you cannot launch any agent, say in the pull request that the review is still to do; your own reading does not replace it.

Fix the blocking findings, run the checks again and ask for a new review, until none blocks. When you think a finding is wrong, give the reviewer your reason in the next round: it decides.

## 5. Update the matching skills

When the code settles or changes the Go form of a convention (a real signature, a folder, a command), correct it in the adapted skill that states it, in the same branch. Other ports edit these files at the same time: change only the lines your port makes wrong, and keep the rule, its origin and its *Dropped* rows.

Done when no line of the skills loaded in step 1 contradicts the code.

## 6. Open the pull request

Merge the base branch, run the checks again, then open it with:

- the link to the sheet, and what changed in it since step 2;
- each acceptance criterion with its evidence, unmet ones first;
- the results of the checks;
- the reviewer's findings, blocking or not, and how each was resolved;
- the skills updated.
