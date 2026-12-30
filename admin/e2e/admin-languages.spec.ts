import { expect, test, type Page } from "@playwright/test";
import { ARTICLES, entryOf, fakeApi } from "./admin-api";
import { noSeriousViolation } from "./axe";

// Spec: F-I18N-01, ADR 0091: the languages of the site and the versions of an entry, from the keyboard.

async function languages(page: Page, others: string[]) {
  const saved: unknown[] = [];
  let locales = { default: "en", others };
  await page.route("**/api/v1/locales", (route) => {
    if (route.request().method() === "PUT") {
      locales = route.request().postDataJSON();
      saved.push(locales);
    }
    return route.fulfill({ json: locales });
  });
  return saved;
}

test("a second language is added from the settings", async ({ page }) => {
  await fakeApi(page, { collections: [ARTICLES] });
  const saved = await languages(page, []);
  await page.goto("/admin/#/settings/general");
  await page.getByLabel("Other languages").fill("fr, de");
  await page.getByRole("button", { name: "Save general settings" }).press("Enter");
  await expect(page.getByText("General settings saved.")).toBeVisible();
  expect(saved).toEqual([{ default: "en", others: ["fr", "de"] }]);
  // axe runs on this screen, this form included, in admin.spec.ts.
});

test("an entry is translated from the editor", async ({ page }) => {
  await fakeApi(page, { collections: [ARTICLES], entries: [entryOf("Hello")] });
  await languages(page, ["fr"]);
  const versions = [{ id: "e1", locale: "en", online: true }];
  await page.route("**/api/v1/collections/articles/entries/*/translations", (route) => {
    if (route.request().method() === "POST") {
      versions.push({ id: "e2", locale: "fr", online: false });
      return route.fulfill({ status: 201, json: { ...entryOf("Hello"), id: "e2", locale: "fr" } });
    }
    return route.fulfill({ json: { translations: versions } });
  });
  await page.route("**/api/v1/collections/articles/entries/e2", (route) =>
    route.fulfill({ json: { ...entryOf("Bonjour"), id: "e2", locale: "fr" } }),
  );
  await page.goto("/admin/#/collections/articles/e1");
  const nav = page.getByRole("navigation", { name: "Languages" });
  await expect(nav.getByText("English (en), shown")).toBeVisible();
  await noSeriousViolation(page);
  await nav.getByRole("button", { name: "Add a version in French (fr)" }).press("Enter");
  await expect(page).toHaveURL(/articles\/e2$/);
  await expect(nav.getByText("French (fr), shown")).toBeVisible();
  await nav.getByRole("button", { name: /Open the version in English/ }).press("Enter");
  await expect(page).toHaveURL(/articles\/e1$/);
});

test("a site with one language shows no language", async ({ page }) => {
  await fakeApi(page, { collections: [ARTICLES], entries: [entryOf("Hello")] });
  await languages(page, []);
  await page.goto("/admin/#/collections/articles/e1");
  await expect(page.getByRole("button", { name: "Publish" })).toBeVisible();
  await expect(page.getByRole("navigation", { name: "Languages" })).toHaveCount(0);
});

test("a menu has one version a language", async ({ page }) => {
  const header = { handle: "header", name: "Header", kind: "menu", sort: "date", can_create: true };
  await fakeApi(page, { collections: [header] });
  await languages(page, ["fr"]);
  const menu = (id: string, locale: string, label: string) => ({
    id,
    locale,
    revision: 1,
    data: { items: [{ label, url: "/" }] },
  });
  const entries = [menu("m2", "fr", "Accueil"), menu("m1", "en", "Home")];
  await page.route("**/api/v1/collections/header/entries**", (route) =>
    route.fulfill({ json: { entries, page: {} } }),
  );
  await page.route("**/api/v1/collections/header/entries/*/translations", (route) =>
    route.fulfill({
      json: { translations: entries.map(({ id, locale }) => ({ id, locale, online: false })) },
    }),
  );
  await page.goto("/admin/#/menus/header");
  const label = page.getByLabel("Label", { exact: true });
  // The default language is shown first, whatever the order of the entries.
  await expect(label).toHaveValue("Home");
  await label.fill("Start");
  const french = page.getByRole("button", { name: /Open the version in French/ });
  await french.press("Enter");
  await page.getByRole("alertdialog").getByRole("button", { name: "Cancel" }).click();
  await expect(label).toHaveValue("Start");
  await french.press("Enter");
  await page.getByRole("alertdialog").getByRole("button").last().click();
  await expect(label).toHaveValue("Accueil");
  await noSeriousViolation(page);
});

