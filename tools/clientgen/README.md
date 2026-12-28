# @cairn-go/clientgen

The settings of Orval that generate the API client of each module of a Cairn application.

In `orval.config.js`, at the root of the workspace, which depends on `@cairn-go/client` and `orval`:

```js
import { clients } from "@cairn-go/clientgen";
import { defineConfig } from "orval";

export default defineConfig(clients(import.meta.dirname, ["modules/*/ui"]));
```

Each folder that has an `openapi.json` gets its client in `src/internal/api`.

Part of [Cairn](https://github.com/cairn-go/cairn), a framework for applications made of modules: all its packages have one version. Under LGPL-3.0; see `LICENSE`, `COPYING` and `NOTICE`.
