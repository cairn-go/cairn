import { defineConfig } from "vitest/config";

export default defineConfig({
  test: {
    environment: "jsdom",
    include: ["modules/*/ui/**/*.test.tsx"],
    setupFiles: ["@cairn-go/testkit/setup"],
  },
});
