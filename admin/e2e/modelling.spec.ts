import { expect, test, type Page } from "@playwright/test";
import { openEntryTab } from "./entry-tab";
import { doc, fakeApi, type FakeApi } from "./admin-api";
import { noSeriousViolation } from "./axe";

// Spec: F-CONT-01, F-CONT-02, F-CONT-04, F-CONT-05, F-CONT-09, ADR-0050: the content model edited in
// the admin, and the entry forms drawn from it.

const fields = [
  { key: "title", type: "text", label: "Title", required: true },
  { key: "intro", type: "textarea", label: "Intro" },
  { key: "pitch", type: "richtext", label: "Pitch" },
  { key: "seats", type: "number", label: "Seats", integer: true },
  { key: "online", type: "boolean", label: "Online" },
  { key: "venue", type: "text", label: "Venue", when: { field: "online", equals: false } },
  { key: "day", type: "date", label: "Day" },
  { key: "starts", type: "datetime", label: "Starts" },
  { key: "tint", type: "color", label: "Tint" },
  { key: "level", type: "select", label: "Level", options: [{ value: "intro", label: "Introduction" }] },
  { key: "topics", type: "select", label: "Topics", multiple: true, options: [{ value: "go" }] },
  { key: "speaker", type: "reference", label: "Speaker", to: ["people"] },
  { key: "site", type: "link", label: "Website" },
  { key: "place", type: "geolocation", label: "Coordinates" },
  {
    key: "contact",
    type: "group",
    label: "Contact",
    fields: [{ key: "email", type: "text", label: "Email" }],
  },
  { key: "slots", type: "repeater", label: "Slots", fields: [{ key: "name", type: "text", label: "Name" }] },
  { key: "raw", type: "json", label: "Raw" },
  { key: "old", type: "custom", label: "Legacy" },
];

const collection = (handle: string, name: string, list: unknown[]) => ({
  handle,
  name,
  sort: "date",
  can_create: true,
  can_delete: true,
  schema_version: 1,
  model: { blueprints: [{ key: "default", fields: list }] },
  definition: { blueprints: [{ key: "default", fields: list }] },
});

const talk = () => ({
  id: "e1",
  slug: "go",
  status: "draft",
  revision: 1,
  updated_at: "2026-12-14T09:00:00Z",
  data: { title: "Go", online: true },
});

const talks = () =>
  collection("talks", "Talks", [...fields, { key: "body", type: "blocks", label: "Content" }]);
const people = collection("people", "People", [{ key: "title", type: "text" }]);

async function open(page: Page, hash: string, list: unknown[] = [talk()]) {
  const api = await fakeApi(page, { collections: [talks(), people] as FakeApi["collections"] });
  api.entries = list as FakeApi["entries"];
  await page.route("**/api/v1/field-sets", (route) => route.fulfill({ json: { field_sets: [] } }));
  await page.goto(`/admin/${hash}`);
  return api;
}

for (const theme of ["light", "dark"] as const) {
  test(`the entry form of every field type has no serious axe violation (${theme})`, async ({ page }) => {
    await open(page, "#/collections/talks/e1", [{ ...talk(), data: { title: "Go", body: doc("Words") } }]);
    await openEntryTab(page);
    await expect(page.getByRole("group", { name: "Coordinates" })).toBeVisible();
    await expect(page.getByRole("textbox", { name: "Pitch" })).toBeVisible();
    if (theme === "dark") await page.evaluate(() => document.documentElement.classList.add("dark"));
    await noSeriousViolation(page);
  });

  test(`the field editor has no serious axe violation (${theme})`, async ({ page }) => {
    await open(page, "#/fields/talks");
    await page.getByRole("button", { name: "Settings of Level" }).click();
    await expect(page.getByLabel("Choices")).toBeVisible();
    if (theme === "dark") await page.evaluate(() => document.documentElement.classList.add("dark"));
    await noSeriousViolation(page);
  });
}

