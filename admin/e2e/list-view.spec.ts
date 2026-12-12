import AxeBuilder from "@axe-core/playwright";
import { expect, test, type Page } from "@playwright/test";

// Spec: ADR-0037 (list view, document overview and multi-block selection; parity matrix lot D).
const editor = (page: Page) => page.getByRole("textbox", { name: "Content" });
const tree = (page: Page) => page.getByRole("tree", { name: "Document blocks" });
const row = (page: Page, text: string) => tree(page).getByRole("treeitem", { name: text });

async function write(page: Page, ...paragraphs: string[]) {
  await page.goto("/?demo=empty");
  await editor(page).click();
  for (const [index, text] of paragraphs.entries()) {
    if (index > 0) await page.keyboard.press("Enter");
    await page.keyboard.type(text);
  }
}

test("the list view shows the blocks, follows the editor and selects blocks with the mouse", async ({
  page,
}) => {
  await write(page, "One", "Two", "Three");
  const toggle = page.getByRole("button", { name: "Document overview", exact: true });
  await expect(toggle).toHaveAttribute("aria-keyshortcuts", "Shift+Alt+O");
  await toggle.click();
  await expect(toggle).toHaveAttribute("aria-pressed", "true");
  await expect(tree(page).getByRole("treeitem")).toHaveCount(3);
  // The current block (where the cursor was) is the selected row.
  await expect(row(page, "Paragraph Three")).toHaveAttribute("aria-selected", "true");

  await row(page, "Paragraph One").click();
  await expect(editor(page).locator("p.ProseMirror-selectednode")).toHaveText("One");
  await expect(row(page, "Paragraph One")).toHaveAttribute("aria-selected", "true");
  await expect(row(page, "Paragraph Three")).toHaveAttribute("aria-selected", "false");

  // Clicking in the editor moves the selected row; typing updates the excerpt after a pause.
  await editor(page).locator("p", { hasText: "Two" }).click();
  await page.keyboard.press("End");
  await page.keyboard.type(" more");
  await expect(row(page, "Paragraph Two more")).toHaveAttribute("aria-selected", "true");
});

test("keyboard only: open the overview, browse the tree, move a block, edit it", async ({ page }) => {
  await write(page, "One", "Two", "Three");
  await page.keyboard.press("Alt+Shift+O");
  // Focus goes to the current block's row.
  await expect(row(page, "Paragraph Three")).toBeFocused();
  await page.keyboard.press("Home");
  await expect(row(page, "Paragraph One")).toBeFocused();
  await page.keyboard.press("ArrowDown");
  await expect(row(page, "Paragraph Two")).toBeFocused();
  await page.keyboard.press(" ");
  await expect(editor(page).locator("p.ProseMirror-selectednode")).toHaveText("Two");

  const ids = await editor(page)
    .locator("p")
    .evaluateAll((nodes) => nodes.map((n) => n.getAttribute("data-id")));
  await page.keyboard.press("Alt+Shift+ArrowUp");
  await expect(editor(page).locator("p")).toHaveText(["Two", "One", "Three"]);
  await expect(row(page, "Paragraph Two")).toBeFocused();
  await expect(tree(page).getByRole("treeitem").first()).toHaveAccessibleName("Paragraph Two");
  expect(await editor(page).locator("p").first().getAttribute("data-id")).toBe(ids[1]);

  await page.keyboard.press("Enter");
  await expect(editor(page)).toBeFocused();
  await page.keyboard.type("!");
  await expect(editor(page).locator("p").first()).toHaveText("Two!");

  // Shift+Tab from the text comes back to the tree; Shift+arrows select several blocks.
  await page.keyboard.press("Shift+Tab");
  await expect(row(page, "Paragraph Two!")).toBeFocused();
  await page.keyboard.press("Shift+ArrowDown");
  await expect(editor(page).locator(".rubrel-range-block")).toHaveCount(2);
  await expect(tree(page).locator('[aria-selected="true"]')).toHaveCount(2);
});

test("containers expand and collapse with the arrow keys", async ({ page }) => {
  await page.goto("/?demo=empty");
  await editor(page).click();
  await page.keyboard.type("/columns");
  await page.keyboard.press("Enter");
  await page.keyboard.type("Inside");
  await page.getByRole("button", { name: "Document overview", exact: true }).click();
  const columns = tree(page).getByRole("treeitem", { name: /^Columns/ });
  await expect(columns).toHaveAttribute("aria-expanded", "true");
  await expect(columns).toHaveAttribute("aria-level", "1");
  await expect(row(page, "Paragraph Inside")).toHaveAttribute("aria-level", "3");
  await columns.click();
  await page.keyboard.press("ArrowLeft");
  await expect(columns).toHaveAttribute("aria-expanded", "false");
  await expect(row(page, "Paragraph Inside")).toHaveCount(0);
  await page.keyboard.press("ArrowRight");
  await expect(row(page, "Paragraph Inside")).toBeVisible();
  await page.keyboard.press("ArrowRight");
  await expect(
    tree(page)
      .getByRole("treeitem", { name: /^Column$/ })
      .first(),
  ).toBeFocused();
  await page.keyboard.press("ArrowLeft");
  await page.keyboard.press("ArrowLeft");
  await expect(columns).toBeFocused();
});

