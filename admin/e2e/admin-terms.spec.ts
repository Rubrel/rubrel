import { expect, test, type Page } from "@playwright/test";
import { fakeApi, type FakeApi } from "./admin-api";
import { noSeriousViolation } from "./axe";

// Spec: F-CONT-01, F-CONT-06, ADR-0082: the terms of a classification and the entries of a manual
// collection are ordered with buttons and keys, picked in the entry form and filtered on in the list.

type Term = { id: string; title: string; parent: string };

const field = (key: string, type: string, label: string, extra: object = {}) => ({
  key,
  type,
  label,
  ...extra,
});
const model = (...fields: unknown[]) => ({ blueprints: [{ key: "default", fields }] });

const TOPICS = {
  handle: "topics",
  name: "Topics",
  sort: "tree",
  classification: true,
  can_create: true,
  can_delete: true,
  can_reorder: true,
  schema_version: 1,
  model: model(
    field("title", "text", "Title"),
    field("parent", "reference", "Parent term", { to: ["topics"] }),
  ),
};

const POSTS = {
  handle: "posts",
  name: "Posts",
  sort: "date",
  url_pattern: "/blog/{slug}",
  can_create: true,
  can_publish: true,
  schema_version: 1,
  model: model(
    field("title", "text", "Title"),
    field("topic", "reference", "Topic", { to: ["topics"] }),
    field("tags", "reference", "Tags", { to: ["topics"], multiple: true }),
  ),
};

// The terms, kept in memory: the list answers in tree order, a placement is recorded, a move rewrites the parent.
function termServer(page: Page, terms: Term[]) {
  const calls: string[] = [];
  const children = (parent: string) => terms.filter((t) => t.parent === parent);
  const inOrder = (parent = ""): Term[] => children(parent).flatMap((t) => [t, ...inOrder(t.id)]);
  const entry = (t: Term) => ({
    id: t.id,
    slug: t.title.toLowerCase(),
    status: "published",
    revision: 1,
    data: { title: t.title, ...(t.parent ? { parent: t.parent } : {}) },
  });
  return page
    .route("**/api/v1/collections/topics/**", async (route) => {
      const request = route.request();
      const path = new URL(request.url()).pathname.replace("/api/v1/collections/topics", "");
      if (path === "/reorder") {
        const ids: string[] = request.postDataJSON().ids;
        calls.push(`reorder ${ids.join(",")}`);
        // The siblings are placed in the order given: they move to the front of the array, in that order.
        const placed = ids.map((id) => terms.find((t) => t.id === id) as Term);
        const rest = terms.filter((t) => !ids.includes(t.id));
        terms.splice(0, terms.length, ...placed, ...rest);
        return route.fulfill({ status: 204 });
      }
      const id = path.replace("/entries/", "");
      const found = terms.find((t) => t.id === id);
      if (path.startsWith("/entries/") && found) {
        if (request.method() === "PUT") {
          const { data } = request.postDataJSON();
          calls.push(`parent ${id} -> ${data.parent ?? "root"}`);
          found.parent = data.parent ?? "";
        }
        return route.fulfill({ json: entry(found) });
      }
      if (path === "/entries" && request.method() === "POST") {
        const { slug, data } = request.postDataJSON();
        if (terms.some((t) => t.title === data.title))
          return route.fulfill({
            status: 409,
            json: { title: "Conflict", detail: "This address is taken." },
          });
        calls.push(`add ${slug} under ${data.parent ?? "root"}`);
        const term = { id: `t${terms.length + 1}`, title: data.title, parent: data.parent ?? "" };
        terms.push(term);
        return route.fulfill({ status: 201, json: { ...entry(term), status: "draft" } });
      }
      if (path === "/entries") return route.fulfill({ json: { entries: inOrder().map(entry), page: {} } });
      return route.fallback();
    })
    .then(() => calls);
}

const TERMS = (): Term[] => [
  { id: "t1", title: "News", parent: "" },
  { id: "t2", title: "Local", parent: "t1" },
  { id: "t3", title: "Sport", parent: "" },
  { id: "t4", title: "Cinema", parent: "" },
];

async function open(page: Page, hash: string, options: Partial<FakeApi> = {}, topics: object = TOPICS) {
  const api = await fakeApi(page, { collections: [topics, POSTS] as FakeApi["collections"], ...options });
  const calls = await termServer(page, TERMS());
  await page.goto(`/admin/${hash}`);
  return { api, calls };
}

const names = (page: Page) => page.locator(".admin-order-name").allTextContents();

