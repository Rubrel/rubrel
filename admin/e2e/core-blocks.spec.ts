import AxeBuilder from "@axe-core/playwright";
import { expect, test, type Locator, type Page } from "@playwright/test";

// Spec: ADR-0037; lot E of docs/specs/Editor-Gutenberg-parity.md (table, buttons, details, spacer):
// each block is inserted and edited with the mouse and with the keyboard alone.
const editor = (page: Page) => page.getByRole("textbox", { name: "Content" });
const inspector = (page: Page, block: string) =>
  page.getByRole("complementary", { name: `${block} settings` });

async function insert(page: Page, query: string) {
  await page.keyboard.type(`/${query}`);
  await page.keyboard.press("Enter");
}

// Keyboard-only path to a control: Tab until it has focus, as a keyboard user would.
async function tabTo(page: Page, target: Locator) {
  for (let i = 0; i < 30; i++) {
    await page.keyboard.press("Tab");
    if (await target.evaluate((element) => element === document.activeElement)) return;
  }
  throw new Error("control not reached with Tab");
}

const cells = (table: Locator) =>
  table
    .locator("tr")
    .evaluateAll((rows) =>
      rows.map((row) => Array.from(row.querySelectorAll("td"), (cell) => cell.textContent)),
    );

test.beforeEach(async ({ page }) => {
  await page.goto("/?demo=empty");
  await editor(page).click();
});

test("table: typing, Tab between cells, a new row from the last cell, Enter as a line break", async ({
  page,
}) => {
  await insert(page, "table");
  const table = editor(page).locator('[data-block="table"]');
  await expect(table.locator("tr")).toHaveCount(2);
  for (const text of ["Item", "Price", "Brick", "2"]) {
    await page.keyboard.type(text);
    await page.keyboard.press("Tab");
  }
  // Tab in the last cell added a row.
  await page.keyboard.type("Lime");
  expect(await cells(table)).toEqual([
    ["Item", "Price"],
    ["Brick", "2"],
    ["Lime", ""],
  ]);
  // Shift+Tab selects the previous cell's text: typing replaces it.
  await page.keyboard.press("Shift+Tab");
  await page.keyboard.type("3");
  await page.keyboard.press("Enter");
  await page.keyboard.type("each");
  await expect(table.locator("tr").nth(1).locator("td")).toHaveCount(2);
  await expect(table.locator("tr").nth(1).locator("td br")).toHaveCount(1);
  // Backspace at the start of a cell never merges it with the previous one.
  await page.keyboard.press("Tab");
  await page.keyboard.press("Home");
  await page.keyboard.press("Backspace");
  await expect(table.locator("tr").nth(2).locator("td")).toHaveText(["Lime", ""]);
  await expect(table.locator("tr").nth(1).locator("td")).toHaveText(["Brick", "3each"]);
  // The cursor in a cell makes the table the current block.
  await expect(inspector(page, "Table")).toBeVisible();
  // The arrow keys move up and down a column, then out of the table: the keyboard is never trapped.
  await page.keyboard.press("ArrowUp");
  await page.keyboard.type("+");
  await expect(table.locator("tr").nth(1).locator("td")).toHaveText(["Brick+", "3each"]);
  await page.keyboard.press("ArrowDown");
  await page.keyboard.press("ArrowDown");
  await page.keyboard.type("After");
  await expect(table).not.toContainText("After");
  await expect(editor(page).locator("p").last()).toHaveText("After");
});

test("table: rows, columns, header and caption from the inspector with the mouse", async ({ page }) => {
  await insert(page, "table");
  const table = editor(page).locator('[data-block="table"]');
  await table.locator("td").first().click();
  const settings = inspector(page, "Table");
  await expect(settings).toContainText("2 rows, 2 columns");
  await settings.getByRole("button", { name: "Add column after" }).click();
  await settings.getByRole("button", { name: "Add row below" }).click();
  await expect(settings).toContainText("3 rows, 3 columns");
  await expect(table.locator("tr").nth(2).locator("td")).toHaveCount(3);
  await settings.getByRole("button", { name: "Remove column" }).click();
  await settings.getByRole("button", { name: "Remove row" }).click();
  await settings.getByRole("button", { name: "Remove row" }).click();
  await expect(settings.getByRole("button", { name: "Remove row" })).toBeDisabled();
  await expect(table.locator("tr")).toHaveCount(1);

  await settings.getByLabel("Header row").uncheck();
  await settings.getByLabel("Caption").fill("Prices in 2026");
  await expect(table).toHaveAttribute("data-header-row", "false");
  await expect(table).toHaveAttribute("data-caption", "Prices in 2026");
  // The block toolbar moves the whole table, never a row or a cell.
  await expect(page.getByRole("toolbar", { name: "Table block tools" })).toBeAttached();
});

