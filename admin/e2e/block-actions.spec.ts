import AxeBuilder from "@axe-core/playwright";
import { expect, test, type Page } from "@playwright/test";

// Spec: ADR-0037 (Gutenberg parity, lot A: options menu, transforms, shortcuts and their help,
// one tab stop per toolbar).
const editor = (page: Page) => page.getByRole("textbox", { name: "Content" });
const paragraphs = (page: Page) => editor(page).locator("p");
const options = (page: Page) => page.getByRole("button", { name: "Options" });
const menu = (page: Page) => page.getByRole("menu", { name: "Options" });
const item = (page: Page, name: string) => menu(page).getByRole("menuitem", { name, exact: true });
const help = (page: Page) => page.getByRole("dialog", { name: "Keyboard shortcuts" });
const ids = (page: Page) =>
  editor(page)
    .locator("[data-id]")
    .evaluateAll((els) => els.map((el) => el.getAttribute("data-id")));

async function expectNoAxeViolation(page: Page) {
  const results = await new AxeBuilder({ page })
    .withTags(["wcag2a", "wcag2aa", "wcag21aa", "wcag22aa"])
    .analyze();
  const blocking = results.violations.filter((v) => v.impact === "serious" || v.impact === "critical");
  expect(blocking, JSON.stringify(blocking, null, 2)).toEqual([]);
}

test.beforeEach(async ({ page }) => {
  await page.goto("/");
  await editor(page).click();
  await page.keyboard.type("First");
  await page.keyboard.press("Enter");
  await page.keyboard.type("Second");
});

test("the options menu duplicates a block with the mouse, with a new id", async ({ page }) => {
  await paragraphs(page).first().click();
  const text = await paragraphs(page).first().boundingBox();
  const button = await options(page).boundingBox();
  if (!text || !button) throw new Error("not visible");
  await page.mouse.move(text.x + 10, text.y + 4);
  await page.mouse.move(button.x + button.width / 2, button.y + button.height / 2, { steps: 20 });
  await page.mouse.down();
  await page.mouse.up();
  await expect(menu(page)).toBeVisible();
  await expect(options(page)).toHaveAttribute("aria-expanded", "true");
  await expect(item(page, "Duplicate")).toHaveAttribute("aria-keyshortcuts", /\+Shift\+D$/);
  await expectNoAxeViolation(page);
  await item(page, "Duplicate").click();
  await expect(menu(page)).toBeHidden();
  await expect(paragraphs(page)).toHaveText(["First", "First", "Second"]);
  const all = await ids(page);
  expect(new Set(all).size).toBe(3);
  await expect(editor(page)).toBeFocused();
});

test("the menu is driven from the keyboard, and Escape returns to its button", async ({ page }) => {
  await page.keyboard.press("Alt+F10");
  await page.keyboard.press("End");
  await expect(options(page)).toBeFocused();
  await page.keyboard.press("Enter");
  await expect(item(page, "Copy block")).toBeFocused();
  await page.keyboard.press("ArrowDown");
  await expect(item(page, "Duplicate")).toBeFocused();
  await page.keyboard.press("End");
  await expect(item(page, "Delete block")).toBeFocused();
  await page.keyboard.press("ArrowDown");
  await expect(item(page, "Copy block")).toBeFocused();
  await page.keyboard.press("ArrowUp");
  await expect(item(page, "Delete block")).toBeFocused();
  await page.keyboard.press("Escape");
  await expect(menu(page)).toBeHidden();
  await expect(options(page)).toBeFocused();

  // Transform the paragraph into a heading, keyboard only.
  await page.keyboard.press("Space");
  await expect(item(page, "Copy block")).toBeFocused();
  // Copy, Duplicate, Add before, Add after, Group, Heading 1, then Heading 2.
  for (let step = 0; step < 6; step++) await page.keyboard.press("ArrowDown");
  await expect(item(page, "Heading 2")).toBeFocused();
  await page.keyboard.press("Enter");
  await expect(editor(page).locator("h2")).toHaveText("Second");
  await expect(editor(page)).toBeFocused();
});

test("only the transforms that apply are offered", async ({ page }) => {
  await page.keyboard.press("Enter");
  await page.keyboard.type("- one");
  await page.keyboard.press("Enter");
  await page.keyboard.type("two");
  await options(page).click();
  const transforms = menu(page).getByRole("group", { name: "Transform to" }).getByRole("menuitem");
  await expect(transforms).toHaveText([
    /Group into a section$/,
    /Paragraph$/,
    /Quote$/,
    /Numbered list$/,
    /Code$/,
  ]);
  await item(page, "Numbered list").click();
  await expect(editor(page).locator("ol > li")).toHaveText(["one", "two"]);
});

