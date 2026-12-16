import AxeBuilder from "@axe-core/playwright";
import { expect, test, type Locator, type Page } from "@playwright/test";

// Spec: ADR-0037, lot B of docs/specs/Editor-Gutenberg-parity.md (formatting toolbar, links through
// safeUrl, text alignment; WCAG 2.2, 2.1.1 keyboard and 2.5.7 dragging, no hover dependency).
const editor = (page: Page) => page.getByRole("textbox", { name: "Content" });
// Text controls live in the block toolbar, above the current block (Gutenberg's model).
const toolbar = (page: Page) => page.getByRole("toolbar", { name: /block tools$/ });
const linkDialog = (page: Page) => page.getByRole("dialog", { name: "Link" });

async function boxOf(locator: Locator) {
  const box = await locator.boundingBox();
  if (!box) throw new Error("element is not visible");
  return box;
}

// The block toolbar is placed above the block in the next frame, and the link popover next to the
// selection.
async function placed(page: Page) {
  await expect(page.locator(".rubrel-block-toolbar")).toHaveCSS("visibility", "visible");
  const popover = page.locator(".rubrel-format");
  if ((await popover.count()) > 0) await expect(popover).toHaveCSS("opacity", "1");
}

// Selects the last characters typed, from the keyboard only.
async function selectBack(page: Page, count: number) {
  for (let i = 0; i < count; i++) await page.keyboard.press("Shift+ArrowLeft");
}

test.beforeEach(async ({ page }) => {
  await page.goto("/?demo=empty");
  await editor(page).click();
  await page.keyboard.type("Hello brave world");
});

test("a mouse selection keeps the toolbar above the block, and it stays put on the way", async ({ page }) => {
  const paragraph = editor(page).locator("p", { hasText: "Hello brave world" });
  // Drag across "brave".
  const range = await paragraph.evaluate((p) => {
    const text = p.firstChild as Text;
    const range = document.createRange();
    range.setStart(text, 6);
    range.setEnd(text, 11);
    const r = range.getBoundingClientRect();
    return { left: r.left, right: r.right, top: r.top, bottom: r.bottom };
  });
  const y = (range.top + range.bottom) / 2;
  await page.mouse.move(range.left + 1, y);
  await page.mouse.down();
  await page.mouse.move(range.right - 1, y, { steps: 10 });
  await page.mouse.up();
  await expect(toolbar(page)).toBeVisible();

  // Never over the selected text.
  const bar = await boxOf(toolbar(page));
  const overlaps =
    bar.x < range.right &&
    bar.x + bar.width > range.left &&
    bar.y < range.bottom &&
    bar.y + bar.height > range.top;
  expect(overlaps).toBe(false);

  // A slow, realistic path from the text to the button: nothing moves or vanishes.
  const bold = toolbar(page).getByRole("button", { name: "Bold" });
  const before = await boxOf(bold);
  await page.mouse.move(before.x + before.width / 2, before.y + before.height / 2, { steps: 30 });
  expect(await boxOf(bold)).toEqual(before);
  await page.mouse.down();
  await page.mouse.up();
  await expect(editor(page).locator("strong")).toHaveText("brave");
  await expect(bold).toHaveAttribute("aria-pressed", "true");
  await expect(bold).toHaveAttribute("aria-keyshortcuts", /^(Meta|Control)\+B$/i);
});

test("from the keyboard: arrows, Enter, Escape, and the state of every mark", async ({ page }) => {
  await selectBack(page, 5);
  // Alt+F10 enters the toolbar; End reaches its last button, Options, then left: More, Link, Italic.
  await page.keyboard.press("Alt+F10");
  await page.keyboard.press("End");
  await expect(toolbar(page).getByRole("button", { name: "Options" })).toBeFocused();
  for (let step = 0; step < 3; step++) await page.keyboard.press("ArrowLeft");
  await expect(toolbar(page).getByRole("button", { name: "Italic" })).toBeFocused();
  await page.keyboard.press("Enter");
  await expect(editor(page).locator("em")).toHaveText("world");
  // Choosing a mark gives the focus back to the text, where Escape would select the block (K4):
  // from the toolbar itself, Escape returns to the text with the selection kept.
  await expect(editor(page)).toBeFocused();
  await page.keyboard.press("Alt+F10");
  await expect(toolbar(page).getByRole("button", { name: "Italic" })).toBeFocused();
  await page.keyboard.press("Escape");
  await expect(editor(page)).toBeFocused();

  // The selection is kept: shortcuts apply to it, and the toolbar shows their state, the less used
  // marks in "More formatting".
  await page.keyboard.press("ControlOrMeta+Shift+s");
  await expect(editor(page).locator("s")).toHaveText("world");
  await expectInMore(page, "Strikethrough", true);
  // Inline code excludes the other marks.
  await page.keyboard.press("ControlOrMeta+e");
  await expect(editor(page).locator("code")).toHaveText("world");
  await expectInMore(page, "Inline code", true);
  await expect(toolbar(page).getByRole("button", { name: "Italic" })).toHaveAttribute(
    "aria-pressed",
    "false",
  );
});

