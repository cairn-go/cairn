# @cairn-go/module

What puts the pages of Cairn modules together: the parent route, menu entries and permissions.

- `rootRoute`: the parent of the routes of every module.
- `UiModule` and `MenuEntry`: what the package of a module exports, for the app to assemble.
- `usePermission(name)` and `requirePermission(name)`: show an action, or a page, to who may use it. The API checks everything on its own.

Part of [Cairn](https://github.com/cairn-go/cairn), a framework for applications made of modules: all its packages have one version. Under LGPL-3.0; see `LICENSE`, `COPYING` and `NOTICE`.