test("table: rows, columns and header row from the inspector with the keyboard alone", async ({ page }) => {
  await insert(page, "table");
  const table = editor(page).locator('[data-block="table"]');
  // From the cell to the block toolbar (Alt+F10), then on with Tab to the table's settings.
  await page.keyboard.press("Alt+F10");
  const settings = inspector(page, "Table");
  await tabTo(page, settings.getByRole("button", { name: "Add column after" }));
  await page.keyboard.press("Enter");
  await expect(table.locator("tr").first().locator("td")).toHaveCount(3);
  await tabTo(page, settings.getByLabel("Header row"));
  await page.keyboard.press("Space");
  await expect(table).toHaveAttribute("data-header-row", "false");
});

test("table: a table pasted from a spreadsheet keeps its cells", async ({ page }) => {
  await page.evaluate(() => {
    const data = new DataTransfer();
    data.setData(
      "text/html",
      "<table><tr><td><p>a</p></td><td>b</td></tr><tr><td>c</td><td>d</td></tr></table>",
    );
    document
      .querySelector('[role="textbox"]')
      ?.dispatchEvent(new ClipboardEvent("paste", { clipboardData: data, bubbles: true, cancelable: true }));
  });
  const table = editor(page).locator('[data-block="table"]');
  await expect(table).toHaveCount(1);
  expect(await cells(table)).toEqual([
    ["a", "b"],
    ["c", "d"],
  ]);
});

test("buttons: labels typed in place, Enter adds a button, links checked by safeUrl", async ({ page }) => {
  await insert(page, "buttons");
  const buttons = editor(page).locator('[data-block="buttons"]');
  await page.keyboard.type("Visit");
  await page.keyboard.press("Enter");
  await page.keyboard.type("Read more");
  const button = buttons.locator('[data-block="button"]');
  await expect(button).toHaveText(["Visit", "Read more"]);
  // Backspace in an empty button removes it.
  await page.keyboard.press("Enter");
  await expect(button).toHaveCount(3);
  await page.keyboard.press("Backspace");
  await expect(button).toHaveText(["Visit", "Read more"]);

  // Mouse: click the first label, then edit its settings.
  await button.first().click();
  const settings = inspector(page, "Button");
  const link = settings.getByLabel("Link");
  await link.fill("javascript:alert(1)");
  await expect(link).toHaveAttribute("aria-invalid", "true");
  await expect(settings).toContainText("this one will be left out");
  await expect(button.first()).not.toHaveAttribute("data-url");
  await link.fill("https://example.test/visit");
  await expect(link).not.toHaveAttribute("aria-invalid");
  await settings.getByLabel("Open in a new tab").check();
  await expect(button.first()).toHaveAttribute("data-url", "https://example.test/visit");
  // The button's style is picked in the Styles tab, from the theme's block styles.
  await settings.getByRole("tab", { name: "Styles" }).click();
  await settings.getByRole("radio", { name: /Outline/ }).click();
  await expect(button.first()).toHaveClass(/rubrel-style-outline/);
  await settings.getByRole("tab", { name: "Settings" }).click();
  await expect(button.first()).toHaveAttribute("data-new-tab", "true");

  // Keyboard: from the second label to its link field with Tab.
  await button.nth(1).click();
  await page.keyboard.press("End");
  await tabTo(page, settings.getByLabel("Link"));
  await page.keyboard.type("/read");
  await expect(button.nth(1)).toHaveAttribute("data-url", "/read");
});

// Spec: ADR-0037, parity review C20: the toolbar link button and Mod-k set a button's address.
test("buttons: the link button and Mod-k edit the button's address", async ({ page }) => {
  await insert(page, "buttons");
  await page.keyboard.type("Visit");
  const button = editor(page).locator('[data-block="button"]');
  await page.mouse.move(5, 5);
  const toolbar = page.getByRole("toolbar", { name: /block tools$/ });
  // The label takes no formatting: only the link is offered.
  await expect(toolbar.getByRole("button", { name: "Bold" })).toHaveCount(0);
  await toolbar.getByRole("button", { name: "Link" }).click();
  const popover = page.getByRole("dialog", { name: "Link" });
  await popover.getByRole("textbox").fill("example.test/visit");
  await popover.getByRole("textbox").press("Enter");
  await expect(button).toHaveAttribute("data-url", "https://example.test/visit");
  await expect(button).toHaveText("Visit");
  await expect(inspector(page, "Button").getByLabel("Link")).toHaveValue("https://example.test/visit");

  await page.keyboard.press("ControlOrMeta+k");
  await expect(popover.getByRole("textbox")).toHaveValue("https://example.test/visit");
  await popover.getByRole("button", { name: "Remove link" }).click();
  await expect(button).not.toHaveAttribute("data-url");
});

