# @cairn-go/testkit

Tests of the React pages of Cairn modules, over a mocked API.

Give `@cairn-go/testkit/setup` to Vitest, in `setupFiles` and in the `types` of the compiler. Then:

```tsx
server.use(getBooksListTitlesMockHandler(["Emma"]));
renderRoutes(routes, "/books", { permissions: ["Books.Books"] });
expect(await screen.findByText("Emma")).toBeInTheDocument();
```

`refuse(status, code, details)` answers a call with an error.

Part of [Cairn](https://github.com/cairn-go/cairn), a framework for applications made of modules: all its packages have one version. Under LGPL-3.0; see `LICENSE`, `COPYING` and `NOTICE`.
