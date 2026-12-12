import AxeBuilder from "@axe-core/playwright";
import { expect, test, type Page } from "@playwright/test";

// Spec: ADR-0037 (inserter panel, block appender, placeholder and theme patterns; parity lot C).
const editor = (page: Page) => page.getByRole("textbox", { name: "Content" });
const toggle = (page: Page) =>
  page
    .getByRole("toolbar", { name: "Editor tools" })
    .getByRole("button", { name: "Block inserter", exact: true });
const panel = (page: Page) => page.getByRole("region", { name: "Block inserter" });
const search = (page: Page) => panel(page).getByRole("combobox", { name: "Search" });
const quick = (page: Page) => page.getByRole("dialog", { name: "Add block" });
// The "+" under the current block (hidden while typing: moving the pointer brings it back).
async function addBelow(page: Page) {
  await page.mouse.move(5, 5);
  return page.getByRole("button", { name: "Add a block below" });
}

async function expectNoAxeViolation(page: Page) {
  const results = await new AxeBuilder({ page })
    .withTags(["wcag2a", "wcag2aa", "wcag21a", "wcag21aa", "wcag22aa"])
    .analyze();
  const blocking = results.violations.filter((v) => v.impact === "serious" || v.impact === "critical");
  expect(blocking, JSON.stringify(blocking, null, 2)).toEqual([]);
}

test.beforeEach(async ({ page }) => {
  await page.goto("/?demo=empty");
  await editor(page).click();
});

test("the current empty paragraph invites to type /", async ({ page }) => {
  await expect(editor(page).locator("p.rubrel-placeholder")).toHaveAttribute(
    "data-placeholder",
    "Type / to choose a block",
  );
  await page.keyboard.type("x");
  await expect(editor(page).locator(".rubrel-placeholder")).toHaveCount(0);
});

test("mouse: open the panel, search and insert a block after the current one", async ({ page }) => {
  await page.keyboard.type("Intro");
  await toggle(page).click();
  await expect(toggle(page)).toHaveAttribute("aria-pressed", "true");
  await expect(search(page)).toBeFocused();
  await expect(panel(page).getByRole("group", { name: "Text" })).toBeVisible();
  await search(page).fill("quo");
  await expect(panel(page).getByRole("option")).toHaveText([/Quote/]);
  await panel(page).getByRole("option", { name: /Quote/ }).click();
  // After the current block (the editor keeps a paragraph at the end of the document).
  await expect(editor(page).locator("> *").nth(1)).toHaveJSProperty("tagName", "BLOCKQUOTE");
  await expect(editor(page)).toBeFocused();
  await page.keyboard.type("Cited");
  await expect(editor(page).locator("blockquote")).toHaveText("Cited");
  // The panel stays open for the next block; its toggle closes it.
  await expect(panel(page)).toBeVisible();
  await toggle(page).click();
  await expect(panel(page)).toBeHidden();
});

test("keyboard: shortcut, search, Enter inserts, Escape returns to the text", async ({ page }) => {
  await page.keyboard.type("Intro");
  await expect(toggle(page)).toHaveAttribute("aria-keyshortcuts", /\+Shift\+Enter$/);
  await page.keyboard.press("ControlOrMeta+Shift+Enter");
  await expect(search(page)).toBeFocused();
  await page.keyboard.type("hea");
  await page.keyboard.press("ArrowDown");
  await expect(panel(page).getByRole("option", { selected: true })).toHaveText(/Heading 3/);
  await page.keyboard.press("Enter");
  await expect(editor(page).locator("h3")).toHaveCount(1);
  await expect(editor(page)).toBeFocused();

  await page.keyboard.press("ControlOrMeta+Shift+Enter");
  await expect(panel(page)).toBeHidden();
  await page.keyboard.press("ControlOrMeta+Shift+Enter");
  await expect(search(page)).toBeFocused();
  await page.keyboard.press("Escape");
  await expect(panel(page)).toBeHidden();
  await expect(editor(page)).toBeFocused();
  await expect(editor(page).locator("> *").nth(1)).toHaveJSProperty("tagName", "H3");
});

