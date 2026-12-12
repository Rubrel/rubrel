import AxeBuilder from "@axe-core/playwright";
import { expect, test, type Page } from "@playwright/test";

// Spec: ADR-0037, parity review C4: the settings sidebar can be closed, and on small screens it and
// the side panels open over the canvas instead of squeezing the page.
const editor = (page: Page) => page.getByRole("textbox", { name: "Content" });
const settings = (page: Page) =>
  page.getByRole("toolbar", { name: "Editor tools" }).getByRole("button", { name: "Settings", exact: true });
const inspector = (page: Page) => page.locator(".rubrel-inspector");
const pageWidth = async (page: Page) => (await page.locator(".rubrel-page").boundingBox())?.width ?? 0;

test("the settings toggle closes the inspector and gives the canvas its width", async ({ page }) => {
  await page.setViewportSize({ width: 1440, height: 900 });
  await page.goto("/?demo=empty");
  await editor(page).click();
  await expect(settings(page)).toHaveAttribute("aria-pressed", "true");
  await expect(settings(page)).toHaveAttribute("aria-controls", /.+/);
  const width = await pageWidth(page);
  const canvas = (await page.locator(".rubrel-canvas").boundingBox())?.width ?? 0;

  await settings(page).click();
  await expect(settings(page)).toHaveAttribute("aria-pressed", "false");
  await expect(inspector(page)).toHaveCount(0);
  expect((await page.locator(".rubrel-canvas").boundingBox())?.width).toBeGreaterThan(canvas);
  expect(await pageWidth(page)).toBe(width);
  // The selection is kept: typing still goes to the text.
  await page.keyboard.type("Still here");
  await expect(editor(page)).toContainText("Still here");

  await settings(page).click();
  await expect(page.getByRole("complementary", { name: "Paragraph settings" })).toBeVisible();
});

test("on a small screen the inspector starts closed and panels open over the page", async ({ page }) => {
  await page.setViewportSize({ width: 390, height: 844 });
  await page.goto("/");
  await expect(settings(page)).toHaveAttribute("aria-pressed", "false");
  await expect(inspector(page)).toHaveCount(0);
  const width = await pageWidth(page);
  expect(width).toBeGreaterThan(300);

  await settings(page).click();
  await expect(inspector(page)).toBeVisible();
  expect(await pageWidth(page)).toBe(width);
  const results = await new AxeBuilder({ page })
    .withTags(["wcag2a", "wcag2aa", "wcag21aa", "wcag22aa"])
    .analyze();
  const blocking = results.violations.filter((v) => v.impact === "serious" || v.impact === "critical");
  expect(blocking, JSON.stringify(blocking, null, 2)).toEqual([]);
  await settings(page).click();

  await page.getByRole("button", { name: "Block inserter", exact: true }).click();
  await expect(page.locator(".rubrel-side-panel")).toBeVisible();
  expect(await pageWidth(page)).toBe(width);
});

// The page keeps its width when the inserter or the document overview opens, at every width.
for (const width of [1024, 1280, 1440]) {
  test(`at ${width} px the side panels never resize the page`, async ({ page }) => {
    await page.setViewportSize({ width, height: 768 });
    await page.goto("/?demo=empty");
    const before = await pageWidth(page);
    for (const panel of ["Block inserter", "Document overview"]) {
      await page.getByRole("toolbar", { name: "Editor tools" }).getByRole("button", { name: panel }).click();
      await expect(page.locator(".rubrel-side-panel")).toBeVisible();
      expect(await pageWidth(page)).toBe(before);
    }
    await settings(page).click();
    expect(await pageWidth(page)).toBe(before);
  });
}

test("the inspector opens as editors last left it, except on small screens", async ({ page }) => {
  await page.setViewportSize({ width: 1440, height: 900 });
  await page.goto("/?demo=empty");
  await settings(page).click();
  await expect(settings(page)).toHaveAttribute("aria-pressed", "false");
  await page.reload();
  await expect(settings(page)).toHaveAttribute("aria-pressed", "false");
  await expect(inspector(page)).toHaveCount(0);
  await settings(page).click();
  await page.reload();
  await expect(settings(page)).toHaveAttribute("aria-pressed", "true");
  // Small screens start closed whatever was stored.
  await page.setViewportSize({ width: 390, height: 844 });
  await page.reload();
  await expect(settings(page)).toHaveAttribute("aria-pressed", "false");
});

test("the inspector falls back to its default when storage is refused", async ({ page }) => {
  await page.addInitScript(() => {
    const refuse = () => {
      throw new DOMException("refused", "SecurityError");
    };
    Object.defineProperty(window, "localStorage", { get: refuse });
  });
  await page.setViewportSize({ width: 1440, height: 900 });
  await page.goto("/?demo=empty");
  await expect(settings(page)).toHaveAttribute("aria-pressed", "true");
  await settings(page).click();
  await expect(settings(page)).toHaveAttribute("aria-pressed", "false");
});
