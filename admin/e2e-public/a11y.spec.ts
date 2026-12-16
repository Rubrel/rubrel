import AxeBuilder from "@axe-core/playwright";
import { expect, test } from "@playwright/test";

// Harness gate "Accessibility: admin and reference theme" (docs/specs/Harness.md): zero serious or
// critical axe violation (WCAG 2.2 AA) on the pages of the demo theme, at desktop and phone width.
const pages = (process.env.RUBREL_SITE_PAGES ?? "").split(" ").filter(Boolean);

test("the run has pages to audit", () => {
  expect(pages.length, "RUBREL_SITE_PAGES is set by tools/seed-public-site.sh").toBeGreaterThan(0);
});

for (const path of pages) {
  for (const [name, size] of [
    ["desktop", { width: 1280, height: 800 }],
    ["phone", { width: 390, height: 844 }],
  ] as const) {
    test(`${path} has no serious or critical axe violation (${name})`, async ({ page }) => {
      await page.setViewportSize(size);
      const response = await page.goto(path);
      expect(response?.status()).toBe(200);
      const results = await new AxeBuilder({ page })
        .withTags(["wcag2a", "wcag2aa", "wcag21a", "wcag21aa", "wcag22aa"])
        .analyze();
      const blocking = results.violations.filter((v) => v.impact === "serious" || v.impact === "critical");
      expect(blocking, JSON.stringify(blocking, null, 2)).toEqual([]);
    });
  }
}
