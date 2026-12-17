import { expect, test } from "@playwright/test";
import { entryOf, fakeApi } from "./admin-api";

// Harness gate "Visual regression" (docs/specs/Harness.md): a difference of more than 0.1% of the pixels
// must be approved, which means regenerating the baselines on purpose: `make front-visual-update`, then
// review the images in the pull request. Baselines are drawn by Chromium on Linux in the pinned Playwright
// image (fonts and anti-aliasing differ elsewhere), so the gate runs there only: `make front-visual`.
test.skip(
  process.env.RUBREL_VISUAL !== "1",
  "run through `make front-visual`, in the pinned Playwright image",
);

const screens = [
  { name: "sign-in", hash: "", signedIn: false, ready: "API token" },
  { name: "collections", hash: "#/collections", signedIn: true, ready: "Articles" },
  { name: "entry-list", hash: "#/collections/articles", signedIn: true, ready: "Hello" },
  { name: "entry-editor", hash: "#/collections/articles/e1", signedIn: true, ready: "First words" },
  { name: "settings-general", hash: "#/settings/general", signedIn: true, ready: "Default language" },
  { name: "settings-redirects", hash: "#/settings/redirects", signedIn: true, ready: "/articles/first" },
  { name: "settings-ai", hash: "#/settings/ai", signedIn: true, ready: "Publish llms.txt" },
  {
    name: "settings-traffic",
    hash: "#/settings/traffic",
    signedIn: true,
    ready: "No visit of an agent in this period.",
  },
];
const sizes = { desktop: { width: 1280, height: 800 }, phone: { width: 390, height: 844 } };

for (const screen of screens) {
  for (const [device, size] of Object.entries(sizes)) {
    for (const theme of ["light", "dark"] as const) {
      test(`${screen.name}, ${device}, ${theme}`, async ({ page }) => {
        await page.setViewportSize(size);
        // Relative dates ("3 hours ago") depend on the wall clock: fix it, three hours after the fixtures.
        await page.clock.setFixedTime(new Date("2026-12-14T12:00:00Z"));
        await fakeApi(page, { signedIn: screen.signedIn, entries: [entryOf("Hello")] });
        await page.goto(`/admin/${screen.hash}`);
        await expect(page.getByText(screen.ready).first()).toBeVisible();
        await page.waitForLoadState("networkidle");
        if (theme === "dark") await page.evaluate(() => document.documentElement.classList.add("dark"));
        await expect(page).toHaveScreenshot(`${screen.name}-${device}-${theme}.png`);
      });
    }
  }
}
