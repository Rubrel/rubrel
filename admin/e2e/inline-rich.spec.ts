import AxeBuilder from "@axe-core/playwright";
import { expect, test, type Page } from "@playwright/test";
import { editor } from "./styles-helpers";

// Spec: docs/specs/Rendering.md milestone 4, ADR-0040 (x-rubrel-inline "rich"): the hero's introduction
// takes bold, italic, code and links, typed in place.
async function insertHero(page: Page) {
  await page.goto("/?demo=empty");
  await editor(page).click();
  await page.keyboard.type("/hero");
  await page.keyboard.press("Enter");
  await page.waitForTimeout(600);
  return editor(page).locator('[data-block="hero"]');
}

const intro = (page: Page) => editor(page).getByRole("textbox", { name: "Introduction" });
const stored = async (page: Page) =>
  JSON.parse((await editor(page).locator('[data-block="hero"]').getAttribute("data-intro")) ?? "[]");

test("bold, italic and code from the keyboard are stored as marks, and undo works", async ({ page }) => {
  await insertHero(page);
  await intro(page).click();
  await page.keyboard.type("plain ");
  await page.keyboard.press("ControlOrMeta+b");
  await page.keyboard.type("bold");
  await page.keyboard.press("ControlOrMeta+b");
  await page.keyboard.press("ControlOrMeta+i");
  await page.keyboard.type(" it");
  await expect
    .poll(() => stored(page))
    .toEqual([
      { type: "text", text: "plain " },
      { type: "text", text: "bold", marks: [{ type: "bold" }] },
      { type: "text", text: " it", marks: [{ type: "italic" }] },
    ]);
  await expect(intro(page).locator("strong")).toHaveText("bold");
  await page.keyboard.press("ControlOrMeta+z");
  await expect.poll(() => stored(page)).toEqual([]);
});

test("the toolbar is reached with Alt+F10, and a link is added from the keyboard", async ({ page }) => {
  await insertHero(page);
  await intro(page).click();
  await page.keyboard.type("docs");
  await page.keyboard.press("ControlOrMeta+a");
  const toolbar = page.getByRole("toolbar", { name: "Text formatting" }).last();
  await page.keyboard.press("Alt+F10");
  await expect(toolbar.getByRole("button", { name: "Bold" })).toBeFocused();
  await page.keyboard.press("ArrowRight");
  await page.keyboard.press("Enter");
  await expect(intro(page).locator("em")).toHaveText("docs");
  await page.keyboard.press("Escape");
  await expect(intro(page)).toBeFocused();

  await page.keyboard.press("ControlOrMeta+k");
  const dialog = page.getByRole("dialog", { name: "Link" });
  await dialog.getByRole("textbox").fill("javascript:alert(1)");
  await page.keyboard.press("Enter");
  await expect(dialog.getByRole("textbox")).toHaveAttribute("aria-invalid", "true");
  await dialog.getByRole("textbox").fill("/docs");
  await page.keyboard.press("Enter");
  await expect(dialog).toHaveCount(0);
  await expect(intro(page)).toBeFocused();
  await expect(intro(page).locator('a[href="/docs"]')).toHaveText("docs");
});

test("Enter and Escape leave the region, and pasted blocks become one line without unsafe links", async ({
  page,
}) => {
  await insertHero(page);
  await intro(page).click();
  await intro(page).evaluate((element) => {
    const data = new DataTransfer();
    data.setData("text/html", '<p><b>one</b></p><p><a href="javascript:alert(1)">two</a></p>');
    data.setData("text/plain", "one\ntwo");
    element.dispatchEvent(new ClipboardEvent("paste", { clipboardData: data, bubbles: true }));
  });
  await expect(intro(page)).toHaveText(/^one two\s*$/);
  await expect(intro(page).locator("a")).toHaveCount(0);
  await page.keyboard.press("Enter");
  await expect(editor(page).getByRole("textbox", { name: "Button label" })).toBeFocused();
  await page.keyboard.press("Escape");
  await expect(editor(page)).toBeFocused();
});

test("the focused rich region and its toolbar pass axe", async ({ page }) => {
  const hero = await insertHero(page);
  await intro(page).click();
  await page.keyboard.type("Readable");
  await expect(hero).toBeVisible();
  await expect(page.getByRole("toolbar", { name: "Text formatting" }).last()).toBeVisible();
  const { violations } = await new AxeBuilder({ page }).analyze();
  expect(violations.filter((v) => v.impact === "serious" || v.impact === "critical")).toEqual([]);
});