// Opens "More formatting", checks a mark's state, and closes the menu back to the text.
async function expectInMore(page: Page, mark: string, checked: boolean) {
  const more = toolbar(page).getByRole("button", { name: "More formatting" });
  await more.click();
  await expect(page.getByRole("menuitemcheckbox", { name: mark })).toHaveAttribute(
    "aria-checked",
    String(checked),
  );
  await page.keyboard.press("Escape");
  await expect(more).toBeFocused();
  await page.keyboard.press("Escape");
  await expect(editor(page)).toBeFocused();
}

test("text alignment of paragraphs and headings", async ({ page }) => {
  // The toolbar steps aside while typing; moving the pointer brings it back.
  await page.mouse.move(5, 5);
  const align = toolbar(page).getByRole("button", { name: "Align text" });
  await align.click();
  // The menu opens on the current choice; arrows move, Enter chooses.
  await expect(page.getByRole("menuitemradio", { name: "Align text left" })).toBeFocused();
  await page.keyboard.press("ArrowDown");
  await page.keyboard.press("Enter");
  await expect(editor(page).locator("p")).toHaveAttribute("data-align", "center");
  await align.click();
  const center = page.getByRole("menuitemradio", { name: "Align text center" });
  await expect(center).toHaveAttribute("aria-checked", "true");
  await center.click();
  await expect(editor(page).locator("p")).not.toHaveAttribute("data-align");

  await page.keyboard.press("End");
  await page.keyboard.press("Enter");
  await page.keyboard.type("## Title");
  await page.mouse.move(5, 5);
  await align.click();
  await page.getByRole("menuitemradio", { name: "Align text right" }).click();
  await expect(editor(page).locator("h2")).toHaveAttribute("data-align", "right");
});

test("the block type switcher turns a paragraph into a heading and back", async ({ page }) => {
  await page.mouse.move(5, 5);
  const type = toolbar(page).getByRole("button", {
    name: "Paragraph: change block type",
  });
  await type.click();
  await expect(page.getByRole("menuitemradio", { name: "Paragraph" })).toHaveAttribute(
    "aria-checked",
    "true",
  );
  await page.getByRole("menuitemradio", { name: "Heading 2" }).click();
  await expect(editor(page).locator("h2")).toHaveText("Hello brave world");
  await expect(toolbar(page).getByRole("button", { name: "Heading 2: change block type" })).toHaveText(
    /Heading 2/,
  );
  // From one level to another: the switcher follows.
  await toolbar(page).getByRole("button", { name: "Heading 2: change block type" }).click();
  await page.getByRole("menuitemradio", { name: "Heading 3" }).click();
  await expect(editor(page).locator("h3")).toHaveText("Hello brave world");
  await toolbar(page).getByRole("button", { name: "Heading 3: change block type" }).click();
  await page.getByRole("menuitemradio", { name: "Paragraph" }).click();
  await expect(editor(page).locator("h2")).toHaveCount(0);
  // A heading at the end got an empty paragraph after it, to keep writing (block appender).
  await expect(editor(page).locator("p").first()).toHaveText("Hello brave world");
});