test("an entry is filled with the fields of its model", async ({ page }) => {
  const api = await open(page, "#/collections/talks/e1", [
    { ...talk(), data: { title: "Go", online: true } },
    { id: "p1", slug: "ada", status: "draft", data: { title: "Ada" } },
  ]);
  await openEntryTab(page);
  await expect(page.getByLabel("Venue")).toHaveCount(0);
  await page.getByLabel("Online").uncheck();
  await page.getByLabel("Venue").fill("Hall");
  await page.getByLabel("Seats").fill("40");
  await page.getByLabel("Level").selectOption("intro");
  await page.getByRole("checkbox", { name: "go" }).check();
  await page.getByLabel("Speaker").selectOption({ label: "Ada" });
  await page.getByLabel("Address", { exact: true }).fill("https://example.com");
  await page.getByLabel("Latitude").fill("48");
  await page.getByLabel("Longitude").fill("-1");
  await page.getByLabel("Email").fill("a@example.com");
  await page.getByRole("button", { name: "Add an item to Slots" }).click();
  await page.getByRole("button", { name: "Add an item to Slots" }).click();
  await page.getByLabel("Name", { exact: true }).nth(0).fill("Morning");
  await page.getByLabel("Name", { exact: true }).nth(1).fill("Evening");
  await page.getByRole("button", { name: "Move item 2 up" }).click();
  await page.getByRole("textbox", { name: "Pitch" }).fill("Fast");
  await page.getByLabel("Raw").fill("{");
  await expect(page.getByText("This is not valid JSON yet")).toBeVisible();
  await page.getByLabel("Raw").fill('{"a": 1}');
  await expect(page.getByText("Legacy cannot be edited here")).toBeVisible();
  await expect(page.getByText("Saved", { exact: true })).toBeVisible();
  await expect
    .poll(() => api.entries[0]?.data)
    .toMatchObject({
      online: false,
      venue: "Hall",
      seats: 40,
      level: "intro",
      topics: ["go"],
      speaker: "p1",
      site: { url: "https://example.com" },
      place: { lat: 48, lng: -1 },
      contact: { email: "a@example.com" },
      slots: [{ name: "Evening" }, { name: "Morning" }],
      pitch: [{ type: "text", text: "Fast" }],
      raw: { a: 1 },
    });
});

// The routes of the model: a dry run that would lose the intro unless its data is dropped.
async function modelRoutes(page: Page) {
  const sent: Record<string, unknown>[] = [];
  await page.route("**/api/v1/collections/talks/model", (route) => {
    const body = route.request().postDataJSON();
    sent.push(body);
    const dropped = body.migrations.some((op: { op: string }) => op.op === "drop");
    if (body.dry_run) {
      const problem = { entry_id: "e1", slug: "go", copy: "working", field: "intro", reason: "removed" };
      const impact = dropped
        ? { rewritten: 1, incomplete: 0, refused: 0 }
        : { rewritten: 0, incomplete: 0, refused: 1, problems: [problem] };
      return route.fulfill({ json: { impact } });
    }
    const saved = { ...talks(), schema_version: 2, definition: body.model, model: body.model };
    return route.fulfill({ json: { collection: saved } });
  });
  const revisions = [2, 1].map((version) => ({ version, created_at: "2026-12-14T09:00:00Z" }));
  await page.route("**/api/v1/collections/talks/schema/**", (route) =>
    route.request().method() === "GET"
      ? route.fulfill({ json: { revisions } })
      : route.fulfill({ status: 409, json: { detail: "The change would lose data." } }),
  );
  return sent;
}

test("fields are changed from the keyboard, and nothing is lost without asking", async ({ page }) => {
  await open(page, "#/fields/talks");
  const sent = await modelRoutes(page);
  await page.getByRole("button", { name: "Remove Intro" }).press("Enter");
  await page.getByRole("button", { name: "Move Pitch up" }).press("Enter");
  await page.getByRole("button", { name: "Settings of Seats" }).press("Enter");
  await page.getByLabel("Key").fill("places");
  await page.getByLabel("Maximum").fill("500");
  await page.getByLabel("Type of the new field").selectOption("select");
  await page.getByRole("button", { name: "Add a field" }).press("Enter");
  await page.getByLabel("Label", { exact: true }).fill("Track room");
  await expect(page.getByLabel("Key")).toHaveValue("track_room");
  await page.getByLabel("Choices").fill("a | Room A\nb");
  await page.getByRole("button", { name: "Save the fields" }).press("Enter");

  await expect(page.getByRole("alert")).toContainText("go (working): intro, removed");
  await page.getByLabel("Delete the stored data of intro").check();
  await page.getByRole("button", { name: "Save the fields" }).press("Enter");
  await expect(page.getByText("1 stored copies of entries will be rewritten.")).toBeVisible();
  await page.getByRole("button", { name: "Publish the change" }).press("Enter");
  await expect(page.getByText("The fields are saved, as version 2.")).toBeVisible();

  expect(sent.at(-1)).toMatchObject({
    based_on: 1,
    dry_run: false,
    migrations: [
      { op: "drop", field: "intro" },
      { op: "rename", field: "seats", to: "places" },
    ],
  });
  const model = sent.at(-1)?.model as { blueprints: { fields: { key: string }[] }[] };
  expect(model.blueprints[0]?.fields.map((f) => f.key).slice(0, 3)).toEqual(["pitch", "title", "places"]);
  expect(model.blueprints[0]?.fields.at(-1)).toMatchObject({
    key: "track_room",
    type: "select",
    options: [{ value: "a", label: "Room A" }, { value: "b" }],
  });

  await page.getByText("History").click();
  await page.getByRole("button", { name: "Restore version 1" }).press("Enter");
  await expect(page.getByRole("alert")).toContainText("would lose data");
});

