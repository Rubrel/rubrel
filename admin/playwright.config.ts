import { defineConfig, devices } from "@playwright/test";
import { knownGaps } from "./e2e/browser-gaps";

// Each worktree running the checks at the same time needs its own port (RUBREL_E2E_PORT).
const port = Number(process.env.RUBREL_E2E_PORT ?? 4173);

export default defineConfig({
  testDir: "./e2e",
  forbidOnly: !!process.env.CI,
  reporter: process.env.CI ? "github" : "list",
  use: { baseURL: `http://localhost:${port}` },
  // Visual regression (e2e/visual.spec.ts): more than 0.1% of the pixels differing fails the test.
  expect: { toHaveScreenshot: { maxDiffPixelRatio: 0.001, animations: "disabled", caret: "hide" } },
  snapshotPathTemplate: "{testDir}/__screenshots__/{testFileName}/{arg}{ext}",
  projects: [
    { name: "chromium", use: { ...devices["Desktop Chrome"] } },
    // Firefox and WebKit run every test but the ones listed with their reason in e2e/browser-gaps.ts, and
    // never the screenshots (drawn once, by Chromium). A test that fails there is run once more, and the
    // report calls it flaky if the second run passes: the nightly workflow reruns every test without retries
    // to find them (tools/flaky.sh).
    {
      name: "firefox",
      use: { ...devices["Desktop Firefox"] },
      retries: process.env.CI ? 1 : 0,
      grepInvert: knownGaps("firefox"),
      testIgnore: /visual\.spec/,
    },
    {
      name: "webkit",
      use: { ...devices["Desktop Safari"] },
      retries: process.env.CI ? 1 : 0,
      grepInvert: knownGaps("webkit"),
      testIgnore: /visual\.spec/,
    },
  ],
  webServer: {
    // --bypass-lock: a demo preview of the same project may already run on another port.
    command: `npx vite preview --port ${port} --strictPort --bypass-lock`,
    url: `http://localhost:${port}`,
    reuseExistingServer: !process.env.CI,
  },
});
