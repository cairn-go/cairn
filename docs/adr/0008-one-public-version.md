# One public version, under ABP's licence

Cairn is published at `github.com/cairn-go/cairn`: a Go module, React packages under `@cairn-go` on npm, and the tools that an application needs to be developed, all under one version number. A correction reaches an application by an upgrade, and the application's repository holds only its own code.

It is public because whoever builds an application must be able to download it, without a token from anybody. It is under LGPL-3.0, the licence of ABP, from which it is ported. Its address names no application and no company, because every Go file of every application holds it: changing it later means changing them all.

## Considered options

- **A copy of Cairn in each application**: nothing to publish, and free to change, but each would carry some 17,000 lines of Go besides the React packages, and corrections would never reach the existing ones.
- **A private dependency**: every developer, CI and sandbox would need an access that somebody gives and renews.

## Consequences

- The history starts with a single commit. What came before was written for a private application, and stays with it.
- A number is never reused: the Go version exists as soon as its tag is public.
- Below `v1`, a version may break compatibility, and its notes say how to migrate.
- Cairn has the same address in every application, so Go reuses what it has compiled of it from one to another. In a trial, with an application renamed, a build took 1.6 s instead of 10.