test("links from the keyboard: add with Mod-k, edit, open and remove", async ({ page }) => {
  await selectBack(page, 5);
  await page.keyboard.press("ControlOrMeta+k");
  const url = linkDialog(page).getByLabel("Link address");
  await expect(url).toBeFocused();
  await page.keyboard.type("example.com");
  await page.keyboard.press("Enter");
  const link = editor(page).locator("a");
  await expect(link).toHaveText("world");
  await expect(link).toHaveAttribute("href", "https://example.com");
  await expect(link).toHaveAttribute("rel", "noopener noreferrer");
  await expect(link).not.toHaveAttribute("target");
  await expect(editor(page)).toBeFocused();
  await expect(toolbar(page).getByRole("button", { name: "Link" })).toHaveAttribute("aria-pressed", "true");

  // Edit: the field starts with the current address; the open link is safe.
  await page.keyboard.press("ArrowLeft");
  await page.keyboard.press("ArrowRight");
  await page.keyboard.press("ControlOrMeta+k");
  await expect(url).toHaveValue("https://example.com");
  const open = linkDialog(page).getByRole("link", {
    name: "Open link in a new tab",
  });
  await expect(open).toHaveAttribute("href", "https://example.com");
  await expect(open).toHaveAttribute("rel", "noopener noreferrer");
  await page.keyboard.press("ControlOrMeta+a");
  await page.keyboard.type("/about");
  await page.keyboard.press("Enter");
  await expect(link).toHaveAttribute("href", "/about");
  await expect(link).toHaveText("world");
  await expect(link).not.toHaveAttribute("rel");

  // Remove, reaching the button with Tab.
  await page.keyboard.press("ControlOrMeta+k");
  await expect(url).toBeFocused();
  await page.keyboard.press("Tab");
  await page.keyboard.press("Tab");
  await page.keyboard.press("Tab");
  await expect(linkDialog(page).getByRole("button", { name: "Remove link" })).toBeFocused();
  await page.keyboard.press("Enter");
  await expect(editor(page).locator("a")).toHaveCount(0);
  await expect(editor(page)).toHaveText("Hello brave world");
  await expect(editor(page)).toBeFocused();
});

test("a selection that starts inside a link is linked as selected", async ({ page }) => {
  await selectBack(page, 11);
  await page.keyboard.press("ControlOrMeta+k");
  await page.keyboard.type("/old");
  await page.keyboard.press("Enter");
  // From inside "brave" to the end of the line.
  await page.keyboard.press("End");
  await selectBack(page, 8);
  await page.keyboard.press("ControlOrMeta+k");
  await page.keyboard.press("ControlOrMeta+a");
  await page.keyboard.type("/new");
  await page.keyboard.press("Enter");
  await expect(editor(page).locator('a[href="/new"]')).toHaveText("ve world");
  await expect(editor(page).locator('a[href="/old"]')).toHaveText("bra");
});

test("an unsafe address is refused, and Escape returns to the text", async ({ page }) => {
  await selectBack(page, 5);
  await page.keyboard.press("ControlOrMeta+k");
  await page.keyboard.type("javascript:alert(1)");
  await page.keyboard.press("Enter");
  const url = linkDialog(page).getByLabel("Link address");
  await expect(url).toHaveAttribute("aria-invalid", "true");
  await expect(url).toHaveAccessibleDescription(/web address/);
  await expect(editor(page).locator("a")).toHaveCount(0);
  await page.keyboard.press("Escape");
  await expect(linkDialog(page)).toHaveCount(0);
  await expect(editor(page)).toBeFocused();
  await expect(toolbar(page)).toBeVisible();
});

test("Mod-k with no selection inserts the address as a link", async ({ page }) => {
  await page.keyboard.type(" ");
  await page.keyboard.press("ControlOrMeta+k");
  await page.keyboard.type("someone@example.com");
  await page.keyboard.press("Enter");
  await expect(editor(page).locator("a")).toHaveAttribute("href", "mailto:someone@example.com");
  await expect(editor(page).locator("a")).toHaveText("mailto:someone@example.com");
});

for (const [kind, clipboard] of [
  [
    "text/html",
    '<p><a href="javascript:alert(1)">bad</a> and <a href="https://ok.test" target="_blank" rel="opener">good</a></p>',
  ],
  [
    "text/plain",
    '**x** <a href="javascript:alert(1)">bad</a> and [good](https://ok.test) [](javascript:alert(2))',
  ],
] as const) {
  test(`pasted links are kept only when safe (${kind})`, async ({ page }) => {
    await page.keyboard.press("Enter");
    await page.evaluate(
      ([type, value]) => {
        const data = new DataTransfer();
        data.setData(type, value);
        document.querySelector('[role="textbox"]')?.dispatchEvent(
          new ClipboardEvent("paste", {
            clipboardData: data,
            bubbles: true,
            cancelable: true,
          }),
        );
      },
      [kind, clipboard] as const,
    );
    await expect(editor(page)).toContainText("bad and good");
    const links = editor(page).locator("a");
    await expect(links).toHaveCount(1);
    await expect(links).toHaveAttribute("href", "https://ok.test");
    await expect(links).not.toHaveAttribute("target");
    await expect(links).toHaveAttribute("rel", "noopener noreferrer");
    await expect(editor(page)).not.toContainText("javascript");
  });
}

