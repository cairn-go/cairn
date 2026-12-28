import { execFileSync, spawnSync } from "node:child_process";
import {
  existsSync,
  globSync,
  mkdirSync,
  mkdtempSync,
  readdirSync,
  readFileSync,
  realpathSync,
  rmSync,
  symlinkSync,
  writeFileSync,
} from "node:fs";
import { tmpdir } from "node:os";
import { dirname, join, relative, resolve } from "node:path";
import { clients } from "@cairn-go/clientgen";
import { generate } from "orval";
import { afterAll, beforeAll, describe, expect, test } from "vitest";
import { pack } from "./pack.js";

const tool = resolve(import.meta.dirname, "..");
const folders = [];

function folder() {
  const path = realpathSync(mkdtempSync(join(tmpdir(), "pack-")));
  folders.push(path);
  return path;
}

function put(root, files) {
  for (const [path, content] of Object.entries(files)) {
    mkdirSync(dirname(join(root, path)), { recursive: true });
    writeFileSync(
      join(root, path),
      typeof content === "string" ? content : JSON.stringify(content),
    );
  }
}

/** Links a package that this tool has, for a workspace that nothing is installed in. */
function link(root, ...names) {
  for (const name of names) {
    mkdirSync(dirname(join(root, "node_modules", name)), { recursive: true });
    symlinkSync(realpathSync(join(tool, "node_modules", name)), join(root, "node_modules", name));
  }
}

/** Installs archives as a package manager does, without what they depend on. */
function install(root, archives) {
  for (const { name, path } of archives) {
    const target = join(root, "node_modules", name);
    mkdirSync(target, { recursive: true });
    execFileSync("tar", ["-xzf", path, "-C", target, "--strip-components=1"]);
  }
}

afterAll(() => {
  for (const path of folders) {
    rmSync(path, { recursive: true, force: true });
  }
});

