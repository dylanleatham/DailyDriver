import { defineConfig } from "@playwright/test";

// BASE_URL says where the running app is; the tests hold no address and no
// secret of their own.
export default defineConfig({
  testDir: "./tests",
  fullyParallel: true,
  use: { baseURL: process.env.BASE_URL ?? "http://localhost:8080" },
});
