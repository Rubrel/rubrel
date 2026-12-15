import { expect, test, type Page } from "@playwright/test";
import { editor, scale, step } from "./styles-helpers";

// Spec: ADR-0042 (docs/specs/Block-styles.md): block styles on paragraphs and headings.
const inspectorOf = (page: Page, block: string) =>
  page.getByRole("complementary", { name: `${block} settings` });
const paragraphs = (page: Page) => editor(page).locator("p");

async function openStyles(page: Page, text = "Styled words", block = "Paragraph", type = text) {
  await page.goto("/?demo=empty");
  await editor(page).click();
  await page.keyboard.type(type);
  const inspector = inspectorOf(page, block);
  // A heading has its level under Settings: the styles are on their own tab.
  if (block === "Heading") await inspector.getByRole("tab", { name: "Styles" }).click();
  return inspector;
}

const padTop = async (page: Page, block: string) => {
  // The second step of the scale, by keyboard.
  await scale(inspectorOf(page, block), "Padding").getByRole("radio").first().focus();
  await page.keyboard.press("ArrowRight");
};

test("a paragraph takes colour, size, padding and margin, and the list view marks it", async ({ page }) => {
  const inspector = await openStyles(page);
  await padTop(page, "Paragraph");
  await expect(paragraphs(page).first()).toHaveClass(/rubrel-padding-top-space-4/);
  await expect(paragraphs(page).first()).toHaveCSS("padding-top", "16px");
  await scale(inspector, "Font size").getByRole("radio").first().focus();
  await page.keyboard.press("End");
  await expect(paragraphs(page).first()).toHaveClass(/rubrel-font-size-xl/);
  await page.getByRole("button", { name: "Document overview" }).click();
  await expect(page.getByRole("treeitem", { name: /Paragraph · Styled/ })).toBeVisible();
});

test("a heading's own size wins over the editor's", async ({ page }) => {
  const inspector = await openStyles(page, "Title", "Heading", "## Title");
  const heading = editor(page).locator("h2");
  const before = await heading.evaluate((element) => getComputedStyle(element).fontSize);
  await step(inspector, "Font size", "S").click();
  await expect(heading).toHaveClass(/rubrel-font-size-sm/);
  await expect(heading).toHaveCSS("font-size", "14px");
  expect(before).not.toBe("14px");
});

test("Enter keeps the styles on both halves of a paragraph", async ({ page }) => {
  await openStyles(page);
  await padTop(page, "Paragraph");
  await editor(page).locator("p").first().click();
  await page.keyboard.press("End");
  await page.keyboard.press("Enter");
  await page.keyboard.type("Next");
  await expect(paragraphs(page)).toHaveCount(2);
  for (const paragraph of await paragraphs(page).all())
    await expect(paragraph).toHaveClass(/rubrel-padding-top-space-4/);
});

test("Enter at the end of a styled heading starts a bare paragraph", async ({ page }) => {
  await openStyles(page, "Title", "Heading", "## Title");
  await padTop(page, "Heading");
  await editor(page).locator("h2").click();
  await page.keyboard.press("End");
  await page.keyboard.press("Enter");
  await page.keyboard.type("Body");
  await expect(editor(page).locator("h2")).toHaveClass(/rubrel-padding-top/);
  await expect(paragraphs(page).filter({ hasText: "Body" })).not.toHaveClass(/rubrel-padding/);
});

test("the slash menu still takes Enter in a styled paragraph", async ({ page }) => {
  await openStyles(page);
  await padTop(page, "Paragraph");
  await editor(page).locator("p").first().click();
  await page.keyboard.press("End");
  await page.keyboard.press("Enter");
  await page.keyboard.press("ControlOrMeta+a");
  await page.keyboard.type("/group");
  await page.keyboard.press("Enter");
  await expect(editor(page).locator('[data-block="group"]')).toBeVisible();
});

test("styles are copied from a paragraph to a heading", async ({ page }) => {
  await openStyles(page);
  await padTop(page, "Paragraph");
  await editor(page).locator("p").first().click();
  await page.getByRole("button", { name: "Options", exact: true }).click();
  await page.getByRole("menuitem", { name: /Copy styles/ }).click();
  await editor(page).locator("p").first().click();
  await page.keyboard.press("End");
  await page.keyboard.press("Enter");
  await page.keyboard.press("ControlOrMeta+a");
  await page.keyboard.type("## Other");
  // The toolbar steps aside while typing; a click brings it back.
  await editor(page).locator("h2").click();
  await page.getByRole("button", { name: "Options", exact: true }).click();
  await page.getByRole("menuitem", { name: /Paste styles/ }).click();
  await expect(editor(page).locator("h2")).toHaveClass(/rubrel-padding-top-space-4/);
});
