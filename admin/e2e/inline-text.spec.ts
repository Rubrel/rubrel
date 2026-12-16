import AxeBuilder from "@axe-core/playwright";
import { expect, test, type Page } from "@playwright/test";
import { editor } from "./styles-helpers";

// Spec: docs/specs/Rendering.md milestone 3, ADR-0040 (x-rubrel-inline "text"), C3 of the parity review:
// the hero's headline and button label are typed in the canvas.
async function insertHero(page: Page, query = "demo=empty") {
  await page.goto(`/?${query}`);
  await editor(page).click();
  await page.keyboard.type("/hero");
  await page.keyboard.press("Enter");
  return editor(page).locator('[data-block="hero"]');
}

const headline = (page: Page) => editor(page).getByRole("textbox", { name: "Headline" });
const label = (page: Page) => editor(page).getByRole("textbox", { name: "Button label" });

test("the headline is typed in the hero, leaves the inspector and is stored on the block", async ({
  page,
}) => {
  const hero = await insertHero(page);
  await headline(page).click();
  await page.keyboard.type("Build with earth");
  await expect(hero).toHaveAttribute("data-headline", "Build with earth");
  await expect(headline(page)).toHaveText("Build with earth");

  const inspector = page.getByRole("complementary", { name: "Hero settings" });
  await expect(inspector).toBeVisible();
  // Typed in place: no field for it, nor for the button label; the link and the other props stay.
  await expect(inspector.getByLabel("Headline")).toHaveCount(0);
  await expect(inspector.getByLabel("Button label")).toHaveCount(0);
  await expect(inspector.getByLabel("Button link")).toBeVisible();
  await expect(inspector.getByLabel("Full width")).toBeVisible();
});

test("the regions are labelled textboxes with a placeholder, and Tab reaches them", async ({ page }) => {
  await insertHero(page);
  await expect(headline(page)).toHaveAttribute("aria-multiline", "false");
  await expect(headline(page)).toHaveAttribute("aria-required", "true");
  await expect(label(page)).not.toHaveAttribute("aria-required", "true");
  await expect(headline(page)).toHaveAttribute("data-placeholder", "Headline");
  await headline(page).focus();
  await page.keyboard.press("Tab");
  await expect(editor(page).getByRole("textbox", { name: "Introduction" })).toBeFocused();
  await page.keyboard.press("Tab");
  await expect(label(page)).toBeFocused();
});

test("undo removes the whole typed word, redo brings it back, from the region and from the page", async ({
  page,
}) => {
  const hero = await insertHero(page);
  // Inserting the block and typing in it are one undo step when they follow within half a second.
  await page.waitForTimeout(600);
  await headline(page).click();
  await page.keyboard.type("First words");
  await expect(hero).toHaveAttribute("data-headline", "First words");
  await page.keyboard.press("ControlOrMeta+z");
  await expect(hero).toHaveAttribute("data-headline", "");
  await expect(headline(page)).toHaveText("");
  await page.keyboard.press("ControlOrMeta+Shift+z");
  await expect(hero).toHaveAttribute("data-headline", "First words");
  await expect(headline(page)).toHaveText("First words");
  // The top bar's buttons act on the same history.
  await page.getByRole("button", { name: /^Undo/ }).click();
  await expect(hero).toHaveAttribute("data-headline", "");
});

test("Enter moves to the next region, then out of the block; Escape selects the block", async ({ page }) => {
  const hero = await insertHero(page);
  await editor(page).locator("p").last().click();
  await page.keyboard.type("Next paragraph");
  await headline(page).click();
  await page.keyboard.type("Title");
  await page.keyboard.press("Enter");
  await expect(editor(page).getByRole("textbox", { name: "Introduction" })).toBeFocused();
  await page.keyboard.press("Enter");
  await expect(label(page)).toBeFocused();
  await page.keyboard.type("Go");
  await expect(hero).toHaveAttribute("data-cta-label", "Go");
  // No line break gets in.
  await expect(label(page)).toHaveText("Go");
  await page.keyboard.press("Enter");
  await expect(headline(page)).not.toBeFocused();
  await expect(editor(page)).toBeFocused();

  await headline(page).click();
  await page.keyboard.press("Escape");
  await expect(editor(page)).toBeFocused();
  await expect(hero).toHaveClass(/ProseMirror-selectednode/);
});

test("the schema's maxLength holds", async ({ page }) => {
  const hero = await insertHero(page);
  await label(page).click();
  await page.keyboard.insertText("x".repeat(60));
  await expect(hero).toHaveAttribute("data-cta-label", "x".repeat(40));
  await expect(label(page)).toHaveText("x".repeat(40));
});

test("pasted text becomes plain text on one line", async ({ page }) => {
  const hero = await insertHero(page);
  await headline(page).click();
  await page.evaluate(() => {
    const data = new DataTransfer();
    data.setData("text/plain", "one\ntwo");
    data.setData("text/html", "<b>one</b><p>two</p>");
    document
      .querySelector('[data-rubrel-region="headline"]')
      ?.dispatchEvent(new ClipboardEvent("paste", { clipboardData: data, bubbles: true, cancelable: true }));
  });
  await expect(hero).toHaveAttribute("data-headline", "one two");
  await expect(headline(page).locator("b")).toHaveCount(0);
});

test("typing in a region does not move the cursor, and the other blocks keep their styles", async ({
  page,
}) => {
  const hero = await insertHero(page);
  await hero.click();
  const inspector = page.getByRole("complementary", { name: "Hero settings" });
  await inspector.getByRole("tab", { name: "Styles" }).click();
  await inspector
    .getByRole("radiogroup", { name: "Block style" })
    .getByRole("radio", { name: /Ink/ })
    .click();
  await headline(page).click();
  await page.keyboard.type("abc");
  await page.keyboard.press("ArrowLeft");
  await page.keyboard.type("X");
  await expect(headline(page)).toHaveText("abXc");
  // Typing keeps the block's style class (the decoration is computed again for this block only).
  await expect(hero).toHaveClass(/rubrel-style-ink/);
});

test("a block that is not rendered keeps its props in the inspector", async ({ page }) => {
  await insertHero(page, "demo=empty&theme=broken");
  const inspector = page.getByRole("complementary", { name: "Hero settings" });
  await expect(inspector.getByLabel("Headline")).toBeVisible();
  await expect(inspector.getByLabel("Button label")).toBeVisible();
});

test("a canvas with the regions passes axe", async ({ page }) => {
  await insertHero(page);
  await headline(page).click();
  await page.keyboard.type("Build with earth");
  const results = await new AxeBuilder({ page }).include(".rubrel-canvas").analyze();
  expect(results.violations.filter((v) => v.impact === "serious" || v.impact === "critical")).toEqual([]);
});

test("a region of a page just opened takes the focus and makes its block current", async ({ page }) => {
  await page.goto("/");
  await expect(page.getByRole("toolbar", { name: "Hero block tools" })).toHaveCount(0);
  await headline(page).first().click();
  await expect(page.getByRole("toolbar", { name: "Hero block tools" })).toBeVisible();
  await expect(page.getByRole("complementary", { name: "Hero settings" })).toBeVisible();
});

test("select all in a region takes its text only, and typing over it leaves the page alone", async ({
  page,
}) => {
  await page.goto("/");
  const blocks = page.locator(".rubrel-editor [data-block]");
  await headline(page).first().click();
  const count = await blocks.count();
  await page.keyboard.press("ControlOrMeta+a");
  await page.keyboard.type("New headline");
  await expect(headline(page).first()).toHaveText("New headline");
  await expect(blocks).toHaveCount(count);
});
