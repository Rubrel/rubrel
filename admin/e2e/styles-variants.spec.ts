import AxeBuilder from "@axe-core/playwright";
import { expect, test } from "@playwright/test";
import { editor } from "./styles-helpers";

// Spec: ADR-0042, milestone 7 of docs/specs/Block-styles.md: block styles (variants) in the Styles tab.
test("the hero's styles come from the theme; picking one stores `variant` and the canvas shows it", async ({
  page,
}) => {
  await page.goto("/?demo=empty");
  await editor(page).click();
  await page.keyboard.type("/hero");
  await page.keyboard.press("Enter");
  const hero = editor(page).locator('[data-block="hero"]');
  await hero.click();
  const inspector = page.getByRole("complementary", { name: "Hero settings" });
  await inspector.getByRole("tab", { name: "Styles" }).click();
  const styles = inspector.getByRole("radiogroup", { name: "Block style" });
  // The theme's default style is selected and stores nothing.
  await expect(styles.getByRole("radio", { name: /Paper/ })).toHaveAttribute("aria-checked", "true");
  await expect(hero).not.toHaveAttribute("data-variant");

  await styles.getByRole("radio", { name: /Ink/ }).click();
  await expect(hero).toHaveAttribute("data-variant", "ink");
  await expect(hero).toHaveClass(/rubrel-style-ink/);
  // The theme's rule for the style applies in the canvas (paper text on ink).
  await expect
    .poll(() => hero.evaluate((element) => getComputedStyle(element).backgroundColor))
    .toBe("rgb(28, 26, 23)");

  // The default style again removes the value.
  await styles.getByRole("radio", { name: /Paper/ }).click();
  await expect(hero).not.toHaveAttribute("data-variant");
  const results = await new AxeBuilder({ page }).include(".rubrel-inspector").analyze();
  expect(results.violations.filter((v) => v.impact === "serious" || v.impact === "critical")).toEqual([]);
});
