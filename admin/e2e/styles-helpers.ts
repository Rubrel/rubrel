import { expect, type Locator, type Page } from "@playwright/test";

// Shared by the Styles tab specs (ADR 0042): the canvas, a group block, and its style panels (a group has no
// settings of its own, so there are no tabs: ADR 0048).
export const editor = (page: Page) => page.getByRole("textbox", { name: "Content" });
export const group = (page: Page) => editor(page).locator('[data-block="group"]');

export async function openGroupStyles(page: Page, query = "demo=empty") {
  await page.goto(`/?${query}`);
  await editor(page).click();
  await page.keyboard.type("/group");
  await page.keyboard.press("Enter");
  await selectGroup(page);
  // The button hands focus back to the canvas a frame later: a test that moves it must come after.
  await expect(editor(page)).toBeFocused();
  return page.getByRole("complementary", { name: "Group settings" });
}

// A scale of the theme in a style panel: joined buttons, one per step (ADR 0048). Its description
// reads the chosen step and its CSS value.
export const scale = (panel: Locator, name: string) => panel.getByRole("radiogroup", { name, exact: true });
export const step = (panel: Locator, name: string, label: string) =>
  scale(panel, name).getByRole("radio", { name: new RegExp(`^${label}, `) });

// The parent button gives the focus back to the page on the next frame (Tiptap's focus command): a
// field filled before that would lose its text to the canvas.
export async function selectGroup(page: Page) {
  await page.getByRole("button", { name: "Edit Group settings" }).click();
  await expect(editor(page)).toBeFocused();
}
