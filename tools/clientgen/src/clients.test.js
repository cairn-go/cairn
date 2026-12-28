import { existsSync, mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { dirname, join } from "node:path";
import { generate } from "orval";
import { afterAll, beforeAll, expect, test } from "vitest";
import { clients } from "./clients.js";

const notes = {
  openapi: "3.1.0",
  info: { title: "Acme", version: "1" },
  paths: {
    "/api/notes": {
      post: {
        operationId: "notes-create",
        requestBody: {
          required: true,
          content: {
            "application/json": {
              schema: {
                type: "object",
                required: ["title"],
                properties: { title: { type: "string", maxLength: 80 } },
              },
            },
          },
        },
        responses: { 204: { description: "Created" } },
      },
    },
  },
};

let root;

const put = (path, content) => {
  mkdirSync(dirname(join(root, path)), { recursive: true });
  writeFileSync(join(root, path), typeof content === "string" ? content : JSON.stringify(content));
};
const read = (path) => readFileSync(join(root, path), "utf8");

// An application: its modules are at its root, and Cairn is installed.
beforeAll(async () => {
  root = mkdtempSync(join(tmpdir(), "clientgen-"));
  put("package.json", { name: "acme", type: "module" });
  put("node_modules/@cairn-go/client/package.json", {
    name: "@cairn-go/client",
    type: "module",
    exports: { ".": "./src/index.ts" },
  });
  put(
    "node_modules/@cairn-go/client/src/index.ts",
    "export async function request<T>(url: string, init?: RequestInit): Promise<T> {\n" +
      "  return (await fetch(url, init)).json() as Promise<T>;\n}\n",
  );
  put("modules/notes/ui/package.json", { name: "@acme/notes" });
  put("modules/notes/ui/openapi.json", notes);
  put("modules/drafts/ui/package.json", { name: "@acme/drafts" });
  put("elsewhere/other/ui/package.json", { name: "@acme/other" });
  put("elsewhere/other/ui/openapi.json", notes);

  for (const options of Object.values(clients(root, ["modules/*/ui"]))) {
    await generate(options, root);
  }
}, 60_000);

afterAll(() => {
  rmSync(root, { recursive: true, force: true });
});

test("a module gets the client of its routes, which calls through Cairn's", () => {
  const client = read("modules/notes/ui/src/internal/api/notes.ts");
  expect(client).toContain("useNotesCreate");
  expect(client).toMatch(/import \{ request \} from ["']@cairn-go\/client["']/);
});

test("a module gets the checks of its inputs, and answers for its tests", () => {
  expect(read("modules/notes/ui/src/internal/api/notes.zod.ts")).toContain("NotesCreateBody");
  expect(read("modules/notes/ui/src/internal/api/notes.msw.ts")).toContain(
    "getNotesCreateMockHandler",
  );
});

test("a module without a document has no client", () => {
  expect(existsSync(join(root, "modules/drafts/ui/src"))).toBe(false);
});

test("only the folders that are told are looked at", () => {
  expect(existsSync(join(root, "elsewhere/other/ui/src"))).toBe(false);
});
