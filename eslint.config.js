import { configuration } from "@cairn-go/frontlint";

export default [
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
