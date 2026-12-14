import AxeBuilder from "@axe-core/playwright";
import { expect, test } from "@playwright/test";
import { group, openGroupStyles } from "./styles-helpers";

// Spec: ADR-0042, milestone 6 of docs/specs/Block-styles.md: the Border and Shadow panels.
test("border: a width also draws a solid line; colour and radius come from the theme", async ({ page }) => {
  const inspector = await openGroupStyles(page);
  const panel = inspector.getByRole("region", { name: "Border" });
  await panel.getByRole("slider", { name: "Border width" }).fill("1");
  await expect(group(page)).toHaveClass(/rubrel-border-width-thin/);
  await expect(group(page)).toHaveClass(/rubrel-border-style-solid/);
  await panel
    .getByRole("radiogroup", { name: "Border colour" })
    .getByRole("radio", { name: /^Cinnabar, / })
    .first()
    .click();
  await expect(group(page)).toHaveClass(/rubrel-border-color-cinnabar/);
  await panel.getByRole("slider", { name: "Corner radius" }).fill("2");
  await expect(group(page)).toHaveClass(/rubrel-radius-md/);
  await expect
    .poll(() => group(page).evaluate((element) => getComputedStyle(element).borderTopLeftRadius))
    .toBe("6px");

  await panel.getByRole("button", { name: "Border options" }).click();
  await page.getByRole("menuitem", { name: "Reset all" }).click();
  await expect(group(page)).not.toHaveClass(/rubrel-(border|radius)/);
});

test("shadow: one preset among the theme's, reset to none; axe", async ({ page }) => {
  const inspector = await openGroupStyles(page);
  const panel = inspector.getByRole("region", { name: "Shadow" });
  await panel.getByRole("radio", { name: "sm" }).click();
  await expect(group(page)).toHaveClass(/rubrel-shadow-sm/);
  await panel.getByRole("button", { name: "Reset Shadow style" }).click();
  await expect(group(page)).not.toHaveClass(/rubrel-shadow/);
  const results = await new AxeBuilder({ page }).include(".rubrel-inspector").analyze();
  expect(results.violations.filter((v) => v.impact === "serious" || v.impact === "critical")).toEqual([]);
});
