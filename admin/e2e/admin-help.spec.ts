import { expect, test, type Page } from "@playwright/test";
import { ARTICLES, entryOf, fakeApi, SESSION } from "./admin-api";
import { noSeriousViolation } from "./axe";

// Spec: F-AIDE-01 (hints, tooltips, panel, guided tour), F-AIDE-02 (the site overrides the help),
// ADR 0079. The Go tests cover the real routes; this fakes them in memory.

const BODYLESS = {
  ...ARTICLES,
  handle: "notes",
  name: "Notes",
  model: {
    blueprints: [
      {
        key: "default",
        fields: [
          { key: "title", type: "text", label: "Title", required: true },
          { key: "summary", type: "text", label: "Summary", help: "Schema help." },
          { key: "author", type: "text", label: "Author" },
        ],
      },
    ],
  },
  schema: {
    type: "object",
    properties: { title: { type: "string" }, summary: { type: "string" }, author: { type: "string" } },
  },
};

const NOTES_HELP = {
  "field.notes.summary": { hint: "Served hint.", tooltip: "Served tooltip: what readers see in lists." },
  "field.notes.author": { tooltip: "Who wrote it." },
};

async function openEntry(page: Page, initial = {}) {
  const api = await fakeApi(page, { entries: [entryOf("Harbour notes")], ...initial });
  await page.goto("/admin/#/collections/articles/e1");
  await expect(page.getByRole("button", { name: "Publish" })).toBeVisible();
  return api;
}

const tour = (page: Page) => page.getByRole("region", { name: /^Guided tour/ });

test("F-AIDE-01: the first article starts a tour that never blocks the work", async ({ page }) => {
  const api = await openEntry(page, { toursSeen: [] });
  await expect(tour(page)).toBeVisible();
  await expect(tour(page)).toContainText("Give it a title");
  await expect(page.locator("[data-help-current]")).toHaveAttribute("data-help-target", "entry.title");

  // The work goes on under it: nothing is inert and the focus stays where the person put it.
  const title = page.getByRole("textbox", { name: "Title" });
  await title.fill("Harbour notes, second draft");
  await expect(title).toHaveValue("Harbour notes, second draft");
  await expect(title).toBeFocused();

  await tour(page).getByRole("button", { name: "Next" }).click();
  await expect(tour(page)).toContainText("Write in blocks");
  await tour(page).getByRole("button", { name: "Back" }).click();
  await expect(tour(page)).toContainText("Give it a title");
  for (const next of ["Write in blocks", "Draft or online", "Publish when it is ready"]) {
    await tour(page).getByRole("button", { name: "Next" }).click();
    await expect(tour(page)).toContainText(next);
  }
  await expect(page.locator("[data-help-current]")).toHaveAttribute("data-help-target", "entry.publish");
  await tour(page).getByRole("button", { name: "Done" }).click();
  await expect(tour(page)).toBeHidden();
  await expect(page.locator("[data-help-current]")).toHaveCount(0);
  expect(api.writes).toContain("PUT /admin/help/tours/first-article");
  expect(api.toursSeen).toEqual(["tour.first-article"]);
});

test("F-AIDE-01: Escape dismisses the tour, and it is not offered again", async ({ page }) => {
  const api = await openEntry(page, { toursSeen: [] });
  await expect(tour(page)).toBeVisible();
  // A screen's title takes the focus as it opens (a person who came by a link or a button): that is the page itself.
  await page.locator("[data-screen-title]").focus();
  await page.keyboard.press("Escape");
  await expect(tour(page)).toBeHidden();
  expect(api.toursSeen).toEqual(["tour.first-article"]);
  await page.reload();
  await expect(page.getByRole("button", { name: "Publish" })).toBeVisible();
  await expect(tour(page)).toBeHidden();
});

test("F-AIDE-01: the help offers the tour again", async ({ page }) => {
  await openEntry(page);
  await expect(tour(page)).toBeHidden();
  await page.keyboard.press("ControlOrMeta+/");
  await page
    .getByRole("dialog", { name: "Help" })
    .getByRole("button", { name: "Take the guided tour again" })
    .click();
  await expect(tour(page)).toBeVisible();
  await expect(page.getByRole("dialog", { name: "Help" })).toBeHidden();
});

