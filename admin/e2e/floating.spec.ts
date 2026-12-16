import { expect, test, type Locator, type Page } from "@playwright/test";

// Spec: ADR-0037 and ADR-0042: every floating surface stays inside the window, wherever it opens.
const VIEWPORTS = [
  { width: 1440, height: 900 },
  { width: 1280, height: 720 },
  { width: 390, height: 844 },
];

const editor = (page: Page) => page.getByRole("textbox", { name: "Content" });
const last = (page: Page) => editor(page).locator("p").last();

async function expectInside(page: Page, surface: Locator) {
  await expect(surface).toBeVisible();
  const view = page.viewportSize() as { width: number; height: number };
  await expect
    .poll(async () => {
      const box = await surface.boundingBox();
      if (!box) return "no box";
      const out = [
        box.x < -0.5 && `left ${box.x}`,
        box.y < -0.5 && `top ${box.y}`,
        box.x + box.width > view.width + 0.5 && `right ${box.x + box.width}`,
        box.y + box.height > view.height + 0.5 && `bottom ${box.y + box.height}`,
      ].filter(Boolean);
      return out.join(", ") || "inside";
    })
    .toBe("inside");
}

// The page with enough paragraphs that the last one is at the foot of the window.
async function fill(page: Page, { close = true } = {}) {
  await page.goto("/?demo=empty");
  await editor(page).click();
  const inspector = page.getByRole("button", { name: "Close settings" });
  if (close && (page.viewportSize()?.width ?? 0) < 480 && (await inspector.count())) await inspector.click();
  await editor(page).click();
  for (let line = 0; line < 24; line++) {
    await page.keyboard.type(`Line ${line}`);
    await page.keyboard.press("Enter");
  }
}

// Scrolls the canvas so the block under test sits at the top or the foot of the window.
const scrollTo = (block: Locator, where: "start" | "end") =>
  block.evaluate((element, at) => element.scrollIntoView({ block: at }), where);

