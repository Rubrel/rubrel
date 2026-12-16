import { expect, test, type Locator, type Page } from "@playwright/test";

// Spec: ADR-0037 (layout blocks: writing inside a column inside a section; moving blocks).
const editor = (page: Page) => page.getByRole("textbox", { name: "Content" });
const boxOf = async (locator: Locator) => {
  const box = await locator.boundingBox();
  if (!box) throw new Error("element is not visible");
  return box;
};
const insert = async (page: Page, name: string) => {
  await page.keyboard.type(`/${name}`);
  await page.keyboard.press("Enter");
};

test.beforeEach(async ({ page }) => {
  await page.goto("/?demo=empty");
  await editor(page).click();
});

test("typing, Markdown shortcuts, / and Enter work inside a column inside a section", async ({ page }) => {
  await insert(page, "section");
  await insert(page, "columns");
  await page.keyboard.type("## Column title");
  await page.keyboard.press("Enter");
  await page.keyboard.type("- one");
  await page.keyboard.press("Enter");
  await page.keyboard.type("two");
  await page.keyboard.press("Enter");
  await page.keyboard.press("Enter");
  await insert(page, "hero");

  const column = editor(page)
    .locator('[data-block="section"] [data-block="columns"] [data-block="column"]')
    .first();
  // Text headings carry an id; the hero's own h2 is part of its rendering.
  await expect(column.locator("h2[data-id]")).toHaveText("Column title");
  await expect(column.locator("li")).toHaveCount(2);
  await expect(column.locator('[data-block="hero"]')).toHaveCount(1);
  await expect(page.getByRole("complementary", { name: "Hero settings" })).toBeVisible();
});

test("Alt+Shift+Arrow moves a block among its siblings", async ({ page }) => {
  await page.keyboard.type("First");
  await page.keyboard.press("Enter");
  await page.keyboard.type("Second");
  await page.keyboard.press("Alt+Shift+ArrowUp");
  await expect(editor(page).locator("p")).toHaveText(["Second", "First"]);
  await page.keyboard.type("!");
  await expect(editor(page).locator("p").first()).toHaveText("Second!");
});

test("a paragraph can be dragged into a column and back out with the toolbar grip", async ({ page }) => {
  await page.keyboard.type("Loose paragraph");
  await page.keyboard.press("Enter");
  await insert(page, "columns");
  const loose = () => editor(page).locator("p", { hasText: "Loose paragraph" });
  const column = editor(page).locator('[data-block="column"]').nth(1);
  const id = await loose().getAttribute("data-id");

  const drag = async (target: { x: number; y: number }) => {
    await loose().click();
    const gripButton = page.getByRole("button", { name: "Drag to move block" });
    // The block toolbar moves above the clicked block on the next frame.
    const text = await boxOf(loose());
    await expect(async () => {
      const bar = await boxOf(page.getByRole("toolbar", { name: /block tools$/ }));
      const gap = text.y - (bar.y + bar.height);
      expect(gap).toBeGreaterThanOrEqual(0);
      expect(gap).toBeLessThan(16);
    }).toPass();
    // Read the grip once the toolbar has stopped moving (it is placed in an animation frame).
    let grip = await boxOf(gripButton);
    await expect(async () => {
      const before = grip;
      await page.evaluate(() => new Promise(requestAnimationFrame));
      grip = await boxOf(gripButton);
      expect(grip).toEqual(before);
    }).toPass();
    // Travel like a hand would: the toolbar follows the selection, so it stays put.
    await page.mouse.move(grip.x + grip.width / 2, grip.y + grip.height / 2, {
      steps: 20,
    });
    await page.mouse.down();
    await page.mouse.move(target.x, target.y, { steps: 20 });
    await page.mouse.up();
  };

  const columnBox = await boxOf(column);
  await drag({
    x: columnBox.x + columnBox.width / 2,
    y: columnBox.y + columnBox.height - 6,
  });
  await expect(column.locator("p", { hasText: "Loose paragraph" })).toHaveCount(1);

  const columns = await boxOf(editor(page).locator('[data-block="columns"]'));
  await drag({
    x: columns.x + columns.width / 2,
    y: columns.y + columns.height + 4,
  });
  await expect(
    editor(page).locator('[data-block="column"] p', {
      hasText: "Loose paragraph",
    }),
  ).toHaveCount(0);
  await expect(loose()).toHaveCount(1);
  // The block keeps its id through both moves (AI provenance is attached to it).
  await expect(loose()).toHaveAttribute("data-id", id ?? "missing");
});

test("a selection can span blocks across columns", async ({ page }) => {
  await insert(page, "columns");
  await page.keyboard.type("Left text");
  const columns = editor(page).locator('[data-block="column"]');
  await columns.nth(1).locator("p").click();
  await page.keyboard.type("Right text");

  await columns
    .nth(0)
    .locator("p")
    .click({ position: { x: 2, y: 5 } });
  await columns
    .nth(1)
    .locator("p")
    .click({ modifiers: ["Shift"], position: { x: 60, y: 5 } });
  const selected = await page.evaluate(() => window.getSelection()?.toString() ?? "");
  expect(selected).toContain("Left text");
  expect(selected).toContain("Right");
});
