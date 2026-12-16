import { expect, test, type Locator, type Page } from "@playwright/test";

// Spec: ADR-0037 (block tools next to the selected block, container selection, column layouts;
// WCAG 2.2, 2.5.7 and keyboard access).
const editor = (page: Page) => page.getByRole("textbox", { name: "Content" });
const rail = (page: Page) => page.getByRole("toolbar", { name: /block tools$/ });
const path = (page: Page) => page.getByRole("toolbar", { name: "Block path" });
const settings = (page: Page, block: string) =>
  page.getByRole("complementary", { name: `${block} settings` });

async function boxOf(locator: Locator) {
  const box = await locator.boundingBox();
  if (!box) throw new Error("element is not visible");
  return box;
}

async function insertColumns(page: Page) {
  await page.keyboard.press("Enter");
  await page.keyboard.type("/columns");
  await page.keyboard.press("Enter");
  await page.keyboard.type("In a column");
}

test.beforeEach(async ({ page }) => {
  await page.goto("/?demo=empty");
  await editor(page).click();
  await page.keyboard.type("First");
  await page.keyboard.press("Enter");
  await page.keyboard.type("Second");
});

// The toolbar sits just above the block, like Gutenberg's, left-aligned with it.
async function expectAbove(page: Page, block: Locator) {
  await expect(async () => {
    const bar = await boxOf(rail(page));
    const text = await boxOf(block);
    const gap = text.y - (bar.y + bar.height);
    expect(gap).toBeGreaterThanOrEqual(0);
    expect(gap).toBeLessThan(16);
    expect(Math.abs(bar.x - text.x)).toBeLessThan(8);
  }).toPass();
}

test("the block toolbar sits above the selected block and stays put on the way to it", async ({ page }) => {
  const second = editor(page).locator("p", { hasText: "Second" });
  await second.click();
  await expect(rail(page)).toHaveAccessibleName("Paragraph block tools");
  await expectAbove(page, second);
  const up = page.getByRole("button", { name: "Move block up" });
  const text = await boxOf(second);
  const before = await boxOf(up);

  // A slow, realistic path from the text to the button: the toolbar must not move or vanish.
  await page.mouse.move(text.x + text.width / 2, text.y + 4);
  await page.mouse.move(before.x + before.width / 2, before.y + before.height / 2, { steps: 30 });
  expect(await boxOf(up)).toEqual(before);
  await page.mouse.down();
  await page.mouse.up();
  await expect(editor(page).locator("p")).toHaveText(["Second", "First"]);
  await expect(page.getByRole("button", { name: "Move block up" })).toBeDisabled();
});

test("the toolbar steps aside while typing and comes back when the pointer moves", async ({ page }) => {
  const second = editor(page).locator("p", { hasText: "Second" });
  // Away from the editor's centre, where the setup clicked: two quick clicks there select a word.
  await second.click({ position: { x: 2, y: 4 } });
  await page.keyboard.press("End");
  await expect(rail(page)).toBeVisible();
  await page.keyboard.type(" more");
  await expect(rail(page)).toBeHidden();
  await page.mouse.move(10, 10);
  await expect(rail(page)).toBeVisible();
  await expectAbove(page, second);
});

test("the block toolbar follows a block deep in a long page", async ({ page }) => {
  await page.goto("/?demo=large");
  const target = editor(page).locator("p", { hasText: "Left column 15" });
  // The editor redraws its blocks while it starts (ids are assigned): retry if the element goes.
  await expect(() => target.scrollIntoViewIfNeeded()).toPass();
  await target.click();
  await expect(rail(page)).toBeInViewport();
  await expectAbove(page, target);
  await expect(path(page)).toBeInViewport();
  await expect(path(page)).toHaveText(/Section›Columns›Column›Paragraph/);
});

test("on a block taller than the screen, the toolbar sticks to the top of the canvas", async ({ page }) => {
  await page.setViewportSize({ width: 1280, height: 500 });
  await page.goto("/?demo=large");
  const section = editor(page).locator('[data-block="section"]').nth(3);
  const heading = section.locator("h2[data-id]");
  await expect(() => heading.scrollIntoViewIfNeeded()).toPass();
  await heading.click();
  await path(page).getByRole("button", { name: "Select Section" }).click();
  // The path is in the footer now (K7): the wheel scrolls the canvas from over the canvas.
  const over = await boxOf(page.locator(".rubrel-canvas"));
  await page.mouse.move(over.x + over.width / 2, over.y + over.height / 2);
  await page.mouse.wheel(0, 300);
  // The canvas scrolls under the top bar: the toolbar stays at its top.
  const canvas = await boxOf(page.locator(".rubrel-canvas"));
  await expect(async () => {
    const bar = await boxOf(rail(page));
    expect(bar.y).toBeGreaterThanOrEqual(canvas.y);
    expect(bar.y).toBeLessThan(canvas.y + 16);
  }).toPass();
});

test("a column is selected by clicking its frame, the path or the parent button", async ({ page }) => {
  await insertColumns(page);
  await expect(settings(page, "Paragraph")).toContainText("Running text, the body of the page.");

  const column = editor(page).locator('[data-block="column"]').first();
  const frame = await boxOf(column);
  await page.mouse.click(frame.x + 4, frame.y + frame.height - 4);
  await expect(rail(page)).toHaveAccessibleName("Column block tools");
  await expect(settings(page, "Column").getByLabel("Width")).toBeVisible();

  await path(page).getByRole("button", { name: "Select Columns" }).click();
  await expect(rail(page)).toHaveAccessibleName("Columns block tools");
  const columns = settings(page, "Columns");
  await columns.getByRole("tab", { name: "Styles" }).click();
  await columns.getByRole("button", { name: "Dimensions options" }).click();
  await page.getByRole("menuitemcheckbox", { name: "Block gap" }).click();
  await columns.getByRole("radiogroup", { name: "Block gap" }).getByRole("radio", { name: /^XL, / }).click();
  await expect(editor(page).locator('[data-block="columns"]')).toHaveClass(/rubrel-gap-space-/);

  await editor(page).locator("p", { hasText: "In a column" }).click();
  await page.getByRole("button", { name: "Select parent block: Column" }).click();
  await expect(rail(page)).toHaveAccessibleName("Column block tools");
});