describe("a workspace with a shared package, a module and a tool", () => {
  const packages = ["shared/*", "modules/*/ui", "tools/greet"];
  const legal = "legal";
  let root;
  let application;
  let archives;

  beforeAll(async () => {
    root = folder();
    put(root, {
      "package.json": { name: "sample", catalog: { react: "19.3.1", "left-pad": "1.3.0" } },
      "tsconfig.json": {
        compilerOptions: {
          target: "ES2024",
          module: "ESNext",
          moduleResolution: "bundler",
          jsx: "react-jsx",
          types: [],
          strict: true,
          allowImportingTsExtensions: true,
          noEmit: true,
          skipLibCheck: true,
        },
      },
      "legal/LICENSE": "the licence\n",
      "legal/COPYING": "what it adds to\n",
      "legal/NOTICE": "who wrote it\n",
      "shared/kit/README.md": "# The kit\n",
      "modules/notes/ui/README.md": "# The notes\n",
      "tools/greet/README.md": "# Greetings\n",
      "shared/kit/package.json": {
        name: "@acme/kit",
        license: "MIT",
        version: "0.0.0",
        private: true,
        type: "module",
        exports: { ".": "./src/index.ts", "./styles.css": "./src/styles.css" },
        dependencies: { "left-pad": "catalog:" },
        peerDependencies: { react: "catalog:" },
        devDependencies: { vitest: "5.1.2" },
      },
      "shared/kit/src/index.ts": 'export { Title } from "./title.tsx";\n',
      "shared/kit/src/styles.css": '@source ".";\n',
      "shared/kit/src/title.tsx":
        'import type { ReactNode } from "react";\n' +
        "export function Title({ children }: { children: ReactNode }) {\n" +
        '  return <h1 className="text-lg">{children}</h1>;\n}\n',
      "shared/kit/src/title.test.tsx": 'import "vitest";\n',
      "modules/notes/ui/package.json": {
        name: "@acme/notes",
        license: "MIT",
        version: "0.0.0",
        private: true,
        type: "module",
        exports: { ".": "./src/index.ts" },
        peerDependencies: { "@acme/kit": "workspace:*", react: "catalog:" },
      },
      "modules/notes/ui/src/index.ts":
        'export { NotesPage } from "./internal/page.tsx";\n' +
        'export const load = () => import("./internal/late.ts");\n',
      "modules/notes/ui/src/internal/late.ts": "export const late = 1;\n",
      "modules/notes/ui/src/internal/page.tsx":
        'import { Title } from "@acme/kit";\n' +
        "export function NotesPage({ count }: { count: number }) {\n" +
        "  return <Title>{count} notes</Title>;\n}\n",
      "modules/notes/ui/src/internal/page.test.tsx": 'import "./api/notes.msw.ts";\n',
      "modules/notes/ui/src/internal/api/notes.msw.ts": "export const mock = 1;\n",
      "tools/greet/package.json": {
        name: "@acme/greet",
        license: "MIT",
        version: "0.0.0",
        private: true,
        type: "module",
        exports: { ".": "./src/greet.js" },
      },
      "tools/greet/src/greet.js":
        "/**\n * @param {string} name\n */\nexport function greet(name) {\n  return name;\n}\n",
    });
    link(root, "react", "@types/react");
    mkdirSync(join(root, "node_modules/@acme"));
    symlinkSync(join(root, "shared/kit"), join(root, "node_modules/@acme/kit"));

    archives = await pack(root, packages, { version: "1.2.3", out: join(root, "out"), legal });

    application = folder();
    link(application, "react", "@types/react");
    install(application, archives);
  }, 60_000);

  const installed = (path) => join(application, "node_modules", path);
  const manifest = (name) => JSON.parse(readFileSync(installed(`${name}/package.json`), "utf8"));

  test("each package becomes an archive", () => {
    expect(archives.map(({ name }) => name).sort()).toEqual([
      "@acme/greet",
      "@acme/kit",
      "@acme/notes",
    ]);
  });

  test("an archive holds what is compiled, its types and its styles, and nothing else", () => {
    const files = globSync("@acme/*/dist/**/*.*", { cwd: installed("") });
    expect(files.sort()).toEqual([
      "@acme/greet/dist/greet.d.ts",
      "@acme/greet/dist/greet.js",
      "@acme/kit/dist/index.d.ts",
      "@acme/kit/dist/index.js",
      "@acme/kit/dist/styles.css",
      "@acme/kit/dist/title.d.ts",
      "@acme/kit/dist/title.js",
      "@acme/notes/dist/index.d.ts",
      "@acme/notes/dist/index.js",
      "@acme/notes/dist/internal/late.d.ts",
      "@acme/notes/dist/internal/late.js",
      "@acme/notes/dist/internal/page.d.ts",
      "@acme/notes/dist/internal/page.js",
    ]);
  });

  test("an archive says under which licence it is, and what it is for", () => {
    const text = (name, file) => readFileSync(installed(`${name}/${file}`), "utf8");
    for (const name of ["@acme/greet", "@acme/kit", "@acme/notes"]) {
      expect(readdirSync(installed(name)).sort()).toEqual([
        "COPYING",
        "LICENSE",
        "NOTICE",
        "README.md",
        "dist",
        "package.json",
      ]);
      expect(text(name, "LICENSE")).toBe("the licence\n");
      expect(manifest(name).license).toBe("MIT");
    }
    expect(text("@acme/kit", "README.md")).toBe("# The kit\n");
  });

  test.each([
    ["licence", { "package.json": { name: "@acme/bare", exports: {} }, "README.md": "# Bare\n" }],
    ["README.md", { "package.json": { name: "@acme/bare", license: "MIT", exports: {} } }],
  ])("a package without its %s is refused", async (missing, files) => {
    const bare = `bare-${missing}`;
    put(join(root, bare), files);
    const packed = pack(root, [bare], { version: "1.2.3", out: join(root, bare, "out"), legal });
    await expect(packed).rejects.toThrow(`@acme/bare has no ${missing}`);
  });

  test("a package has the version asked for, and asks for its own family at that version", () => {
    expect(manifest("@acme/notes")).toMatchObject({
      version: "1.2.3",
      peerDependencies: { "@acme/kit": "1.2.3", react: "^19.3.1" },
    });
    expect(manifest("@acme/kit").dependencies).toEqual({ "left-pad": "1.3.0" });
  });

  test("a package can be published, and says nothing of how it is developed", () => {
    expect(manifest("@acme/kit")).not.toHaveProperty("private");
    expect(manifest("@acme/kit")).not.toHaveProperty("devDependencies");
  });

  test("an application runs what it has installed", () => {
    put(application, {
      "run.mjs":
        'import { load, NotesPage } from "@acme/notes";\n' +
        'import { greet } from "@acme/greet";\n' +
        "console.log(NotesPage({ count: 2 }).props.children.join(''), (await load()).late, greet('you'));\n",
    });
    expect(
      execFileSync(process.execPath, ["run.mjs"], { cwd: application, encoding: "utf8" }),
    ).toBe("2 notes 1 you\n");
  });

  test("the inside of a package cannot be reached", () => {
    put(application, { "deep.mjs": 'import "@acme/notes/dist/internal/page.js";\n' });
    const { status, stderr } = spawnSync(process.execPath, ["deep.mjs"], {
      cwd: application,
      encoding: "utf8",
    });
    expect(status).not.toBe(0);
    expect(stderr).toContain("ERR_PACKAGE_PATH_NOT_EXPORTED");
  });

  test.each([
    ["bundler", "ESNext"],
    ["nodenext", "NodeNext"],
  ])("an application checks its own types with others settings: %s", (moduleResolution, module) => {
    put(application, {
      "right.tsx":
        'import { NotesPage } from "@acme/notes";\n' +
        'import { greet } from "@acme/greet";\n' +
        "export const page = <NotesPage count={greet('two').length} />;\n",
      "wrong.tsx":
        'import { NotesPage } from "@acme/notes";\n' +
        'import { greet } from "@acme/greet";\n' +
        'export const page = <NotesPage count="two" />;\n' +
        "export const greeting = greet(2);\n",
    });
    const check = (file) => {
      put(application, {
        "package.json": { type: "module" },
        "tsconfig.json": {
          compilerOptions: {
            module,
            moduleResolution,
            target: "ES2022",
            jsx: "react-jsx",
            types: [],
            strict: true,
            exactOptionalPropertyTypes: true,
            noPropertyAccessFromIndexSignature: true,
            noEmit: true,
            skipLibCheck: false,
          },
          files: [file],
        },
      });
      return spawnSync(join(tool, "node_modules/.bin/tsc"), ["-p", application], {
        encoding: "utf8",
      }).stdout;
    };
    expect(check("right.tsx")).toBe("");
    const mistakes = check("wrong.tsx");
    expect(mistakes).toContain("wrong.tsx(3");
    expect(mistakes).toContain("wrong.tsx(4");
  });

  test("a package that needs one left out is refused", async () => {
    await expect(
      pack(root, ["modules/*/ui"], { version: "1.2.3", out: join(root, "refused"), legal }),
    ).rejects.toThrow("@acme/kit");
    expect(existsSync(join(root, "refused"))).toBe(false);
  });

  test("a package that does not compile is refused, with the reason", async () => {
    put(root, {
      "broken/package.json": {
        name: "@acme/broken",
        license: "MIT",
        exports: { ".": "./src/index.ts" },
      },
      "broken/README.md": "# Broken\n",
      "broken/src/index.ts": 'export const count: number = "two";\n',
    });
    await expect(
      pack(root, ["broken"], { version: "1.2.3", out: join(root, "out"), legal }),
    ).rejects.toThrow("TS2322");
  });
});

