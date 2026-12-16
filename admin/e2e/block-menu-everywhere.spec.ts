import AxeBuilder from "@axe-core/playwright";
import { expect, test, type Locator, type Page } from "@playwright/test";

// Spec: ADR-0037, K3 of docs/specs/Editor-Gutenberg-parity.md (G25, G32, G39, G40, G47, E4, E9,
// E10): the block menu from the toolbar, a right-click, Shift+F10 and list view rows, for one block
// or several; whole blocks through the clipboard; a polite "Copied" status.
const editor = (page: Page) => page.getByRole("textbox", { name: "Content" });
const paragraphs = (page: Page) => editor(page).locator("p");
const menu = (page: Page) => page.getByRole("menu", { name: "Options" });
const item = (page: Page, name: string) => menu(page).getByRole("menuitem", { name, exact: true });
const status = (page: Page) => page.locator(".rubrel-status");
const rangeToolbar = (page: Page, count: number) =>
  page.getByRole("toolbar", { name: `Tools for ${count} blocks`, exact: true });

async function boxOf(locator: Locator) {
  const box = await locator.boundingBox();
  if (!box) throw new Error("element is not visible");
  return box;
}

test.beforeEach(async ({ page, context }) => {
  await context.grantPermissions(["clipboard-read", "clipboard-write"]);
  await page.goto("/?demo=empty");
  await editor(page).click();
  for (const [index, text] of ["One", "Two", "Three"].entries()) {
    if (index) await page.keyboard.press("Enter");
    await page.keyboard.type(text);
  }
});

// "Two" and "Three" selected as blocks, from the keyboard.
async function selectLastTwo(page: Page) {
  await page.keyboard.press("Shift+ArrowUp");
  await expect(rangeToolbar(page, 2)).toBeVisible();
}

test("Mod+C and Mod+V copy whole selected blocks, with new ids, and say so", async ({ page }) => {
  await selectLastTwo(page);
  await page.keyboard.press("ControlOrMeta+c");
  await expect(status(page)).toHaveText("Copied 2 blocks");
  // Escape collapses the selection into "Two"; then a new paragraph at the end.
  await page.keyboard.press("Escape");
  await page.keyboard.press("ArrowDown");
  await page.keyboard.press("End");
  await page.keyboard.press("Enter");
  await page.keyboard.press("ControlOrMeta+v");
  await expect(paragraphs(page)).toHaveText(["One", "Two", "Three", "Two", "Three"]);
  const ids = await paragraphs(page).evaluateAll((nodes) => nodes.map((node) => node.dataset.id));
  expect(new Set(ids).size).toBe(ids.length);
});

test("Mod+X cuts the selected blocks; text inside one block copies as text", async ({ page }) => {
  await selectLastTwo(page);
  await page.keyboard.press("ControlOrMeta+x");
  await expect(status(page)).toHaveText("Cut 2 blocks");
  await expect(paragraphs(page)).toHaveText(["One"]);
  // A word, not a block: the browser's own copy, no status.
  await page.keyboard.press("End");
  await page.keyboard.press("Shift+ArrowLeft");
  await page.keyboard.press("ControlOrMeta+c");
  await page.keyboard.press("End");
  await page.keyboard.press("ControlOrMeta+v");
  await expect(paragraphs(page)).toHaveText(["Onee"]);
});

test("the multi-selection toolbar has the block menu: duplicate and copy act on every block", async ({
  page,
}) => {
  await selectLastTwo(page);
  await rangeToolbar(page, 2).getByRole("button", { name: "Options" }).click();
  await expect(item(page, "Copy 2 blocks")).toBeFocused();
  await item(page, "Duplicate").click();
  await expect(paragraphs(page)).toHaveText(["One", "Two", "Three", "Two", "Three"]);
  await expect(rangeToolbar(page, 2)).toBeVisible();
  await rangeToolbar(page, 2).getByRole("button", { name: "Options" }).click();
  await item(page, "Copy 2 blocks").click();
  await expect(status(page)).toHaveText("Copied 2 blocks");
});

test("a right-click opens the block menu for the block under the pointer", async ({ page }) => {
  await paragraphs(page).first().click({ button: "right" });
  await expect(menu(page)).toBeVisible();
  const results = await new AxeBuilder({ page })
    .include('[role="menu"]')
    .withTags(["wcag2a", "wcag2aa", "wcag21aa", "wcag22aa"])
    .analyze();
  expect(results.violations, JSON.stringify(results.violations, null, 2)).toEqual([]);
  await item(page, "Duplicate").click();
  await expect(paragraphs(page)).toHaveText(["One", "One", "Two", "Three"]);
});

