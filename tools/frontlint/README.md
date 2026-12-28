# @cairn-go/frontlint

The ESLint rules of a Cairn application: which React package may import which.

In `eslint.config.js`, at the root of the workspace:

```js
import { configuration } from "@cairn-go/frontlint";

export default configuration(import.meta.dirname, {
  scopes: ["@acme"],
  modules: ["modules/*/ui"],
  app: "app",
});
```

`scopes` and `modules` are required; `shared`, `samples`, `app` and `endToEnd` are for who has them. TypeScript 6 must be installed as `typescript`, which typescript-eslint needs.

Part of [Cairn](https://github.com/cairn-go/cairn), a framework for applications made of modules: all its packages have one version. Under LGPL-3.0; see `LICENSE`, `COPYING` and `NOTICE`.
