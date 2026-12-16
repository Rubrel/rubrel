import { expect, test, type Page } from "@playwright/test";
import { noSeriousViolation } from "./axe";

// Spec: ADR-0037, K9 of docs/specs/Editor-Gutenberg-parity.md (G1 to G7, G9 to G11): writing modes,
// the Markdown and JSON views and the preferences dialog, from the options menu.
const editor = (page: Page) => page.getByRole("textbox", { name: "Content" });
const workspace = (page: Page) => page.locator(".rubrel-workspace");

async function menu(page: Page) {
  await page.getByRole("button", { name: "Editor options" }).click();
  const list = page.getByRole("menu", { name: "Editor options" });
  await expect(list.getByRole("menuitemcheckbox", { name: "Spotlight" })).toBeVisible();
  return list;
}

test.beforeEach(async ({ page }) => {
  await page.goto("/?demo=empty");
  await editor(page).click();
  await page.keyboard.type("One");
  await page.keyboard.press("Enter");
  await page.keyboard.type("Two");
});

test("spotlight dims the other blocks, distraction free hides the chrome until focus", async ({ page }) => {
  await (await menu(page)).getByRole("menuitemcheckbox", { name: "Spotlight" }).click();
  await expect(workspace(page)).toHaveAttribute("data-spotlight", "true");
  await expect(editor(page).locator("p").first()).toHaveCSS("opacity", "0.3");
  await expect(editor(page).locator("p").nth(1)).toHaveCSS("opacity", "1");
  await page.getByRole("menuitemcheckbox", { name: "Distraction free" }).click();
  await expect(workspace(page)).toHaveAttribute("data-distraction-free", "true");
  await page.keyboard.press("Escape");
  await editor(page).click();
  await expect(page.locator(".rubrel-top-bar")).toHaveCSS("opacity", "0");
  // Focus in the bar brings it back, so the menu stays reachable by keyboard.
  await page.getByRole("button", { name: "Editor options" }).focus();
  await expect(page.locator(".rubrel-top-bar")).toHaveCSS("opacity", "1");
  // Kept for the next visit.
  await page.reload();
  await expect(workspace(page)).toHaveAttribute("data-spotlight", "true");
});

test("top toolbar mode docks the block toolbar at the top of the page", async ({ page }) => {
  await (await menu(page)).getByRole("menuitemcheckbox", { name: "Top toolbar" }).click();
  await page.keyboard.press("Escape");
  await page.keyboard.press("Alt+F10");
  const bar = page.getByRole("toolbar", { name: / block tools$/ });
  await expect(bar).toBeVisible();
  const canvas = page.locator(".rubrel-canvas");
  await expect
    .poll(async () => ((await bar.boundingBox())?.y ?? 99) - ((await canvas.boundingBox())?.y ?? 0))
    .toBeLessThan(8);
});

test("the Markdown and JSON views show the entry, read-only, and lead back", async ({ page }) => {
  await (await menu(page)).getByRole("menuitemradio", { name: "Markdown" }).click();
  const text = page.getByRole("textbox", { name: "Markdown of the entry" });
  await expect(text).toHaveValue(/One\s+Two/);
  await expect(text).toHaveJSProperty("readOnly", true);
  await noSeriousViolation(page);
  await (await menu(page)).getByRole("menuitemradio", { name: "JSON" }).click();
  await expect(page.getByRole("textbox", { name: "JSON of the entry" })).toHaveValue(/"type": "paragraph"/);
  await page.getByRole("button", { name: "Back to the visual editor" }).click();
  await expect(editor(page)).toBeVisible();
});

test("preferences: block path, list view, labels and hidden blocks, at 390 px too", async ({ page }) => {
  await (await menu(page)).getByRole("menuitem", { name: "Preferences" }).click();
  const dialog = page.getByRole("dialog", { name: "Preferences" });
  await expect(dialog).toBeVisible();
  await dialog.getByLabel("Show the block path").uncheck();
  await dialog.getByLabel("Keep the list view open").check();
  await dialog.getByLabel("Quote", { exact: true }).uncheck();
  await dialog.getByLabel("Show names on the top bar's buttons").check();
  await page.setViewportSize({ width: 390, height: 800 });
  await noSeriousViolation(page);
  await dialog.getByRole("button", { name: "Close" }).click();
  await expect(page.getByRole("toolbar", { name: "Block path" })).toHaveCount(0);
  await page.reload();
  await editor(page).click();
  // A phone keeps the page: the list view would cover it.
  await expect(page.getByRole("region", { name: "Document overview" })).toHaveCount(0);
  await page.keyboard.type("/quo");
  await expect(page.getByRole("option", { name: /Quote/ })).toHaveCount(0);
});

test("the list view preference opens the overview at once on a wide screen", async ({ page }) => {
  await page.addInitScript(() =>
    localStorage.setItem("rubrel.editor.preferences", JSON.stringify({ listView: true })),
  );
  await page.goto("/?demo=empty");
  await expect(page.getByRole("region", { name: "Document overview" })).toBeVisible();
});
