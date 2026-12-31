# Cairn brings what every host does

The host of every application starts from the package `hosting`: it opens the database, builds the modules of Cairn and those of the application, migrates, seeds, reads the settings, refuses requests from other sites and serves. An application gives its title and its modules. Before, each application wrote all of this from the parts, some three hundred lines, one of which is a protection whose absence nothing shows.

It always has `identity`, `permission-management` and `account`, because users, roles and signing in are what every application has, and because the first two need each other: only one place has to know how to build them.

## Considered options

- **A template to copy**: free to change, but a correction would never reach the applications that already exist.
- **Parts and a guide**, as before: each application would have to test them again.
- **A package that takes any list of modules**, those of Cairn included: every application would write the same wiring, with its cycle.

## Consequences

- `hosting` imports modules, which no other package of Cairn does. The dependency check gives it the rules of a host: it sees only the descriptors of modules, and only hosts and the tests of modules import it.
- The names of the environment variables are part of what a version promises.
- A missing setting stops the host at start-up, when the application builds its modules. A host that migrates, or that writes the OpenAPI documents, has no settings at all, and none is missing.
- The host serves the built pages from a folder, not from its binary: Go compiles without the front end. It reads them all at start-up, so that no request reaches the disk, and compresses only them: an answer of the API may be streamed.
- An application that needs another host can still write one from the parts. It then has to refuse the requests of other sites itself.
