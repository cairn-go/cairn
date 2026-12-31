import { mkdirSync, mkdtempSync, rmSync, symlinkSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { dirname, join } from "node:path";
import { ESLint } from "eslint";
import tseslint from "typescript-eslint";
import { afterAll, beforeAll, describe, expect, test } from "vitest";
import { configuration, importRules } from "./config.js";

// A workspace like this one: each package with its entry point and an internal file.
const packages = {
  "@cairn-go/client": "cairn/frontend/client",
  "@cairn-go/ui": "cairn/frontend/ui",
  "@cairn-go/testkit": "cairn/frontend/testkit",
  "@cairn-go/shell": "cairn/frontend/shell",
  "@cairn-go/identity": "cairn/modules/identity/ui",
  "@cairn-go/permission-management": "cairn/modules/permission-management/ui",
  "@cairn-go/books": "cairn/module/testdata/modules/books/ui",
  "@acme/customers": "acme/modules/customers/ui",
  "@acme/orders": "acme/modules/orders/ui",
  "@acme/app": "acme/app",
  "@acme/e2e": "acme/e2e",
};

// Where the packages of this workspace are, as its eslint.config.js tells it.
const layout = {
  scopes: ["@acme"],
  shared: ["cairn/frontend/*"],
  client: "cairn/frontend/client",
  testkit: "cairn/frontend/testkit",
  shell: "cairn/frontend/shell",
  modules: ["cairn/modules/*/ui", "acme/modules/*/ui"],
  samples: ["cairn/module/testdata/modules/*/ui"],
  app: "acme/app",
  endToEnd: "acme/e2e",
};

const roots = [];
let root;
let eslint;

/** Writes a workspace: its packages, linked as Bun does, and those installed from a registry. */
function workspace(packages, installed = []) {
  const root = mkdtempSync(join(tmpdir(), "frontlint-"));
  roots.push(root);
  const putPackage = (name, folder) => {
    put(
      root,
      `${folder}/package.json`,
      JSON.stringify({ name, exports: { ".": "./src/index.ts" } }),
    );
    put(root, `${folder}/src/index.ts`, "export const entry = 1;");
    put(root, `${folder}/src/internal/api/client.ts`, "export const internal = 1;");
  };
  for (const [name, folder] of Object.entries(packages)) {
    putPackage(name, folder);
    const link = join(root, "node_modules", name);
    mkdirSync(dirname(link), { recursive: true });
    symlinkSync(join(root, folder), link);
  }
  for (const name of installed) {
    putPackage(name, join("node_modules", name));
  }
  return root;
}

function put(root, path, content) {
  mkdirSync(dirname(join(root, path)), { recursive: true });
  writeFileSync(join(root, path), content);
}

function linter(root, layout) {
  return new ESLint({
    cwd: root,
    overrideConfigFile: true,
    overrideConfig: [
      { files: ["**/*.ts"], languageOptions: { parser: tseslint.parser } },
      ...importRules(root, layout),
    ],
  });
}

beforeAll(() => {
  root = workspace(packages);
  put(root, "acme/shared/format.ts", "export const format = 1;");
  eslint = linter(root, layout);
});

afterAll(() => {
  for (const root of roots) {
    rmSync(root, { recursive: true, force: true });
  }
});

/** The rules that refuse this code in a file of this package. */
function refusals(name, code, file = "src/internal/page.ts") {
  return refusalsIn(eslint, join(root, packages[name], file), code);
}

async function refusalsIn(eslint, filePath, code) {
  const [result] = await eslint.lintText(code, { filePath });
  expect(result.messages.filter((message) => message.fatal)).toEqual([]);
  return result.messages.map((message) => message.ruleId);
}

test.each([
  ["a module", "@acme/orders", "@cairn-go/client"],
  ["a module of Cairn", "@cairn-go/identity", "@cairn-go/ui"],
  ["a shared package", "@cairn-go/ui", "@cairn-go/client"],
  ["the shell", "@cairn-go/shell", "@cairn-go/ui"],
  ["the shell", "@cairn-go/shell", "@cairn-go/identity"],
  ["the app", "@acme/app", "@cairn-go/shell"],
  ["the app", "@acme/app", "@cairn-go/ui"],
  ["the app", "@acme/app", "@cairn-go/identity"],
  ["the app", "@acme/app", "@acme/customers"],
])("%s, %s, may import %s", async (_, from, to) => {
  expect(await refusals(from, `import "${to}";`)).toEqual([]);
});

test("a file outside every package is refused", async () => {
  const [result] = await eslint.lintText("export const format = 1;", {
    filePath: join(root, "acme/shared/format.ts"),
  });
  expect(result.messages).not.toEqual([]);
});

test("a module may import its own files", async () => {
  expect(await refusals("@cairn-go/identity", 'import "./api/client.ts";')).toEqual([]);
});

test.each([
  ["another module's package", "@acme/orders", "@acme/customers"],
  ["another module's package", "@acme/orders", "@cairn-go/identity"],
  ["another module's package", "@cairn-go/identity", "@cairn-go/permission-management"],
  [
    "another module's client",
    "@acme/orders",
    "../../../../customers/ui/src/internal/api/client.ts",
  ],
  ["another module's client", "@acme/orders", "@acme/customers/src/internal/api/client"],
  ["a module of the application from Cairn", "@cairn-go/identity", "@acme/customers"],
  ["a module of the application from Cairn's shared packages", "@cairn-go/ui", "@acme/customers"],
  [
    "a package of the application by its path",
    "@cairn-go/ui",
    "../../../../../acme/app/src/index.ts",
  ],
  ["a module from a shared package", "@cairn-go/ui", "@cairn-go/identity"],
  ["the shell from a module", "@acme/customers", "@cairn-go/shell"],
  ["the shell from a module of Cairn", "@cairn-go/identity", "@cairn-go/shell"],
  ["the shell from a shared package", "@cairn-go/ui", "@cairn-go/shell"],
  ["a module of the application from the shell", "@cairn-go/shell", "@acme/customers"],
  ["the app from the shell", "@cairn-go/shell", "@acme/app"],
  ["the sample module from the shell", "@cairn-go/shell", "@cairn-go/books"],
  ["the tests' package from the shell", "@cairn-go/shell", "@cairn-go/testkit"],
  ["the inside of a module", "@cairn-go/shell", "@cairn-go/identity/src/internal/api/client"],
  ["the app from a module", "@acme/customers", "@acme/app"],
  ["a package that nobody declares", "@acme/customers", "@cairn-go/missing"],
  ["the inside of a module", "@acme/app", "@cairn-go/identity/src/internal/api/client"],
  [
    "the inside of a module by its path",
    "@acme/app",
    "../../../../cairn/modules/identity/ui/src/internal/api/client.ts",
  ],
  ["the inside of a shared package", "@cairn-go/identity", "@cairn-go/ui/src/internal/api/client"],
  ["the sample module from the app", "@acme/app", "@cairn-go/books"],
  ["the tests' package outside tests", "@cairn-go/identity", "@cairn-go/testkit"],
  ["a module from the end-to-end test", "@acme/e2e", "@acme/customers"],
  ["the app from the end-to-end test", "@acme/e2e", "@acme/app"],
  ["the end-to-end test from the app", "@acme/app", "@acme/e2e"],
  ["a file outside every package", "@cairn-go/identity", "../../../../../acme/shared/format.ts"],
])("%s is refused: %s imports %s", async (_, from, to) => {
  expect(await refusals(from, `import "${to}";`)).not.toEqual([]);
  expect(await refusals(from, `export * from "${to}";`)).not.toEqual([]);
  expect(await refusals(from, `void import("${to}");`)).not.toEqual([]);
  expect(await refusals(from, `import type { T } from "${to}";`)).not.toEqual([]);
  expect(await refusals(from, `export { x } from "${to}";`)).not.toEqual([]);
});

test("tests may also import the tests' package, but no sample module", async () => {
  const code = 'import "@cairn-go/testkit";';
  expect(await refusals("@cairn-go/identity", code, "src/internal/page.test.ts")).toEqual([]);
  expect(await refusals("@cairn-go/client", code, "src/request.test.ts")).toEqual([]);
  expect(await refusals("@cairn-go/shell", code, "src/start.test.ts")).toEqual([]);
  const sample = 'import "@cairn-go/books";';
  expect(await refusals("@acme/app", sample, "src/router.test.ts")).not.toEqual([]);
  expect(await refusals("@cairn-go/identity", sample, "src/internal/page.test.ts")).not.toEqual([]);
});

test.each([
  "fetch('/api/x')",
  "window.fetch('/api/x')",
  "globalThis.fetch('/api/x')",
  'import { request } from "@cairn-go/client";',
  'import * as client from "@cairn-go/client";',
])("a page does not call the API by hand: %s", async (code) => {
  expect(await refusals("@cairn-go/identity", code)).not.toEqual([]);
  expect(await refusals("@acme/app", code)).not.toEqual([]);
});

test("the client package makes the calls", async () => {
  expect(await refusals("@cairn-go/client", "fetch('/api/x')")).toEqual([]);
});

// An application: its modules and its app are at its root, and Cairn is installed.
describe("a front end arranged otherwise", () => {
  const packages = {
    "@acme/notes": "modules/notes/ui",
    "@acme/tasks": "modules/tasks/ui",
    "@acme/charts": "shared/charts",
    "@acme/app": "app",
    "@acme/e2e": "e2e",
  };
  const cairn = ["client", "module", "ui", "testkit", "shell", "identity"].map(
    (name) => `@cairn-go/${name}`,
  );

  let root;
  let eslint;

  beforeAll(() => {
    root = workspace(packages, cairn);
    put(root, "modules/format.ts", "export const format = 1;");
    eslint = linter(root, {
      scopes: ["@acme"],
      shared: ["shared/*"],
      modules: ["modules/*/ui"],
      app: "app",
      endToEnd: "e2e",
    });
  });

  const refusals = (name, code, file = "src/internal/page.ts") =>
    refusalsIn(eslint, join(root, packages[name], file), code);

  test.each([
    ["@acme/notes", "@cairn-go/client"],
    ["@acme/notes", "@cairn-go/module"],
    ["@acme/notes", "@cairn-go/ui"],
    ["@acme/notes", "@acme/charts"],
    ["@acme/notes", "react"],
    ["@acme/charts", "@cairn-go/ui"],
    ["@acme/app", "@cairn-go/ui"],
    ["@acme/app", "@cairn-go/shell"],
    ["@acme/app", "@cairn-go/identity"],
    ["@acme/app", "@acme/notes"],
    ["@acme/app", "@acme/charts"],
  ])("%s may import %s", async (from, to) => {
    expect(await refusals(from, `import "${to}";`)).toEqual([]);
  });

  test.each([
    ["another module", "@acme/notes", "@acme/tasks"],
    ["another module by its path", "@acme/notes", "../../../../tasks/ui/src/index.ts"],
    ["a module of Cairn", "@acme/notes", "@cairn-go/identity"],
    ["Cairn's shell", "@acme/notes", "@cairn-go/shell"],
    ["Cairn's shell from a shared package", "@acme/charts", "@cairn-go/shell"],
    ["the app", "@acme/notes", "@acme/app"],
    ["a package that nobody declares", "@acme/notes", "@acme/missing"],
    ["a module from a shared package", "@acme/charts", "@acme/notes"],
    ["a module of Cairn from a shared package", "@acme/charts", "@cairn-go/identity"],
    ["the inside of a module", "@acme/app", "@acme/notes/src/internal/api/client"],
    ["the inside of a module of Cairn", "@acme/app", "@cairn-go/identity/src/internal/api/client"],
    ["the inside of a shared package", "@acme/notes", "@acme/charts/src/internal/api/client"],
    ["the tests' package outside tests", "@acme/notes", "@cairn-go/testkit"],
    ["the tests' package outside tests", "@acme/app", "@cairn-go/testkit"],
    ["a module from the end-to-end test", "@acme/e2e", "@acme/notes"],
    ["a module of Cairn from the end-to-end test", "@acme/e2e", "@cairn-go/identity"],
    ["a file outside every package", "@acme/notes", "../../../../format.ts"],
  ])("%s is refused: %s imports %s", async (_, from, to) => {
    expect(await refusals(from, `import "${to}";`)).not.toEqual([]);
    expect(await refusals(from, `export * from "${to}";`)).not.toEqual([]);
    expect(await refusals(from, `void import("${to}");`)).not.toEqual([]);
  });

  test("tests may import the tests' package, and no more than before", async () => {
    const file = "src/internal/page.test.ts";
    expect(await refusals("@acme/notes", 'import "@cairn-go/testkit";', file)).toEqual([]);
    expect(await refusals("@acme/app", 'import "@cairn-go/testkit";', file)).toEqual([]);
    expect(await refusals("@acme/notes", 'import "@acme/tasks";', file)).not.toEqual([]);
    expect(await refusals("@acme/notes", 'import "@cairn-go/identity";', file)).not.toEqual([]);
  });

  test("a file outside every package is refused, but not the settings at the root", async () => {
    const code = "export const format = 1;";
    expect(await refusalsIn(eslint, join(root, "modules/format.ts"), code)).not.toEqual([]);
    expect(await refusalsIn(eslint, join(root, "vitest.config.ts"), code)).toEqual([]);
  });

  test.each(["fetch('/api/x')", 'import { request } from "@cairn-go/client";'])(
    "a page does not call the API by hand: %s",
    async (code) => {
      expect(await refusals("@acme/notes", code)).not.toEqual([]);
      expect(await refusals("@acme/app", code)).not.toEqual([]);
    },
  );
});

test("the generated clients are not linted, wherever the modules are", async () => {
  const root = workspace({ "@acme/notes": "features/notes" });
  const eslint = new ESLint({
    cwd: root,
    overrideConfigFile: true,
    overrideConfig: configuration(root, { scopes: ["@acme"], modules: ["features/*"] }),
  });
  const ignored = (path) => eslint.isPathIgnored(join(root, "features/notes", path));
  expect(await ignored("src/internal/api/client.ts")).toBe(true);
  expect(await ignored("src/index.ts")).toBe(false);
});

test("a setting that nobody knows is refused", () => {
  expect(() => importRules(root, { ...layout, module: ["modules/*"] })).toThrow("module");
});

test("a setting that is missing is said", () => {
  expect(() => importRules(root, { ...layout, modules: undefined })).toThrow("modules");
});
