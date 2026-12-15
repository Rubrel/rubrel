import { defineConfig, devices } from "@playwright/test";

// The public site of the demo theme, served by the real Rubrel binary: tools/with-site.sh starts it and
// sets RUBREL_SITE_URL. Run through `make site-a11y`; no web server of its own here.
export default defineConfig({
  testDir: "./e2e-public",
  forbidOnly: !!process.env.CI,
  reporter: process.env.CI ? "github" : "list",
  use: { baseURL: process.env.RUBREL_SITE_URL },
  projects: [{ name: "chromium", use: { ...devices["Desktop Chrome"] } }],
});
