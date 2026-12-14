import AxeBuilder from "@axe-core/playwright";
import { expect, test, type Page } from "@playwright/test";
import { scale, step } from "./styles-helpers";

// Spec: ADR-0042, milestone 3 of docs/specs/Block-styles.md: the Styles tab and its Dimensions panel.
const editor = (page: Page) => page.getByRole("textbox", { name: "Content" });
const group = (page: Page) => editor(page).locator('[data-block="group"]');

async function openGroupStyles(page: Page) {
  await page.goto("/?demo=empty");
  await editor(page).click();
  await page.keyboard.type("/group");
  await page.keyboard.press("Enter");
  await page
    .getByRole("complementary", { name: /settings$/ })
    .getByRole("button", { name: "Edit Group settings" })
    .click();
  const inspector = page.getByRole("complementary", { name: "Group settings" });
  await inspector.getByRole("tab", { name: "Styles" }).click();
  return inspector;
}

test("padding is picked on the theme's spacing scale; the canvas shows it and Reset removes it", async ({
  page,
}) => {
  const inspector = await openGroupStyles(page);
  const panel = inspector.getByRole("region", { name: "Dimensions" });
  const padding = scale(panel, "Padding");
  await expect(padding).toHaveAccessibleDescription("Default");
  // Linked sides by default: one step of the scale (space-6, M on the scale) sets all four.
  await step(panel, "Padding", "M").click();
  await expect(padding).toHaveAccessibleDescription("M · 1.5rem");
  for (const side of ["top", "right", "bottom", "left"]) {
    await expect(group(page)).toHaveClass(new RegExp(`rubrel-padding-${side}-space-6`));
  }
  // The theme's stylesheet is in the canvas: the class has an effect (1.5rem = 24px).
  await expect
    .poll(() => group(page).evaluate((element) => getComputedStyle(element).paddingTop))
    .toBe("24px");
  const stored = await group(page).getAttribute("data-style");
  expect(JSON.parse(stored ?? "{}")).toEqual({
    spacing: { padding: { top: "space-6", right: "space-6", bottom: "space-6", left: "space-6" } },
  });

  await panel.getByRole("button", { name: "Reset Padding" }).click();
  await expect(group(page)).not.toHaveClass(/rubrel-padding/);
  await expect(group(page)).not.toHaveAttribute("data-style");
});

test("sides can be set one by one; the panel menu shows optional controls and resets all", async ({
  page,
}) => {
  const inspector = await openGroupStyles(page);
  const panel = inspector.getByRole("region", { name: "Dimensions" });
  await panel.getByRole("button", { name: "Link all sides" }).click();
  await panel.getByRole("combobox", { name: "Padding top" }).selectOption("space-4");
  await expect(group(page)).toHaveClass(/rubrel-padding-top-space-4/);
  await expect(group(page)).not.toHaveClass(/rubrel-padding-left/);

  // Margin and block gap are optional: the theme lists only padding.
  await expect(scale(panel, "Block gap")).toHaveCount(0);
  await panel.getByRole("button", { name: "Dimensions options" }).click();
  await page.getByRole("menuitemcheckbox", { name: "Block gap" }).click();
  await step(panel, "Block gap", "XS").click();
  await expect(group(page)).toHaveClass(/rubrel-gap-space-2/);

  await panel.getByRole("button", { name: "Dimensions options" }).click();
  await page.getByRole("menuitem", { name: "Reset all" }).click();
  await expect(group(page)).not.toHaveClass(/rubrel-(padding|gap)/);
});

test("a scale works from the keyboard and the Styles tab has no serious axe violation", async ({ page }) => {
  const inspector = await openGroupStyles(page);
  const padding = scale(inspector, "Padding");
  // One tab stop: the arrows, Home and End move between the steps and choose.
  await padding.getByRole("radio").first().focus();
  await page.keyboard.press("Space");
  await expect(padding).toHaveAccessibleDescription("XS · 0.5rem");
  await page.keyboard.press("End");
  await expect(padding).toHaveAccessibleDescription("2XL · 4rem");
  await expect(padding.getByRole("radio", { name: "2XL, 4rem" })).toBeFocused();
  await page.keyboard.press("ArrowLeft");
  await expect(padding).toHaveAccessibleDescription("XL · 3rem");
  const results = await new AxeBuilder({ page }).include(".rubrel-inspector").analyze();
  expect(results.violations.filter((v) => v.impact === "serious" || v.impact === "critical")).toEqual([]);
});