for (const scheme of ["light", "dark"] as const) {
  test(`the tour stays inside a phone's screen and passes axe (${scheme})`, async ({ page }) => {
    await page.setViewportSize({ width: 390, height: 640 });
    await openEntry(page, { toursSeen: [] });
    if (scheme === "dark") await page.evaluate(() => document.documentElement.classList.add("dark"));
    await expect(tour(page)).toBeInViewport({ ratio: 1 });
    await noSeriousViolation(page);
  });
}

test("F-AIDE-01: the panel reads the served text of the screen and of the collection", async ({ page }) => {
  await fakeApi(page, {
    help: {
      "screen.entries": { panel: "Served panel of the list." },
      "collection.articles": { panel: "What articles are for." },
    },
  });
  await page.goto("/admin/#/collections/articles");
  await page.getByRole("button", { name: "Help" }).click();
  const help = page.getByRole("dialog", { name: "Help" });
  await expect(help).toContainText("Served panel of the list.");
  await expect(help).toContainText("What articles are for.");
});

test("F-AIDE-01: a help that cannot be loaded does not stop the panel", async ({ page }) => {
  await fakeApi(page);
  await page.route("**/api/v1/admin/help?*", (route) =>
    route.fulfill({ status: 500, json: { detail: "down" } }),
  );
  await page.goto("/admin/#/collections");
  await page.getByRole("button", { name: "Help" }).click();
  const help = page.getByRole("dialog", { name: "Help" });
  await expect(help).toContainText("could not be loaded");
  await expect(help).toContainText("Anywhere in the admin");
});

test("F-AIDE-01: a field shows its served hint, and a tooltip a keyboard can reach and dismiss", async ({
  page,
}) => {
  await fakeApi(page, {
    collections: [BODYLESS],
    entries: [entryOf("Harbour notes")],
    help: NOTES_HELP,
  });
  await page.goto("/admin/#/collections/notes/e1");
  const summary = page.getByRole("textbox", { name: "Summary" });
  await expect(summary).toHaveAccessibleDescription("Served hint.");

  const tip = page.getByRole("button", { name: "About Summary" });
  const text = page.getByRole("tooltip", { name: "" }).first();
  await expect(page.getByText("Served tooltip")).toBeHidden();
  await tip.focus();
  await expect(page.getByText("Served tooltip")).toBeVisible();
  await expect(tip).toHaveAccessibleDescription(/Served tooltip/);
  await page.keyboard.press("Escape");
  await expect(page.getByText("Served tooltip")).toBeHidden();
  await expect(tip).toBeFocused();
  await tip.blur();
  await tip.hover();
  await expect(page.getByText("Served tooltip")).toBeVisible();
  // WCAG 1.4.13: the pointer can move onto the text without it going away.
  await page.getByText("Served tooltip").hover();
  await expect(page.getByText("Served tooltip")).toBeVisible();
  await expect(text).toBeVisible();
  // A field with no tooltip has no button.
  await expect(page.getByRole("button", { name: "About Author" })).toBeVisible();
  await expect(page.getByRole("button", { name: /^About Title/ })).toHaveCount(0);
});

for (const scheme of ["light", "dark"] as const) {
  test(`a tooltip stays inside a phone's screen and passes axe (${scheme})`, async ({ page }) => {
    await page.setViewportSize({ width: 390, height: 640 });
    await fakeApi(page, { collections: [BODYLESS], entries: [entryOf("Harbour notes")], help: NOTES_HELP });
    await page.goto("/admin/#/collections/notes/e1");
    if (scheme === "dark") await page.evaluate(() => document.documentElement.classList.add("dark"));
    await page.getByRole("button", { name: "About Summary" }).click();
    await expect(page.getByText("Served tooltip")).toBeInViewport({ ratio: 1 });
    await noSeriousViolation(page);
  });
}