test("Shift+F10 opens the block menu at the caret; Escape gives the text its focus back", async ({
  page,
}) => {
  await page.keyboard.press("Shift+F10");
  await expect(item(page, "Copy block")).toBeFocused();
  await page.keyboard.press("Escape");
  await expect(menu(page)).toHaveCount(0);
  await expect(editor(page)).toBeFocused();
});

test("list view rows open the block menu: right-click, the row button and Shift+F10", async ({ page }) => {
  await page.getByRole("button", { name: "Document overview", exact: true }).click();
  const tree = page.getByRole("tree", { name: "Document blocks" });
  const row = (text: string) => tree.getByRole("treeitem", { name: `Paragraph ${text}` });
  await row("One").click({ button: "right" });
  await expect(menu(page)).toBeVisible();
  await item(page, "Delete block").click();
  await expect(paragraphs(page)).toHaveText(["Two", "Three"]);

  await row("Two").hover();
  await row("Two").locator(".rubrel-tree-options").click();
  await item(page, "Duplicate").click();
  await expect(paragraphs(page)).toHaveText(["Two", "Two", "Three"]);

  await row("Three").click();
  await page.keyboard.press("Shift+F10");
  await expect(item(page, "Copy block")).toBeFocused();
  await page.keyboard.press("Escape");
  await expect(row("Three")).toBeFocused();
});

test("the drag handle of a multi-selection moves every block, ids kept", async ({ page }) => {
  await paragraphs(page).first().click();
  await page.keyboard.press("Shift+ArrowDown");
  await expect(rangeToolbar(page, 2)).toBeVisible();
  const ids = await paragraphs(page).evaluateAll((nodes) => nodes.map((node) => node.dataset.id));
  const grip = await boxOf(rangeToolbar(page, 2).getByRole("button", { name: "Drag to move 2 blocks" }));
  const target = await boxOf(paragraphs(page).nth(2));
  await page.mouse.move(grip.x + grip.width / 2, grip.y + grip.height / 2, { steps: 10 });
  await page.mouse.down();
  // Past the end of the last line: ProseMirror drops after the block (before it from its first half).
  await page.mouse.move(target.x + target.width - 4, target.y + target.height / 2, { steps: 20 });
  await page.mouse.up();
  await expect(paragraphs(page)).toHaveText(["Three", "One", "Two"]);
  const after = await paragraphs(page).evaluateAll((nodes) => nodes.map((node) => node.dataset.id));
  expect(after).toEqual([ids[2], ids[0], ids[1]]);
});

test("the help lists the clipboard chords of the block menu", async ({ page }) => {
  await page.keyboard.press("ControlOrMeta+/");
  const keys = page
    .getByRole("dialog", { name: "Keyboard shortcuts" })
    .locator("dt", { hasText: /^Cut block$/ })
    .locator("+ dd kbd");
  await expect(keys).toHaveCount(1);
});

test("a list view row's options button is reachable with Tab, named, and goes back to its row", async ({
  page,
}) => {
  await page.getByRole("button", { name: "Document overview", exact: true }).click();
  const tree = page.getByRole("tree", { name: "Document blocks" });
  const row = tree.getByRole("treeitem", { name: "Paragraph Two", exact: true });
  await row.click();
  await expect(row).toBeFocused();
  // The tree stays one tab stop: Tab from the row goes into it, to its button.
  await expect(tree.locator('button[tabindex="0"]')).toHaveCount(0);
  await page.keyboard.press("Tab");
  const options = row.getByRole("button", { name: "Options for Paragraph" });
  await expect(options).toBeFocused();
  await page.keyboard.press("Enter");
  await expect(item(page, "Copy block")).toBeFocused();
  await page.keyboard.press("Escape");
  await expect(row).toBeFocused();
  await page.keyboard.press("Tab");
  await page.keyboard.press("ArrowLeft");
  await expect(row).toBeFocused();
  await page.keyboard.press("Tab");
  await page.keyboard.press("Shift+Tab");
  await expect(row).toBeFocused();
  // Enter on the button does not edit the block: the tree's keys stay on the rows.
  await expect(editor(page)).not.toBeFocused();
  const results = await new AxeBuilder({ page }).include(".rubrel-tree").analyze();
  expect(results.violations).toEqual([]);
});
