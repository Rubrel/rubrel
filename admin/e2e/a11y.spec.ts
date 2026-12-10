import AxeBuilder from "@axe-core/playwright";
import { expect, test } from "@playwright/test";

// Harness gate: zero serious or critical axe violation (WCAG 2.2 AA), see docs/specs/Harness.md.
const screens = ["/"];

for (const path of screens) {
  for (const theme of ["light", "dark"] as const) {
    test(`${path} has no serious or critical axe violation (${theme})`, async ({ page }) => {
      await page.goto(path);
      // Lazy chunks (the block editor) must be on screen before the audit.
      await page.waitForLoadState("networkidle");
      if (theme === "dark") {
        await page.evaluate(() => document.documentElement.classList.add("dark"));
      }
      const results = await new AxeBuilder({ page })
        .withTags(["wcag2a", "wcag2aa", "wcag21a", "wcag21aa", "wcag22aa"])
        .analyze();
      const blocking = results.violations.filter((v) => v.impact === "serious" || v.impact === "critical");
      expect(blocking, JSON.stringify(blocking, null, 2)).toEqual([]);
    });
  }
}
