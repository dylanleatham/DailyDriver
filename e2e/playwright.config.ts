import { defineConfig } from "@playwright/test";

// BASE_URL says where the running app is; the tests hold no address and no
// secret of their own. The garage tests need the car that learn-todays-car
// learns, so the 'garage' project runs only after the 'learn' project passes.
export default defineConfig({
  testDir: "./tests",
  fullyParallel: true,
  use: { baseURL: process.env.BASE_URL ?? "http://localhost:8080" },
  projects: [
    { name: "learn", testMatch: /learn-todays-car\.spec\.ts/ },
    {
      name: "garage",
      testIgnore: /learn-todays-car\.spec\.ts/,
      dependencies: ["learn"],
    },
  ],
});