for (const theme of ["light", "dark"] as const) {
  test(`the block toolbar, its menus, a link and the link popover pass axe (${theme})`, async ({ page }) => {
    if (theme === "dark") await page.evaluate(() => document.documentElement.classList.add("dark"));
    const audit = async () => {
      await placed(page);
      const builder = new AxeBuilder({ page }).include(".rubrel-editor-frame");
      if ((await page.locator(".rubrel-format").count()) > 0) builder.include(".rubrel-format");
      const results = await builder
        .withTags(["wcag2a", "wcag2aa", "wcag21a", "wcag21aa", "wcag22aa"])
        .analyze();
      const blocking = results.violations.filter((v) => v.impact === "serious" || v.impact === "critical");
      expect(blocking, JSON.stringify(blocking, null, 2)).toEqual([]);
    };
    await selectBack(page, 5);
    await audit();
    // With a menu open.
    await toolbar(page).getByRole("button", { name: "Align text" }).click();
    await audit();
    await page.keyboard.press("Escape");
    await page.keyboard.press("Escape");
    await expect(editor(page)).toBeFocused();
    await page.keyboard.press("ControlOrMeta+k");
    await page.keyboard.type("/x");
    await page.keyboard.press("Enter");
    await page.keyboard.press("ControlOrMeta+k");
    await expect(linkDialog(page)).toBeVisible();
    await audit();
    // The preview of the link under the caret (inside it; at its end, typing goes on after the link).
    await page.keyboard.press("Escape");
    await page.keyboard.press("ArrowLeft");
    await page.keyboard.press("ArrowRight");
    await expect(page.getByRole("group", { name: "Link" })).toBeVisible();
    await audit();
  });
}

// Spec: ADR-0037, parity review C5: a click in a link shows it; the link field opens under the
// text, away from the block toolbar, and the text being linked stays marked.
test("Mod-k opens under the selection and keeps the selected text marked", async ({ page }) => {
  await selectBack(page, 5);
  await page.keyboard.press("ControlOrMeta+k");
  await placed(page);
  const popover = await boxOf(linkDialog(page));
  const word = await boxOf(editor(page).locator(".rubrel-link-target"));
  await expect(editor(page).locator(".rubrel-link-target")).toHaveText("world");
  expect(popover.y).toBeGreaterThanOrEqual(word.y + word.height);
  const bar = await boxOf(toolbar(page));
  expect(popover.y).toBeGreaterThanOrEqual(bar.y + bar.height);
  await expect(linkDialog(page).getByLabel("Link address")).toHaveAttribute("placeholder", /.+/);
  await page.keyboard.press("Escape");
  await expect(editor(page).locator(".rubrel-link-target")).toHaveCount(0);
});

test("a click in a link shows its address, with edit and remove", async ({ page }) => {
  await selectBack(page, 5);
  await page.keyboard.press("ControlOrMeta+k");
  await page.keyboard.type("example.com");
  await page.keyboard.press("Enter");
  const preview = page.getByRole("group", { name: "Link" });
  // Typing after the link shows nothing; a click in the link shows the preview.
  await page.keyboard.press("End");
  await expect(preview).toHaveCount(0);
  await editor(page).locator("a").click();
  await expect(preview.getByRole("link", { name: "https://example.com" })).toHaveAttribute(
    "href",
    "https://example.com",
  );
  await preview.getByRole("button", { name: "Edit link" }).click();
  await expect(linkDialog(page).getByLabel("Link address")).toHaveValue("https://example.com");
  await page.keyboard.press("Escape");
  await expect(linkDialog(page)).toHaveCount(0);
  await page.keyboard.press("ArrowLeft");
  await expect(preview).toBeVisible();
  await preview.getByRole("button", { name: "Remove link" }).click();
  await expect(editor(page).locator("a")).toHaveCount(0);
  await expect(preview).toHaveCount(0);
  await expect(editor(page)).toHaveText("Hello brave world");
});
