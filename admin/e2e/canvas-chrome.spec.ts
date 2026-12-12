import AxeBuilder from "@axe-core/playwright";
import { expect, test, type Locator, type Page } from "@playwright/test";

// Spec: ADR-0037 (Gutenberg parity, K7 without the frames): the block path in a footer under the
// canvas with a Document item, the "+" in the gap between blocks, drag feedback, and a page
// without a card or a ring. The container frames and their labels stay as they are.
const editor = (page: Page) => page.getByRole("textbox", { name: "Content" });
const path = (page: Page) => page.getByRole("toolbar", { name: "Block path" });
const rail = (page: Page) => page.getByRole("toolbar", { name: /block tools$/ });
const plus = (page: Page) => page.locator(".rubrel-add-below");

async function boxOf(locator: Locator) {
  const box = await locator.boundingBox();
  if (!box) throw new Error("not laid out");
  return box;
}

test.beforeEach(async ({ page }) => {
  await page.goto("/");
  await expect(editor(page)).toBeVisible();
});

test("the block path sits in a footer under the canvas and starts with Document", async ({ page }) => {
  const canvas = await boxOf(page.locator(".rubrel-canvas"));
  const footer = await boxOf(path(page));
  expect(footer.y).toBeGreaterThanOrEqual(canvas.y + canvas.height - 1);
  // Nothing current yet: Document is the whole path.
  await expect(path(page).getByRole("button")).toHaveText(["Document"]);
  await expect(path(page).getByRole("button", { name: "Document" })).toHaveAttribute("aria-current", "true");

  await editor(page).locator('[data-block="column"] p').first().click();
  await expect(path(page).getByRole("button")).toHaveText(["Document", "Columns", "Column", "Paragraph"]);
  await expect(path(page).getByRole("button", { name: "Select Paragraph" })).toHaveAttribute(
    "aria-current",
    "true",
  );
  await path(page).getByRole("button", { name: "Select Columns" }).click();
  await expect(rail(page)).toHaveAccessibleName("Columns block tools");
});

test("Document clears the selection until a block is chosen again", async ({ page }) => {
  const first = editor(page).locator("p").first();
  await first.click();
  await expect(rail(page)).toBeVisible();
  await expect(editor(page).locator(".rubrel-current-block")).toHaveCount(1);

  await path(page).getByRole("button", { name: "Document" }).click();
  await expect(path(page).getByRole("button")).toHaveText(["Document"]);
  await expect(rail(page)).toBeHidden();
  await expect(plus(page)).toBeHidden();
  await expect(editor(page).locator(".rubrel-current-block")).toHaveCount(0);
  await expect(page.locator(".rubrel-inspector")).toContainText("Select a block to edit its settings.");

  // A click in the text makes its block current again.
  await first.click();
  await expect(rail(page)).toBeVisible();
  await expect(path(page).getByRole("button", { name: "Select Paragraph" })).toBeVisible();

  // So does a block chosen in the list view.
  await path(page).getByRole("button", { name: "Document" }).click();
  await page.getByRole("button", { name: "Document overview", exact: true }).click();
  await page.getByRole("treeitem", { name: /^Hero/ }).click();
  await expect(rail(page)).toHaveAccessibleName("Hero block tools");
});

test("the + sits in the gap under the current block and does not cover its text or the next block's", async ({
  page,
}) => {
  const blocks = [
    editor(page).locator("p").first(),
    editor(page).locator("h2", { hasText: "Blocks you already know" }),
  ];
  for (const block of blocks) {
    await block.click();
    await expect(plus(page)).toBeVisible();
    const next = block.locator("xpath=following-sibling::*[1]");
    const current = await boxOf(block);
    const following = await boxOf(next);
    // Centred in the gap between the two blocks (placed in an animation frame).
    const gap = (current.y + current.height + following.y) / 2;
    await expect(async () => {
      const box = await boxOf(plus(page).locator("span"));
      expect(Math.abs(box.y + box.height / 2 - gap)).toBeLessThanOrEqual(1);
    }).toPass();
    const disc = await boxOf(plus(page).locator("span"));
    // The glyphs of both blocks stay clear (their line boxes may share the leading).
    const glyphs = async (locator: Locator) =>
      locator.evaluate((element) => {
        // The rectangles of the text itself: a rendered theme block has padding of its own.
        const walker = document.createTreeWalker(element, NodeFilter.SHOW_TEXT);
        const rects: { top: number; bottom: number; left: number; right: number }[] = [];
        for (let text = walker.nextNode(); text; text = walker.nextNode()) {
          const range = document.createRange();
          range.selectNodeContents(text);
          rects.push(
            ...[...range.getClientRects()].map((r) => ({
              top: r.top,
              bottom: r.bottom,
              left: r.left,
              right: r.right,
            })),
          );
        }
        return rects;
      });
    for (const rect of [...(await glyphs(block)), ...(await glyphs(next))]) {
      const overlapsX = rect.left < disc.x + disc.width && rect.right > disc.x;
      const overlapsY = rect.top < disc.y + disc.height - 2 && rect.bottom > disc.y + 2;
      expect(overlapsX && overlapsY, JSON.stringify({ rect, disc })).toBe(false);
    }
  }
});

