import { configuration } from "@cairn-go/frontlint";

export default configuration(import.meta.dirname, {
  scopes: ["@shop"],
  modules: ["modules/*/ui"],
  app: "app",
  endToEnd: "e2e",
});