test("a section's width in the layout is a block alignment choice", async ({ page }) => {
  await page.goto("/?demo=empty");
  await editor(page).click();
  await page.keyboard.type("/section");
  await page.keyboard.press("Enter");
  await page.getByRole("button", { name: "Edit Section settings" }).click();
  const inspector = page.getByRole("complementary", { name: "Section settings" });
  await inspector.getByRole("tab", { name: "Styles" }).click();
  await inspector.getByRole("radio", { name: "Wide" }).click();
  await expect(editor(page).locator('[data-block="section"]')).toHaveClass(/rubrel-align-wide/);
  await inspector.getByRole("button", { name: "Reset Block width" }).click();
  await expect(editor(page).locator('[data-block="section"]')).not.toHaveClass(/rubrel-align/);
});

test("padding per screen size: the switcher, the inherited value, markers and the canvas", async ({
  page,
}) => {
  const inspector = await openGroupStyles(page);
  const panel = inspector.getByRole("region", { name: "Dimensions" });
  const padding = scale(panel, "Padding");
  await step(panel, "Padding", "S").click();
  await expect(padding).toHaveAccessibleDescription("S · 1rem");

  const switcher = inspector.getByRole("group", { name: "Screen size" });
  await expect(switcher.getByRole("button", { name: "All sizes" })).toHaveAttribute("aria-pressed", "true");
  await switcher.getByRole("button", { name: "Tablet, 48rem and up" }).click();
  // The control shows what it inherits, and the canvas page takes the breakpoint's width.
  await expect(padding).toHaveAccessibleDescription("S · 1rem (from All sizes)");
  await expect
    .poll(() =>
      page
        .locator(".rubrel-page")
        .evaluate((page) => (page as HTMLElement).style.getPropertyValue("--rubrel-page-width")),
    )
    .toBe("48rem");

  await step(panel, "Padding", "L").click();
  const stored = JSON.parse((await group(page).getAttribute("data-style")) ?? "{}");
  expect(stored.spacing.padding.top).toEqual({ base: "space-4", md: expect.stringMatching(/^space-/) });
  // The canvas shows the value flat: a base class, never a breakpoint class.
  await expect(group(page)).not.toHaveClass(/rubrel-md-/);
  await expect(group(page)).toHaveClass(new RegExp(`rubrel-padding-top-${stored.spacing.padding.top.md}`));

  // Back at All sizes: the base value, and a marker for the size that has its own.
  await switcher.getByRole("button", { name: "All sizes" }).click();
  await expect(padding).toHaveAccessibleDescription("S · 1rem also set at Tablet");
  await expect(group(page)).toHaveClass(/rubrel-padding-top-space-4/);

  // Reset at a breakpoint removes only its key.
  await switcher.getByRole("button", { name: "Tablet, 48rem and up" }).click();
  await panel.getByRole("button", { name: "Reset Padding" }).click();
  const after = JSON.parse((await group(page).getAttribute("data-style")) ?? "{}");
  expect(after.spacing.padding.top).toBe("space-4");

  const results = await new AxeBuilder({ page }).include(".rubrel-inspector").analyze();
  expect(results.violations.filter((v) => v.impact === "serious" || v.impact === "critical")).toEqual([]);
});

test("block width is only offered at All sizes", async ({ page }) => {
  await page.goto("/?demo=empty");
  await editor(page).click();
  await page.keyboard.type("/section");
  await page.keyboard.press("Enter");
  await page.getByRole("button", { name: "Edit Section settings" }).click();
  const inspector = page.getByRole("complementary", { name: "Section settings" });
  await inspector.getByRole("tab", { name: "Styles" }).click();
  await expect(inspector.getByRole("radio", { name: "Wide" })).toBeVisible();
  await inspector.getByRole("button", { name: "Tablet, 48rem and up" }).click();
  await expect(inspector.getByRole("radio", { name: "Wide" })).toHaveCount(0);
});
