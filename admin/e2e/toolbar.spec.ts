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
  await page.goto("/");
  await editor(page).click();
  await page.keyboard.type("First");
  await page.keyboard.press("Enter");
  await page.keyboard.type("Second");
});

test("the rail sits next to the selected block and stays put on the way to it", async ({ page }) => {
  const first = editor(page).locator("p", { hasText: "First" });
  await first.click();
  await expect(rail(page)).toHaveAccessibleName("Paragraph block tools");
  const down = page.getByRole("button", { name: "Move block down" });
  // The rail has moved to the first block (in this short page, its old place is only pixels away).
  await expect(page.getByRole("button", { name: "Move block up" })).toBeDisabled();
  const text = await boxOf(first);
  await expect(async () => {
    expect(Math.abs((await boxOf(rail(page))).y - text.y)).toBeLessThan(16);
  }).toPass();
  const before = await boxOf(down);
  expect(before.x + before.width).toBeLessThanOrEqual(text.x);

  // A slow, realistic path from the text to the button: the rail must not move or vanish.
  await page.mouse.move(text.x + text.width / 2, text.y + 4);
  await page.mouse.move(before.x + before.width / 2, before.y + before.height / 2, { steps: 30 });
  expect(await boxOf(down)).toEqual(before);
  await page.mouse.down();
  await page.mouse.up();
  await expect(editor(page).locator("p")).toHaveText(["Second", "First"]);
  await expect(page.getByRole("button", { name: "Move block down" })).toBeDisabled();
});

test("the rail follows a block deep in a long page", async ({ page }) => {
  await page.goto("/?demo=large");
  const target = editor(page).locator("p", { hasText: "Left column 15" });
  // The editor redraws its blocks while it starts (ids are assigned): retry if the element goes.
  await expect(() => target.scrollIntoViewIfNeeded()).toPass();
  await target.click();
  await expect(rail(page)).toBeInViewport();
  await expect(async () => {
    expect(Math.abs((await boxOf(rail(page))).y - (await boxOf(target)).y)).toBeLessThan(16);
  }).toPass();
  await expect(path(page)).toBeInViewport();
  await expect(path(page)).toHaveText(/Section›Columns›Column›Paragraph/);
});

test("a column is selected by clicking its frame, the path or the parent button", async ({ page }) => {
  await insertColumns(page);
  await expect(settings(page, "Paragraph")).toContainText("no settings");

  const column = editor(page).locator('[data-block="column"]').first();
  const frame = await boxOf(column);
  await page.mouse.click(frame.x + 4, frame.y + frame.height - 4);
  await expect(rail(page)).toHaveAccessibleName("Column block tools");
  await expect(settings(page, "Column").getByLabel("Width")).toBeVisible();

  await path(page).getByRole("button", { name: "Select Columns" }).click();
  await expect(rail(page)).toHaveAccessibleName("Columns block tools");
  await settings(page, "Columns").getByLabel("Gap").selectOption("large");
  await expect(editor(page).locator('[data-block="columns"]')).toHaveAttribute("data-gap", "large");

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
  const layout = settings(page, "Columns").getByRole("button", { name: "25 / 50 / 25" });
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

test("Alt+F10 moves focus to the rail, arrows move in it, Escape returns to the text", async ({ page }) => {
  await page.keyboard.press("Alt+F10");
  await expect(page.getByRole("button", { name: "Drag to move block" })).toBeFocused();
  await page.keyboard.press("ArrowDown");
  await expect(page.getByRole("button", { name: "Move block up" })).toBeFocused();
  await page.keyboard.press("Enter");
  await expect(editor(page).locator("p")).toHaveText(["Second", "First"]);
  await page.keyboard.press("Escape");
  await expect(editor(page)).toBeFocused();
});
