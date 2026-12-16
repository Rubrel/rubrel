import AxeBuilder from "@axe-core/playwright";
import { expect, test, type Page } from "@playwright/test";

// Spec: ADR-0037 (Gutenberg parity, lot A: options menu, transforms, shortcuts and their help,
// one tab stop per toolbar).
const editor = (page: Page) => page.getByRole("textbox", { name: "Content" });
const paragraphs = (page: Page) => editor(page).locator("p");
const options = (page: Page) => page.getByRole("button", { name: "Options", exact: true });
const menu = (page: Page) => page.getByRole("menu", { name: "Options", exact: true });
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
  await page.goto("/?demo=empty");
  await editor(page).click();
  await page.keyboard.type("First");
  await page.keyboard.press("Enter");
  await page.keyboard.type("Second");
  // The block toolbar steps aside while typing; moving the pointer brings it back.
  await page.mouse.move(5, 5);
});

test("the options menu duplicates a block with the mouse, with a new id", async ({ page }) => {
  // The toolbar sits above the current block (the second), over the left of the first one: click
  // the first block's right end.
  const first = await paragraphs(page).first().boundingBox();
  if (!first) throw new Error("not visible");
  await paragraphs(page)
    .first()
    .click({ position: { x: first.width - 8, y: first.height / 2 } });
  const text = await paragraphs(page).first().boundingBox();
  // The toolbar moves above the clicked block in the next frame.
  await expect(async () => {
    const bar = await page.getByRole("toolbar", { name: /block tools$/ }).boundingBox();
    expect(bar && text && bar.y + bar.height <= text.y).toBe(true);
  }).toPass();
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
  await expect(item(page, "Cut block")).toBeFocused();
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

  // Transform the paragraph into a heading, keyboard only, with the block type switcher.
  await page.keyboard.press("Home");
  const type = page.getByRole("button", {
    name: "Paragraph: change block type",
  });
  await expect(type).toBeFocused();
  await page.keyboard.press("Space");
  // The menu opens on the current type: Paragraph, then Heading 1 and Heading 2.
  const heading2 = page.getByRole("menuitemradio", { name: "Heading 2" });
  await expect(page.getByRole("menuitemradio", { name: "Paragraph" })).toBeFocused();
  await page.keyboard.press("ArrowDown");
  await page.keyboard.press("ArrowDown");
  await expect(heading2).toBeFocused();
  await page.keyboard.press("Enter");
  await expect(editor(page).locator("h2")).toHaveText("Second");
});

test("only the transforms that apply are offered", async ({ page }) => {
  await page.keyboard.press("Enter");
  await page.keyboard.type("- one");
  await page.keyboard.press("Enter");
  await page.keyboard.type("two");
  await page.mouse.move(5, 5);
  await page.getByRole("button", { name: /change block type$/ }).click();
  // The current type is checked; only the transforms that apply are listed.
  await expect(page.getByRole("menuitemradio")).toHaveText([
    /Paragraph$/,
    /Quote$/,
    /Bulleted list$/,
    /Numbered list$/,
    /Code$/,
    /Group into a section$/,
  ]);
  await page.getByRole("menuitemradio", { name: "Numbered list" }).click();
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

// Spec: ADR-0037, parity review C1 and C9: chords match exactly, Gutenberg's move and remove chords
// work as well as ours.
test("Gutenberg's move chords move the block and never insert one", async ({ page }) => {
  const second = editor(page).locator("p", { hasText: "Second" });
  const id = await second.getAttribute("data-id");
  await page.keyboard.press("ControlOrMeta+Shift+Alt+t");
  await expect(paragraphs(page)).toHaveText(["Second", "First"]);
  await page.keyboard.press("ControlOrMeta+Shift+Alt+y");
  await expect(paragraphs(page)).toHaveText(["First", "Second"]);
  await expect(second).toHaveAttribute("data-id", id ?? "");
  // Gutenberg's access modifier: Control+Option on macOS, Shift+Alt elsewhere.
  const apple = await page.evaluate(() => /Mac/.test(navigator.platform));
  await page.keyboard.press(apple ? "Control+Alt+z" : "Shift+Alt+z");
  await expect(paragraphs(page)).toHaveText(["First"]);
});

test("the shortcuts help lists both chords of a block action", async ({ page }) => {
  await page.keyboard.press("ControlOrMeta+/");
  const row = help(page)
    .locator("dt", { hasText: /^Move block up$/ })
    .locator("+ dd kbd");
  await expect(row).toHaveCount(2);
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
  await page.getByRole("button", { name: "Paragraph: change block type" }).click();
  await page.getByRole("menuitemradio", { name: "Group into a section" }).click();
  await expect(editor(page).locator('[data-block="section"] p')).toHaveText("Second");
  await expect(page.getByRole("toolbar", { name: /block tools$/ })).toHaveAccessibleName(
    "Section block tools",
  );
  await page.getByRole("button", { name: "Section: change block type" }).click();
  await page.getByRole("menuitemradio", { name: "Ungroup" }).click();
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

test("the shortcuts help opens from the keyboard and the top bar options, and gives the focus back", async ({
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
  // Polled: at either end a focus guard hands the focus back into the dialog a tick later.
  await expect
    .poll(() => help(page).evaluate((dialog) => dialog.contains(document.activeElement)))
    .toBe(true);
  await page.keyboard.press("Escape");
  await expect(help(page)).toBeHidden();
  await expect(editor(page)).toBeFocused();

  await page.keyboard.press("ControlOrMeta+/");
  await expect(help(page)).toBeVisible();
  await help(page).getByRole("button", { name: "Close" }).click();
  await expect(help(page)).toBeHidden();

  // From the top bar's options menu (K2).
  await page
    .getByRole("toolbar", { name: "Editor tools" })
    .getByRole("button", { name: "Editor options" })
    .click();
  await page.getByRole("menuitem", { name: "Keyboard shortcuts" }).click();
  await expect(help(page)).toBeVisible();
  await page.keyboard.press("Escape");
  await expect(page.getByRole("button", { name: "Editor options" })).toBeFocused();
});

test("the block toolbar and the block path are one tab stop each", async ({ page }) => {
  await page.keyboard.type(" typed");
  // Tab brings back the toolbar, hidden while typing, and enters it.
  await page.keyboard.press("Tab");
  await expect(page.getByRole("button", { name: "Paragraph: change block type" })).toBeFocused();
  await page.keyboard.press("End");
  await expect(options(page)).toBeFocused();
  // The block path is in the footer (K7), after the inspector: Tab reaches it once.
  const path = page.getByRole("toolbar", { name: "Block path" });
  await expect(path.locator('button[tabindex="0"]')).toHaveCount(1);
  // A paragraph's style panels are all in the sidebar, before the footer.
  for (let step = 0; step < 60; step++) {
    if (await path.evaluate((bar) => bar.contains(document.activeElement))) break;
    await page.keyboard.press("Tab");
  }
  await expect(path.getByRole("button", { name: "Document" })).toBeFocused();
  await page.keyboard.press("End");
  await expect(path.getByRole("button", { name: "Select Paragraph" })).toBeFocused();
  // Back to the block toolbar, which remembers the button focused last.
  await options(page).focus();
  await expect(options(page)).toBeFocused();
  await expect(page.locator('.rubrel-block-toolbar button[tabindex="0"]')).toHaveCount(1);
});
