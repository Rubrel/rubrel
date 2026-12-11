import { expect, test, type Page } from "@playwright/test";

// Spec: ADR-0037, K1 of docs/specs/Editor-Gutenberg-parity.md (G17–G19, G22–G24, G27, G45, E5, E7):
// Gutenberg's chords, matched exactly, and listed in the shortcuts help.
const editor = (page: Page) => page.getByRole("textbox", { name: "Content" });
const help = (page: Page) => page.getByRole("dialog", { name: "Keyboard shortcuts" });
const slashMenu = (page: Page) => page.getByRole("listbox", { name: "Insert a block" });

// Gutenberg's access modifier: Control+Option on macOS, Shift+Alt elsewhere.
async function access(page: Page) {
  const apple = await page.evaluate(() => /Mac/.test(navigator.platform));
  return apple ? "Control+Alt" : "Shift+Alt";
}

const selectedText = (page: Page) => page.evaluate(() => getSelection()?.toString() ?? "");

test.beforeEach(async ({ page }) => {
  await page.goto("/?demo=empty");
  await editor(page).click();
});

test("heading chords turn a paragraph into a heading of any level and back, text and id kept", async ({
  page,
}) => {
  await page.keyboard.type("Title words");
  const id = await editor(page).locator("p").first().getAttribute("data-id");
  const chord = await access(page);
  await page.keyboard.press(`${chord}+2`);
  await expect(editor(page).locator("h2")).toHaveText("Title words");
  await expect(editor(page).locator("h2")).toHaveAttribute("data-id", id ?? "missing");
  await page.keyboard.press(`${chord}+5`);
  await expect(editor(page).locator("h5")).toHaveText("Title words");
  await page.keyboard.press(`${chord}+0`);
  await expect(editor(page).locator("p").first()).toHaveText("Title words");
  // The caret stayed in the text: typing goes on where it was.
  await page.keyboard.type("!");
  await expect(editor(page).locator("p").first()).toHaveText("Title words!");
});

test("Mod+G groups the selected blocks", async ({ page }) => {
  await page.keyboard.type("One");
  await page.keyboard.press("Enter");
  await page.keyboard.type("Two");
  await page.keyboard.press("Shift+ArrowUp");
  await expect(page.getByRole("toolbar", { name: "Tools for 2 blocks" })).toBeVisible();
  await page.keyboard.press("ControlOrMeta+g");
  await expect(editor(page).locator('[data-block="section"] p')).toHaveText(["One", "Two"]);
});

test("Mod+Shift+, shows and hides the settings sidebar from the text", async ({ page }) => {
  const settings = page.getByRole("button", { name: "Settings", exact: true });
  await expect(settings).toHaveAttribute("aria-pressed", "true");
  await page.keyboard.press("ControlOrMeta+Shift+Comma");
  await expect(settings).toHaveAttribute("aria-pressed", "false");
  await expect(page.locator(".rubrel-inspector")).toHaveCount(0);
  await expect(editor(page)).toBeFocused();
  await page.keyboard.press("ControlOrMeta+Shift+Comma");
  await expect(settings).toHaveAttribute("aria-pressed", "true");
  await expect(settings).toHaveAttribute("aria-keyshortcuts", /^(Meta|Control)\+Shift\+,$/);
});

test("Mod+Shift+K removes a link and the access chord + X toggles inline code", async ({ page }) => {
  await page.keyboard.type("See this");
  for (let i = 0; i < 4; i++) await page.keyboard.press("Shift+ArrowLeft");
  await page.keyboard.press("ControlOrMeta+k");
  await page.keyboard.type("example.com");
  await page.keyboard.press("Enter");
  await expect(editor(page).locator("a")).toHaveText("this");
  await page.keyboard.press("ControlOrMeta+Shift+k");
  await expect(editor(page).locator("a")).toHaveCount(0);
  // Without a link the chord is used up: the link field does not open (exact chords).
  await page.keyboard.press("ControlOrMeta+Shift+k");
  await expect(page.getByRole("dialog", { name: "Link" })).toHaveCount(0);
  await page.keyboard.press(`${await access(page)}+x`);
  await expect(editor(page).locator("code")).toHaveText("this");
  await page.keyboard.press(`${await access(page)}+x`);
  await expect(editor(page).locator("code")).toHaveCount(0);
});

