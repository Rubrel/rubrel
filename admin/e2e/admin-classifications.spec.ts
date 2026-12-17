import { expect, test, type Page } from "@playwright/test";
import { ARTICLES, entryOf, fakeApi, type FakeApi } from "./admin-api";
import { noSeriousViolation } from "./axe";

// Spec: F-CONT-06, F-CONT-01, ADR-0089: a classification is a collection of terms, and the admin shows it
// as one: its own group in the sidebar, its kind and term count in the list of collections, a tree of
// terms with their usage in place of a table of entries, "New term" and a form that adds one.
// The fixture has the shape of a demo site: themes, a tree of five terms.

const THEMES = {
  handle: "themes",
  name: "Themes",
  sort: "tree",
  classification: true,
  can_create: true,
  can_delete: true,
  can_publish: true,
  can_reorder: true,
  model: {
    blueprints: [
      {
        key: "default",
        fields: [
          { key: "title", type: "text", label: "Title", required: true },
          { key: "parent", type: "reference", label: "Parent term", to: ["themes"] },
        ],
      },
    ],
  },
};

const TERMS = [
  ["t1", "Typography", ""],
  ["t2", "Serif", "t1"],
  ["t3", "Sans", "t1"],
  ["t4", "Ornaments", ""],
  ["t5", "Initials", "t4"],
] as const;

const USED: Record<string, number> = { t1: 0, t2: 2, t3: 1, t4: 0, t5: 0 };

async function open(page: Page, hash: string) {
  const api = await fakeApi(page, {
    collections: [ARTICLES, THEMES] as FakeApi["collections"],
    entries: [entryOf("Hello")],
  });
  const created: unknown[] = [];
  const terms = () =>
    TERMS.map(([id, title, parent]) => ({
      id,
      slug: title.toLowerCase(),
      status: "published",
      revision: 1,
      updated_at: "2026-12-14T09:00:00Z",
      data: { title, ...(parent ? { parent } : {}) },
    }));
  await page.route("**/api/v1/collections/themes/entries**", (route) => {
    const request = route.request();
    if (request.method() === "POST") {
      created.push(request.postDataJSON());
      return route.fulfill({ status: 201, json: { ...terms()[0], id: "t6" } });
    }
    return route.fulfill({ json: { entries: terms(), page: {} } });
  });
  await page.route("**/api/v1/collections/themes/entries/*/references", (route) => {
    const id = route.request().url().split("/entries/")[1]?.split("/")[0] ?? "";
    const n = USED[id] ?? 0;
    return route.fulfill({
      json: { usages: Array.from({ length: n }, (_, i) => ({ collection: "articles", entry_id: `a${i}` })) },
    });
  });
  await page.goto(`/admin/${hash}`);
  return { api, created };
}

test("a classification has a group of its own in the sidebar, apart from the content", async ({ page }) => {
  await open(page, "#/collections");
  const nav = page.getByRole("navigation");
  await expect(nav.getByText("Classifications", { exact: true })).toBeVisible();
  await expect(nav.getByRole("link", { name: "Themes" })).toBeVisible();
  await expect(nav.getByRole("link", { name: "Articles" })).toBeVisible();
  // The content list under "Collections" no longer holds the terms.
  const group = nav.locator("[data-slot=sidebar-group]").filter({ hasText: "Classifications" });
  await expect(group.getByRole("link", { name: "Themes" })).toBeVisible();
  await expect(group.getByRole("link", { name: "Articles" })).toHaveCount(0);
});

test("the list of collections tells content from classifications, with the term count", async ({ page }) => {
  await open(page, "#/collections");
  await expect(page.getByRole("heading", { name: "Content collections" })).toBeVisible();
  await expect(page.getByRole("heading", { name: "Classifications" })).toBeVisible();
  const row = page.getByRole("row", { name: /Themes/ });
  await expect(row).toContainText("Tree");
  await expect(row).toContainText("5 terms");
  await expect(page.getByRole("row", { name: /Articles/ })).toContainText("/articles/{slug}");
  await noSeriousViolation(page);
});