for (const viewport of VIEWPORTS) {
  test.describe(`${viewport.width}x${viewport.height}`, () => {
    test.use({ viewport });

    test("the slash menu, at the foot and at the top, keeps its active option in sight", async ({ page }) => {
      await fill(page);
      await page.keyboard.type("/");
      const menu = page.getByRole("listbox", { name: "Insert a block" });
      await expectInside(page, menu);
      await page.keyboard.press("ArrowUp");
      await expectInside(page, menu.getByRole("option", { selected: true }));
      await scrollTo(last(page), "start");
      await expectInside(page, menu);
      await page.keyboard.press("ArrowDown");
      await expectInside(page, menu.getByRole("option", { selected: true }));
    });

    test("the quick inserter under the last block", async ({ page }) => {
      await fill(page);
      await page.mouse.move(10, 10);
      await last(page).click();
      await page.getByRole("button", { name: "Add a block below" }).click();
      const dialog = page.getByRole("dialog", { name: "Add block" });
      await expectInside(page, dialog);
      await expectInside(page, dialog.getByRole("button", { name: "Browse all" }));
      await expect(dialog.getByRole("combobox")).toBeFocused();
      await page.keyboard.press("ArrowUp");
      await expectInside(page, dialog.getByRole("option", { selected: true }));
    });

    test("the toolbar of a rich text region and its link form", async ({ page }) => {
      await fill(page);
      await page.keyboard.type("/hero");
      await page.keyboard.press("Enter");
      const intro = editor(page).getByRole("textbox", { name: "Introduction" });
      await intro.click();
      await page.keyboard.type("docs");
      const toolbar = page.getByRole("toolbar", { name: "Text formatting" }).last();
      await expectInside(page, toolbar);
      await scrollTo(intro, "start");
      await expectInside(page, toolbar);
      await page.keyboard.press("ControlOrMeta+a");
      await page.keyboard.press("ControlOrMeta+k");
      await expectInside(page, page.getByRole("dialog", { name: "Link" }));
    });

    test("the block toolbar and its menus, at the top and the foot", async ({ page }) => {
      await fill(page);
      const toolbar = page.getByRole("toolbar", { name: "Paragraph block tools" });
      for (const where of ["start", "end"] as const) {
        const block = editor(page).locator("p").nth(12);
        await scrollTo(block, where);
        await block.click();
        await expectInside(page, toolbar);
        for (const name of [/change block type/, "Align text", "More formatting", "Options"]) {
          await toolbar.getByRole("button", { name }).click();
          await expectInside(page, page.getByRole("menu"));
          await page.keyboard.press("End");
          await expectInside(page, page.locator("[role^=menuitem]:focus"));
          await page.keyboard.press("Escape");
          await expect(page.getByRole("menu")).toBeHidden();
        }
      }
    });

    test("the right-click menu in each corner", async ({ page }) => {
      await fill(page);
      for (const x of [2, viewport.width - 2])
        for (const y of [2, viewport.height - 2]) {
          await last(page).evaluate(
            (element, at) =>
              element.dispatchEvent(
                new MouseEvent("contextmenu", {
                  bubbles: true,
                  cancelable: true,
                  clientX: at.x,
                  clientY: at.y,
                }),
              ),
            { x, y },
          );
          await expectInside(page, page.getByRole("menu"));
          await page.keyboard.press("Escape");
        }
    });

    test("the link popover at the foot and the top", async ({ page }) => {
      await fill(page);
      await page.keyboard.type("A link at the very end of a rather long line of text");
      await page.keyboard.press("ControlOrMeta+k");
      const popover = page.getByRole("dialog", { name: "Link" });
      await expectInside(page, popover);
      await expect(popover.getByRole("textbox", { name: "Link address" })).toBeFocused();
      await scrollTo(last(page), "start");
      await expectInside(page, popover);
    });

    test("the editor options menu and the top bar tooltips", async ({ page }) => {
      await page.goto("/?demo=empty");
      const bar = page.getByRole("toolbar", { name: "Editor tools" });
      for (const button of await bar.locator(".rubrel-tip-host > button").all()) {
        if (!(await button.isVisible())) continue;
        await button.focus();
        await page.keyboard.press("Shift+Tab");
        await page.keyboard.press("Tab");
        const tip = button.locator("xpath=..").locator(".rubrel-tip-box");
        if (await tip.isVisible()) await expectInside(page, tip);
      }
      await bar.getByRole("button", { name: "Editor options" }).click();
      await expectInside(page, page.getByRole("menu"));
    });

    test("a style panel's options menu at the foot of the sidebar", async ({ page }) => {
      await page.goto("/?demo=empty");
      await editor(page).click();
      await page.keyboard.type("Words");
      const inspector = page.getByRole("complementary", { name: "Paragraph settings" });
      if (!(await inspector.isVisible()))
        await page.getByRole("button", { name: "Settings", exact: true }).click();
      await inspector.getByRole("tab", { name: "Styles" }).click();
      const trigger = inspector.getByRole("button", { name: "Dimensions options" });
      for (const where of ["end", "start"] as const) {
        await scrollTo(trigger, where);
        await trigger.click();
        await expectInside(page, page.getByRole("menu"));
        await page.keyboard.press("End");
        await expectInside(page, page.locator("[role^=menuitem]:focus"));
        await page.keyboard.press("Escape");
      }
    });

    test("the list view's row menu and the shortcuts dialog", async ({ page }) => {
      await fill(page, { close: true });
      await page.getByRole("button", { name: "Document overview" }).click();
      const row = page.getByRole("treeitem").last();
      await scrollTo(row, "end");
      await row.click({ button: "right" });
      await expectInside(page, page.getByRole("menu"));
      await page.keyboard.press("Escape");
      await page.getByRole("button", { name: "Editor options" }).click();
      await page.getByRole("menuitem", { name: /Keyboard shortcuts/ }).click();
      await expectInside(page, page.getByRole("dialog", { name: "Keyboard shortcuts" }));
    });
  });
}

// A short window: a menu taller than the room scrolls inside itself, the focused item in sight.
test.describe("a short window", () => {
  test.use({ viewport: { width: 900, height: 320 } });

  test("the block menu is capped and scrolls", async ({ page }) => {
    await page.goto("/?demo=empty");
    await editor(page).click();
    await page.keyboard.type("Words");
    await editor(page).locator("p").first().click({ button: "right" });
    const menu = page.getByRole("menu");
    await expectInside(page, menu);
    expect(await menu.evaluate((element) => element.scrollHeight > element.clientHeight)).toBe(true);
    await page.keyboard.press("End");
    await expectInside(page, page.locator("[role^=menuitem]:focus"));
  });
});
