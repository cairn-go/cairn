import { clients } from "@cairn-go/clientgen";
import { defineConfig } from "orval";

export default defineConfig(
  clients(import.meta.dirname, ["modules/*/ui", "module/testdata/modules/*/ui"]),
);
