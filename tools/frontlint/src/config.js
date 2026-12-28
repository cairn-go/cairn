import { globSync, readFileSync } from "node:fs";
import { join } from "node:path";
import js from "@eslint/js";
import boundaries from "eslint-plugin-boundaries";
import hooks from "eslint-plugin-react-hooks";
import tseslint from "typescript-eslint";

const sources = "**/*.{ts,tsx}";
const tests = "**/*.test.{ts,tsx}";

/**
 * Where a workspace has its packages, as folders from its root or patterns of folders.
 * Only what it has is given: Cairn's packages may also be installed.
 *
 * @typedef {object} Layout
 * @property {string[]} scopes The npm scopes of its packages, such as "@acme". Cairn's is known.
 * @property {string[]} modules The React packages of its modules.
 * @property {string[]} [shared] The packages that any module may import.
 * @property {string} [client] The one of these that calls the API: Cairn's, where it is developed.
 * @property {string} [testkit] The package that only tests may import.
 * @property {string} [shell] Cairn's shell, where it is developed: only the app imports it, and it
 *   puts modules together as the app does, but only Cairn's.
 * @property {string[]} [samples] Modules made for tests, which no other package imports.
 * @property {string} [app] The app, which puts the modules together.
 * @property {string} [endToEnd] The end-to-end test, which imports no other package.
 */

/**
 * The front end's lint rules for the workspace at this folder.
 *
 * @param {string} root
 * @param {Layout} layout
 */
export function configuration(root, layout) {
  const { modules, samples } = checked(layout);
  const clients = [...modules, ...samples].map((folder) => `${folder}/src/internal/api/`);
  return [
    { ignores: ["**/dist/", "**/.aspire/", ...clients] },
    { linterOptions: { reportUnusedDisableDirectives: "error" } },
    js.configs.recommended,
    ...[...tseslint.configs.strictTypeChecked, ...tseslint.configs.stylisticTypeChecked].map(
      (config) => ({ ...config, files: [sources] }),
    ),
    {
      files: [sources],
      languageOptions: { parserOptions: { projectService: true, tsconfigRootDir: root } },
    },
    { files: [sources], ...hooks.configs.flat.recommended },
    ...importRules(root, layout),
  ];
}

/**
 * Which package may import which: the rules of the abp-dependency-rules skill
 * for React packages, and the API reached only through the generated clients.
 *
 * @param {string} root
 * @param {Layout} layout
 */
