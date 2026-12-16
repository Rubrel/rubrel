import { expect, test, type Page } from "@playwright/test";
import { ARTICLES, entryOf, fakeApi } from "./admin-api";
import { noSeriousViolation } from "./axe";

// Spec: F-CONT-07, ADR-0055: menus and global content, from the keyboard.

const HEADER = {
  handle: "header",
  name: "Header",
  kind: "menu",
  sort: "date",
  can_create: true,
  can_publish: true,
};

const SITE = {
  handle: "site",
  name: "Site",
  kind: "global",
  sort: "date",
  can_create: true,
  can_publish: true,
  model: {
    blueprints: [{ key: "default", fields: [{ key: "text", type: "textarea", label: "Text" }] }],
  },
};

// The pages a menu may link to.
const articles = (page: Page) =>
  page.route("**/api/v1/collections/articles/entries**", (route) =>
    route.fulfill({ json: { entries: [{ ...entryOf("Hello"), published_revision: 1 }], page: {} } }),
  );

const labels = (page: Page) => page.getByLabel("Label", { exact: true });

test("a menu is built, reordered, saved and published from the keyboard", async ({ page }) => {
  const api = await fakeApi(page, { collections: [ARTICLES, HEADER] });
  await articles(page);
  await page.goto("/admin/#/collections");
  await expect(page.getByRole("link", { name: "Header" })).toHaveCount(0);
  await page.getByRole("link", { name: "Menus" }).press("Enter");
  await expect(page.getByRole("heading", { name: "Menus" })).toBeFocused();
  await page.getByRole("link", { name: "Header" }).press("Enter");
  await expect(page.getByRole("heading", { name: "Header" })).toBeFocused();

  const add = page.getByRole("button", { name: "Add link", exact: true });
  await add.press("Enter");
  await expect(labels(page).first()).toBeFocused();
  await page.keyboard.type("Home");
  await page.getByLabel("Address").fill("/");
  await add.press("Enter");
  await expect(labels(page).nth(1)).toBeFocused();
  await page.getByLabel("Links to").nth(1).selectOption({ label: "A page of the site" });
  await page.getByLabel("Page", { exact: true }).selectOption({ label: "Hello (Articles)" });

  // The second link takes the first place, and the focus goes with it.
  await page.getByRole("button", { name: "Move up: Hello (Articles)" }).press("Enter");
  await expect(labels(page).nth(1)).toHaveValue("Home");
  await expect(page.getByText("Hello (Articles) is now link 1.")).toBeAttached();
  // Already first: the button is off, so the focus moves to the link's first field.
  await expect(labels(page).first()).toBeFocused();

  const indent = page.getByRole("button", { name: "Make a sub-link: Home" });
  await indent.press("Enter");
  await expect(page.getByRole("group", { name: "Link 1.1" })).toBeVisible();
  await expect(indent).toBeDisabled();
  await page.getByRole("button", { name: "Move out a level: Home" }).press("Enter");
  await expect(page.getByRole("group", { name: "Link 2" })).toBeVisible();

  await page.getByRole("button", { name: "Save draft" }).press("Enter");
  await expect(page.getByText("Draft saved.")).toBeVisible();
  expect(api.entries[0]?.data).toEqual({ items: [{ entry: "e1" }, { label: "Home", url: "/" }] });
  await page.getByRole("button", { name: "Publish" }).press("Enter");
  await expect(page.getByText("Menu published.")).toBeVisible();
  expect(api.entries[0]?.status).toBe("published");
  await noSeriousViolation(page);

  // Narrow and dark: nothing is pushed off the screen.
  await page.setViewportSize({ width: 390, height: 800 });
  await page.emulateMedia({ colorScheme: "dark" });
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(390);
  await noSeriousViolation(page);

  await page.getByRole("button", { name: "Remove: Home" }).press("Enter");
  await expect(page.getByText("Home removed.")).toBeAttached();
  // Leaving with unsaved links asks first.
  await page.getByRole("link", { name: "All menus" }).press("Enter");
  await page.getByRole("alertdialog").getByRole("button", { name: "Cancel" }).click();
  await expect(page.getByRole("button", { name: "Save draft" })).toBeVisible();
});

test("a new menu is named and opened", async ({ page }) => {
  const api = await fakeApi(page, { collections: [] });
  await page.goto("/admin/#/menus");
  await page.getByLabel("Name").fill("Footer");
  await page.getByRole("button", { name: "Create menu" }).press("Enter");
  await expect(page.getByRole("heading", { name: "Footer" })).toBeVisible();
  await expect(page.getByText("This menu has no link yet.")).toBeVisible();
  expect(api.writes).toContain("POST /collections");
  expect(api.collections[0]).toMatchObject({ kind: "menu", handle: "footer" });
});

test("global content is written in the editor, without slug or search panel", async ({ page }) => {
  const api = await fakeApi(page, { collections: [SITE] });
  await page.goto("/admin/#/globals");
  await page.getByRole("link", { name: "Site" }).press("Enter");
  await page.getByRole("button", { name: "Start writing" }).press("Enter");
  await page.getByLabel("Text").fill("All rights reserved.");
  await expect(page.getByText("Saved", { exact: true })).toBeVisible();
  expect(api.entries[0]?.data.text).toBe("All rights reserved.");
  await expect(page.getByLabel("Slug")).toHaveCount(0);
  await expect(page.getByText("Search and sharing")).toHaveCount(0);
  await noSeriousViolation(page);
  await page.getByRole("link", { name: "Back to Site" }).press("Enter");
  await expect(page.getByRole("heading", { name: "Global content", exact: true })).toBeFocused();
});
