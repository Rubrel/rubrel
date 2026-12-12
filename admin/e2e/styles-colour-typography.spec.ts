import AxeBuilder from "@axe-core/playwright";
import { expect, test, type Page } from "@playwright/test";

// Spec: ADR-0042, milestone 5 of docs/specs/Block-styles.md: the Colour and Typography panels.
const editor = (page: Page) => page.getByRole("textbox", { name: "Content" });
const group = (page: Page) => editor(page).locator('[data-block="group"]');

async function openGroupStyles(page: Page) {
  await page.goto("/?demo=empty");
  await editor(page).click();
  await page.keyboard.type("/group");
  await page.keyboard.press("Enter");
  await page.getByRole("button", { name: "Edit Group settings" }).click();
  const inspector = page.getByRole("complementary", { name: "Group settings" });
  await inspector.getByRole("tab", { name: "Styles" }).click();
  return inspector;
}

test("colours come from the palette; the canvas shows them; low contrast is announced", async ({ page }) => {
  const inspector = await openGroupStyles(page);
  const panel = inspector.getByRole("region", { name: "Colour" });
  const text = panel.getByRole("radiogroup", { name: "Text colour" });
  const background = panel.getByRole("radiogroup", { name: "Background colour" });
  await text.getByRole("radio", { name: /^Ink, #1c1a17$/ }).click();
  await background.getByRole("radio", { name: /^Ink, / }).click();
  await expect(panel.getByRole("status")).toContainText("Low contrast: 1.0:1");
  await expect(group(page)).toHaveClass(/rubrel-color-ink/);
  await expect(group(page)).toHaveClass(/rubrel-bg-ink/);

  // A readable pair has no warning, and the canvas applies the colour for real.
  await background.getByRole("radio", { name: /^Paper, / }).click();
  await expect(panel.getByRole("status")).toBeEmpty();
  await expect
    .poll(() => group(page).evaluate((element) => getComputedStyle(element).backgroundColor))
    .toBe("rgb(251, 248, 241)");

  // The link colour is optional: the panel menu adds it.
  await expect(panel.getByRole("radiogroup", { name: "Link colour" })).toHaveCount(0);
  await panel.getByRole("button", { name: "Colour options" }).click();
  await page.getByRole("menuitemcheckbox", { name: "Link colour" }).click();
  await expect(panel.getByRole("radiogroup", { name: "Link colour" })).toBeVisible();

  await panel.getByRole("button", { name: "Reset Background colour" }).click();
  await expect(group(page)).not.toHaveClass(/rubrel-bg-/);
  const results = await new AxeBuilder({ page }).include(".rubrel-inspector").analyze();
  expect(results.violations.filter((v) => v.impact === "serious" || v.impact === "critical")).toEqual([]);
});

test("typography: font size on the scale, per screen size", async ({ page }) => {
  const inspector = await openGroupStyles(page);
  const panel = inspector.getByRole("region", { name: "Typography" });
  const size = panel.getByRole("slider", { name: "Font size" });
  await size.fill("2");
  await expect(size).toHaveAttribute("aria-valuetext", /^md, 1rem/);
  await expect(group(page)).toHaveClass(/rubrel-font-size-md/);

  // The font size varies per screen size; family does not.
  await inspector.getByRole("button", { name: "Tablet, 48rem and up" }).click();
  await expect(panel.getByRole("slider", { name: "Font size" })).toHaveAttribute(
    "aria-valuetext",
    /from All sizes/,
  );
});

test("a button takes a letter case; only the controls its supports allow are offered", async ({ page }) => {
  await page.goto("/?demo=empty");
  await editor(page).click();
  await page.keyboard.type("/buttons");
  await page.keyboard.press("Enter");
  await page.keyboard.type("Visit");
  await editor(page).locator('[data-block="button"]').first().click();
  const inspector = page.getByRole("complementary", { name: "Button settings" });
  await inspector.getByRole("tab", { name: "Styles" }).click();
  const panel = inspector.getByRole("region", { name: "Typography" });
  await expect(panel.getByLabel("Font family")).toHaveCount(0);
  await panel.getByRole("radio", { name: "Upper" }).click();
  await expect(editor(page).locator('[data-block="button"]')).toHaveClass(/rubrel-case-upper/);
  await panel.getByRole("button", { name: "Reset Letter case" }).click();
  await expect(editor(page).locator('[data-block="button"]')).not.toHaveClass(/rubrel-case-/);
});
