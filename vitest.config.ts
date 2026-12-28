import { configDefaults, defineConfig } from "vitest/config";

export default defineConfig({
  test: {
    projects: [
      {
        test: {
          name: "react",
          environment: "jsdom",
          include: ["**/*.test.{ts,tsx}"],
          exclude: [...configDefaults.exclude, "tools/testdata/**"],
          setupFiles: ["frontend/testkit/src/setup.ts"],
        },
      },
      { test: { name: "node", environment: "node", include: ["tools/**/*.test.js"] } },
    ],
  },
});
