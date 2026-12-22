import { defineConfig, devices } from "@playwright/test";

// End-to-end tests run against the real stack: the built web app, the Go API, Postgres, Redis
// and the auth service. Start the back end first (docker compose up, or see the README).
const baseURL = process.env.E2E_BASE_URL ?? "http://localhost:3000";

export default defineConfig({
  testDir: "./e2e",
  timeout: 60_000,
  retries: process.env.CI ? 1 : 0,
  reporter: process.env.CI ? [["list"], ["html", { open: "never" }]] : "list",
  use: { baseURL, trace: "retain-on-failure" },
  projects: [
    // 360 px wide: the smallest phone the product must work on.
    { name: "small-android", use: { ...devices["Galaxy S9+"], viewport: { width: 360, height: 640 } } },
    { name: "pixel", use: { ...devices["Pixel 7"] } },
  ],
  webServer: process.env.E2E_BASE_URL
    ? undefined
    : { command: "npm run start", url: baseURL, reuseExistingServer: true, timeout: 120_000 },
});
