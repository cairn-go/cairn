import { execFile } from "node:child_process";
import {
  copyFileSync,
  cpSync,
  existsSync,
  globSync,
  mkdirSync,
  mkdtempSync,
  readFileSync,
  rmSync,
  writeFileSync,
} from "node:fs";
import { tmpdir } from "node:os";
import { basename, dirname, join, relative, resolve } from "node:path";
import { fileURLToPath } from "node:url";
import { promisify } from "node:util";

const run = promisify(execFile);
const tsc = join(
  dirname(fileURLToPath(import.meta.resolve("@typescript/native/package.json"))),
  "bin/tsc",
);

/**
 * Packs React packages, and tools in JavaScript, as npm will serve them. Here, a package exports
 * its sources, so that a change shows at once; its archive only holds what its entry points
 * reach, compiled, with its types and its style sheets.
 *
 * Each package is compiled in its `dist` folder, with the compiler settings of the workspace.
 *
 * @param {string} root The workspace: its `tsconfig.json`, and the catalog of its `package.json`.
 * @param {string[]} folders The packages: folders from the root, or patterns of folders.
 * @param {{ version: string, out: string, legal: string }} options The version of them all, where
 *   to write, and the folder of the licence that goes in each archive.
 * @returns {Promise<{ name: string, path: string }[]>} The archives.
 */
export async function pack(root, folders, { version, out, legal }) {
  const { catalog = {} } = readJson(join(root, "package.json"));
  const packages = inOrder(
    globSync(
      folders.map((folder) => `${folder}/package.json`),
      { cwd: root, exclude: ["**/node_modules/**"] },
    ).map((path) => {
      const manifest = readJson(join(root, path));
      return { name: manifest.name, folder: dirname(resolve(root, path)), manifest };
    }),
  );
  for (const one of packages) {
    documented(one);
  }
  for (const one of packages) {
    await compile(root, one, packages);
  }

  mkdirSync(out, { recursive: true });
  const archives = [];
  const notices = legalFiles.map((name) => join(resolve(root, legal), name));
  for (const one of packages) {
    archives.push({ name: one.name, path: await archive(one, { catalog, version, out, notices }) });
  }
  return archives;
}

const readme = "README.md";
// The licence, the one it adds to, and what comes from others.
const legalFiles = ["LICENSE", "COPYING", "NOTICE"];

/** Refuses a package that would be published without its licence or a word on what it is for. */
function documented({ name, folder, manifest }) {
  if (!manifest.license) {
    throw new Error(`${name} has no licence: give it the field "license"`);
  }
  if (!existsSync(join(folder, readme))) {
    throw new Error(`${name} has no ${readme}`);
  }
}

/** Each package after those of the workspace that it needs, whose types it is compiled with. */
function inOrder(packages) {
  const ordered = new Set();
  const visit = (one, path) => {
    if (path.includes(one)) {
      throw new Error(`these packages need each other: ${path.map(({ name }) => name).join(", ")}`);
    }
    for (const name of siblings(one.manifest)) {
      const needed = packages.find((other) => other.name === name);
      if (!needed) {
        throw new Error(`${one.name} needs ${name}, which is not among the packages to pack`);
      }
      visit(needed, [...path, one]);
    }
    ordered.add(one);
  };
  for (const one of packages) {
    visit(one, []);
  }
  return [...ordered];
}

function siblings({ dependencies = {}, peerDependencies = {} }) {
  return Object.entries({ ...dependencies, ...peerDependencies })
    .filter(([, version]) => version === "workspace:*")
    .map(([name]) => name);
}