test("Gutenberg shortcuts duplicate, insert and remove blocks", async ({ page }) => {
  const second = editor(page).locator("p", { hasText: "Second" });
  const id = await second.getAttribute("data-id");
  await page.keyboard.press("ControlOrMeta+Alt+t");
  await page.keyboard.type("Before");
  await expect(paragraphs(page)).toHaveText(["First", "Before", "Second"]);
  await expect(second).toHaveAttribute("data-id", id ?? "");
  await page.keyboard.press("ControlOrMeta+Alt+y");
  await page.keyboard.type("After");
  await expect(paragraphs(page)).toHaveText(["First", "Before", "After", "Second"]);
  await page.keyboard.press("ControlOrMeta+Shift+d");
  await expect(paragraphs(page)).toHaveText(["First", "Before", "After", "After", "Second"]);
  await page.keyboard.press("Shift+Alt+z");
  await page.keyboard.press("Shift+Alt+z");
  await expect(paragraphs(page)).toHaveText(["First", "Before", "Second"]);
  expect(new Set(await ids(page)).size).toBe(3);
});

test("a copied block pastes as a new block with new ids", async ({ page, context }) => {
  await context.grantPermissions(["clipboard-read", "clipboard-write"]);
  await page.keyboard.press("Enter");
  await page.keyboard.type("/columns");
  await page.keyboard.press("Enter");
  await page.keyboard.type("Left");
  await page
    .getByRole("toolbar", { name: "Block path" })
    .getByRole("button", { name: "Select Columns" })
    .click();
  await options(page).click();
  await item(page, "Copy block").click();
  await paragraphs(page).first().click();
  await page.keyboard.press("End");
  await page.keyboard.press("Enter");
  await page.keyboard.press("ControlOrMeta+v");
  await expect(editor(page).locator('[data-block="columns"]')).toHaveCount(2);
  await expect(editor(page).locator('[data-block="column"]', { hasText: "Left" })).toHaveCount(2);
  const all = await ids(page);
  expect(new Set(all).size).toBe(all.length);
});

test("group and ungroup a block, and a full row of columns cannot grow", async ({ page }) => {
  await options(page).click();
  await item(page, "Group into a section").click();
  await expect(editor(page).locator('[data-block="section"] p')).toHaveText("Second");
  await expect(page.getByRole("toolbar", { name: /block tools$/ })).toHaveAccessibleName(
    "Section block tools",
  );
  await options(page).click();
  await item(page, "Ungroup").click();
  await expect(editor(page).locator('[data-block="section"]')).toHaveCount(0);
  // The editor keeps an empty paragraph after a section that ends the page (StarterKit).
  await expect(paragraphs(page)).toHaveText(["First", "Second", ""]);

  await page.keyboard.press("End");
  await page.keyboard.press("Enter");
  await page.keyboard.type("/columns");
  await page.keyboard.press("Enter");
  const path = page.getByRole("toolbar", { name: "Block path" });
  await path.getByRole("button", { name: "Select Columns" }).click();
  await page
    .getByRole("complementary", { name: "Columns settings" })
    .getByRole("button", { name: "4", exact: true })
    .click();
  await editor(page).locator('[data-block="column"] p').first().click();
  await path.getByRole("button", { name: "Select Column", exact: true }).click();
  await options(page).click();
  await expect(item(page, "Duplicate")).toHaveAttribute("aria-disabled", "true");
  await expect(item(page, "Delete block")).not.toHaveAttribute("aria-disabled");
  await page.keyboard.press("Escape");
  await expect(options(page)).toBeFocused();
});

test("the shortcuts help opens from the keyboard and the top bar, and gives the focus back", async ({
  page,
}) => {
  await page.keyboard.press("Shift+Alt+h");
  await expect(help(page)).toBeVisible();
  await expect(help(page)).toContainText("Duplicate");
  await expect(help(page)).toContainText("Move focus to the block tools");
  await expectNoAxeViolation(page);
  await page.keyboard.press("Tab");
  await page.keyboard.press("Tab");
  await page.keyboard.press("Tab");
  expect(await help(page).evaluate((dialog) => dialog.contains(document.activeElement))).toBe(true);
  await page.keyboard.press("Escape");
  await expect(help(page)).toBeHidden();
  await expect(editor(page)).toBeFocused();

  await page.keyboard.press("ControlOrMeta+/");
  await expect(help(page)).toBeVisible();
  await help(page).getByRole("button", { name: "Close" }).click();
  await expect(help(page)).toBeHidden();

  await page
    .getByRole("toolbar", { name: "Editor tools" })
    .getByRole("button", { name: "Keyboard shortcuts" })
    .click();
  await expect(help(page)).toBeVisible();
  await page.keyboard.press("Escape");
  await expect(editor(page)).toBeFocused();
});

test("the rail and the block path are one tab stop each", async ({ page }) => {
  await page.keyboard.press("Tab");
  await expect(page.getByRole("button", { name: "Drag to move block" })).toBeFocused();
  await page.keyboard.press("End");
  await expect(options(page)).toBeFocused();
  await page.keyboard.press("Tab");
  const path = page.getByRole("toolbar", { name: "Block path" });
  await expect(path.getByRole("button", { name: "Select Paragraph" })).toBeFocused();
  await page.keyboard.press("Shift+Tab");
  // The rail remembers the button focused last.
  await expect(options(page)).toBeFocused();
  await expect(page.locator('.rubrel-rail button[tabindex="0"]')).toHaveCount(1);
});
