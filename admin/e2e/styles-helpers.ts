import type { Locator, Page } from "@playwright/test";

// Shared by the Styles tab specs (ADR 0042): the canvas, a group block, and its open Styles tab.
export const editor = (page: Page) => page.getByRole("textbox", { name: "Content" });
export const group = (page: Page) => editor(page).locator('[data-block="group"]');

export async function openGroupStyles(page: Page, query = "demo=empty") {
  await page.goto(`/?${query}`);
  await editor(page).click();
  await page.keyboard.type("/group");
  await page.keyboard.press("Enter");
  await page.getByRole("button", { name: "Edit Group settings" }).click();
  const inspector = page.getByRole("complementary", { name: "Group settings" });
  await inspector.getByRole("tab", { name: "Styles" }).click();
  return inspector;
}

// A scale of the theme in a style panel: joined buttons, one per step (ADR 0048). Its description
// reads the chosen step and its CSS value.
export const scale = (panel: Locator, name: string) => panel.getByRole("radiogroup", { name, exact: true });
export const step = (panel: Locator, name: string, label: string) =>
  scale(panel, name).getByRole("radio", { name: new RegExp(`^${label}, `) });