/** Only what the entry points reach is compiled: neither the tests, nor what only they use. */
async function compile(root, { name, folder, manifest }, packages) {
  const dist = join(folder, "dist");
  rmSync(dist, { recursive: true, force: true });
  mkdirSync(dist);

  const sources = Object.values(manifest.exports);
  for (const source of sources.filter((source) => !isCode(source))) {
    const target = join(folder, compiled(source));
    mkdirSync(dirname(target), { recursive: true });
    copyFileSync(join(folder, source), target);
  }

  // The other packages by their compiled types: their sources are not this one's.
  const paths = packages.flatMap((other) =>
    Object.entries(other.manifest.exports)
      .filter(([, source]) => isCode(source))
      .map(([entry, source]) => [
        join(other.name, entry),
        [join(other.folder, typesOf(compiled(source)))],
      ]),
  );
  const settings = join(dist, "tsconfig.json");
  writeFileSync(
    settings,
    JSON.stringify({
      extends: join(root, "tsconfig.json"),
      compilerOptions: {
        noEmit: false,
        declaration: true,
        allowJs: true,
        rootDir: join(folder, "src"),
        outDir: dist,
        rewriteRelativeImportExtensions: true,
        paths: Object.fromEntries(paths),
      },
      files: sources.filter(isCode).map((source) => join(folder, source)),
      include: [],
    }),
  );
  try {
    await run(process.execPath, [tsc, "--project", settings], { cwd: root });
  } catch (error) {
    throw new Error(`${name} does not compile:\n${error.stdout || error.message}`, {
      cause: error,
    });
  }
  rmSync(settings);
}

async function archive({ folder, manifest }, { catalog, version, out, notices }) {
  const stage = mkdtempSync(join(tmpdir(), "pack-"));
  try {
    cpSync(join(folder, "dist"), join(stage, "dist"), { recursive: true });
    for (const file of [...notices, join(folder, readme)]) {
      copyFileSync(file, join(stage, basename(file)));
    }
    writeFileSync(
      join(stage, "package.json"),
      `${JSON.stringify(published(manifest, catalog, version), null, 2)}\n`,
    );
    const { stdout } = await run("bun", ["pm", "pack", "--quiet", "--destination", resolve(out)], {
      cwd: stage,
    });
    return join(resolve(out), basename(stdout.trim()));
  } finally {
    rmSync(stage, { recursive: true, force: true });
  }
}

const onlyHere = ["private", "scripts", "devDependencies"];

/** The package.json of the archive: entry points compiled, and versions that npm understands. */
function published(manifest, catalog, version) {
  const { dependencies, peerDependencies } = manifest;
  const kept = Object.entries(manifest).filter(([name]) => !onlyHere.includes(name));
  const versions = (asked, prefix) =>
    Object.fromEntries(
      Object.entries(asked).map(([name, wanted]) => {
        if (wanted === "workspace:*") {
          return [name, version];
        }
        const exact = wanted === "catalog:" ? catalog[name] : wanted;
        if (!exact) {
          throw new Error(`${manifest.name}: the catalog has no version of ${name}`);
        }
        return [name, prefix + exact];
      }),
    );
  return {
    ...Object.fromEntries(kept),
    version,
    exports: Object.fromEntries(
      Object.entries(manifest.exports).map(([entry, source]) => [
        entry,
        isCode(source)
          ? { types: typesOf(compiled(source)), default: compiled(source) }
          : compiled(source),
      ]),
    ),
    files: ["dist", ...legalFiles],
    // What Cairn was tried with. A peer is the application's to choose, within the same major.
    ...(dependencies && { dependencies: versions(dependencies, "") }),
    ...(peerDependencies && { peerDependencies: versions(peerDependencies, "^") }),
  };
}

function isCode(path) {
  return /\.(tsx?|js)$/.test(path);
}

/** Where a source goes: ./src/index.ts becomes ./dist/index.js. */
function compiled(source) {
  const path = relative("src", source);
  if (path.startsWith("..")) {
    throw new Error(`${source} is exported, but it is not in src`);
  }
  return `./dist/${path.replace(/\.tsx?$/, ".js")}`;
}

function typesOf(script) {
  return script.replace(/\.js$/, ".d.ts");
}

function readJson(path) {
  return JSON.parse(readFileSync(path, "utf8"));
}
