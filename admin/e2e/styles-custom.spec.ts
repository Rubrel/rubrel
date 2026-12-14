import AxeBuilder from "@axe-core/playwright";
import { expect, test } from "@playwright/test";
import { group, openGroupStyles } from "./styles-helpers";

// Spec: ADR-0042, milestone 9 of docs/specs/Block-styles.md: custom values behind the theme switch
// (the demo theme allows dimensions, up to 120rem) and the styles.manage permission.
test("a manager adds a custom height; the theme's limit and kind are checked; it can be reset", async ({
  page,
}) => {
  const inspector = await openGroupStyles(page);
  const panel = inspector.getByRole("region", { name: "Custom values" });
  const value = panel.getByLabel("Value");

  await value.fill("200rem");
  await expect(value).toHaveAttribute("aria-invalid", "true");
  await expect(panel.getByText("This theme limits custom lengths to 120rem.")).toBeVisible();
  await expect(panel.getByRole("button", { name: "Add" })).toBeDisabled();
  await value.fill("#fff");
  await expect(panel.getByText(/different kind of value/)).toBeVisible();

  await panel.getByLabel("Property").selectOption({ label: "Dimensions min height" });
  await value.fill("20rem");
  await panel.getByRole("button", { name: "Add" }).click();
  await expect(group(page)).toHaveClass(/rubrel-c-[0-9a-f]{8}/);
  await expect.poll(() => group(page).evaluate((el) => getComputedStyle(el).minBlockSize)).toBe("320px");
  await expect(panel.getByText("20rem")).toBeVisible();

  const results = await new AxeBuilder({ page }).include(".rubrel-inspector").analyze();
  expect(results.violations.filter((v) => v.impact === "serious" || v.impact === "critical")).toEqual([]);

  await panel.getByRole("button", { name: "Reset Dimensions min height" }).click();
  await expect(group(page)).not.toHaveClass(/rubrel-c-/);
});

test("without styles.manage the form is replaced by a note", async ({ page }) => {
  const inspector = await openGroupStyles(page, "demo=empty&styles=editor");
  const panel = inspector.getByRole("region", { name: "Custom values" });
  await expect(panel.getByText(/needs the styles.manage permission/)).toBeVisible();
  await expect(panel.getByLabel("Value")).toHaveCount(0);
});
