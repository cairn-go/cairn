# @cairn-go/account

The React part of the Cairn module account: the menu of the user, and the page of a failed sign-in.

It goes with the Go module `github.com/cairn-go/cairn/modules/account`, of the same version.

The app lists its `routes`, `menu` and `publicPaths` with those of the other modules. `@cairn-go/shell` calls `loadCurrentUser` before it shows a page, and has `UserMenu` in its frame. Import `@cairn-go/account/styles.css` after the theme of `@cairn-go/ui`.

Part of [Cairn](https://github.com/cairn-go/cairn), a framework for applications made of modules: all its packages have one version. Under LGPL-3.0; see `LICENSE`, `COPYING` and `NOTICE`.
