import { configuration } from "@cairn-go/frontlint";

export default [
  // An application of its own, which the trial checks.
  { ignores: ["tools/testdata/"] },
  ...configuration(import.meta.dirname, {
    scopes: [],
    shared: ["frontend/*"],
    client: "frontend/client",
    testkit: "frontend/testkit",
    modules: ["modules/*/ui"],
    samples: ["module/testdata/modules/*/ui"],
  }),
  { files: ["tools/**/*.js"], rules: { "no-undef": "off" } },
];
