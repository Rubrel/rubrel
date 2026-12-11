import { expect, test, type Page } from "@playwright/test";

// Spec: ADR-0037 (`/` menu; theme block registered from outside the editor package).
const editor = (page: Page) => page.getByRole("textbox", { name: "Content" });
const menu = (page: Page) => page.getByRole("listbox", { name: "Insert a block" });

test.beforeEach(async ({ page }) => {
  await page.goto("/?demo=empty");
  await editor(page).click();
});

test("typing / opens the menu and filters it", async ({ page }) => {
  await page.keyboard.type("/");
  await expect(menu(page)).toBeVisible();
  await page.keyboard.type("her");
  await expect(menu(page).getByRole("option")).toHaveText([/Hero/]);
  const active = await editor(page).getAttribute("aria-activedescendant");
  expect(active).toBe("rubrel-slash-hero");
});

test("Enter inserts the theme block with its schema defaults", async ({ page }) => {
  await page.keyboard.type("/hero");
  await page.keyboard.press("Enter");
  await expect(menu(page)).toBeHidden();
  const hero = editor(page).locator('[data-block="hero"]');
  await expect(hero).toHaveAttribute("data-tone", "paper");
  await expect(hero).toHaveAttribute("data-id", /.+/);
});

test("arrow keys move the active option and Escape closes", async ({ page }) => {
  await page.keyboard.type("/");
  await page.keyboard.press("ArrowDown");
  await expect(menu(page).getByRole("option", { selected: true })).toHaveText(/Heading 3/);
  await page.keyboard.press("Enter");
  await expect(editor(page).locator("h3")).toHaveCount(1);
  await page.keyboard.type("/");
  await page.keyboard.press("Escape");
  await expect(menu(page)).toBeHidden();
});
