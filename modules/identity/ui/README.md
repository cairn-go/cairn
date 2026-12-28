# @cairn-go/identity

The React part of the Cairn module identity: the pages of users and roles.

It goes with the Go module `github.com/cairn-go/cairn/modules/identity`, of the same version.

The app lists its `routes` and `menu` with those of the other modules, which `@cairn-go/shell` assembles. It also fills `IdentityPagesSlots` with what `@cairn-go/permission-management` exports, for the rows to open the permissions of a user or of a role. Import `@cairn-go/identity/styles.css` after the theme of `@cairn-go/ui`.

Part of [Cairn](https://github.com/cairn-go/cairn), a framework for applications made of modules: all its packages have one version. Under LGPL-3.0; see `LICENSE`, `COPYING` and `NOTICE`.
