import { expect, test, type Page } from "@playwright/test";

// Spec: ADR-0037 (single block editor: writing flow, Markdown shortcuts and paste, stable ids).
const editor = (page: Page) => page.getByRole("textbox", { name: "Content" });

test.beforeEach(async ({ page }) => {
  await page.goto("/?demo=empty");
  await editor(page).click();
});

test("Markdown shortcuts turn typed prefixes into blocks", async ({ page }) => {
  await page.keyboard.type("## A heading");
  await page.keyboard.press("Enter");
  await page.keyboard.type("- first item");
  await page.keyboard.press("Enter");
  await page.keyboard.type("second item");
  const box = editor(page);
  await expect(box.locator("h2")).toHaveText("A heading");
  await expect(box.locator("ul > li")).toHaveCount(2);
});

test("pasted Markdown becomes blocks", async ({ page }) => {
  await page.evaluate(() => {
    const data = new DataTransfer();
    data.setData("text/plain", "# Pasted\n\n> A quote\n\nSome **bold** words.");
    document
      .querySelector('[role="textbox"]')
      ?.dispatchEvent(new ClipboardEvent("paste", { clipboardData: data, bubbles: true, cancelable: true }));
  });
  const box = editor(page);
  await expect(box.locator("h1")).toHaveText("Pasted");
  await expect(box.locator("blockquote")).toContainText("A quote");
  await expect(box.locator("strong")).toHaveText("bold");
});

test("every block carries a unique id that survives editing", async ({ page }) => {
  await page.keyboard.type("First");
  await page.keyboard.press("Enter");
  await page.keyboard.type("Second");
  const ids = await editor(page)
    .locator("p")
    .evaluateAll((nodes) => nodes.map((n) => n.getAttribute("data-id")));
  expect(ids).toHaveLength(2);
  expect(new Set(ids).size).toBe(2);
  expect(ids.every(Boolean)).toBe(true);

  await page.keyboard.type(" paragraph");
  const after = await editor(page)
    .locator("p")
    .evaluateAll((nodes) => nodes.map((n) => n.getAttribute("data-id")));
  expect(after).toEqual(ids);
});

test("a pasted copy gets a new id and the original keeps its own", async ({ page, context }) => {
  await context.grantPermissions(["clipboard-read", "clipboard-write"]);
  await page.keyboard.type("Original");
  const original = editor(page).locator("p").first();
  const id = await original.getAttribute("data-id");
  await page.keyboard.press("ControlOrMeta+a");
  await page.keyboard.press("ControlOrMeta+c");
  await page.keyboard.press("ArrowRight");
  await page.keyboard.press("Enter");
  await page.keyboard.press("ControlOrMeta+v");

  const ids = await editor(page)
    .locator("p")
    .evaluateAll((nodes) => nodes.map((n) => n.getAttribute("data-id")));
  expect(ids[0]).toBe(id);
  expect(new Set(ids).size).toBe(ids.length);
  await expect(editor(page).locator("p", { hasText: "Original" })).toHaveCount(2);
});