test("terms are ordered with buttons and with keys, and each move is announced", async ({ page }) => {
  const { calls } = await open(page, "#/collections/topics");
  await page.getByRole("button", { name: "Order", exact: true }).press("Enter");
  await expect(page.getByRole("heading", { name: "Order of Topics" })).toBeVisible();
  expect(await names(page)).toEqual(["News", "Local", "Sport", "Cinema"]);

  // The first of its siblings cannot go up; the focus follows the button that was used.
  const down = page.getByRole("button", { name: "Move down: News" });
  await expect(page.getByRole("button", { name: "Move up: News" })).toBeDisabled();
  await down.press("Enter");
  await expect(page.getByText("News is number 2 of 3.")).toBeAttached();
  expect(await names(page)).toEqual(["Sport", "News", "Local", "Cinema"]);
  await expect.poll(() => calls).toEqual(["reorder t3,t1,t4"]);
  await expect(down).toBeFocused();

  // At the end of the list the button is off, so the focus goes to the next one in the row.
  await down.press("Enter");
  await expect(page.getByText("News is number 3 of 3.")).toBeAttached();
  await expect(down).toBeDisabled();
  await expect(page.getByRole("button", { name: "Move up: News" })).toBeFocused();

  // Alt and an arrow key do what the buttons do.
  await page.keyboard.press("Alt+ArrowUp");
  await expect(page.getByText("News is number 2 of 3.")).toBeAttached();
  await page.keyboard.press("Alt+ArrowRight");
  await expect(
    page.getByText("News moved. Its new place reaches the site when it is published."),
  ).toBeAttached();
  await expect.poll(() => calls.slice(-2)).toEqual(["parent t1 -> t3", "reorder t1"]);
  expect(await names(page)).toEqual(["Sport", "News", "Local", "Cinema"]);
  await noSeriousViolation(page);

  await page.getByRole("button", { name: "Done" }).press("Enter");
  await expect(page.getByRole("heading", { name: "Topics" })).toBeFocused();
  await expect(page.getByRole("button", { name: "Order", exact: true })).toBeVisible();
});

test("a term moves under another and out again, which edits its parent", async ({ page }) => {
  const { calls } = await open(page, "#/collections/topics");
  await page.getByRole("button", { name: "Order", exact: true }).press("Enter");
  await page.getByRole("button", { name: "Move under the one above: Cinema" }).press("Enter");
  await expect(
    page.getByText("Cinema moved. Its new place reaches the site when it is published."),
  ).toBeAttached();
  await expect.poll(() => calls).toEqual(["parent t4 -> t3", "reorder t4"]);
  expect(await names(page)).toEqual(["News", "Local", "Sport", "Cinema"]);
  // It is a child now: it can leave, but not go under anything.
  await expect(page.getByRole("button", { name: "Move under the one above: Cinema" })).toBeDisabled();
  await page.getByRole("button", { name: "Move out of its parent: Cinema" }).press("Enter");
  await expect.poll(() => calls.slice(2)).toEqual(["parent t4 -> root", "reorder t1,t3,t4"]);
  // A child of a root has the focus-visible controls too: nothing is drag-only.
  await expect(page.getByRole("button", { name: "Move out of its parent: Local" })).toBeEnabled();
});

test("what the role may not write is not sent back, and a read-only parent is not moved", async ({
  page,
}) => {
  const sent: string[] = [];
  page.on("request", (request) => {
    if (request.method() === "PUT") sent.push(JSON.stringify(request.postDataJSON().data));
  });
  await open(page, "#/collections/topics", {}, { ...TOPICS, read_only_fields: ["title"] });
  await page.getByRole("button", { name: "Order", exact: true }).press("Enter");
  await page.getByRole("button", { name: "Move under the one above: Cinema" }).press("Enter");
  await expect.poll(() => sent).toEqual(['{"parent":"t3"}']);
});

test("a parent the role may not change is not moved from the ordering screen; siblings still are", async ({
  page,
}) => {
  await open(page, "#/collections/topics", {}, { ...TOPICS, read_only_fields: ["parent"] });
  await page.getByRole("button", { name: "Order", exact: true }).press("Enter");
  await expect(page.getByRole("button", { name: "Move down: News" })).toBeEnabled();
  await expect(page.getByRole("button", { name: /Move under the one above/ })).toHaveCount(0);
  await expect(page.getByRole("button", { name: /Move out of its parent/ })).toHaveCount(0);
});

test("the ordering screen fits a phone, in the dark", async ({ page }) => {
  // The size and scheme are set before the screen loads: narrowing the window on this screen crashes Firefox's
  // page under axe (the sidebar turns into a sheet), which is the browser's fault and not what is checked here.
  await page.setViewportSize({ width: 390, height: 800 });
  await page.emulateMedia({ colorScheme: "dark" });
  await open(page, "#/collections/topics");
  await page.getByRole("button", { name: "Order", exact: true }).press("Enter");
  await expect(page.getByRole("button", { name: "Move down: News" })).toBeVisible();
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(390);
  await noSeriousViolation(page);
});

const POST = {
  id: "e1",
  slug: "first",
  status: "draft",
  revision: 1,
  updated_at: "2026-12-14T09:00:00Z",
  data: { title: "First", tags: ["t4"] },
};