test("drag and drop in the list view moves a block and keeps its id", async ({ page }) => {
  await write(page, "One", "Two", "Three");
  await page.getByRole("button", { name: "Document overview", exact: true }).click();
  const id = await editor(page).locator("p", { hasText: "One" }).getAttribute("data-id");
  const target = await row(page, "Paragraph Three").boundingBox();
  if (!target) throw new Error("no row");
  await row(page, "Paragraph One").dragTo(row(page, "Paragraph Three"), {
    targetPosition: { x: 20, y: target.height - 2 },
  });
  await expect(editor(page).locator("p")).toHaveText(["Two", "Three", "One"]);
  await expect(editor(page).locator("p", { hasText: "One" })).toHaveAttribute("data-id", id ?? "missing");
  await expect(tree(page).getByRole("treeitem").last()).toHaveAccessibleName("Paragraph One");
});

test("shift+click selects several blocks; the block toolbar moves and removes them; Escape collapses", async ({
  page,
}) => {
  await write(page, "One", "Two", "Three", "Four");
  const blocks = editor(page).locator("p");
  await blocks.nth(1).click();
  await blocks.nth(2).click({ modifiers: ["Shift"] });
  await expect(editor(page).locator(".rubrel-range-block")).toHaveCount(2);

  await page.getByRole("button", { name: "Move block up" }).click();
  await expect(blocks).toHaveText(["Two", "Three", "One", "Four"]);
  await expect(editor(page).locator(".rubrel-range-block")).toHaveCount(2);
  await page.keyboard.press("Alt+Shift+ArrowDown");
  await expect(blocks).toHaveText(["One", "Two", "Three", "Four"]);

  await page.keyboard.press("Escape");
  await expect(editor(page).locator(".rubrel-range-block")).toHaveCount(0);
  await expect(page.getByRole("button", { name: /selected blocks$/ })).toHaveCount(0);

  await blocks.nth(0).click();
  await page.keyboard.press("Shift+ArrowDown");
  await page.keyboard.press("Shift+ArrowDown");
  await expect(editor(page).locator(".rubrel-range-block")).toHaveCount(3);
  await page.getByRole("button", { name: "Remove selected blocks" }).click();
  await expect(blocks).toHaveText(["Four"]);
});

// Spec: ADR-0037, parity review C2: the toolbar and the inspector act on the whole selection.
test("several selected blocks get a toolbar for all of them and no single-block settings", async ({
  page,
}) => {
  await write(page, "One", "Two", "Three", "Four");
  const blocks = editor(page).locator("p");
  await blocks.nth(0).click();
  await page.keyboard.press("Shift+ArrowDown");
  await page.keyboard.press("Shift+ArrowDown");
  await page.mouse.move(5, 5);
  // Named for the selection, not "3 blocks block tools".
  const toolbar = page.getByRole("toolbar", { name: "Tools for 3 blocks", exact: true });
  const switcher = toolbar.getByRole("button", { name: "3 blocks: change block type" });
  await expect(switcher).toBeVisible();
  // K3 (G39, G40): the block menu and the drag handle act on all of them.
  await expect(toolbar.getByRole("button", { name: "Options" })).toBeVisible();
  await expect(toolbar.getByRole("button", { name: "Drag to move 3 blocks" })).toBeEnabled();
  await expect(page.getByRole("complementary", { name: "Block settings" })).toContainText(
    "3 blocks are selected.",
  );
  const results = await new AxeBuilder({ page })
    .include(".rubrel-block-toolbar")
    .withTags(["wcag2a", "wcag2aa", "wcag21aa", "wcag22aa"])
    .analyze();
  expect(results.violations, JSON.stringify(results.violations, null, 2)).toEqual([]);
  // A single-block action does not touch the first block only.
  await page.keyboard.press("ControlOrMeta+Alt+t");
  await expect(blocks).toHaveText(["One", "Two", "Three", "Four"]);

  await switcher.click();
  await expect(page.getByRole("menuitemradio")).toHaveText([/Group into a section$/]);
  await page.getByRole("menuitemradio", { name: "Group into a section" }).click();
  await expect(editor(page).locator('[data-block="section"] p')).toHaveText(["One", "Two", "Three"]);
  await expect(blocks).toHaveText(["One", "Two", "Three", "Four"]);
});

