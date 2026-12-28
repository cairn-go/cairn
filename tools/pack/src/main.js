// Packs these packages of the current folder's workspace, all under one version:
//   bun run pack --version 0.1.0 --out archives --legal . <folder or pattern>...
// The licence of them all is in the folder --legal: LICENSE, COPYING and NOTICE.
import { parseArgs } from "node:util";
import { pack } from "./pack.js";

const { values, positionals } = parseArgs({
  allowPositionals: true,
  options: {
    version: { type: "string", default: "0.0.0" },
    out: { type: "string" },
    legal: { type: "string", default: "." },
  },
});
if (!values.out || positionals.length === 0) {
  throw new Error("tell where to write the archives, --out, then the packages");
}
try {
  for (const { path } of await pack(process.cwd(), positionals, values)) {
    console.log(path);
  }
} catch (error) {
  console.error(error.message);
  process.exitCode = 1;
}
