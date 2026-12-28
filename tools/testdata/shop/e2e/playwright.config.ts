import { defineConfig } from "@playwright/test";

export default defineConfig({
  forbidOnly: Boolean(process.env.CI),
  reporter: process.env.CI ? [["list"], ["github"]] : "list",
  // Where the shop is served, with an identity provider that signs its only account in.
  use: { baseURL: process.env.SHOP_URL, colorScheme: "light", locale: "en-US" },
});