test("the remove chord removes every selected block", async ({ page }) => {
  await write(page, "One", "Two", "Three", "Four");
  await editor(page).locator("p").nth(0).click();
  await page.keyboard.press("Shift+ArrowDown");
  await page.keyboard.press("Shift+ArrowDown");
  await expect(editor(page).locator(".rubrel-range-block")).toHaveCount(3);
  const apple = await page.evaluate(() => /Mac/.test(navigator.platform));
  await page.keyboard.press("Shift+Alt+z");
  await expect(editor(page).locator("p")).toHaveText(["Four"]);
  await page.keyboard.press("ControlOrMeta+z");
  await page.keyboard.press(apple ? "Control+Alt+z" : "Shift+Alt+z");
  await expect(editor(page).locator("p")).toHaveText(["Four"]);
});

// Spec: ADR-0037, parity review C9: Gutenberg's access chord toggles the overview too.
test("Gutenberg's overview chord toggles the document overview, listed in the help", async ({ page }) => {
  await write(page, "One");
  const apple = await page.evaluate(() => /Mac/.test(navigator.platform));
  const toggle = page.getByRole("button", { name: "Document overview", exact: true });
  await page.keyboard.press(apple ? "Control+Alt+o" : "Shift+Alt+o");
  await expect(toggle).toHaveAttribute("aria-pressed", "true");
  await page.keyboard.press(apple ? "Control+Alt+o" : "Shift+Alt+o");
  await expect(toggle).toHaveAttribute("aria-pressed", "false");
  // One more modifier is another chord.
  await page.keyboard.press("Control+Shift+Alt+o");
  await expect(toggle).toHaveAttribute("aria-pressed", "false");
  await page.keyboard.press("ControlOrMeta+/");
  const keys = page
    .getByRole("dialog", { name: "Keyboard shortcuts" })
    .locator("dt", { hasText: /^Document overview$/ })
    .locator("+ dd kbd");
  await expect(keys).toHaveCount(apple ? 2 : 1);
});

test("the outline lists headings, flags skipped levels and counts the text", async ({ page }) => {
  await page.goto("/?demo=empty");
  await editor(page).click();
  await page.keyboard.type("## Intro");
  await page.keyboard.press("Enter");
  await page.keyboard.type("Hello brave world");
  await page.keyboard.press("Enter");
  await page.keyboard.type("#### Deep");
  await page.keyboard.press("Alt+Shift+O");
  await page.getByRole("tab", { name: "Outline" }).click();
  const outline = page.getByRole("tabpanel", { name: "Outline" });
  await expect(outline.getByRole("button")).toHaveText(["H2Intro", "H4Deep"]);
  await expect(outline.getByText("Skipped heading level")).toHaveCount(1);
  // Four blocks: the editor keeps an empty paragraph at the end of the page.
  const stats = outline.getByLabel("Document statistics");
  await expect(stats).toContainText("Words5");
  await expect(stats).toContainText("Blocks4");
  await expect(stats).toContainText("Less than a minute");
  await outline.getByRole("button", { name: "H2 Intro" }).click();
  await expect(editor(page)).toBeFocused();
  await page.keyboard.type("!");
  await expect(editor(page).locator("h2")).toHaveText("Intro!");
});

test("the open document overview has no serious or critical axe violation", async ({ page }) => {
  await write(page, "One", "Two");
  await page.getByRole("button", { name: "Document overview", exact: true }).click();
  await expect(tree(page)).toBeVisible();
  for (const tab of ["List view", "Outline"]) {
    await page.getByRole("tab", { name: tab }).click();
    for (const theme of ["light", "dark"]) {
      await page.evaluate(
        (dark) => document.documentElement.classList.toggle("dark", dark),
        theme === "dark",
      );
      const results = await new AxeBuilder({ page })
        .withTags(["wcag2a", "wcag2aa", "wcag21a", "wcag21aa", "wcag22aa"])
        .analyze();
      const blocking = results.violations.filter((v) => v.impact === "serious" || v.impact === "critical");
      expect(blocking, JSON.stringify(blocking, null, 2)).toEqual([]);
    }
  }
});

test("Shift+arrows extend from the current block; closing the panel gives focus back to the text", async ({
  page,
}) => {
  await write(page, "One", "Two", "Three");
  await page.keyboard.press("Alt+Shift+O");
  await expect(row(page, "Paragraph Three")).toBeFocused();
  await page.keyboard.press("Shift+ArrowUp");
  await expect(tree(page).locator('[aria-selected="true"]')).toHaveCount(2);
  await expect(editor(page).locator(".rubrel-range-block")).toHaveText(["Two", "Three"]);
  await page.keyboard.press("Alt+Shift+O");
  await expect(tree(page)).toHaveCount(0);
  await expect(editor(page)).toBeFocused();
});

test("selecting a far block from the list view scrolls the editor to it", async ({ page }) => {
  await page.goto("/?demo=large");
  await page.getByRole("button", { name: "Document overview", exact: true }).click();
  await row(page, "Heading Section 20").click();
  await expect(page.getByRole("heading", { name: "Section 20" })).toBeInViewport();
  await page.keyboard.press("Home");
  await page.keyboard.press(" ");
  await expect(editor(page).locator('[data-block="section"]').first()).toBeInViewport();
});