test("a classification reads as terms: a tree, their parents and how often they are used", async ({
  page,
}) => {
  await open(page, "#/collections/themes");
  await expect(page.getByRole("heading", { name: "Themes", level: 1 })).toBeVisible();
  await expect(page.getByRole("button", { name: "New term" })).toBeVisible();
  await expect(page.getByRole("button", { name: "New entry" })).toHaveCount(0);
  await expect(page.getByText("5 terms", { exact: true })).toBeVisible();
  await expect(page.getByRole("columnheader", { name: "Term" })).toBeVisible();
  await expect(page.getByRole("columnheader", { name: "Used by" })).toBeVisible();

  const serif = page.getByRole("row", { name: /Serif/ });
  await expect(serif).toContainText("Child of Typography");
  await expect(serif.locator("[data-depth='1']")).toHaveCount(1);
  const root = page.getByRole("row").filter({ has: page.getByRole("rowheader", { name: /^Typography/ }) });
  await expect(root.locator("[data-depth]")).toHaveCount(0);
  await expect(serif).toContainText("2 entries");
  await expect(page.getByRole("row", { name: /Sans/ })).toContainText("1 entry");
  await expect(page.getByRole("row", { name: /Initials/ })).toContainText("Not used");
  // Terms are not filtered by a term.
  await expect(page.getByLabel("Any Parent term")).toHaveCount(0);
  await noSeriousViolation(page);
});

test("a term is added where the terms are, under a parent, and the next one is ready", async ({ page }) => {
  const { created } = await open(page, "#/collections/themes");
  await page.getByRole("button", { name: "New term" }).click();
  await expect(page.getByLabel("Term", { exact: true })).toBeFocused();
  await page.getByLabel("Term", { exact: true }).fill("Slab serif");
  await page.getByLabel("Parent term").selectOption({ label: "– Serif" });
  await page.keyboard.press("Enter");
  await expect(page.getByRole("status").filter({ hasText: "was added as a draft" })).toContainText(
    "Slab serif",
  );
  expect(created).toHaveLength(1);
  expect(created[0]).toMatchObject({ slug: "slab-serif", data: { title: "Slab serif", parent: "t2" } });
  await expect(page.getByLabel("Term", { exact: true })).toBeFocused();
  await expect(page.getByLabel("Term", { exact: true })).toHaveValue("");
});

test("the palette and the home screen say terms, not entries", async ({ page }) => {
  await open(page, "#/home");
  await expect(page.getByRole("button", { name: "New term in Themes" })).toBeVisible();
  await expect(page.getByRole("button", { name: "New entry in Themes" })).toHaveCount(0);
  await page.getByRole("button", { name: /^Search/ }).click();
  await expect(page.getByRole("option", { name: "New entry in Articles" })).toBeVisible();
  await expect(page.getByRole("option", { name: "New term in Themes" })).toBeVisible();
  await expect(page.getByRole("option", { name: "Open the terms of Themes" })).toBeVisible();
  await page.getByRole("option", { name: "New term in Themes" }).click();
  await expect(page.getByLabel("Term", { exact: true })).toBeFocused();
});

test("the kind of a new collection is chosen among three tiles", async ({ page }) => {
  await open(page, "#/new-collection");
  const kinds = page.getByRole("radiogroup", { name: "What does it hold?" });
  await expect(kinds.getByRole("radio")).toHaveCount(3);
  await expect(kinds.getByRole("radio", { name: /^Content/ })).toBeChecked();
  await kinds.getByRole("radio", { name: /Hierarchical classification/ }).click();
  await expect(page.getByLabel("Sorting")).toHaveValue("tree");
  await expect(page.getByText("Terms that each have a parent")).toBeVisible();
  // The tiles move with the arrow keys.
  await kinds.getByRole("radio", { name: /Hierarchical classification/ }).focus();
  await page.keyboard.press("ArrowUp");
  await expect(kinds.getByRole("radio", { name: /Flat classification/ })).toBeChecked();
  await noSeriousViolation(page);
});

for (const scheme of ["light", "dark"] as const) {
  for (const hash of ["#/collections", "#/collections/themes", "#/new-collection", "#/home"]) {
    test(`${hash} passes axe (${scheme})`, async ({ page }) => {
      await page.emulateMedia({ colorScheme: scheme });
      await open(page, hash);
      await page.waitForLoadState("networkidle");
      if (scheme === "dark") await page.evaluate(() => document.documentElement.classList.add("dark"));
      await noSeriousViolation(page);
    });
  }
}

test("the terms do not scroll sideways on a phone", async ({ page }) => {
  await page.setViewportSize({ width: 390, height: 800 });
  await open(page, "#/collections/themes");
  await expect(page.getByRole("rowheader", { name: /^Serif/ })).toBeVisible();
  expect(await page.evaluate(() => document.documentElement.scrollWidth - innerWidth)).toBeLessThanOrEqual(0);
});
