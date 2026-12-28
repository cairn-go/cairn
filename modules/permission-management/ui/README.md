# @cairn-go/permission-management

The React part of the Cairn module permission-management: the page and the dialog that grant permissions.

It goes with the Go module `github.com/cairn-go/cairn/modules/permission-management`, of the same version.

The app lists its `routes` and `menu` with those of the other modules. `userPermissions` and `rolePermissions`, for who has `grantPermission`, go in the slots of `@cairn-go/identity`, where `@cairn-go/shell` puts them. Import `@cairn-go/permission-management/styles.css` after the theme of `@cairn-go/ui`.

Part of [Cairn](https://github.com/cairn-go/cairn), a framework for applications made of modules: all its packages have one version. Under LGPL-3.0; see `LICENSE`, `COPYING` and `NOTICE`.
