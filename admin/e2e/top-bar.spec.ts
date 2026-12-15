import AxeBuilder from "@axe-core/playwright";
import { expect, test, type Page } from "@playwright/test";

// Spec: ADR-0037 (Gutenberg parity, K2: the top bar laid out as Gutenberg's header, with Lucide
// icons, tooltips that show the chord, and an options menu).
const bar = (page: Page) => page.getByRole("toolbar", { name: "Editor tools" });
const editor = (page: Page) => page.getByRole("textbox", { name: "Content" });
const button = (page: Page, name: string) => bar(page).getByRole("button", { name, exact: true });
const tipOf = (page: Page, name: string) => button(page, name).locator("xpath=..").locator(".rubrel-tip");

async function noAxeViolation(page: Page) {
  const results = await new AxeBuilder({ page })
    .include(".rubrel-top-bar")
    .withTags(["wcag2a", "wcag2aa", "wcag21a", "wcag21aa", "wcag22aa"])
    .analyze();
  const blocking = results.violations.filter((v) => v.impact === "serious" || v.impact === "critical");
  expect(blocking, JSON.stringify(blocking, null, 2)).toEqual([]);
}

test.beforeEach(async ({ page }) => {
  await page.goto("/");
  await expect(editor(page)).toBeVisible();
});

test("the bar has the tools on the left, the title in the middle and settings and options on the right", async ({
  page,
}) => {
  const names = await bar(page)
    .getByRole("button")
    .evaluateAll((buttons) => buttons.map((b) => b.getAttribute("aria-label")));
  expect(names).toEqual([
    "Block inserter",
    "Undo",
    "Redo",
    "Document overview",
    "Device preview",
    "Settings",
    "Editor options",
  ]);
  const title = bar(page).getByRole("heading", { name: "Editor tour" });
  await expect(title).toBeVisible();
  // Centred on the bar.
  const barBox = await bar(page).boundingBox();
  const titleBox = await title.boundingBox();
  if (!barBox || !titleBox) throw new Error("no layout");
  expect(Math.abs(titleBox.x + titleBox.width / 2 - (barBox.x + barBox.width / 2))).toBeLessThan(2);
  expect(barBox.height).toBe(56); // --topbar-height, its bottom rule included.
  // One control size and one icon size.
  const sizes = await bar(page)
    .getByRole("button")
    .evaluateAll((buttons) =>
      buttons.map((b) => {
        const icon = b.querySelector("svg")?.getBoundingClientRect();
        return `${b.clientWidth}x${b.clientHeight} ${icon?.width}x${icon?.height}`;
      }),
    );
  expect(new Set(sizes)).toEqual(new Set(["36x36 20x20"]));
});

test("a long title is cut with an ellipsis and the bar keeps its height, down to a phone", async ({
  page,
}) => {
  for (const width of [1440, 390]) {
    await page.setViewportSize({ width, height: 800 });
    const title = bar(page).getByRole("heading");
    await title.evaluate((h) => (h.textContent = "A very long entry title ".repeat(12)));
    const cut = await title.evaluate((h) => ({
      overflow: h.scrollWidth > h.clientWidth,
      ellipsis: getComputedStyle(h).textOverflow,
    }));
    expect(cut).toEqual({ overflow: true, ellipsis: "ellipsis" });
    const box = await bar(page).boundingBox();
    expect(box?.height).toBe(56);
    // Every control stays on screen.
    for (const name of ["Block inserter", "Settings", "Editor options"]) {
      const control = await button(page, name).boundingBox();
      expect(control && control.x >= 0 && control.x + control.width <= width).toBe(true);
    }
  }
});

test("the primary inserter and a pressed toggle look different, and nothing moves on hover", async ({
  page,
}) => {
  const inserter = button(page, "Block inserter");
  const settings = button(page, "Settings");
  await expect(settings).toHaveAttribute("aria-pressed", "true");
  const background = (name: string) =>
    button(page, name).evaluate((b) => getComputedStyle(b).backgroundColor);
  const primary = await background("Block inserter");
  const pressed = await background("Settings");
  const idle = await background("Undo");
  expect(new Set([primary, pressed, idle]).size).toBe(3);

  const boxes = () =>
    bar(page)
      .getByRole("button")
      .evaluateAll((buttons) => buttons.map((b) => JSON.stringify(b.getBoundingClientRect())));
  const before = await boxes();
  for (const name of ["Block inserter", "Redo", "Settings"]) await button(page, name).hover();
  expect(await boxes()).toEqual(before);
  // Opening the inserter keeps it primary, with a close icon.
  await inserter.click();
  await expect(inserter).toHaveAttribute("aria-pressed", "true");
  // The colour without the pointer on it: hovering darkens it, through a transition.
  await page.mouse.move(0, 400);
  await expect(inserter).toHaveCSS("background-color", primary);
  expect(await boxes()).toEqual(before);
});