test("a dragged block dims in place and a chip with its name follows the pointer", async ({ page }) => {
  await page.addInitScript(() => {
    const original = DataTransfer.prototype.setDragImage;
    DataTransfer.prototype.setDragImage = function (image, x, y) {
      (window as unknown as { dragImage: string }).dragImage = `${image.className}:${image.textContent}`;
      original.call(this, image, x, y);
    };
  });
  await page.goto("/?demo=empty");
  await editor(page).click();
  await page.keyboard.type("First");
  await page.keyboard.press("Enter");
  await page.keyboard.type("Second");
  const first = editor(page).locator("p").first();
  await first.click();
  const grip = await boxOf(page.getByRole("button", { name: "Drag to move block" }));
  await page.mouse.move(grip.x + grip.width / 2, grip.y + grip.height / 2, { steps: 5 });
  await page.mouse.down();
  const target = await boxOf(editor(page).locator("p").nth(1));
  await page.mouse.move(target.x + target.width - 4, target.y + target.height / 2, { steps: 10 });
  expect(await page.evaluate(() => (window as unknown as { dragImage: string }).dragImage)).toBe(
    "rubrel-drag-chip:Paragraph",
  );
  await expect(page.locator(".rubrel-drag-chip")).toHaveCount(0);
  await expect(first).toHaveClass(/rubrel-drag-source/);
  await expect(first).toHaveCSS("opacity", "0.4");
  await page.mouse.up();
  await expect(editor(page).locator("p")).toHaveText(["Second", "First"]);
  await expect(editor(page).locator(".rubrel-drag-source")).toHaveCount(0);
});

test("the page has no card or ring; container frames keep their dashed rule and label", async ({ page }) => {
  await editor(page).locator("p").first().click();
  const frame = page.locator(".rubrel-editor-frame");
  await expect(frame).toHaveCSS("border-top-width", "0px");
  await expect(frame).toHaveCSS("outline-style", "none");
  const canvas = await page.locator(".rubrel-canvas").evaluate((el) => getComputedStyle(el).backgroundColor);
  const sheet = await editor(page).evaluate((el) => getComputedStyle(el).backgroundColor);
  expect(sheet).toBe(canvas);
  // A theme block is rendered by the theme: no frame (theme-blocks.spec.ts), but its label stays.
  const hero = editor(page).locator('[data-block="hero"]');
  await expect(hero).toHaveCSS("border-top-style", "none");
  await expect(hero).toHaveAttribute("data-label", "Hero");
  await expect(editor(page).locator('[data-block="group"]').first()).toHaveCSS("border-top-style", "dashed");
});

for (const theme of ["light", "dark"] as const) {
  test(`the footer passes axe (${theme})`, async ({ page }) => {
    if (theme === "dark") await page.evaluate(() => document.documentElement.classList.add("dark"));
    await editor(page).locator('[data-block="column"] p').first().click();
    await path(page).getByRole("button", { name: "Document" }).focus();
    const results = await new AxeBuilder({ page })
      .include(".rubrel-block-path")
      .withTags(["wcag2a", "wcag2aa", "wcag21a", "wcag21aa", "wcag22aa"])
      .analyze();
    const blocking = results.violations.filter((v) => v.impact === "serious" || v.impact === "critical");
    expect(blocking, JSON.stringify(blocking, null, 2)).toEqual([]);
  });
}
