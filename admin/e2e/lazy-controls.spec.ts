import { expect, test, type Page } from "@playwright/test";

// Spec: ADR-0037 (K0 of docs/specs/Editor-Gutenberg-parity.md): the controls shown after a
// selection (inspector form, text controls, toolbar menus, link popover) are a lazy chunk, loaded
// while the editor is idle, so they are there by the first click and nothing changes for editors.
const editor = (page: Page) => page.getByRole("textbox", { name: "Content" });
const controlsLoaded = (page: Page) =>
  page.evaluate(() =>
    performance
      .getEntriesByType("resource")
      .some((entry) => /\/assets\/controls-[^/]+\.js$/.test(entry.name)),
  );

test("the controls chunk loads while the editor is idle, before any selection", async ({ page }) => {
  await page.goto("/?demo=empty");
  await expect(editor(page)).toBeVisible();
  await expect.poll(() => controlsLoaded(page)).toBe(true);
});

test("text controls and the link field are there at the first selection, focus and Alt+F10 unchanged", async ({
  page,
}) => {
  await page.goto("/?demo=empty");
  await expect.poll(() => controlsLoaded(page)).toBe(true);
  await editor(page).click();
  await page.keyboard.type("Lazy words");
  const bar = page.getByRole("toolbar", { name: /block tools$/ });
  await page.keyboard.press("Alt+F10");
  await expect(bar.getByRole("button", { name: "Bold" })).toBeVisible();
  // One tab stop: the toolbar's first button holds it, the late-arriving controls do not.
  await expect(bar.locator('button[tabindex="0"]')).toHaveCount(1);
  await page.keyboard.press("End");
  await page.keyboard.press("ArrowLeft");
  await page.keyboard.press("ArrowLeft");
  await expect(bar.getByRole("button", { name: "Link" })).toBeFocused();
  await page.keyboard.press("Escape");
  await expect(editor(page)).toBeFocused();
  // The link field takes the focus at once: typed text goes into it, not into the document.
  for (let i = 0; i < 5; i++) await page.keyboard.press("Shift+ArrowLeft");
  await page.keyboard.press("ControlOrMeta+k");
  await page.keyboard.type("example.com");
  await expect(page.getByRole("dialog", { name: "Link" }).getByLabel("Link address")).toHaveValue(
    "example.com",
  );
  await expect(editor(page)).toHaveText("Lazy words");
});

// Markdown (the marked parser and the serializer) is a lazy chunk too: copying whole blocks puts
// Markdown on the clipboard once it is there, and a paste before it waits for it.
test("the Markdown chunk loads while the editor is idle; copied blocks are Markdown text", async ({
  page,
  context,
}) => {
  await context.grantPermissions(["clipboard-read", "clipboard-write"]);
  await page.goto("/?demo=empty");
  await expect
    .poll(() =>
      page.evaluate(() =>
        performance
          .getEntriesByType("resource")
          .some((entry) => /\/assets\/markdown-[^/]+\.js$/.test(entry.name)),
      ),
    )
    .toBe(true);
  await editor(page).click();
  await page.keyboard.type("## Title");
  await page.keyboard.press("Enter");
  await page.keyboard.type("Some ");
  await page.keyboard.press("ControlOrMeta+b");
  await page.keyboard.type("bold");
  await page.keyboard.press("Escape");
  await page.keyboard.press("Shift+ArrowUp");
  await page.keyboard.press("ControlOrMeta+c");
  await expect
    .poll(() => page.evaluate(() => navigator.clipboard.readText()))
    .toBe("## Title\n\nSome **bold**");
});

// Spec: ADR-0042, milestone 1 of docs/specs/Block-styles.md: the inspector is a lazy chunk fetched
// with the editor, and nothing changes for editors.
test("the inspector comes in its own chunk and edits the selected block as before", async ({ page }) => {
  await page.goto("/?demo=empty");
  await expect
    .poll(() =>
      page.evaluate(() =>
        performance
          .getEntriesByType("resource")
          .some((entry) => /\/assets\/Inspector-[^/]+\.js$/.test(entry.name)),
      ),
    )
    .toBe(true);
  await editor(page).click();
  await page.keyboard.type("/hero");
  await page.keyboard.press("Enter");
  const hero = editor(page).locator('[data-block="hero"]');
  await hero.click();
  const inspector = page.getByRole("complementary", { name: "Hero settings" });
  await expect(inspector.getByLabel("Button link")).toBeVisible();
  // The hero supports styles: the Settings and Styles tabs show, and the Styles chunk arrives.
  await expect(inspector.getByRole("tablist", { name: "Inspector sections" })).toBeVisible();
  await inspector.getByRole("tab", { name: "Styles" }).click();
  await expect(inspector.getByRole("region", { name: "Dimensions" })).toBeVisible();
});
