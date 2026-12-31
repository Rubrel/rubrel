import { expect, test, type Page } from "@playwright/test";
import { ARTICLES, entryOf, fakeApi, SESSION } from "./admin-api";
import { noSeriousViolation } from "./axe";

// Spec: F-EDIT-02, F-EDIT-05, ADR-0080: starting an entry from a template, saving one, and the warning
// that someone else has the entry open. The Go tests cover the real routes; this fakes them.

const AT = "2026-12-15T09:12:00Z";
const doc = (text: string, locked = false) => ({
  type: "doc",
  content: [
    { type: "paragraph", attrs: { id: "a" }, content: [{ type: "text", text }] },
    {
      type: "section",
      attrs: { id: "band", locked },
      content: [{ type: "paragraph", content: [{ type: "text", text: "Fixed" }] }],
    },
  ],
});

const TEMPLATES = [
  {
    id: "faq",
    name: "FAQ",
    description: "Questions and answers.",
    shipped: true,
    data: { $document: doc("Ask away", true) },
  },
  { id: "weekly", name: "Weekly note", description: "", shipped: false, data: { summary: "Every week" } },
];

async function open(page: Page, route: string, may = false, start = "") {
  const api = await fakeApi(page, { entries: [entryOf("Hello", doc("Intro"))] });
  const calls: string[] = [];
  const holder = { name: "Ben", you: false, since: AT };
  const claim = { held: false, holder, beat: 15 };
  await page.route("**/api/v1/session", (r) =>
    r.fulfill({ json: { ...SESSION, permissions: { ...SESSION.permissions, manage_templates: may } } }),
  );
  await page.route("**/api/v1/admin/**", async (r) => {
    const request = r.request();
    const { pathname } = new URL(request.url());
    // What AI may do for the entry is asked for too (ADR 0099), and has specs of its own.
    if (pathname.includes("/admin/ai/")) return r.fulfill({ status: 404 });
    calls.push(`${request.method()} ${pathname.replace("/api/v1/admin", "")}`);
    if (pathname.endsWith("/templates") && request.method() === "GET") {
      return r.fulfill({ json: { templates: TEMPLATES, start, can_manage: may } });
    }
    if (pathname.endsWith("/templates/start")) {
      start = request.postDataJSON().template;
      return r.fulfill({ status: 204 });
    }
    if (pathname.endsWith("/templates")) return r.fulfill({ status: 201, json: { id: "t1", name: "x" } });
    if (pathname.endsWith("/take")) return r.fulfill({ json: { held: true, beat: 15 } });
    if (pathname.endsWith("/lock") && request.method() === "DELETE") return r.fulfill({ status: 204 });
    return r.fulfill({ json: route === "held" ? { held: true, beat: 15 } : claim });
  });
  return { api, calls };
}

test("an entry starts from a template, with its blocks and fields", async ({ page }) => {
  const { api } = await open(page, "held");
  await page.goto("/admin/#/collections/articles");
  await page.getByRole("button", { name: "New entry" }).click();
  const dialog = page.getByRole("dialog");
  await expect(dialog.getByLabel("Start from")).toBeVisible();
  await expect(dialog.getByLabel("Start from").locator("option")).toHaveText([
    "A blank page",
    "FAQ",
    "Weekly note",
  ]);
  await noSeriousViolation(page);
  await dialog.getByLabel("Start from").selectOption("faq");
  await expect(dialog).toContainText("Questions and answers.");
  await dialog.getByLabel("Title").fill("Help");
  await dialog.getByRole("button", { name: "Create draft" }).click();
  await expect.poll(() => api.entries.length).toBe(2);
  const created = api.entries[1]?.data as {
    title: string;
    body: { content: { attrs: { locked?: boolean } }[] };
  };
  expect(created.title).toBe("Help");
  expect(created.body.content[1]?.attrs.locked).toBe(true);
});

test("a saved template fills the fields the collection has", async ({ page }) => {
  const { api } = await open(page, "held");
  await page.goto("/admin/#/collections/articles");
  await page.getByRole("button", { name: "New entry" }).click();
  const dialog = page.getByRole("dialog");
  await dialog.getByLabel("Start from").selectOption("weekly");
  await dialog.getByLabel("Title").fill("Week 50");
  await dialog.getByRole("button", { name: "Create draft" }).click();
  await expect.poll(() => api.entries.length).toBe(2);
  expect(api.entries[1]?.data).toMatchObject({ title: "Week 50", summary: "Every week" });
});

// Spec: F-EDIT-02: the new entries of a collection start from the template chosen for it.
test("a new entry starts from the template of its collection, or from a blank page", async ({ page }) => {
  const { api } = await open(page, "held", false, "weekly");
  await page.goto("/admin/#/collections/articles");
  await page.getByRole("button", { name: "New entry" }).click();
  const dialog = page.getByRole("dialog");
  await expect(dialog.getByLabel("Start from")).toHaveValue("weekly");
  await expect(dialog.getByText("Every new entry here starts from this.")).toBeVisible();
  // Its author may choose otherwise, and not change it for the others.
  await expect(dialog.getByRole("button", { name: /Start every new entry/ })).toHaveCount(0);
  await dialog.getByLabel("Title").fill("Week 51");
  await page.keyboard.press("Enter");
  await expect.poll(() => api.entries.length).toBe(2);
  expect(api.entries[1]?.data).toMatchObject({ title: "Week 51", summary: "Every week" });
});

