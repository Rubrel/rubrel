import AxeBuilder from "@axe-core/playwright";
import { expect, test, type Page } from "@playwright/test";

// Spec: ADR-0037, K11 (design pass on the panels' shell, ADR 0030 tokens): a sticky header with a
// close button on every panel, brand tabs, collapsible sections, token-styled fields, and panels
// that never resize the canvas.
const editor = (page: Page) => page.getByRole("textbox", { name: "Content" });
const bar = (page: Page) => page.getByRole("toolbar", { name: "Editor tools" });
const toggle = (page: Page, name: string) => bar(page).getByRole("button", { name, exact: true });
const inspector = (page: Page) => page.locator(".rubrel-inspector");

async function noAxeViolation(page: Page, selector: string) {
  const results = await new AxeBuilder({ page })
    .include(selector)
    .withTags(["wcag2a", "wcag2aa", "wcag21a", "wcag21aa", "wcag22aa"])
    .analyze();
  const blocking = results.violations.filter((v) => v.impact === "serious" || v.impact === "critical");
  expect(blocking, JSON.stringify(blocking, null, 2)).toEqual([]);
}

test.beforeEach(async ({ page }) => {
  await page.goto("/");
  await expect(editor(page)).toBeVisible();
  await editor(page).locator("p").first().click();
});

test("every panel has a header with its title and a close button that gives the focus back", async ({
  page,
}) => {
  for (const [name, close] of [
    ["Block inserter", "Close block inserter"],
    ["Document overview", "Close document overview"],
  ] as const) {
    await toggle(page, name).click();
    const panel = page.getByRole("region", { name });
    await expect(panel.getByRole("heading", { level: 2, name })).toBeVisible();
    await panel.getByRole("button", { name: close }).click();
    await expect(panel).toBeHidden();
    await expect(toggle(page, name)).toHaveAttribute("aria-pressed", "false");
    await expect(editor(page)).toBeFocused();
  }
  await expect(inspector(page).getByRole("heading", { level: 2, name: "Paragraph settings" })).toBeVisible();
  await inspector(page).getByRole("button", { name: "Close settings" }).click();
  await expect(inspector(page)).toBeHidden();
  await expect(toggle(page, "Settings")).toHaveAttribute("aria-pressed", "false");
  await expect(editor(page)).toBeFocused();
});

test("the panel header stays at the top while the panel scrolls", async ({ page }) => {
  await page.setViewportSize({ width: 1440, height: 320 });
  await toggle(page, "Document overview").click();
  const panel = page.getByRole("region", { name: "Document overview" });
  await panel.getByRole("tab", { name: "Outline" }).click();
  const header = panel.locator(".rubrel-panel-header");
  const before = await header.boundingBox();
  await expect(async () => {
    await panel.evaluate((element) => element.scrollTo(0, 200));
    expect(await panel.evaluate((element) => element.scrollTop)).toBeGreaterThan(0);
  }).toPass();
  expect(await header.boundingBox()).toEqual(before);
});

test("tabs mark the selected one in cinnabar, and sections fold with a turning chevron", async ({ page }) => {
  await toggle(page, "Document overview").click();
  const panel = page.getByRole("region", { name: "Document overview" });
  const primary = await page.evaluate(() =>
    getComputedStyle(document.documentElement).getPropertyValue("--primary").trim(),
  );
  const rgb = await page.evaluate((color) => {
    const probe = document.createElement("i");
    probe.style.color = color;
    document.body.append(probe);
    const value = getComputedStyle(probe).color;
    probe.remove();
    return value;
  }, primary);
  await expect(panel.getByRole("tab", { name: "List view" })).toHaveCSS("border-bottom-color", rgb);
  await expect(panel.getByRole("tab", { name: "Outline" })).toHaveCSS(
    "border-bottom-color",
    "rgba(0, 0, 0, 0)",
  );

  await panel.getByRole("tab", { name: "Outline" }).click();
  const headings = panel.locator("details", { hasText: "Headings" });
  await expect(headings).toHaveAttribute("open", "");
  await headings.locator("summary").click();
  await expect(headings).not.toHaveAttribute("open", "");
  await expect(headings.getByRole("list")).toBeHidden();
  await headings.locator("summary").focus();
  await page.keyboard.press("Enter");
  await expect(headings).toHaveAttribute("open", "");
});

test("fields use the control height, the tokens and a visible focus ring", async ({ page }) => {
  await editor(page)
    .locator('[data-block="column"]')
    .first()
    .click({ position: { x: 4, y: 40 } });
  const width = inspector(page).getByLabel("Width");
  await expect(width).toHaveCSS("height", "36px");
  const chosen = width.getByRole("radio", { checked: true });
  await chosen.focus();
  await page.keyboard.press("Shift+Tab");
  await page.keyboard.press("Tab");
  await expect(chosen).toBeFocused();
  await expect(chosen).toHaveCSS("outline-width", "2px");
  await toggle(page, "Block inserter").click();
  const search = page.getByRole("combobox", { name: "Search" });
  await expect(search).toHaveAttribute("placeholder", "Search");
  await expect(search).toHaveCSS("height", "36px");
});

for (const width of [1440, 1024, 390]) {
  test(`opening a panel never resizes the page at ${width} px`, async ({ page }) => {
    await page.setViewportSize({ width, height: 800 });
    const pageWidth = () => page.locator(".rubrel-page").evaluate((element) => element.clientWidth);
    const start = await pageWidth();
    for (const name of ["Block inserter", "Document overview"]) {
      await toggle(page, name).click();
      expect(await pageWidth()).toBe(start);
    }
    await toggle(page, "Settings").click();
    expect(await pageWidth()).toBe(start);
  });
}

for (const theme of ["light", "dark"] as const) {
  test(`the panels pass axe (${theme}), and motion stops when reduced`, async ({ page }) => {
    await page.emulateMedia({ reducedMotion: "reduce" });
    if (theme === "dark") await page.evaluate(() => document.documentElement.classList.add("dark"));
    await noAxeViolation(page, ".rubrel-inspector");
    await toggle(page, "Block inserter").click();
    await noAxeViolation(page, ".rubrel-side-panel");
    await toggle(page, "Document overview").click();
    await page.getByRole("tab", { name: "Outline" }).click();
    await noAxeViolation(page, ".rubrel-side-panel");
    const chevron = await page
      .locator(".rubrel-section > summary")
      .first()
      .evaluate((summary) => getComputedStyle(summary, "::after").transitionDuration);
    expect(chevron).toBe("0s");
  });
}
