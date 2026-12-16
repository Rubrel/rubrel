import { expect, test, type Page } from "@playwright/test";
import { ARTICLES, entryOf, fakeApi, type FakeEntry } from "./admin-api";
import { noSeriousViolation } from "./axe";

// Spec: F-CONT-01, F-EDIT-02, F-EDIT-03, F-RECH-01, ADR-0089: the tasks of a list, done in a few clicks.

const entry = (id: string, title: string, more: Partial<FakeEntry> = {}): FakeEntry => ({
  ...entryOf(title),
  id,
  slug: title.toLowerCase().replaceAll(" ", "-"),
  ...more,
});

const THREE = () => [
  entry("e1", "First draft"),
  entry("e2", "Second draft"),
  entry("e3", "Online", { status: "published", published_revision: 1 }),
];

// More than a short list: the filters show.
const MANY = () => [...THREE(), ...[4, 5, 6, 7, 8].map((n) => entry(`e${n}`, `Note ${n}`))];

async function openList(page: Page, entries = THREE()) {
  const api = await fakeApi(page, { entries });
  await page.goto("/admin/#/collections/articles");
  await expect(page.getByRole("table")).toBeVisible();
  return api;
}

const toasts = (page: Page) => page.getByRole("region", { name: "Notifications" });
const bar = (page: Page) => page.getByRole("region", { name: "Selected entries" });
const tick = (page: Page, title: string) => page.getByRole("checkbox", { name: `Select ${title}` });

test("several drafts are published at once, after a question", async ({ page }) => {
  const api = await openList(page);
  await tick(page, "First draft").click();
  await tick(page, "Second draft").click({ modifiers: ["Shift"] });
  await expect(bar(page)).toContainText("2 selected");
  await bar(page).getByRole("button", { name: "Publish", exact: true }).click();
  await expect(page.getByRole("alertdialog")).toContainText("Publish 2 entries?");
  expect(api.writes).toEqual([]);
  await page.getByRole("button", { name: "Continue" }).click();
  await expect(toasts(page)).toContainText("Published: 2 entries.");
  expect(api.writes).toEqual([
    "POST /collections/articles/entries/e1/publish",
    "POST /collections/articles/entries/e2/publish",
  ]);
  await expect(bar(page)).toHaveCount(0);
});

test("Shift extends the selection over a range, and Escape clears it", async ({ page }) => {
  await openList(page);
  await tick(page, "First draft").click();
  await tick(page, "Online").click({ modifiers: ["Shift"] });
  await expect(bar(page)).toContainText("3 selected");
  await tick(page, "Online").press("Escape");
  await expect(bar(page)).toHaveCount(0);
});

test("archiving drafts can be undone, once", async ({ page }) => {
  const api = await openList(page);
  await page.getByRole("button", { name: "Draft: change the status of First draft" }).click();
  await page.getByRole("menuitem", { name: "Archive" }).click();
  await expect(toasts(page)).toContainText("Archived: First draft.");
  await toasts(page).getByRole("button", { name: "Undo" }).click();
  await expect(toasts(page)).toContainText("Restored to draft: First draft.");
  expect(api.writes).toEqual([
    "POST /collections/articles/entries/e1/archive",
    "POST /collections/articles/entries/e1/unarchive",
  ]);
});

test("archiving what is online asks first and offers no undo", async ({ page }) => {
  await openList(page);
  await page.getByRole("button", { name: "Published: change the status of Online" }).click();
  await page.getByRole("menuitem", { name: "Archive" }).click();
  await expect(page.getByRole("alertdialog")).toContainText("What is online goes offline.");
  await page.getByRole("button", { name: "Continue" }).click();
  await expect(toasts(page)).toContainText("Archived: Online.");
  await expect(toasts(page).getByRole("button", { name: "Undo" })).toHaveCount(0);
});

test("what the server refuses stays on the screen, entry by entry", async ({ page }) => {
  await openList(page);
  await page.route("**/entries/e2/publish", (route) =>
    route.fulfill({ status: 403, json: { detail: "You may not do this." } }),
  );
  await page.getByRole("checkbox", { name: "Select all entries shown" }).click();
  await bar(page).getByRole("button", { name: "Publish", exact: true }).click();
  await page.getByRole("button", { name: "Continue" }).click();
  await expect(page.getByRole("alert")).toContainText("Second draft: You may not do this.");
  await expect(toasts(page)).toContainText("Published: First draft.");
});

test("an entry whose rights stop at reading offers no step that takes the publish right", async ({
  page,
}) => {
  const writer = { ...ARTICLES, can_publish: false, can_delete: false };
  await fakeApi(page, { collections: [writer], entries: THREE() });
  await page.goto("/admin/#/collections/articles");
  await page.getByRole("checkbox", { name: "Select all entries shown" }).click();
  await expect(bar(page).getByRole("button", { name: "Send to review" })).toBeVisible();
  for (const name of ["Publish", "Unpublish", "Delete"]) {
    await expect(bar(page).getByRole("button", { name, exact: true })).toHaveCount(0);
  }
});

