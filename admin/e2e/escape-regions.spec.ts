import { expect, test, type Page } from "@playwright/test";
import { noSeriousViolation } from "./axe";

// Spec: ADR-0037, K4 of docs/specs/Editor-Gutenberg-parity.md (G20, G21, E6, E16, C8): Escape
// selects the block, Escape again clears the selection, the arrows move between blocks, and
// Control+backquote walks the labelled regions.
const editor = (page: Page) => page.getByRole("textbox", { name: "Content" });
const status = (page: Page) => page.locator(".rubrel-status");

test.beforeEach(async ({ page }) => {
  await page.goto("/?demo=empty");
  await editor(page).click();
  await page.keyboard.type("One");
  await page.keyboard.press("Enter");
  await page.keyboard.type("Two");
});

test("Escape selects the block, the arrows move to the next, Enter goes back into the text", async ({
  page,
}) => {
  await page.keyboard.press("Escape");
  await expect(status(page)).toHaveText("Paragraph selected");
  await expect(editor(page).locator(".rubrel-current-block")).toHaveText("Two");
  // Typing does not replace the selected block.
  await page.keyboard.type("x");
  await expect(editor(page).locator("p")).toHaveText(["One", "Two"]);
  await page.keyboard.press("ArrowUp");
  await expect(editor(page).locator(".rubrel-current-block")).toHaveText("One");
  await page.keyboard.press("ArrowUp");
  await expect(editor(page).locator(".rubrel-current-block")).toHaveText("One");
  await page.keyboard.press("ArrowDown");
  await expect(editor(page).locator(".rubrel-current-block")).toHaveText("Two");
  await page.keyboard.press("Enter");
  await page.keyboard.type("!");
  await expect(editor(page).locator("p")).toHaveText(["One", "!Two"]);
});

test("a second Escape clears the selection: no block is current", async ({ page }) => {
  await page.keyboard.press("Escape");
  await page.keyboard.press("Escape");
  await expect(editor(page).locator(".rubrel-current-block")).toHaveCount(0);
  await expect(page.locator(".rubrel-inspector")).toContainText("Select a block to edit its settings.");
  await expect(page.getByRole("toolbar", { name: "Block path" }).getByRole("button").first()).toHaveAttribute(
    "aria-current",
    "true",
  );
});

test("Escape still closes the slash menu first, and a range of blocks collapses first", async ({ page }) => {
  await page.keyboard.press("Enter");
  await page.keyboard.type("/");
  await expect(page.getByRole("listbox", { name: "Insert a block" })).toBeVisible();
  await page.keyboard.press("Escape");
  await expect(page.getByRole("listbox", { name: "Insert a block" })).toHaveCount(0);
  await expect(editor(page).locator(".rubrel-current-block")).toHaveCount(1);
  await page.keyboard.press("Shift+ArrowUp");
  await expect(page.getByRole("toolbar", { name: /Tools for \d+ blocks/ })).toBeVisible();
  await page.keyboard.press("Escape");
  await expect(page.getByRole("toolbar", { name: /Tools for \d+ blocks/ })).toHaveCount(0);
});

test("Control+backquote walks the regions forward and Shift goes back", async ({ page }) => {
  const focused = () =>
    page.evaluate(() => {
      const region = document.activeElement?.closest("[data-region]");
      return region?.className.split(" ")[0] ?? "none";
    });
  // The sidebar loads on its own: the walk starts once it is there.
  await expect(page.locator(".rubrel-inspector")).toBeVisible();
  await page.keyboard.press("Control+Backquote");
  // After the page: the settings sidebar (or the block path when it is closed).
  expect(await focused()).toBe("rubrel-inspector");
  await page.keyboard.press("Control+Backquote");
  expect(await focused()).toBe("rubrel-block-path");
  await page.keyboard.press("Control+Backquote");
  expect(await focused()).toBe("rubrel-top-bar");
  await page.keyboard.press("Control+Backquote");
  await expect(editor(page)).toBeFocused();
  await page.keyboard.press("Control+Shift+Backquote");
  expect(await focused()).toBe("rubrel-top-bar");
  await page.keyboard.press("Control+Alt+n");
  await expect(editor(page)).toBeFocused();
  await page.keyboard.press("Control+Alt+p");
  expect(await focused()).toBe("rubrel-top-bar");
});

test("the regions and the new keys are listed in the help, at 390 px too, without a violation", async ({
  page,
}) => {
  await page.setViewportSize({ width: 390, height: 800 });
  await page.keyboard.press("Shift+Alt+h");
  const help = page.getByRole("dialog", { name: "Keyboard shortcuts" });
  await expect(help).toContainText("Move between regions");
  await expect(help).toContainText("Select or clear the block");
  await noSeriousViolation(page);
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(390);
});
