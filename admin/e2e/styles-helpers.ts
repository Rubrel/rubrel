import type { Page } from "@playwright/test";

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
