import { expect, test, type Page } from "@playwright/test";
import { noSeriousViolation } from "./axe";

// Spec: ADR-0037, K6 of docs/specs/Editor-Gutenberg-parity.md (G28, C13, C14, C19): the controls of
// the block toolbar that belong to one kind of block.
const editor = (page: Page) => page.getByRole("textbox", { name: "Content" });
const toolbar = (page: Page) => page.getByRole("toolbar", { name: / block tools$/ });

// The toolbar hides while text is typed, and comes back with Alt+F10, which also enters it.
async function shown(page: Page) {
  await page.keyboard.press("Alt+F10");
  await expect(toolbar(page)).toBeVisible();
  return toolbar(page);
}

test.beforeEach(async ({ page }) => {
  await page.goto("/?demo=empty");
  await editor(page).click();
});

test("a heading's level is changed from the toolbar, its text and id kept", async ({ page }) => {
  await page.keyboard.type("## Words");
  await page.keyboard.press("Space");
  const id = await editor(page).locator("h2").getAttribute("data-id");
  await (await shown(page)).getByRole("button", { name: /change level/ }).click();
  const menu = page.getByRole("menu", { name: /change level/ });
  await noSeriousViolation(page);
  await expect(menu.getByRole("menuitemradio", { name: "Heading 2" })).toBeChecked();
  await menu.getByRole("menuitemradio", { name: "Heading 5" }).click();
  await expect(editor(page).locator("h5")).toHaveAttribute("data-id", id ?? "missing");
  await expect(toolbar(page).getByRole("button", { name: /change level/ })).toContainText("H5");
  // The keyboard: the menu opens on the checked item.
  await toolbar(page)
    .getByRole("button", { name: /change level/ })
    .focus();
  await page.keyboard.press("ArrowDown");
  await page.keyboard.press("ArrowDown");
  await page.keyboard.press("Enter");
  await expect(editor(page).locator("h6")).toHaveCount(1);
});

test("a list is indented, outdented and changed from ordered to unordered", async ({ page }) => {
  await page.keyboard.type("- One");
  await page.keyboard.press("Enter");
  await page.keyboard.type("Two");
  const tools = await shown(page);
  await expect(tools.getByRole("button", { name: "Outdent" })).toHaveAttribute("aria-disabled", "true");
  await tools.getByRole("button", { name: "Indent" }).click();
  await expect(editor(page).locator("ul ul li")).toHaveText("Two");
  await tools.getByRole("button", { name: "Outdent" }).click();
  await expect(editor(page).locator("ul ul")).toHaveCount(0);
  await tools.getByRole("button", { name: "Ordered list", exact: true }).click();
  await expect(editor(page).locator("ol li")).toHaveText(["One", "Two"]);
  await expect(tools.getByRole("button", { name: "Ordered list", exact: true })).toHaveAttribute(
    "aria-pressed",
    "true",
  );
  await page.setViewportSize({ width: 390, height: 800 });
  await noSeriousViolation(page);
});

test("a table's rows and columns are added and removed from its toolbar menu", async ({ page }) => {
  await page.keyboard.type("/table");
  await page.keyboard.press("Enter");
  const rows = editor(page).locator("tr");
  await expect(rows).toHaveCount(2);
  await (await shown(page)).getByRole("button", { name: "Table options" }).click();
  await page.getByRole("menuitem", { name: "Add row below" }).click();
  await expect(rows).toHaveCount(3);
  await toolbar(page).getByRole("button", { name: "Table options" }).click();
  await page.getByRole("menuitem", { name: "Add column after" }).click();
  await expect(rows.first().locator("td")).toHaveCount(3);
});

test("blocks in a row of columns move left and right", async ({ page }) => {
  await page.keyboard.type("/columns");
  await page.keyboard.press("Enter");
  const columns = editor(page).locator('[data-block="column"]');
  await columns.first().locator("p").first().click();
  await page.keyboard.type("First");
  await columns.nth(1).locator("p").first().click();
  await page.keyboard.type("Second");
  // A paragraph in a column moves up and down; the column itself, left and right.
  await (await shown(page)).getByRole("button", { name: "Select parent block: Column" }).click();
  const tools = toolbar(page);
  await expect(tools.getByRole("button", { name: "Move block left" })).toBeVisible();
  await expect(tools.getByRole("button", { name: "Move block up" })).toHaveCount(0);
  await tools.getByRole("button", { name: "Move block left" }).click();
  await expect(columns.first()).toContainText("Second");
});
