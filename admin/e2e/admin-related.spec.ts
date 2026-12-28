import { expect, test, type Page } from "@playwright/test";
import { ARTICLES, entryOf, fakeApi, type FakeApi } from "./admin-api";
import { noSeriousViolation } from "./axe";
import { openEntryTab } from "./entry-tab";

// Spec: F-RECH-03, ADR-0093: related entries in the entry's tab: pins, suggestions and hidden entries.

const id = (n: number) => `00000000-0000-4000-8000-00000000000${n}`;

async function open(page: Page, more: Partial<FakeApi["collections"][0]> = {}, data = {}) {
  const others = ["Second", "Third", "Fourth"].map((title, i) => ({
    ...entryOf(title),
    id: id(i + 2),
    slug: title.toLowerCase(),
  }));
  const first = entryOf("Hello");
  const api = await fakeApi(page, {
    collections: [{ ...ARTICLES, related: true, ...more }],
    entries: [{ ...first, data: { ...first.data, ...data } }, ...others],
  });
  await page.route("**/entries/e1/related?*", (route) =>
    route.fulfill({
      json: {
        entries: [
          { id: id(3), slug: "third", title: "Third", online: true, reason: "terms", shared_terms: 2 },
          { id: id(4), slug: "fourth", title: "Fourth", online: false, reason: "terms", shared_terms: 1 },
        ],
      },
    }),
  );
  await page.goto("/admin/#/collections/articles/e1");
  await expect(page.getByRole("textbox", { name: "Content" })).toBeVisible();
  await openEntryTab(page);
  return api;
}

const panel = (page: Page) => page.getByRole("group", { name: "Related entries", exact: true }).last();
const list = (page: Page, name: string) => panel(page).getByRole("region", { name });
const saved = (api: FakeApi) => expect.poll(() => api.entries[0]?.data._related);

test("an editor pins, orders, hides and restores", async ({ page }) => {
  const api = await open(page);
  await page.getByText("Related entries", { exact: true }).click();
  await expect(list(page, "Suggested").getByText("2 shared terms")).toBeVisible();
  await expect(list(page, "Suggested").getByText("Not published")).toBeVisible();

  await panel(page).getByRole("button", { name: "Pin Third" }).click();
  await expect(panel(page).getByRole("status")).toHaveText("Third is pinned.");
  await panel(page).getByLabel("Entry to pin").selectOption("Second");
  await expect(list(page, "Pinned").getByText("Second")).toHaveCount(0); // choosing is not pinning yet
  await panel(page).getByRole("button", { name: "Pin this entry" }).click();
  await expect(panel(page).getByRole("button", { name: "Move Second up" })).toBeFocused();
  await saved(api).toEqual({ pinned: [id(3), id(2)] });

  // The keys alone: the focus follows the row that moved.
  await panel(page).getByRole("button", { name: "Move Second up" }).focus();
  await page.keyboard.press("Enter");
  await expect(panel(page).getByRole("status")).toHaveText("Second is number 1 of 2.");
  await expect(panel(page).getByRole("button", { name: "Move Second down" })).toBeFocused();

  await panel(page).getByRole("button", { name: "Hide Fourth" }).click();
  await expect(panel(page).getByRole("button", { name: "Stop hiding Fourth" })).toBeFocused();
  await saved(api).toEqual({ pinned: [id(2), id(3)], excluded: [id(4)] });
  await noSeriousViolation(page);

  await panel(page).getByRole("button", { name: "Stop hiding Fourth" }).click();
  await expect(list(page, "Suggested").getByText("Fourth")).toBeVisible();
  await panel(page).getByRole("button", { name: "Unpin Third" }).click();
  await panel(page).getByRole("button", { name: "Unpin Second" }).click();
  await expect(panel(page)).toBeFocused();
  await saved(api).toEqual({});
});

test("who may not write the choices only reads them", async ({ page }) => {
  await open(page, { read_only_fields: ["_related"] }, { _related: { pinned: [id(9)], excluded: [id(2)] } });
  await page.getByText("Related entries", { exact: true }).click();
  await expect(list(page, "Pinned").getByText("An entry that is gone or that you may not see")).toBeVisible();
  await expect(list(page, "Suggested").getByText("Third")).toBeVisible();
  await expect(list(page, "Hidden").getByText("Second")).toBeVisible();
  await expect(panel(page).getByRole("button")).toHaveCount(1); // the suggestions can be refreshed
});

test("a collection that does not show related entries has no such section", async ({ page }) => {
  await open(page, { related: false });
  await expect(page.getByText("Search and sharing")).toBeVisible();
  await expect(page.getByText("Related entries", { exact: true })).toHaveCount(0);
});

test("whoever manages the model turns them on", async ({ page }) => {
  await fakeApi(page, {
    collections: [{ ...ARTICLES, definition: ARTICLES.model }],
  });
  await page.route("**/field-sets", (route) => route.fulfill({ json: { field_sets: [] } }));
  await page.goto("/admin/#/fields/articles");
  const patch = page.waitForRequest((request) => request.method() === "PATCH");
  await page.getByRole("checkbox", { name: "Show related entries" }).click();
  expect((await patch).postDataJSON()).toEqual({ related: true });
  await expect(page.getByRole("checkbox", { name: "Show related entries" })).toBeChecked();
});
