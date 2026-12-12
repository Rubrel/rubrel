import AxeBuilder from "@axe-core/playwright";
import { expect, test, type Page } from "@playwright/test";

// Spec: docs/specs/Rendering.md milestone 5, ADR-0041: the inserter shows what each pattern looks like.
async function openPatterns(page: Page) {
  await page.goto("/?demo=empty");
  await page.getByRole("button", { name: "Block inserter" }).click();
  await page.getByRole("tab", { name: "Patterns" }).click();
  return page.getByRole("listbox", { name: "Patterns" });
}

test("a pattern is previewed with the theme's components and styles", async ({ page }) => {
  const list = await openPatterns(page);
  const option = list.getByRole("option", { name: /Hero with text/ });
  const heading = option.locator(".rubrel-preview .hero h2");
  await expect(heading).toBeVisible();
  await expect(heading).toHaveCSS("font-size", "40px");
});

test("a preview is a picture: nothing in it takes focus or is read, and axe passes", async ({ page }) => {
  const list = await openPatterns(page);
  const preview = list.locator(".rubrel-preview").first();
  await expect(preview).toHaveAttribute("aria-hidden", "true");
  await expect(preview).toHaveAttribute("inert", "");
  await expect(list.getByRole("link")).toHaveCount(0);
  await expect(list.getByRole("heading")).toHaveCount(0);
  const { violations } = await new AxeBuilder({ page }).analyze();
  expect(violations.filter((v) => v.impact === "serious" || v.impact === "critical")).toEqual([]);
});
