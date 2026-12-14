import { defineConfig, devices } from "@playwright/test";

// Each worktree running the checks at the same time needs its own port (RUBREL_E2E_PORT).
const port = Number(process.env.RUBREL_E2E_PORT ?? 4173);

export default defineConfig({
  testDir: "./e2e",
  forbidOnly: !!process.env.CI,
  reporter: process.env.CI ? "github" : "list",
  use: { baseURL: `http://localhost:${port}` },
  projects: [{ name: "chromium", use: { ...devices["Desktop Chrome"] } }],
  webServer: {
    // --bypass-lock: a demo preview of the same project may already run on another port.
    command: `npx vite preview --port ${port} --strictPort --bypass-lock`,
    url: `http://localhost:${port}`,
    reuseExistingServer: !process.env.CI,
  },
});
