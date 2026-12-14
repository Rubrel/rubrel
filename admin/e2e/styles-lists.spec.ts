import { expect, test, type Page } from "@playwright/test";
import { editor, step } from "./styles-helpers";

// Spec: ADR-0042 (docs/specs/Block-styles.md sections 1 and 2): block styles and supports of lists and
// quotes.
async function open(page: Page, markdown: string, block: string) {
  await page.goto("/?demo=empty");
  await editor(page).click();
  await page.keyboard.type(markdown);
  return page.getByRole("complementary", { name: `${block} settings` });
}

const blocks = [
  { block: "Quote", typed: "> Said once", element: "blockquote", variant: "Tinted" },
  { block: "Bulleted list", typed: "- One", element: "ul", variant: "Tinted" },
  { block: "Numbered list", typed: "1. One", element: "ol", variant: "Tinted" },
];

for (const { block, typed, element, variant } of blocks) {
  test(`a ${block.toLowerCase()} takes a block style and presets`, async ({ page }) => {
    const inspector = await open(page, typed, block);
    const target = editor(page).locator(element);
    await inspector.getByRole("radio", { name: variant }).click();
    await expect(target).toHaveClass(new RegExp(`rubrel-style-${variant.toLowerCase()}`));
    await expect(target).toHaveCSS("padding-top", "24px");
    await step(inspector, "Font size", "S").click();
    await expect(target).toHaveCSS("font-size", "14px");
    // The block's styles come before its advanced settings.
    const headings = await inspector.getByRole("button", { expanded: false }).allInnerTexts();
    expect(headings.at(-1)).toContain("Advanced");
  });
}

test("splitting a styled list in two keeps the look of both halves", async ({ page }) => {
  const inspector = await open(page, "- One", "Bulleted list");
  await inspector.getByRole("radio", { name: "Tinted" }).click();
  // Three items, then the middle one emptied: Enter on it lifts it out, which splits the list.
  await editor(page).getByText("One").click();
  await page.keyboard.press("ArrowRight");
  await page.keyboard.press("ArrowRight");
  await page.keyboard.press("ArrowRight");
  await page.keyboard.press("Enter");
  await page.keyboard.type("x");
  await page.keyboard.press("Enter");
  await page.keyboard.type("Two");
  await editor(page).getByText("x", { exact: true }).selectText();
  await page.keyboard.press("Backspace");
  await page.keyboard.press("Enter");
  const lists = editor(page).locator("ul");
  await expect(lists).toHaveCount(2);
  for (const list of await lists.all()) await expect(list).toHaveClass(/rubrel-style-tinted/);
});

test("the spacer's height reads as a step, never as its token", async ({ page }) => {
  await page.goto("/?demo=empty");
  await editor(page).click();
  await page.keyboard.type("/spacer");
  await page.keyboard.press("Enter");
  const settings = page.getByRole("complementary", { name: "Spacer settings" });
  await expect(settings.getByRole("radiogroup", { name: "Height" })).toBeVisible();
  await expect(settings).not.toContainText(/space-\d/i);
});
