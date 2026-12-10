import { expect, test, type Page } from "@playwright/test";

// Spec: ADR-0037 (block toolbar anchored to the selected block; WCAG 2.2, 2.5.7 and keyboard access).
const editor = (page: Page) => page.getByRole("textbox", { name: "Content" });
const toolbar = (page: Page) => page.getByRole("toolbar");

test.beforeEach(async ({ page }) => {
  await page.goto("/");
  await editor(page).click();
  await page.keyboard.type("First");
  await page.keyboard.press("Enter");
  await page.keyboard.type("Second");
});

test("the toolbar follows the selected block and stays reachable with the mouse", async ({ page }) => {
  await editor(page).locator("p", { hasText: "First" }).click();
  await expect(toolbar(page)).toHaveAccessibleName("Paragraph block tools");
  const down = page.getByRole("button", { name: "Move block down" });
  const box = await down.boundingBox();
  if (!box) throw new Error("toolbar is hidden");
  // A slow, realistic path from the text to the button: the toolbar must not move or vanish.
  await page.mouse.move(box.x + box.width / 2, box.y + box.height / 2, { steps: 30 });
  await expect(down).toBeVisible();
  await page.mouse.down();
  await page.mouse.up();
  await expect(editor(page).locator("p")).toHaveText(["Second", "First"]);
  await expect(page.getByRole("button", { name: "Move block down" })).toBeDisabled();
});

test("Select parent climbs from a paragraph to its column and columns", async ({ page }) => {
  await page.keyboard.press("Enter");
  await page.keyboard.type("/columns");
  await page.keyboard.press("Enter");
  await page.keyboard.type("In a column");
  await expect(page.getByRole("complementary", { name: "Paragraph settings" })).toContainText("no settings");

  await page.getByRole("button", { name: "Select parent block" }).click();
  await expect(toolbar(page)).toHaveAccessibleName("Column block tools");
  await expect(page.getByRole("complementary", { name: "Column settings" })).toBeVisible();
  await page.getByRole("button", { name: "Select parent block" }).click();
  await expect(toolbar(page)).toHaveAccessibleName("Columns block tools");
  await page.getByRole("complementary", { name: "Columns settings" }).getByLabel("Gap").selectOption("large");
  await expect(editor(page).locator('[data-block="columns"]')).toHaveAttribute("data-gap", "large");
});

test("the inspector offers the parent's settings for a block without settings", async ({ page }) => {
  await page.keyboard.press("Enter");
  await page.keyboard.type("/section");
  await page.keyboard.press("Enter");
  await page.keyboard.type("In a section");
  await page.getByRole("button", { name: "Edit Section settings" }).click();
  await expect(page.getByRole("complementary", { name: "Section settings" })).toBeVisible();
});

test("Alt+F10 moves focus to the toolbar and Escape returns to the text", async ({ page }) => {
  await page.keyboard.press("Alt+F10");
  await expect(page.getByRole("button", { name: "Select parent block" })).toBeDisabled();
  await expect(page.getByRole("button", { name: "Drag to move block" })).toBeFocused();
  await page.keyboard.press("Tab");
  await expect(page.getByRole("button", { name: "Move block up" })).toBeFocused();
  await page.keyboard.press("Enter");
  await expect(editor(page).locator("p")).toHaveText(["Second", "First"]);
  await page.keyboard.press("Escape");
  await expect(editor(page)).toBeFocused();
});
