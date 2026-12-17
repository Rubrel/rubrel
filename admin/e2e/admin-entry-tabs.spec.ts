import { expect, test, type Page } from "@playwright/test";
import { entryOf, fakeApi } from "./admin-api";
import { noSeriousViolation } from "./axe";
import { openEntryTab } from "./entry-tab";

// Spec: F-EDIT-01, F-EDIT-04, F-SEO-01, ADR-0037, ADR-0046: the editor's sidebar has two tabs, the
// entry's (fields, search and sharing, languages, templates) and the block's. Under the title only the
// title remains.

async function open(page: Page) {
  const api = await fakeApi(page, { entries: [entryOf("Hello")] });
  await page.goto("/admin/#/collections/articles/e1");
  await expect(page.getByRole("textbox", { name: "Content" })).toBeVisible();
  return api;
}

const tab = (page: Page, name: "Entry" | "Block") => page.getByRole("tab", { name: new RegExp(`^${name}`) });

test("the fields and the search settings are in the sidebar, not under the title", async ({ page }) => {
  await open(page);
  await expect(tab(page, "Entry")).toHaveAttribute("aria-selected", "true");
  const sidebar = page.getByRole("complementary");
  await expect(sidebar.getByRole("heading", { name: "Entry fields" })).toBeVisible();
  await expect(sidebar.getByText("Search and sharing")).toBeVisible();
  await expect(page.locator(".admin-entry-head").getByText("Entry fields")).toHaveCount(0);
  await expect(page.locator(".admin-entry-head").getByText("Search and sharing")).toHaveCount(0);
  await noSeriousViolation(page);
});

test("the block's tab comes with the caret, and the entry's tab keeps what was typed", async ({ page }) => {
  const api = await open(page);
  await page.getByLabel("Summary").fill("Short");
  await tab(page, "Block").click();
  await expect(page.getByText("Select a block to edit its settings.")).toBeVisible();
  await tab(page, "Entry").click();
  await expect(page.getByLabel("Summary")).toHaveValue("Short");
  // Closing and opening the sidebar does not bring back the entry as it was loaded.
  await page.getByRole("button", { name: "Close settings" }).click();
  await page.getByRole("button", { name: "Settings", exact: true }).click();
  await expect(page.getByLabel("Summary")).toHaveValue("Short");
  await expect.poll(() => api.entries[0]?.data.summary).toBe("Short");

  // Typing in the text brings the block's tab, and the text keeps the focus.
  await page.getByRole("textbox", { name: "Content" }).click();
  await expect(tab(page, "Block")).toHaveAttribute("aria-selected", "true");
  await expect(page.getByRole("textbox", { name: "Content" })).toBeFocused();
});

test("the tab chosen by hand is the one the next entry opens on", async ({ page }) => {
  await open(page);
  await tab(page, "Block").click();
  await page.reload();
  await expect(tab(page, "Block")).toHaveAttribute("aria-selected", "true");
});

test("a shortcut and a command of the palette open the entry's tab", async ({ page }) => {
  await open(page);
  await page.getByRole("button", { name: "Close settings" }).click();
  await page.getByRole("textbox", { name: "Content" }).click();
  await page.keyboard.press("Shift+Alt+KeyE");
  await expect(tab(page, "Entry")).toBeFocused();
  await expect(tab(page, "Entry")).toHaveAttribute("aria-selected", "true");

  await tab(page, "Block").click();
  await page.getByRole("button", { name: /^Search/ }).click();
  await page.getByRole("option", { name: "Open the entry's settings" }).click();
  await expect(tab(page, "Entry")).toBeFocused();
});

test("a publish the server refuses for a field opens the entry's tab on it", async ({ page }) => {
  await open(page);
  await page.route("**/api/v1/collections/articles/entries/e1/publish", (route) =>
    route.fulfill({
      status: 422,
      json: {
        title: "Unprocessable Entity",
        detail: "validation failed",
        errors: [{ pointer: "/data/summary", detail: "is too long" }],
      },
    }),
  );
  await tab(page, "Block").click();
  await page.getByRole("button", { name: "Publish", exact: true }).click();
  await page.getByRole("dialog").getByRole("button", { name: "Publish now" }).click();
  await expect(page.getByRole("dialog")).toHaveCount(0);
  await expect(tab(page, "Entry")).toHaveAttribute("aria-selected", "true");
  await expect(page.getByLabel("Summary")).toBeFocused();
  await expect(page.getByLabel("Summary")).toHaveAttribute("aria-invalid", "true");
  await expect(tab(page, "Entry")).toContainText("1");
  await expect(page.getByRole("alert").filter({ hasText: "is too long" }).first()).toBeVisible();
  await noSeriousViolation(page);
});

test("the sidebar is closed on a phone and the entry's tab opens from the bar", async ({ page }) => {
  await page.setViewportSize({ width: 390, height: 800 });
  await open(page);
  await expect(page.getByRole("tab", { name: /^Entry/ })).toHaveCount(0);
  await openEntryTab(page);
  await expect(page.getByRole("heading", { name: "Entry fields" })).toBeVisible();
  expect(
    await page.evaluate(() => document.documentElement.scrollWidth - window.innerWidth),
  ).toBeLessThanOrEqual(0);
  await noSeriousViolation(page);
});

for (const scheme of ["light", "dark"] as const) {
  test(`the entry's tab passes axe (${scheme})`, async ({ page }) => {
    await page.emulateMedia({ colorScheme: scheme });
    await open(page);
    if (scheme === "dark") await page.evaluate(() => document.documentElement.classList.add("dark"));
    await page.getByText("Search and sharing").click();
    await noSeriousViolation(page);
  });
}