// Spec: F-CONT-06, F-CONT-08: a missing term is added from the field that needs it, and chosen there.
test("a term is added from the picker with the keyboard, and chosen", async ({ page }) => {
  const { api, calls } = await open(page, "#/collections/posts/e1", { entries: [structuredClone(POST)] });
  const add = page.getByRole("button", { name: "New term in Topics" });
  await add.first().press("Enter");
  const dialog = page.getByRole("dialog", { name: "New term in Topics" });
  await expect(dialog.getByText("It starts as a draft")).toBeVisible();

  // A refusal is said in the dialog, and what was typed stays.
  await expect(dialog.getByLabel("Term", { exact: true })).toBeFocused();
  await page.keyboard.type("Sport");
  await page.keyboard.press("Enter");
  await expect(dialog.getByText("This address is taken.")).toBeVisible();

  await dialog.getByLabel("Term", { exact: true }).fill("Weather");
  await dialog.getByLabel("Parent term").selectOption({ label: "News" });
  await dialog.getByRole("button", { name: "Add", exact: true }).press("Enter");
  await expect(dialog).toHaveCount(0);
  await expect(add.first()).toBeFocused();
  await expect(page.getByText("“Weather” was added as a draft and chosen here.")).toBeVisible();
  const topic = page.getByLabel("Topic", { exact: true });
  await expect(topic).toHaveValue("t5");
  await expect(topic.locator("option")).toHaveText([
    "None",
    "News",
    "– Local",
    "– Weather",
    "Sport",
    "Cinema",
  ]);
  expect(calls).toEqual(["add weather under t1"]);
  await expect.poll(() => api.entries[0]?.data).toMatchObject({ topic: "t5", tags: ["t4"] });

  // A field that holds several terms keeps the ones it had.
  await add.last().press("Enter");
  await dialog.getByLabel("Term", { exact: true }).fill("Radio");
  await page.keyboard.press("Enter");
  await expect(page.getByRole("group", { name: "Tags" }).getByLabel("Radio")).toBeChecked();
  await expect.poll(() => api.entries[0]?.data).toMatchObject({ topic: "t5", tags: ["t4", "t6"] });
  await noSeriousViolation(page);
});

test("the dialog that adds a term from the picker has no violation and fits a phone", async ({ page }) => {
  await page.setViewportSize({ width: 390, height: 800 });
  await open(page, "#/collections/posts/e1", { entries: [structuredClone(POST)] });
  await page.getByRole("button", { name: "New term in Topics" }).first().press("Enter");
  await expect(page.getByRole("dialog", { name: "New term in Topics" })).toBeVisible();
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(390);
  await noSeriousViolation(page);
  await page.keyboard.press("Escape");
  await expect(page.getByRole("dialog", { name: "New term in Topics" })).toHaveCount(0);
});

for (const [who, topics] of [
  ["may not add a term", { ...TOPICS, can_create: false }],
  ["may not name one", { ...TOPICS, read_only_fields: ["title"] }],
] as const)
  test(`whoever ${who} only picks`, async ({ page }) => {
    await open(page, "#/collections/posts/e1", { entries: [structuredClone(POST)] }, topics);
    await expect(page.getByLabel("Topic", { exact: true })).toBeVisible();
    await expect(page.getByRole("button", { name: "New term in Topics" })).toHaveCount(0);
  });

test("the term picker shows the tree, and the list can be narrowed to a term", async ({ page }) => {
  const { api } = await open(page, "#/collections/posts/e1");
  api.entries = [
    {
      id: "e1",
      slug: "first",
      status: "draft",
      revision: 1,
      updated_at: "2026-12-14T09:00:00Z",
      data: { title: "First", topic: "t2" },
    },
  ];
  await page.reload();
  const topic = page.getByLabel("Topic", { exact: true });
  await expect(topic.locator("option")).toHaveText(["None", "News", "– Local", "Sport", "Cinema"]);
  await expect(topic).toHaveValue("t2");
  const tags = page.getByRole("group", { name: "Tags" });
  await expect(tags.locator("label", { hasText: "Local" })).toHaveCSS("padding-inline-start", "20px");
  await tags.getByLabel("Cinema").check();
  await noSeriousViolation(page);

  // The list asks the server for the entries that carry the term.
  const filters: (string | null)[] = [];
  await page.route("**/api/v1/collections/posts/entries?**", (route) => {
    const filter = new URL(route.request().url()).searchParams.get("filter");
    filters.push(filter);
    return route.fulfill({ json: { entries: filter ? [] : api.entries, page: {} } });
  });
  await page.goto("/admin/#/collections/posts");
  const filter = page.getByLabel("Filter by Topic");
  await filter.selectOption({ label: "Sport" });
  await expect(page.getByText("No entry matches.")).toBeVisible();
  await expect.poll(() => filters.at(-1)).toBe('{"topic":"t3"}');
  await page.getByLabel("Filter by Tags").selectOption({ label: "Cinema" });
  await expect.poll(() => filters.at(-1)).toBe('{"topic":"t3","tags":{"contains":"t4"}}');
  await filter.selectOption({ label: "Any Topic" });
  await page.getByLabel("Filter by Tags").selectOption({ label: "Any Tags" });
  await expect(page.getByRole("link", { name: "First" })).toBeVisible();
  await expect.poll(() => filters.at(-1)).toBeNull();
});