test("a blueprint is added and chosen for a new entry", async ({ page }) => {
  await open(page, "#/fields/talks");
  const sent = await modelRoutes(page);
  await page.getByRole("button", { name: "Add a blueprint" }).click();
  await page.getByLabel("Name of the blueprint").fill("Workshop");
  await page.getByLabel("Blueprint", { exact: true }).selectOption({ label: "default" });
  await page.getByRole("button", { name: "Save the fields" }).click();
  await expect.poll(() => sent.length).toBe(1);
  expect(sent[0]?.model).toMatchObject({ blueprints: [{ key: "default" }, { label: "Workshop" }] });
});

// WCAG 1.4.10: no horizontal scrolling down to 320 px.
for (const [hash, ready] of [
  ["#/fields/talks", "Level"],
  ["#/collections/talks/e1", ""],
] as const) {
  test(`${hash} reflows on a narrow phone`, async ({ page }) => {
    await page.setViewportSize({ width: 320, height: 640 });
    await open(page, hash);
    if (ready) await page.getByText(ready).first().click();
    else await openEntryTab(page);
    await page.waitForLoadState("networkidle");
    expect(
      await page.evaluate(() => document.documentElement.scrollWidth - window.innerWidth),
    ).toBeLessThanOrEqual(0);
  });
}

test("a referenced entry says where it is used before it is deleted", async ({ page }) => {
  const api = await open(page, "#/collections/talks");
  const deleted: string[] = [];
  await page.route("**/api/v1/collections/talks/entries/e1**", (route) => {
    if (route.request().method() === "DELETE") {
      deleted.push(new URL(route.request().url()).search);
      // The list asks the server again: the entry is no longer there.
      api.entries = [];
      return route.fulfill({ status: 204 });
    }
    const used = { collection: "people", id: "p1", slug: "ada", title: "Ada" };
    return route.fulfill({ json: { entries: [used], others: 2 } });
  });
  await page.getByRole("button", { name: "Actions for Go" }).press("Enter");
  await page.getByRole("menuitem", { name: "Delete Go" }).press("Enter");
  const dialog = page.getByRole("dialog", { name: "Delete Go?" });
  await expect(dialog.getByRole("link", { name: "Ada" })).toBeVisible();
  await expect(dialog).toContainText("Used in 3 other entries");
  await noSeriousViolation(page);
  await page.keyboard.press("Escape");
  await expect(dialog).toHaveCount(0);
  expect(deleted).toEqual([]);

  await page.getByRole("button", { name: "Actions for Go" }).click();
  await page.getByRole("menuitem", { name: "Delete Go" }).click();
  await page.getByRole("button", { name: "Delete anyway" }).click();
  await expect(page.getByRole("button", { name: "Actions for Go" })).toHaveCount(0);
  await expect(page.getByRole("region", { name: "Notifications" })).toContainText("Moved to the trash: Go.");
  expect(deleted).toEqual(["?confirm=references"]);
});