// Orval looks for some declarations in the text of the file that it finds, which is compiled.
test("the clients generated with the installed package have the type of its errors", async () => {
  const source = resolve(tool, "../../frontend/client");
  let repository = source;
  while (!existsSync(join(repository, "bun.lock"))) {
    repository = dirname(repository);
  }
  const application = folder();
  const archives = await pack(repository, [relative(repository, source)], {
    version: "1.2.3",
    out: join(application, "archives"),
    legal: resolve(tool, "../.."),
  });
  put(application, {
    "package.json": { name: "acme", type: "module" },
    "modules/notes/ui/package.json": { name: "@acme/notes" },
    "modules/notes/ui/openapi.json": {
      openapi: "3.1.0",
      info: { title: "Acme", version: "1" },
      paths: {
        "/api/notes": {
          delete: {
            operationId: "notes-clear",
            responses: {
              204: { description: "Cleared" },
              default: {
                description: "Refused",
                content: { "application/json": { schema: { type: "object" } } },
              },
            },
          },
        },
      },
    },
  });
  install(application, archives);

  for (const options of Object.values(clients(application, ["modules/*/ui"]))) {
    await generate(options, application);
  }
  const client = readFileSync(
    join(application, "modules/notes/ui/src/internal/api/notes.ts"),
    "utf8",
  );
  expect(client).toMatch(/import type \{ ErrorType \} from ['"]@cairn-go\/client['"]/);
}, 60_000);