test("a selected container ignores typing and Enter goes inside it", async ({ page }) => {
  await insertColumns(page);
  await path(page).getByRole("button", { name: "Select Columns" }).click();
  await page.keyboard.type("x");
  await expect(editor(page).locator('[data-block="column"]')).toHaveCount(2);
  await expect(editor(page)).toContainText("In a column");
  await page.keyboard.press("Enter");
  await page.keyboard.type("Typed ");
  await expect(editor(page).locator('[data-block="column"]').first()).toContainText("Typed In a column");
});

test("a paste on a selected container adds to it instead of replacing it", async ({ page, context }) => {
  await context.grantPermissions(["clipboard-read", "clipboard-write"]);
  await insertColumns(page);
  await editor(page).locator("p", { hasText: "First" }).click({ clickCount: 3 });
  await page.keyboard.press("ControlOrMeta+c");
  await editor(page).locator("p", { hasText: "In a column" }).click();
  await path(page).getByRole("button", { name: "Select Column", exact: true }).click();
  await page.keyboard.press("ControlOrMeta+v");
  // The column keeps its text; the pasted words land at its end.
  await expect(editor(page).locator('[data-block="column"]').first()).toHaveText(/^In a column.*First$/);
});

test("the number of columns and their widths are chosen in the inspector, content kept", async ({ page }) => {
  await insertColumns(page);
  await path(page).getByRole("button", { name: "Select Columns" }).click();
  const columns = editor(page).locator('[data-block="column"]');

  await settings(page, "Columns").getByRole("button", { name: "3", exact: true }).click();
  await expect(columns).toHaveCount(3);
  const layout = settings(page, "Columns").getByRole("button", {
    name: "25 / 50 / 25",
  });
  await layout.click();
  await expect(layout).toHaveAttribute("aria-pressed", "true");
  const [left, middle] = [await boxOf(columns.nth(0)), await boxOf(columns.nth(1))];
  expect(middle.width / left.width).toBeGreaterThan(1.9);

  await settings(page, "Columns").getByRole("button", { name: "2", exact: true }).click();
  await expect(columns).toHaveCount(2);
  await expect(editor(page)).toContainText("In a column");
  await editor(page).focus();
  await page.keyboard.press("ControlOrMeta+z");
  await expect(columns).toHaveCount(3);
});

test("the inspector offers the parent's settings", async ({ page }) => {
  await page.keyboard.press("Enter");
  await page.keyboard.type("/section");
  await page.keyboard.press("Enter");
  await page.keyboard.type("In a section");
  await page.getByRole("button", { name: "Edit Section settings" }).click();
  await expect(settings(page, "Section")).toBeVisible();
});

test("Alt+F10 moves focus to the block toolbar, arrows move in it, Escape returns to the text", async ({
  page,
}) => {
  // Hidden while typing, the toolbar comes back with Alt+F10 and takes the focus.
  await page.keyboard.press("Alt+F10");
  await expect(page.getByRole("button", { name: "Paragraph: change block type" })).toBeFocused();
  await page.keyboard.press("ArrowRight");
  await expect(page.getByRole("button", { name: "Drag to move block" })).toBeFocused();
  await page.keyboard.press("ArrowRight");
  await expect(page.getByRole("button", { name: "Move block up" })).toBeFocused();
  await page.keyboard.press("Enter");
  await expect(editor(page).locator("p")).toHaveText(["Second", "First"]);
  await page.keyboard.press("Escape");
  await expect(editor(page)).toBeFocused();
});

// Spec: ADR-0037, parity review C7: nothing is selected before editors start editing.
test("on first load no block is current until the text takes focus", async ({ page }) => {
  await page.goto("/");
  const content = page.getByRole("textbox", { name: "Content" });
  await expect(content.locator("h1, h2").first()).toBeVisible();
  await expect(page.getByRole("complementary", { name: "Block settings" })).toContainText(
    "Select a block to edit its settings.",
  );
  await expect(content.locator(".rubrel-current-block")).toHaveCount(0);
  await expect(page.getByRole("toolbar", { name: /block tools$/ })).toBeHidden();
  await content.locator("h1, h2").first().click();
  await expect(content.locator(".rubrel-current-block")).toHaveCount(1);
  await expect(page.getByRole("toolbar", { name: /block tools$/ })).toBeVisible();
});

test("on a phone the block's tools hold in one row", async ({ page }) => {
  await page.setViewportSize({ width: 390, height: 800 });
  await page.goto("/?demo=empty");
  const content = page.getByRole("textbox", { name: "Content" });
  await content.click();
  await page.keyboard.type("/group");
  await page.keyboard.press("Enter");
  await content.locator("p").first().click();
  const bar = page.locator(".rubrel-block-toolbar");
  await expect(bar).toBeVisible();
  // The most tools a text block has: inside a container, with the button to its parent.
  expect((await bar.boundingBox())?.height).toBeLessThan(48);
  for (const tool of await bar.getByRole("button").all())
    expect((await tool.boundingBox())?.width).toBeGreaterThanOrEqual(24);
});