test("patterns insert with new ids every time", async ({ page }) => {
  await page.keyboard.type("Intro");
  const before = await editor(page).locator("p").first().getAttribute("data-id");
  await toggle(page).click();
  await panel(page).getByRole("tab", { name: "Patterns" }).click();
  await expect(panel(page).getByRole("group", { name: "Calls to action" })).toBeVisible();
  const pattern = panel(page).getByRole("option", { name: /Call to action/ });
  await pattern.click();
  await pattern.click();
  const sections = editor(page).locator('[data-block="section"]');
  await expect(sections).toHaveCount(2);
  await expect(sections.first().locator("a").first()).toHaveAttribute("href", "/contact");
  const ids = await editor(page)
    .locator("[data-id]")
    .evaluateAll((nodes) => nodes.map((n) => n.getAttribute("data-id")));
  expect(ids.every((id) => id)).toBe(true);
  expect(new Set(ids).size).toBe(ids.length);
  await expect(editor(page).locator("p").first()).toHaveAttribute("data-id", before ?? "");
});

test("keyboard: insert a pattern from the Patterns tab", async ({ page }) => {
  await page.keyboard.press("ControlOrMeta+Shift+Enter");
  await expect(search(page)).toBeFocused();
  await page.keyboard.press("Shift+Tab");
  await expect(panel(page).getByRole("tab", { name: "Blocks" })).toBeFocused();
  await page.keyboard.press("ArrowRight");
  await expect(panel(page).getByRole("tab", { name: "Patterns" })).toHaveAttribute("aria-selected", "true");
  await page.keyboard.press("Tab");
  await expect(search(page)).toBeFocused();
  await page.keyboard.type("two-column");
  await page.keyboard.press("Enter");
  // The pattern replaces the empty paragraph; the cursor lands at the start of its first heading.
  await expect(editor(page).locator("> *").first()).toHaveAttribute("data-block", "columns");
  await expect(editor(page).locator('[data-block="column"]')).toHaveCount(2);
  await page.keyboard.type("!");
  await expect(editor(page).locator("h3").first()).toHaveText("!First feature");
});

test("the + under the current block opens a quick inserter; it adds after the block", async ({ page }) => {
  await page.keyboard.type("Intro");
  await (await addBelow(page)).click();
  await expect(quick(page).getByRole("combobox", { name: "Search" })).toBeFocused();
  await page.keyboard.press("Escape");
  await expect(quick(page)).toBeHidden();
  await expect(editor(page)).toBeFocused();

  await (await addBelow(page)).click();
  await page.keyboard.type("divider");
  await page.keyboard.press("Enter");
  await expect(quick(page)).toBeHidden();
  await expect(editor(page).locator("> *").nth(0)).toHaveText("Intro");
  await expect(editor(page).locator("> *").nth(1)).toHaveJSProperty("tagName", "HR");
});

test("in a column, the + adds inside the column; on a column, it adds a column", async ({ page }) => {
  await page.keyboard.type("/columns");
  await page.keyboard.press("Enter");
  await page.keyboard.type("Left");
  const column = editor(page).locator('[data-block="column"]').first();
  await (await addBelow(page)).click();
  await quick(page).getByRole("option", { name: /Quote/ }).click();
  await expect(column.locator("> blockquote")).toHaveCount(1);

  await page
    .getByRole("toolbar", { name: "Block path" })
    .getByRole("button", { name: "Select Column", exact: true })
    .click();
  await page.mouse.move(5, 5);
  await page.getByRole("button", { name: "Add a Column after this one" }).click();
  await expect(editor(page).locator('[data-block="column"]')).toHaveCount(3);
});

test("an empty container shows a + that inserts inside it", async ({ page }) => {
  await page.keyboard.type("/section");
  await page.keyboard.press("Enter");
  const section = editor(page).locator('[data-block="section"]');
  const plus = section.locator(".rubrel-appender");
  await expect(plus).toBeVisible();
  await plus.click();
  await quick(page).getByRole("option", { name: /Quote/ }).click();
  await expect(section.locator("> blockquote")).toHaveCount(1);
  await expect(section.locator("> p")).toHaveCount(0);
  await expect(plus).toHaveCount(0);
});

test("Browse all opens the inserter panel", async ({ page }) => {
  await (await addBelow(page)).click();
  await quick(page).getByRole("button", { name: "Browse all" }).click();
  await expect(quick(page)).toBeHidden();
  await expect(panel(page)).toBeVisible();
  await expect(search(page)).toBeFocused();
});

for (const theme of ["light", "dark"] as const) {
  test(`the open inserter panel and quick inserter have no serious axe violation (${theme})`, async ({
    page,
  }) => {
    if (theme === "dark") await page.evaluate(() => document.documentElement.classList.add("dark"));
    await toggle(page).click();
    await expect(search(page)).toBeFocused();
    await expectNoAxeViolation(page);
    await panel(page).getByRole("tab", { name: "Patterns" }).click();
    await expectNoAxeViolation(page);
    await (await addBelow(page)).click();
    await expect(quick(page)).toBeVisible();
    await expectNoAxeViolation(page);
  });
}