// A template saved from an entry carries its blueprint, which the dialog then takes.
test("the template of a collection brings its blueprint", async ({ page }) => {
  const { api } = await open(page, "held", false, "weekly");
  const fields = [
    { key: "title", type: "text", label: "Title" },
    { key: "summary", type: "text", label: "Summary" },
  ];
  const model = {
    blueprints: [
      { key: "plain", label: "Plain", fields },
      { key: "weekly", label: "Weekly", fields },
    ],
  };
  api.collections = [{ ...ARTICLES, model }];
  await page.route("**/api/v1/admin/collections/articles/templates", (r) =>
    r.fulfill({
      json: {
        templates: [{ ...TEMPLATES[1], data: { _blueprint: "weekly", summary: "Every week" } }],
        start: "weekly",
        can_manage: false,
      },
    }),
  );
  await page.goto("/admin/#/collections/articles");
  await page.getByRole("button", { name: "New entry" }).click();
  const dialog = page.getByRole("dialog");
  await expect(dialog.getByLabel("Start from")).toHaveValue("weekly");
  await expect(dialog.getByLabel("Blueprint")).toHaveValue("weekly");
  await dialog.getByLabel("Title").fill("Week 52");
  await page.keyboard.press("Enter");
  await expect.poll(() => api.entries.length).toBe(2);
  expect(api.entries[1]?.data).toMatchObject({ _blueprint: "weekly", summary: "Every week" });
});

test("a person who manages templates chooses what the entries of a collection start from", async ({
  page,
}) => {
  const { calls } = await open(page, "held", true);
  await page.goto("/admin/#/collections/articles");
  await page.getByRole("button", { name: "New entry" }).click();
  const dialog = page.getByRole("dialog");
  const always = dialog.getByRole("button", { name: "Start every new entry here from this" });
  await expect(dialog.getByLabel("Start from")).toHaveValue("");
  await expect(always).toHaveCount(0);
  await dialog.getByLabel("Start from").selectOption("faq");
  await always.press("Enter");
  await expect(dialog.getByText("Every new entry here starts from this.")).toBeVisible();
  await expect(dialog.getByLabel("Start from")).toBeFocused();
  expect(calls).toContain("PUT /collections/articles/templates/start");
  await noSeriousViolation(page);
  await page.reload();
  await page.getByRole("button", { name: "New entry" }).click();
  await expect(dialog.getByLabel("Start from")).toHaveValue("faq");
  // Back to a blank page.
  await dialog.getByLabel("Start from").selectOption("");
  await always.press("Enter");
  await expect(always).toHaveCount(0);
});

test("someone else's lock is a warning that never stops the writing", async ({ page }) => {
  const { api, calls } = await open(page, "taken");
  await page.goto("/admin/#/collections/articles/e1");
  const notice = page.getByRole("status").filter({ hasText: "Ben has had this entry open since" });
  await expect(notice).toBeVisible();
  await noSeriousViolation(page);
  // Saving goes on.
  await page.getByRole("textbox", { name: "Title" }).fill("Still saved");
  await expect(page.getByText("Saved", { exact: true })).toBeVisible();
  expect(api.entries[0]?.data.title).toBe("Still saved");
  // Taking over is a button, and the warning goes.
  await notice.getByRole("button", { name: "Take over editing" }).click();
  await expect(page.getByText("You are the one editing this entry again.")).toBeVisible();
  expect(calls).toContain("POST /collections/articles/entries/e1/lock/take");
});

test("a person who manages templates saves an entry as one", async ({ page }) => {
  const { calls } = await open(page, "held", true);
  await page.goto("/admin/#/collections/articles/e1");
  await page.getByRole("button", { name: "Save as a template" }).click();
  const dialog = page.getByRole("dialog");
  await noSeriousViolation(page);
  await dialog.getByLabel("Template name").fill("Weekly");
  await dialog.getByRole("button", { name: "Save template" }).click();
  await expect(page.getByText("Saved as a template: Weekly.")).toBeVisible();
  expect(calls).toContain("POST /collections/articles/templates");
});

test("others are not offered to save a template", async ({ page }) => {
  await open(page, "held", false);
  await page.goto("/admin/#/collections/articles/e1");
  await expect(page.getByRole("textbox", { name: "Content" })).toBeVisible();
  await expect(page.getByRole("button", { name: "Save as a template" })).toHaveCount(0);
});

test("the editor refuses a change in a locked block", async ({ page }) => {
  await open(page, "held");
  // The entry's own document, with the band locked.
  const api = await fakeApi(page, { entries: [entryOf("Hello", doc("Intro", true))] });
  await page.goto("/admin/#/collections/articles/e1");
  const band = page.locator(".rubrel-locked");
  await expect(band).toHaveAttribute("aria-description", "Locked by a template");
  await band.click();
  await page.keyboard.type("Q");
  await expect(band).toContainText("Fixed");
  await expect(band).not.toContainText("Q");
  await expect(page.getByText("This block is locked by a template and cannot be changed")).toBeVisible();
  expect(api.writes).toEqual([]);
});

test("the notice fits at 390px", async ({ page }) => {
  await page.setViewportSize({ width: 390, height: 800 });
  await open(page, "taken");
  await page.goto("/admin/#/collections/articles/e1");
  const notice = page.getByRole("status").filter({ hasText: "Ben has had this entry open" });
  await expect(notice).toBeVisible();
  const box = await notice.boundingBox();
  expect(box && box.x >= 0 && box.x + box.width <= 390).toBe(true);
});
