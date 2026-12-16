import { expect, test, type Page } from "@playwright/test";
import { noSeriousViolation } from "./axe";

// Spec: ADR-0037, K8 of docs/specs/Editor-Gutenberg-parity.md (G42, G44, E14): most used blocks first
// in the inserter, blocks and patterns dragged onto the page, a 350 px panel.
const editor = (page: Page) => page.getByRole("textbox", { name: "Content" });
const toggle = (page: Page) =>
  page
    .getByRole("toolbar", { name: "Editor tools" })
    .getByRole("button", { name: "Block inserter", exact: true });
const panel = (page: Page) => page.getByRole("region", { name: "Block inserter" });

test.beforeEach(async ({ page }) => {
  await page.goto("/?demo=empty");
  await editor(page).click();
});

test("the blocks used most come first, once something was inserted", async ({ page }) => {
  await toggle(page).click();
  await expect(panel(page).getByRole("group", { name: "Most used" })).toHaveCount(0);
  await panel(page).getByRole("option", { name: /Quote/ }).click();
  await panel(page).getByRole("option", { name: /Quote/ }).first().click();
  await expect(panel(page).getByRole("group").first()).toHaveAccessibleName("Most used");
  await expect(panel(page).getByRole("group", { name: "Most used" }).getByRole("option")).toHaveText([
    /Quote/,
  ]);
  // Searching lists the matches only.
  await panel(page).getByRole("combobox", { name: "Search" }).fill("quo");
  await expect(panel(page).getByRole("group", { name: "Most used" })).toHaveCount(0);
});

test("a block is dragged from the inserter onto the page, between two blocks", async ({ page }) => {
  await page.keyboard.type("One");
  await page.keyboard.press("Enter");
  await page.keyboard.type("Two");
  await page.keyboard.press("Enter");
  await page.keyboard.type("Three");
  await page.keyboard.press("ArrowUp");
  await page.keyboard.press("ArrowUp");
  await toggle(page).click();
  const tile = panel(page).getByRole("option", { name: /Quote/ });
  await expect(tile).toBeVisible();
  expect((await panel(page).boundingBox())?.width).toBe(350);
  await expect(tile).toHaveAttribute("draggable", "true");
  // Dropped on the second paragraph, the block lands after it, before the third. The first is the
  // current block: its toolbar is above it, out of the way.
  await tile.dragTo(editor(page).locator("p").nth(1), { targetPosition: { x: 200, y: 8 } });
  await expect(editor(page).locator("blockquote")).toHaveCount(1);
  await expect
    .poll(() =>
      editor(page)
        .locator("> *")
        .evaluateAll((nodes) => nodes.map((node) => node.tagName)),
    )
    .toEqual(["P", "P", "BLOCKQUOTE", "P"]);
  await expect(editor(page).locator("> p")).toHaveText(["One", "Two", "Three"]);
});

test("a pattern is dragged onto the page as well; the panel fits a phone and has no violation", async ({
  page,
}) => {
  await toggle(page).click();
  await panel(page).getByRole("tab", { name: "Patterns" }).click();
  const card = panel(page).getByRole("option").first();
  await expect(card).toHaveAttribute("draggable", "true");
  const before = await editor(page).locator("> *").count();
  await card.dragTo(editor(page).locator("p").first());
  await expect.poll(() => editor(page).locator("> *").count()).toBeGreaterThan(before);
  await page.setViewportSize({ width: 390, height: 800 });
  await expect(panel(page)).toBeVisible();
  expect((await panel(page).boundingBox())?.width).toBeLessThanOrEqual(390);
  await noSeriousViolation(page);
});