test("the server narrows by status and word, and the view is saved and found again", async ({ page }) => {
  await openList(page, MANY());
  await page.getByRole("button", { name: "Drafts", exact: true }).click();
  await expect(tick(page, "Online")).toHaveCount(0);
  const asked = page.waitForRequest((r) => r.url().includes("filter="));
  await page.getByRole("searchbox").fill("second");
  expect(JSON.parse(new URL((await asked).url()).searchParams.get("filter") as string)).toEqual({
    status: "draft",
    title: { contains: "second" },
  });
  await expect(tick(page, "First draft")).toHaveCount(0);

  await page.getByRole("button", { name: "Save view" }).click();
  await page.getByLabel("Name of the view").fill("My second");
  await page.keyboard.press("Enter");
  await page.getByRole("button", { name: "Reset filters" }).click();
  await expect(tick(page, "Online")).toBeVisible();
  await page.getByRole("combobox", { name: "Saved views" }).selectOption("My second");
  await expect(page.getByRole("searchbox")).toHaveValue("second");

  // Coming back from an entry, the list is as it was left.
  await page.getByRole("link", { name: "Second draft" }).click();
  await page.getByRole("link", { name: "Back to Articles" }).click();
  await expect(page.getByRole("searchbox")).toHaveValue("second");
});

test("a short list has no filters to clutter it", async ({ page }) => {
  await openList(page);
  await expect(page.getByRole("searchbox")).toHaveCount(0);
});

test("the focus is not lost when the selection bar leaves", async ({ page }) => {
  await openList(page);
  await tick(page, "First draft").click();
  await bar(page).getByRole("button", { name: "Archive" }).press("Enter");
  await expect(page.getByRole("checkbox", { name: "Select all entries shown" })).toBeFocused();
});

test("a row opens its entry wherever it is clicked, and its controls keep their click", async ({ page }) => {
  await openList(page);
  await tick(page, "First draft").click();
  await expect(page).toHaveURL(/#\/collections\/articles$/);
  await page.getByRole("row", { name: /First draft/ }).click({ position: { x: 200, y: 8 } });
  await expect(page).toHaveURL(/#\/collections\/articles\/e1$/);
});

test("a title is changed from the list", async ({ page }) => {
  const api = await openList(page);
  await page.getByRole("button", { name: "Actions for First draft" }).click();
  await page.getByRole("menuitem", { name: "Quick edit" }).click();
  await page.getByRole("dialog").getByLabel("Title").fill("Renamed");
  await page.keyboard.press("Enter");
  await expect(page.getByRole("link", { name: "Renamed" })).toBeVisible();
  expect(api.writes).toEqual(["PUT /collections/articles/entries/e1"]);
});

test("entries are created one after the other without leaving the list", async ({ page }) => {
  const api = await openList(page);
  await page.getByRole("button", { name: "New entry" }).click();
  const dialog = page.getByRole("dialog");
  for (const title of ["One more", "And another"]) {
    await dialog.getByLabel("Title", { exact: true }).fill(title);
    await page.keyboard.press("ControlOrMeta+Enter");
    await expect(dialog.getByRole("status")).toContainText(`“${title}” was created.`);
    await expect(dialog.getByLabel("Title", { exact: true })).toBeFocused();
  }
  await page.keyboard.press("Escape");
  await expect(page.getByRole("link", { name: "And another" })).toBeVisible();
  expect(api.writes).toHaveLength(2);
});

test("home starts an entry in one click and lists what waits", async ({ page }) => {
  await fakeApi(page, { entries: [entry("e1", "Waiting", { status: "in_review" })] });
  await page.goto("/admin/#/home");
  await expect(page.getByRole("region", { name: "Awaiting review" })).toContainText("Waiting");
  await page.getByRole("button", { name: "New entry in Articles" }).click();
  await expect(page.getByRole("dialog", { name: "New entry" }).getByLabel("Title")).toBeFocused();
});

test("the first visit says what to do", async ({ page }) => {
  await fakeApi(page, { collections: [] });
  await page.goto("/admin/#/home");
  await expect(page.getByRole("main")).toContainText("Three steps to a first page");
  await noSeriousViolation(page);
});

for (const scheme of ["light", "dark"] as const) {
  for (const width of [1280, 390]) {
    test(`the selection bar and a toast pass axe (${scheme}, ${width}px)`, async ({ page }) => {
      await page.emulateMedia({ colorScheme: scheme });
      await page.setViewportSize({ width, height: 800 });
      await openList(page);
      await page.getByRole("button", { name: "Draft: change the status of First draft" }).click();
      await page.getByRole("menuitem", { name: "Archive" }).click();
      await expect(toasts(page)).toContainText("Archived");
      await tick(page, "Second draft").click();
      await expect(bar(page)).toBeVisible();
      await noSeriousViolation(page);
      // A toast keeps nothing from the screen: the palette still opens.
      await page.keyboard.press("ControlOrMeta+k");
      await expect(page.getByRole("dialog", { name: "Command palette" })).toBeVisible();
    });
  }
}
