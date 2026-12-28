# Changes

What each version changes, the latest first. Below `v1`, a version may break compatibility: what breaks is under "Breaking", with how to migrate. These are the notes of the version, and of its pre-releases.

## 0.1.0

The first version. A Go module, React packages and tools, under one number:

- **Go packages** for what every module needs: domain and audit, unit of work, events, persistence on PostgreSQL with ent, HTTP APIs with huma, permissions, sessions, emails, blobs.
- **Modules**, each with its API and its pages: `identity`, `permission-management` and `account`.
- **React packages** under `@cairn-go`: components and theme, the client of the API, what puts the pages of modules together, and the pages of the three modules.
- **Tools**: `entgen`, `depcheck` and `zitadelapp` in Go, `@cairn-go/clientgen` and `@cairn-go/frontlint` on npm, and the test kits of both sides.

The README says how to start an application.
