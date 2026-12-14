import { expect, test, type Page } from "@playwright/test";

// Spec: ADR-0037, parity review C22: undo and redo work while focus is in the inspector.
const editor = (page: Page) => page.getByRole("textbox", { name: "Content" });

test("Mod-z and Mod-Shift-z undo and redo an inspector change from the inspector", async ({ page }) => {
  await page.goto("/?demo=empty");
  await editor(page).click();
  await page.keyboard.type("/buttons");
  await page.keyboard.press("Enter");
  await page.keyboard.type("Visit");
  const button = editor(page).locator('[data-block="button"]');
  const style = page.getByRole("complementary", { name: "Button settings" }).getByLabel("Style");
  // The history groups changes made less than 500 ms apart: keep the typing out of this step.
  await page.waitForTimeout(600);
  await style.focus();
  await style.selectOption("outline");
  await expect(button).toHaveAttribute("data-variant", "outline");
  await expect(style).toBeFocused();
  await page.keyboard.press("ControlOrMeta+z");
  await expect(button).toHaveAttribute("data-variant", "primary");
  await expect(button).toHaveText("Visit");
  await page.keyboard.press("ControlOrMeta+Shift+z");
  await expect(button).toHaveAttribute("data-variant", "outline");
});