// ADR 0089 with ADR 0091: translations are rows of their own, often under one title.
test("the list and the home say which language a version is in", async ({ page }) => {
  const version = (id: string, locale: string) => ({ ...entryOf("Hello"), id, locale });
  await fakeApi(page, { collections: [ARTICLES], entries: [version("e1", "en"), version("e2", "fr")] });
  await languages(page, ["fr"]);
  await page.goto("/admin/#/collections/articles");
  await expect(page.getByText("French (fr)")).toBeVisible();
  await expect(page.getByRole("checkbox", { name: "Select Hello, fr" })).toBeVisible();
  await noSeriousViolation(page);
  await page.goto("/admin/#/");
  await expect(page.getByRole("link", { name: "Hello, fr" }).first()).toBeVisible();
});

// ADR 0103: a list in one language, and the translations that are behind their source.
test("a list is narrowed to a language and marks the translations out of date", async ({ page }) => {
  const entries = Array.from({ length: 8 }, (_, i) => ({
    ...entryOf(`Page ${i + 1}`),
    id: `e${i + 1}`,
    locale: i % 2 ? "fr" : "en",
    outdated: i === 1 || undefined,
  }));
  await fakeApi(page, { collections: [ARTICLES], entries });
  await languages(page, ["fr"]);
  const asked: (string | null)[] = [];
  page.on("request", (r) => {
    if (r.url().includes("/articles/entries?")) asked.push(new URL(r.url()).searchParams.get("filter"));
  });
  await page.goto("/admin/#/collections/articles");
  await expect(page.getByRole("row", { name: /Page 2/ }).getByText("out of date")).toBeVisible();
  await expect(page.getByText("out of date")).toHaveCount(1);
  await noSeriousViolation(page);

  const filter = page.getByLabel("Filter by language");
  await filter.selectOption("fr");
  await expect.poll(() => asked.at(-1)).toBe('{"locale":"fr"}');
  // A saved view keeps the language.
  await page.getByRole("button", { name: "Save view" }).click();
  await page.getByLabel("Name of the view").fill("In French");
  await page.getByRole("button", { name: "Save", exact: true }).click();
  await page.getByRole("button", { name: "Reset filters" }).click();
  await expect(filter).toHaveValue("");
  await page.getByLabel("Saved views").selectOption("In French");
  await expect(filter).toHaveValue("fr");
});

test("a site with one language has no language filter", async ({ page }) => {
  const entries = Array.from({ length: 8 }, (_, i) => ({ ...entryOf(`Page ${i + 1}`), id: `e${i + 1}` }));
  await fakeApi(page, { collections: [ARTICLES], entries });
  await languages(page, []);
  await page.goto("/admin/#/collections/articles");
  await expect(page.getByLabel("Sort by")).toBeVisible();
  await expect(page.getByLabel("Filter by language")).toHaveCount(0);
});

test("the versions of an entry say which are out of date", async ({ page }) => {
  await fakeApi(page, { collections: [ARTICLES], entries: [entryOf("Hello")] });
  await languages(page, ["fr", "de"]);
  await page.route("**/api/v1/collections/articles/entries/*/translations", (route) =>
    route.fulfill({
      json: {
        translations: [
          { id: "e0", locale: "en", online: true },
          { id: "e1", locale: "fr", online: true, outdated: true },
          { id: "e3", locale: "de", online: true, outdated: true },
        ],
      },
    }),
  );
  await page.goto("/admin/#/collections/articles/e1");
  const nav = page.getByRole("navigation", { name: "Languages" });
  await expect(
    nav.getByRole("listitem").filter({ hasText: "French" }).getByText("out of date"),
  ).toBeVisible();
  await expect(
    nav.getByRole("listitem").filter({ hasText: "German" }).getByText("out of date"),
  ).toBeVisible();
  await expect(nav.getByText("out of date")).toHaveCount(2);
  await noSeriousViolation(page);
});