async function openHelpScreen(page: Page) {
  await fakeApi(page);
  await page.route("**/api/v1/session", (route) =>
    route.fulfill({ json: { ...SESSION, permissions: { ...SESSION.permissions, manage_help: true } } }),
  );
  const writes: string[] = [];
  const row = (key: string, shipped: object, site: object = {}) => ({
    key,
    kind: key.split(".")[0],
    source: "core",
    shipped,
    site,
    effective: { ...shipped, ...site },
  });
  let rows = [
    row("screen.entries", { panel: "Shipped panel of the list." }),
    row("field.notes.summary", { hint: "Schema help." }),
    row("tour.first-article", { steps: [{ target: "entry.title", title: "Title", body: "Say it." }] }),
  ];
  await page.route("**/api/v1/admin/help/entries**", (route) => {
    const request = route.request();
    const key = decodeURIComponent(new URL(request.url()).pathname.split("/entries/")[1] ?? "");
    if (request.method() === "GET") return route.fulfill({ json: { entries: rows } });
    writes.push(`${request.method()} ${key} ${request.postData() ?? ""}`);
    rows = rows.map((r) =>
      r.key !== key
        ? r
        : request.method() === "PUT"
          ? { ...r, site: request.postDataJSON(), effective: { ...r.shipped, ...request.postDataJSON() } }
          : { ...r, site: {}, effective: r.shipped },
    );
    return route.fulfill({ status: 204 });
  });
  await page.goto("/admin/#/help");
  await expect(page.getByRole("heading", { name: "Help texts" })).toBeVisible();
  return writes;
}

test("F-AIDE-02: the site administrator overrides a help text and resets it", async ({ page }) => {
  const writes = await openHelpScreen(page);
  await page.getByLabel("Find a key").fill("entries");
  await expect(page.getByText("field.notes.summary")).toBeHidden();
  await page.getByRole("button", { name: "Edit screen.entries" }).press("Enter");
  await expect(page.getByText("Shipped text: Shipped panel of the list.")).toBeVisible();
  await page.getByLabel("Panel").fill("Our own words.");
  await page.getByRole("button", { name: "Save" }).press("Enter");
  await expect(page.getByText("Our own words.")).toBeVisible();
  await expect(page.getByText("Changed", { exact: true })).toBeVisible();
  expect(writes).toEqual(['PUT screen.entries {"panel":"Our own words."}']);

  await page.getByRole("button", { name: "Edit screen.entries" }).click();
  await page.getByRole("button", { name: "Reset to the shipped text" }).click();
  await page.getByRole("alertdialog").getByRole("button", { name: "Continue" }).click();
  await expect(page.getByText("Shipped panel of the list.")).toBeVisible();
  expect(writes[1]).toBe("DELETE screen.entries ");
});

test("F-AIDE-02: the steps of a tour are edited", async ({ page }) => {
  const writes = await openHelpScreen(page);
  await page.getByRole("button", { name: "Edit tour.first-article" }).click();
  await page.getByLabel("Step 1: title").fill("Name it");
  await page.getByRole("button", { name: "Add a step" }).click();
  await page.getByLabel("Step 2: title").fill("Finish");
  await page.getByLabel("Step 2: text").fill("Publish.");
  await page.getByRole("button", { name: "Save" }).click();
  await expect(page.getByRole("heading", { name: "Help texts" })).toBeVisible();
  expect(writes[0]).toContain('"title":"Name it"');
  expect(writes[0]).toContain('"title":"Finish"');
});

for (const scheme of ["light", "dark"] as const) {
  test(`the help texts screen passes axe and fits a phone (${scheme})`, async ({ page }) => {
    await page.setViewportSize({ width: 390, height: 800 });
    await openHelpScreen(page);
    await page.getByRole("button", { name: "Edit screen.entries" }).click();
    if (scheme === "dark") await page.evaluate(() => document.documentElement.classList.add("dark"));
    await noSeriousViolation(page);
    expect(
      await page.evaluate(() => document.documentElement.scrollWidth - window.innerWidth),
    ).toBeLessThanOrEqual(0);
  });
}
