import { expect, test, type Page } from "@playwright/test";

// Spec: ADR-0037 (editor layout: top bar with history, side panel slot, inspector).
const editor = (page: Page) => page.getByRole("textbox", { name: "Content" });

test("undo and redo from the top bar, with their shortcuts announced", async ({ page }) => {
  await page.goto("/?demo=empty");
  const bar = page.getByRole("toolbar", { name: "Editor tools" });
  const undo = bar.getByRole("button", { name: "Undo" });
  const redo = bar.getByRole("button", { name: "Redo" });
  await expect(undo).toBeDisabled();
  await expect(undo).toHaveAttribute("aria-keyshortcuts", /\+Z$/);

  await editor(page).click();
  await page.keyboard.type("Hello");
  await undo.click();
  await expect(editor(page)).not.toContainText("Hello");
  await expect(editor(page)).toBeFocused();
  await redo.click();
  await expect(editor(page)).toContainText("Hello");
  await expect(redo).toBeDisabled();
});

test("block toolbar buttons announce their shortcuts", async ({ page }) => {
  await page.goto("/?demo=empty");
  await editor(page).click();
  await page.keyboard.type("One");
  await page.keyboard.press("Enter");
  await page.keyboard.type("Two");
  // The toolbar steps aside while typing; moving the pointer brings it back.
  await page.mouse.move(10, 10);
  const up = page.getByRole("button", { name: "Move block up" });
  await expect(up).toHaveAttribute("aria-keyshortcuts", /^Alt\+Shift\+ArrowUp$/);
  await page.keyboard.press("Alt+Shift+ArrowUp");
  await expect(editor(page).locator("p")).toHaveText(["Two", "One"]);
});
