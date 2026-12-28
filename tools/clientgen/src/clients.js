import { existsSync, globSync, readFileSync } from "node:fs";
import { join } from "node:path";

/**
 * Orval's configuration for the workspace at this folder: one client per module, from the
 * document of that module's routes alone, `openapi.json`, which is written first. A module
 * only has to have a React package, whose name without its scope names the client. The root
 * depends on `@cairn-go/client`: Orval looks for it from there.
 *
 * @param {string} root
 * @param {string[]} modules The React packages of the modules: folders from the root, or patterns.
 * @returns {Record<string, import("orval").OptionsExport>}
 */
export function clients(root, modules) {
  const packages = globSync(modules, { cwd: root }).filter((folder) =>
    existsSync(join(root, folder, "openapi.json")),
  );

  const configuration = {};
  for (const folder of packages) {
    const packageJson = join(folder, "package.json");
    const { name } = JSON.parse(readFileSync(join(root, packageJson), "utf8"));
    const module = name.split("/").at(-1);
    const input = join(folder, "openapi.json");
    const api = join(folder, "src/internal/api");
    configuration[name] = {
      input,
      output: {
        target: join(api, `${module}.ts`),
        schemas: join(api, "model"),
        client: "react-query",
        httpClient: "fetch",
        mode: "split",
        mock: true,
        clean: true,
        packageJson,
        override: {
          mutator: { path: "@cairn-go/client", name: "request" },
          fetch: { includeHttpResponseReturnType: false },
        },
      },
    };
    configuration[`${name} (zod)`] = {
      input,
      output: {
        target: join(api, `${module}.zod.ts`),
        client: "zod",
        mode: "single",
        packageJson,
      },
    };
  }
  return configuration;
}