test("details: summary and open state from the inspector, content typed in place", async ({ page }) => {
  await insert(page, "details");
  const details = editor(page).locator('[data-block="details"]');
  await page.keyboard.type("Two working days.");
  await expect(details.locator("p")).toHaveText("Two working days.");

  // Keyboard: Tab to the parent's settings, then to its summary.
  await tabTo(page, page.getByRole("button", { name: "Edit Details settings" }));
  await page.keyboard.press("Enter");
  // The button selects the details and returns the focus to the editor.
  await expect(editor(page)).toBeFocused();
  const settings = inspector(page, "Details");
  await tabTo(page, settings.getByLabel("Summary"));
  await page.keyboard.type("Shipping times");
  await expect(details).toHaveAttribute("data-summary", "Shipping times");

  // Mouse.
  await settings.getByLabel("Open by default").check();
  await expect(details).toHaveAttribute("data-open", "true");
});

test("callout: tone and title from the inspector, content typed in place", async ({ page }) => {
  await insert(page, "callout");
  const callout = editor(page).locator('[data-block="callout"]');
  await expect(callout).toHaveAttribute("data-tone", "note");
  await page.keyboard.type("Save your work.");
  await expect(callout.locator("p")).toHaveText("Save your work.");

  // Keyboard: Tab to the parent's settings, then to its title, shown above the content.
  await tabTo(page, page.getByRole("button", { name: "Edit Callout settings" }));
  await page.keyboard.press("Enter");
  const settings = inspector(page, "Callout");
  await tabTo(page, settings.getByLabel("Title"));
  await page.keyboard.type("Before you start");
  expect(await callout.evaluate((block) => getComputedStyle(block, "::after").content)).toBe(
    '"Before you start"',
  );

  // Mouse.
  await settings.getByRole("radio", { name: "Warning" }).click();
  await expect(callout).toHaveAttribute("data-tone", "warning");
});

test("spacer: a theme spacing step, chosen with the mouse or the keyboard", async ({ page }) => {
  await insert(page, "spacer");
  const spacer = editor(page).locator('[data-block="spacer"]');
  await expect(spacer).toHaveAttribute("data-height", "space-8");
  const before = (await spacer.boundingBox())?.height ?? 0;

  await spacer.click();
  const settings = inspector(page, "Spacer");
  const height = settings.getByRole("radiogroup", { name: "Height" });
  await height.getByRole("radio", { name: "2XL" }).click();
  await expect(spacer).toHaveAttribute("data-height", "space-9");
  expect((await spacer.boundingBox())?.height ?? 0).toBeGreaterThan(before);

  // Keyboard: from the text after it, ArrowUp selects the spacer; Tab reaches its height.
  await editor(page).locator("p").last().click();
  await page.keyboard.press("ArrowUp");
  await expect(spacer).toHaveClass(/ProseMirror-selectednode/);
  await tabTo(page, height.getByRole("radio", { name: "2XL" }));
  await page.keyboard.press("Home");
  await page.keyboard.press("ArrowRight");
  await expect(spacer).toHaveAttribute("data-height", "space-4");
});

test("the new blocks and their settings have no serious or critical axe violation", async ({ page }) => {
  for (const block of ["table", "buttons", "details", "callout", "spacer"]) {
    await insert(page, block);
    await page.keyboard.type(block === "spacer" ? "" : "Text");
    // On to the empty paragraph after the new block.
    await editor(page).locator(":scope > p").last().click();
  }
  for (const block of ["table", "buttons", "button", "details", "callout", "spacer"]) {
    await expect(editor(page).locator(`[data-block="${block}"]`)).toHaveCount(1);
  }
  const audit = async () => {
    for (const theme of ["light", "dark"]) {
      await page.evaluate(
        (dark) => document.documentElement.classList.toggle("dark", dark),
        theme === "dark",
      );
      const results = await new AxeBuilder({ page })
        .withTags(["wcag2a", "wcag2aa", "wcag21a", "wcag21aa", "wcag22aa"])
        .analyze();
      const blocking = results.violations.filter((v) => v.impact === "serious" || v.impact === "critical");
      expect(blocking, JSON.stringify(blocking, null, 2)).toEqual([]);
    }
  };
  // The table's row and column controls on screen.
  await editor(page).locator('[data-block="table"] td').first().click();
  await expect(inspector(page, "Table").getByRole("button", { name: "Add row below" })).toBeVisible();
  await audit();
  // The warning of a link that will not be published on screen.
  await editor(page).locator('[data-block="button"]').click();
  await inspector(page, "Button").getByLabel("Link").fill("javascript:alert(1)");
  await expect(inspector(page, "Button")).toContainText("this one will be left out");
  await audit();
});