test("Mod+A selects the block's text first, then every block", async ({ page }) => {
  await page.keyboard.type("First block");
  await page.keyboard.press("Enter");
  await page.keyboard.type("Second block");
  await page.keyboard.press("ArrowLeft");
  await page.keyboard.press("ControlOrMeta+a");
  await expect.poll(() => selectedText(page)).toBe("Second block");
  await page.keyboard.press("ControlOrMeta+a");
  await expect.poll(() => selectedText(page)).toContain("First block");
  await expect(page.getByRole("toolbar", { name: "Tools for 2 blocks" })).toBeVisible();
});

test("/ opens the inserter at the start of a block only", async ({ page }) => {
  await page.keyboard.type("Choose this and /or that");
  await expect(slashMenu(page)).toHaveCount(0);
  await page.keyboard.press("Enter");
  await page.keyboard.type("/");
  await expect(slashMenu(page)).toBeVisible();
  await page.keyboard.press("Escape");
});

test("Alt+L in the list view collapses every branch but the focused block's", async ({ page }) => {
  await page.keyboard.type("Top");
  await page.keyboard.press("Enter");
  await page.keyboard.type("/columns");
  await page.keyboard.press("Enter");
  await page.keyboard.type("Inside");
  await page.getByRole("button", { name: "Document overview", exact: true }).click();
  const tree = page.getByRole("tree", { name: "Document blocks" });
  const columns = tree.getByRole("treeitem", { name: /^Columns/ });
  const column = tree.getByRole("treeitem", { name: /^Column$/ });
  await expect(column).toHaveCount(2);
  await tree.getByRole("treeitem", { name: "Paragraph Inside" }).click();
  await page.keyboard.press("Alt+l");
  await expect(column.first()).toHaveAttribute("aria-expanded", "true");
  await expect(column.nth(1)).toHaveAttribute("aria-expanded", "false");
  await tree.getByRole("treeitem", { name: "Paragraph Top" }).click();
  await page.keyboard.press("Alt+l");
  await expect(columns).toHaveAttribute("aria-expanded", "false");
  await expect(tree.getByRole("treeitem", { name: "Paragraph Top" })).toBeFocused();
});

test("the shortcuts help lists the new chords", async ({ page }) => {
  await page.keyboard.press("ControlOrMeta+/");
  const keys = (label: string) =>
    help(page)
      .locator("dt", { hasText: new RegExp(`^${label}$`) })
      // The first row: the Markdown section repeats some names.
      .first()
      .locator("+ dd kbd");
  await expect(keys("Group into a section")).toHaveCount(1);
  await expect(keys("Settings")).toHaveCount(1);
  await expect(keys("Remove link")).toHaveCount(1);
  await expect(keys("Heading 6")).toHaveCount(2);
  await expect(keys("Inline code")).toHaveCount(2);
  await expect(keys("Select the block's text, then all blocks")).toHaveCount(1);
  await expect(keys("List view: collapse the other branches")).toHaveCount(1);
});

// ProseMirror's keymap retries Ctrl+Shift+K as Ctrl+K: the exact chord must win on every
// platform, so the non-Apple notation is checked whatever machine runs the tests.
test("Ctrl+Shift+K removes a link with non-Apple chords too", async ({ page }) => {
  await page.addInitScript(() => Object.defineProperty(navigator, "platform", { get: () => "Linux x86_64" }));
  await page.goto("/?demo=empty");
  await editor(page).click();
  await page.keyboard.type("See this");
  for (let i = 0; i < 4; i++) await page.keyboard.press("Shift+ArrowLeft");
  await page.keyboard.press("Control+k");
  await page.keyboard.type("example.com");
  await page.keyboard.press("Enter");
  await expect(editor(page).locator("a")).toHaveText("this");
  await page.keyboard.press("Control+Shift+k");
  await expect(editor(page).locator("a")).toHaveCount(0);
  await expect(page.getByRole("dialog", { name: "Link" })).toHaveCount(0);
});
