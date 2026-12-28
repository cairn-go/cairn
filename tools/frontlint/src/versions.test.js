import { existsSync, readFileSync } from "node:fs";
import { dirname, join } from "node:path";
import { expect, test } from "vitest";

// The workspace that these files are developed in.
let root = import.meta.dirname;
while (!existsSync(join(root, "bun.lock"))) {
  if (root === dirname(root)) {
    throw new Error("no folder above this one has a bun.lock");
  }
  root = dirname(root);
}

// Bun writes in its lock file what each package.json asks for. It is JSON with
// trailing commas.
const lock = JSON.parse(readFileSync(join(root, "bun.lock"), "utf8").replace(/,(\s*[}\]])/g, "$1"));

const exact = /^(npm:(@[^/@]+\/)?[^/@]+@)?\d+\.\d+\.\d+(-[\w.]+)?$/;

test("every version is an exact one", () => {
  const asked = [
    ...Object.entries(lock.catalog),
    ...Object.values(lock.workspaces).flatMap((workspace) =>
      ["dependencies", "devDependencies", "peerDependencies", "optionalDependencies"].flatMap(
        (kind) => Object.entries(workspace[kind] ?? {}),
      ),
    ),
  ].filter(([, version]) => version !== "workspace:*" && version !== "catalog:");

  expect(asked.length).toBeGreaterThan(0);
  expect(asked.filter(([, version]) => !exact.test(version))).toEqual([]);
});