export function importRules(root, layout) {
  const { scopes, shared, client, testkit, shell, modules, samples, app, endToEnd } =
    checked(layout);
  // The first pattern that matches gives a package its place.
  const elements = [
    { type: "testkit", folders: testkit },
    { type: "shell", folders: shell },
    { type: "shared", folders: shared },
    { type: "module", folders: modules },
    { type: "sample-module", folders: samples },
    { type: "app", folders: app },
    // It only knows the application by its pages: it imports no other package.
    { type: "end-to-end-test", folders: endToEnd },
  ].flatMap(({ type, folders }) => folders.map((pattern) => ({ type, pattern })));

  const scope = `(${[cairn, ...scopes].map(escaped).join("|")})/`;
  const deep = {
    regex: `^${scope}[^/]+/`,
    message: "A package is only reached through its index.ts.",
  };
  // The pattern of the shared packages may match the shell, which is not one.
  const ofTheShell = packageNames(root, shell);
  const open = [
    ...["client", "module", "ui", "testkit"].map((name) => `${cairn}/${name}`),
    ...packageNames(root, [...shared, ...testkit]).filter((name) => !ofTheShell.includes(name)),
  ];
  const otherThanShared = {
    regex: `^(?!(${open.map(escaped).join("|")})$)${scope}`,
    message: "A module or a shared package only imports shared packages.",
  };
  const ofTheApplication = scopes.map((name) => ({
    regex: `^${escaped(name)}/`,
    message: "Cairn's shell knows no application.",
  }));
  const anyPackage = {
    regex: `^${scope}`,
    message: "The end-to-end test only knows the application by its pages.",
  };

  // Those that the app puts together.
  const parts = [...shared, ...testkit, ...modules, ...samples];
  const topFolders = [...new Set(elements.map(({ pattern }) => pattern.split("/")[0]))];

  return [
    {
      files: [sources],
      plugins: { boundaries },
      settings: {
        "import/resolver": { typescript: { alwaysTryTypes: true } },
        "boundaries/root-path": root,
        "boundaries/dependency-nodes": ["import", "export", "dynamic-import"],
        "boundaries/elements": elements,
        "boundaries/files": [
          { pattern: "**/src/index.ts", category: "entry" },
          { pattern: tests, category: "test" },
        ],
      },
      rules: {
        "boundaries/dependencies": [
          "error",
          {
            default: "disallow",
            checkUnknownLocals: true,
            message: "{{from.element.type}} must not import {{to.element.type}} here",
            policies: [
              ...["shared", "testkit", "module", "sample-module"].map((type) =>
                allow({ element: { type } }, "shared"),
              ),
              allow({ element: { type: "shell" } }, "shared", "module"),
              allow({ element: { type: "app" } }, "shared", "module", "shell"),
              allow({ file: { categories: "test" } }, "testkit"),
            ],
          },
        ],
      },
    },
    // eslint-plugin-boundaries says nothing of an import that does not resolve, such as a
    // deep one that the exports field blocks, nor of an installed package: these go by their
    // name. Of these blocks, the last one that matches a file replaces the others.
    { files: [sources], rules: refuse([deep, calls, testsOnly]) },
    { files: [tests], rules: refuse([deep, calls]) },
    ...within(parts, sources, refuse([deep, otherThanShared, calls, testsOnly])),
    ...within(parts, tests, refuse([deep, otherThanShared, calls])),
    ...within(shell, sources, refuse([deep, ...ofTheApplication, calls, testsOnly])),
    ...within(shell, tests, refuse([deep, ...ofTheApplication, calls])),
    ...within(endToEnd, sources, refuse([anyPackage])),
    ...within(topFolders, sources, { "boundaries/no-unknown-files": "error" }),
    {
      files: [sources],
      ignores: client.map((folder) => `${folder}/**`),
      rules: {
        "no-restricted-globals": ["error", { name: "fetch", message: callsByHand }],
        "no-restricted-properties": [
          "error",
          ...["window", "globalThis", "self"].map((object) => ({
            object,
            property: "fetch",
            message: callsByHand,
          })),
        ],
      },
    },
  ];
}

// The scope of Cairn's packages, whether they are here or installed.
const cairn = "@cairn-go";

const callsByHand = "Call the API through the client that Orval generates for the module.";

const calls = {
  regex: `^${cairn}/client$`,
  importNames: ["request"],
  message: callsByHand,
};

const testsOnly = {
  regex: `^${cairn}/testkit$`,
  message: "Only tests import the testkit.",
};

const required = ["scopes", "modules"];
const optional = ["shared", "client", "testkit", "shell", "samples", "app", "endToEnd"];

/** The settings as lists. A name that is wrong or missing would silently leave a rule out. */
function checked(layout) {
  const names = [...required, ...optional];
  const unknown = Object.keys(layout).filter((name) => !names.includes(name));
  if (unknown.length > 0) {
    throw new Error(`frontlint does not know these settings: ${unknown.join(", ")}`);
  }
  const missing = required.filter((name) => layout[name] === undefined);
  if (missing.length > 0) {
    throw new Error(`frontlint needs these settings: ${missing.join(", ")}`);
  }
  return Object.fromEntries(names.map((name) => [name, [layout[name] ?? []].flat()]));
}

function packageNames(root, folders) {
  const files = folders.map((folder) => `${folder}/package.json`);
  return globSync(files, { cwd: root }).map(
    (path) => JSON.parse(readFileSync(join(root, path), "utf8")).name,
  );
}

function escaped(text) {
  return text.replace(/[$()*+.?[\\\]^{|}]/g, "\\$&");
}

/** These rules for these files of these folders; nothing when there is no folder. */
function within(folders, files, rules) {
  return folders.length > 0 ? [{ files: folders.map((folder) => join(folder, files)), rules }] : [];
}

function allow(from, ...types) {
  return {
    from,
    allow: types.map((type) => ({ to: { element: { type }, file: { categories: "entry" } } })),
  };
}

/** Refuses these names in static imports, and in dynamic ones, which ESLint's own rule leaves out. */
function refuse(patterns) {
  return {
    "no-restricted-imports": ["error", { patterns }],
    "no-restricted-syntax": [
      "error",
      ...patterns
        .filter(({ importNames }) => !importNames)
        .map(({ regex, message }) => ({
          selector: `ImportExpression[source.value=/${regex.replaceAll("/", "\\x2F")}/]`,
          message,
        })),
    ],
  };
}