test("a field set is created, changed and refused when it would lose data", async ({ page }) => {
  await open(page, "#/fields/talks");
  const sent: string[] = [];
  const seo = { handle: "seo", name: "SEO", version: 1, fields: [{ key: "summary", type: "text" }] };
  await page.route("**/api/v1/field-sets**", (route) => {
    const method = route.request().method();
    if (method === "GET") return route.fulfill({ json: { field_sets: [seo] } });
    sent.push(`${method} ${route.request().postData()}`);
    if (method === "POST") return route.fulfill({ status: 201, json: seo });
    return route.fulfill({ status: 409, json: { detail: "The change would lose data." } });
  });
  await page.getByRole("link", { name: "Field sets" }).click();
  await page.getByText("SEO", { exact: true }).click();
  await page.getByRole("button", { name: "Remove summary" }).click();
  await noSeriousViolation(page);
  await page.getByRole("button", { name: "Save SEO" }).click();
  await expect(page.getByRole("alert")).toContainText("would lose data");
  await page.getByRole("button", { name: "Delete SEO" }).click();
  await page
    .getByRole("form", { name: "Add a field set" })
    .getByLabel("Name of the field set")
    .fill("Social card");
  await page.getByRole("button", { name: "Add a field set" }).click();
  await expect.poll(() => sent.length).toBe(3);
  expect(sent[0]).toContain('"based_on":1');
  expect(sent[2]).toContain('"handle":"social-card"');
});

test("a hierarchical classification is created with a parent for each term", async ({ page }) => {
  await open(page, "#/new-collection");
  const sent: { model: unknown }[] = [];
  await page.route("**/api/v1/collections", (route) => {
    if (route.request().method() !== "POST") return route.fallback();
    sent.push(route.request().postDataJSON());
    return route.fulfill({ status: 201, json: collection("topics", "Topics", []) });
  });
  await page.getByLabel("Name", { exact: true }).fill("Topics");
  await page.getByRole("radio", { name: /Hierarchical classification/ }).click();
  await page.getByRole("button", { name: "Create collection" }).click();
  await expect.poll(() => sent.length).toBe(1);
  expect(JSON.stringify(sent[0]?.model)).toContain('"key":"parent","type":"reference"');
  expect(JSON.stringify(sent[0]?.model)).toContain('"to":["topics"]');
});

// Spec: F-CONT-01, ADR 0080: a collection may start from ready-made fields.
test("a collection starts from ready-made fields, or from a title and a content", async ({ page }) => {
  await open(page, "#/new-collection");
  const sent: { model: { blueprints: { fields: { key: string }[] }[] } }[] = [];
  await page.route("**/api/v1/collections", (route) => {
    if (route.request().method() !== "POST") return route.fallback();
    sent.push(route.request().postDataJSON());
    return route.fulfill({ status: 422, json: { title: "Unprocessable", detail: "Not now" } });
  });
  const keys = async (choose: string) => {
    await page.getByLabel("Start from").selectOption(choose);
    const before = sent.length;
    await page.getByRole("button", { name: "Create collection" }).click();
    await expect.poll(() => sent.length).toBe(before + 1);
    return sent.at(-1)?.model.blueprints[0]?.fields.map((field) => field.key);
  };
  await page.getByLabel("Name", { exact: true }).fill("Agenda");
  expect(await keys("events")).toEqual(["title", "starts_at", "ends_at", "place", "registration", "body"]);
  await expect(page.getByText("A start, an end, a place and a link to register.")).toBeVisible();
  await noSeriousViolation(page);
  expect(await keys("")).toEqual(["title", "body"]);
  // Terms have their own fields: there is nothing to start from.
  await page.getByLabel("Start from").selectOption("people");
  await page.getByRole("radio", { name: /Flat classification/ }).click();
  await expect(page.getByLabel("Start from")).toHaveCount(0);
  await page.getByRole("button", { name: "Create collection" }).click();
  await expect.poll(() => sent.length).toBe(3);
  expect(sent[2]?.model.blueprints[0]?.fields.map((field) => field.key)).toEqual(["title", "body"]);
});

test("an entry's detail view shows where it is used", async ({ page }) => {
  await open(page, "#/collections/talks/e1");
  const used = { collection: "people", id: "p1", slug: "ada", title: "Ada" };
  await page.route("**/api/v1/collections/talks/entries/e1/references", (route) =>
    route.fulfill({ json: { entries: [used], others: 0 } }),
  );
  await openEntryTab(page);
  await page.getByText("Used in", { exact: true }).click();
  await expect(page.getByRole("link", { name: "Ada" })).toBeVisible();
  await expect(page.getByText("Used in 1 other entries.")).toBeVisible();
  await noSeriousViolation(page);
});