test("tooltips show the name and the chord on keyboard focus and on hover, and Escape hides them", async ({
  page,
}) => {
  await editor(page).locator("p").first().click();
  await page.keyboard.type("x");
  const undo = button(page, "Undo");
  await expect(undo).toHaveAttribute("aria-keyshortcuts", /^(Meta|Control)\+Z$/);
  await expect(tipOf(page, "Undo")).toBeHidden();
  // Keyboard focus shows the tip at once.
  await button(page, "Block inserter").focus();
  await page.keyboard.press("Tab");
  await expect(undo).toBeFocused();
  await expect(tipOf(page, "Undo")).toBeVisible();
  await expect(tipOf(page, "Undo")).toHaveText(/^Undo(⌘Z|Ctrl\+Z)$/);
  await noAxeViolation(page);
  await page.keyboard.press("Escape");
  await expect(tipOf(page, "Undo")).toBeHidden();
  // A hover shows it after a short delay.
  await button(page, "Document overview").hover();
  await expect(tipOf(page, "Document overview")).toBeHidden();
  await expect(tipOf(page, "Document overview")).toBeVisible();
  await expect(tipOf(page, "Document overview")).toContainText("Document overview");
});

test("undo and redo stay focusable when there is nothing to undo, and do nothing", async ({ page }) => {
  await page.goto("/?demo=empty");
  const undo = button(page, "Undo");
  await expect(undo).toHaveAttribute("aria-disabled", "true");
  await undo.focus();
  await expect(undo).toBeFocused();
  await page.keyboard.press("Enter");
  await expect(editor(page)).toHaveText("");
});

test("the options menu holds the shortcuts help and copies the whole entry as Markdown", async ({
  page,
  context,
}) => {
  await context.grantPermissions(["clipboard-read", "clipboard-write"]);
  const options = button(page, "Editor options");
  await expect(options).toHaveAttribute("aria-haspopup", "menu");
  await options.click();
  const menu = page.getByRole("menu", { name: "Editor options" });
  await expect(menu).toBeVisible();
  await expect(options).toHaveAttribute("aria-expanded", "true");
  const help = menu.getByRole("menuitem", { name: "Keyboard shortcuts" });
  // The menu opens on its first item, the writing modes (K9); the tools follow the views.
  await expect(menu.getByRole("menuitemcheckbox", { name: "Top toolbar" })).toBeFocused();
  await help.focus();
  await page.keyboard.press("ArrowDown");
  await expect(menu.getByRole("menuitem", { name: "Copy all blocks as Markdown" })).toBeFocused();
  await page.keyboard.press("ArrowUp");
  await expect(help).toBeFocused();
  await noAxeViolation(page);
  await page.keyboard.press("Escape");
  await expect(menu).toBeHidden();
  await expect(options).toBeFocused();

  await options.click();
  await menu.getByRole("menuitem", { name: "Copy all blocks as Markdown" }).click();
  await expect(page.getByRole("status")).toHaveText("Copied all blocks as Markdown");
  await expect(options).toBeFocused();
  // The clipboard is written asynchronously; Markdown is its plain text.
  await expect.poll(() => page.evaluate(() => navigator.clipboard.readText())).toMatch(/^# /);
  expect(await page.evaluate(() => navigator.clipboard.readText())).toContain("## Blocks you already know");

  // A click outside closes it.
  await options.click();
  await expect(menu).toBeVisible();
  await page.mouse.click(700, 500);
  await expect(menu).toBeHidden();
});

for (const theme of ["light", "dark"] as const) {
  test(`the top bar passes axe (${theme})`, async ({ page }) => {
    if (theme === "dark") await page.evaluate(() => document.documentElement.classList.add("dark"));
    await noAxeViolation(page);
    await button(page, "Block inserter").click();
    await button(page, "Document overview").focus();
    await noAxeViolation(page);
  });
}

test("outside Apple devices the tooltips and the help write chords with Ctrl, Shift and Alt", async ({
  page,
}) => {
  await page.addInitScript(() => Object.defineProperty(navigator, "platform", { get: () => "Win32" }));
  await page.goto("/");
  await button(page, "Block inserter").focus();
  await page.keyboard.press("Tab");
  await expect(tipOf(page, "Undo")).toHaveText("UndoCtrl+Z");
  await page.keyboard.press("Tab");
  await page.keyboard.press("Tab");
  await expect(tipOf(page, "Document overview")).toHaveText("Document overviewShift+Alt+O");
  await button(page, "Editor options").click();
  await page.getByRole("menuitem", { name: "Keyboard shortcuts" }).click();
  const help = page.getByRole("dialog", { name: "Keyboard shortcuts" });
  await expect(help).toContainText("Ctrl+Alt+T");
  await expect(help).not.toContainText("⌘");
  await expect(help).not.toContainText("⌥");
});
