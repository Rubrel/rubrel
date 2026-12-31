import { expect, test } from "@playwright/test";
import { openEntryTab } from "./entry-tab";
import { ARTICLES, doc, entryOf, fakeApi } from "./admin-api";
import { noSeriousViolation } from "./axe";

// Spec: F-CONT-01, F-EDIT-01, F-EDIT-04, F-EDIT-06, F-USR-01, ADR-0046: the admin at /admin/.

const screens = [
  { name: "sign-in", hash: "", signedIn: false, ready: "API token" },
  { name: "home", hash: "", signedIn: true, ready: "Recent work" },
  { name: "collections", hash: "#/collections", signedIn: true, ready: "Articles" },
  { name: "new collection", hash: "#/new-collection", signedIn: true, ready: "URL pattern" },
  { name: "entry list", hash: "#/collections/articles", signedIn: true, ready: "Hello" },
  { name: "entry editor", hash: "#/collections/articles/e1", signedIn: true, ready: "First words" },
  { name: "general settings", hash: "#/settings/general", signedIn: true, ready: "Default language" },
  { name: "redirects", hash: "#/settings/redirects", signedIn: true, ready: "/articles/first" },
  { name: "AI usage", hash: "#/settings/ai", signedIn: true, ready: "Publish llms.txt" },
  {
    name: "agent traffic",
    hash: "#/settings/traffic",
    signedIn: true,
    ready: "No visit of an agent in this period.",
  },
];

for (const screen of screens) {
  for (const theme of ["light", "dark"] as const) {
    for (const width of [1280, 390]) {
      test(`${screen.name} has no serious or critical axe violation (${theme}, ${width}px)`, async ({
        page,
      }) => {
        await page.setViewportSize({ width, height: 800 });
        await fakeApi(page, { signedIn: screen.signedIn, entries: [entryOf("Hello")] });
        await page.goto(`/admin/${screen.hash}`);
        await expect(page.getByText(screen.ready).first()).toBeVisible();
        await page.waitForLoadState("networkidle");
        if (theme === "dark") await page.evaluate(() => document.documentElement.classList.add("dark"));
        await noSeriousViolation(page);
      });
    }
  }

  // WCAG 1.4.10: no horizontal scrolling down to 320 px.
  test(`${screen.name} reflows on a narrow phone`, async ({ page }) => {
    await page.setViewportSize({ width: 320, height: 640 });
    await fakeApi(page, { signedIn: screen.signedIn, entries: [entryOf("Hello")] });
    await page.goto(`/admin/${screen.hash}`);
    await expect(page.getByText(screen.ready).first()).toBeVisible();
    await page.waitForLoadState("networkidle");
    // What sticks out of the window, outside the areas that scroll on their own.
    const outside = await page.evaluate(() =>
      [...document.querySelectorAll("body *:not([data-slot=table-container] *, .rubrel-tip, .rubrel-tip *)")]
        .filter((element) => element.getBoundingClientRect().right > window.innerWidth + 0.5)
        .map((element) => `${element.tagName} ${element.getAttribute("class")}`),
    );
    expect(outside).toEqual([]);
    expect(
      await page.evaluate(() => document.documentElement.scrollWidth - window.innerWidth),
    ).toBeLessThanOrEqual(0);
    if (screen.name === "entry editor") {
      await expect(page.getByRole("button", { name: "Editor options" })).toBeInViewport({ ratio: 1 });
    }
  });
}

test("a collection and an article are created from the keyboard", async ({ page }) => {
  const api = await fakeApi(page, { signedIn: false, collections: [] });
  await page.goto("/admin/");
  await page.getByLabel("API token").fill("wrong");
  await page.keyboard.press("Enter");
  await expect(page.getByRole("alert")).toHaveText(
    "This token does not open the admin. Check it and try again.",
  );
  await page.getByLabel("API token").fill("good-token");
  await page.keyboard.press("Enter");

  await page.getByRole("link", { name: "New collection" }).press("Enter");
  await expect(page.getByRole("heading", { name: "New collection" })).toBeFocused();
  await page.getByLabel("Name", { exact: true }).fill("Notes d'été");
  await expect(page.getByLabel("Handle")).toHaveValue("notes-d-ete");
  await expect(page.getByLabel("URL pattern")).toHaveValue("/notes-d-ete/{slug}");
  await page.keyboard.press("Enter");

  await expect(page.getByRole("heading", { name: "Notes d'été" })).toBeFocused();
  expect(api.collections[0]?.model).toMatchObject({
    blueprints: [{ fields: [{ key: "title" }, { key: "body", type: "blocks" }] }],
  });
  await page.getByRole("button", { name: "New entry" }).press("Enter");
  await expect(page.getByLabel("Title", { exact: true })).toBeFocused();
  await page.getByLabel("Title", { exact: true }).fill("Hello world");
  await expect(page.getByLabel("Slug")).toHaveValue("hello-world");
  await page.keyboard.press("Enter");

  const title = page.getByRole("textbox", { name: "Title" });
  await expect(title).toHaveValue("Hello world");
  await expect(page.getByRole("textbox", { name: "Content" })).toBeVisible();
  await title.press("Enter");
  await expect(page.getByRole("textbox", { name: "Content" })).toBeFocused();
  await page.keyboard.type("The first paragraph.");
  await expect(page.getByText("Saved", { exact: true })).toBeVisible();
  expect(api.entries[0]?.data).toMatchObject({ title: "Hello world", body: { type: "doc" } });
  expect(JSON.stringify(api.entries[0]?.data.body)).toContain("The first paragraph.");
});

test("opening an entry writes nothing", async ({ page }) => {
  const api = await fakeApi(page, { entries: [entryOf("Hello")] });
  await page.goto("/admin/#/collections/articles/e1");
  await expect(page.getByText("First words")).toBeVisible();
  await page.waitForTimeout(1500); // longer than the autosave delay
  expect(api.writes).toEqual([]);
});

test("a failed save says so, keeps the text and can be retried", async ({ page }) => {
  const api = await fakeApi(page, { entries: [entryOf("Hello")], failSaves: 500 });
  await page.goto("/admin/#/collections/articles/e1");
  await openEntryTab(page);
  await page.getByLabel("Summary").fill("Short");
  await expect(page.getByText("Not saved")).toBeVisible();
  await expect(page.getByRole("alert")).toContainText("The server refused the draft.");

  // Leaving asks first; staying keeps the screen.
  await page.getByRole("link", { name: "Back to Articles" }).click();
  await page.getByRole("alertdialog").getByRole("button", { name: "Cancel" }).click();
  await expect(page.getByLabel("Summary")).toHaveValue("Short");
  await expect(page).toHaveURL(/#\/collections\/articles\/e1$/);

  api.failSaves = 0;
  await page.getByRole("button", { name: "Save again" }).click();
  await expect(page.getByText("Saved", { exact: true })).toBeVisible();
  expect(api.entries[0]?.data.summary).toBe("Short");
});

test("the preview saves the draft before it asks for a link", async ({ page }) => {
  const api = await fakeApi(page, { entries: [entryOf("Hello")] });
  await page.goto("/admin/#/collections/articles/e1");
  await page.getByText("First words").click();
  await page.keyboard.type("!");
  await page.getByRole("button", { name: "Device preview", exact: true }).click();
  await expect(page.locator("iframe")).toHaveAttribute("src", "/preview/abc");
  expect(api.writes.slice(0, 2)).toEqual([
    "PUT /collections/articles/entries/e1",
    "POST /collections/articles/entries/e1/preview",
  ]);
});

// Spec: F-EDIT-06: the page shows the title and the fields too, so the preview follows them.
test("the preview follows the title, not only the text", async ({ page }) => {
  const api = await fakeApi(page, { entries: [entryOf("Hello")] });
  await page.goto("/admin/#/collections/articles/e1");
  await page.getByRole("button", { name: "Device preview", exact: true }).click();
  await expect(page.locator("iframe")).toHaveAttribute("src", "/preview/abc");
  const links = () => api.writes.filter((write) => write.endsWith("/preview")).length;
  expect(links()).toBe(1);
  await page.getByRole("textbox", { name: "Title" }).fill("Hello again");
  await expect.poll(links).toBe(2);
  expect(api.entries[0]?.data.title).toBe("Hello again");
});

test("a session that ends while writing loses nothing", async ({ page }) => {
  const api = await fakeApi(page, { entries: [entryOf("Hello")] });
  await page.goto("/admin/#/collections/articles/e1");
  await expect(page.getByText("First words")).toBeVisible();
  api.signedIn = false;
  await page.getByRole("textbox", { name: "Title" }).fill("Hello again");
  const dialog = page.getByRole("dialog");
  await expect(dialog).toContainText("Your session has ended.");
  await noSeriousViolation(page);
  await dialog.getByLabel("API token").fill("good-token");
  await page.keyboard.press("Enter");
  await expect(page.getByText("Saved", { exact: true })).toBeVisible();
  expect(api.entries[0]?.data.title).toBe("Hello again");
});

test("an ended session can be left without the token", async ({ page }) => {
  const api = await fakeApi(page, { entries: [entryOf("Hello")] });
  await page.goto("/admin/#/collections/articles/e1");
  await expect(page.getByText("First words")).toBeVisible();
  api.signedIn = false;
  await page.getByRole("textbox", { name: "Title" }).fill("Hello again");
  await page.getByRole("dialog").getByRole("button", { name: "Leave without saving" }).press("Enter");
  await expect(page.getByRole("heading", { name: "Sign in" })).toBeVisible();
  await expect(page.getByRole("dialog")).toHaveCount(0);
});

test("an entry with a block this editor does not know is not opened", async ({ page }) => {
  const body = { type: "doc", content: [{ type: "hero", attrs: { title: "Theme block" } }] };
  const api = await fakeApi(page, { entries: [entryOf("Hello", body)] });
  await page.goto("/admin/#/collections/articles/e1");
  await expect(page.getByRole("alert")).toContainText("this editor cannot show");
  await expect(page.getByRole("textbox", { name: "Content" })).toHaveCount(0);
  expect(api.writes).toEqual([]);
});

test("signing out returns to the sign-in screen", async ({ page }) => {
  const api = await fakeApi(page, { collections: [ARTICLES], entries: [entryOf("Hello", doc("x"))] });
  await page.goto("/admin/#/collections");
  await page.getByRole("button", { name: "Sign out" }).click();
  await expect(page.getByLabel("API token")).toBeVisible();
  expect(api.signedIn).toBe(false);
});

test("ADR-0086: the new entry dialog and the row menu pass axe and close with Escape", async ({ page }) => {
  await fakeApi(page, { entries: [entryOf("Hello")] });
  await page.goto("/admin/#/collections/articles");
  await page.getByRole("button", { name: "Actions for Hello" }).click();
  await expect(page.getByRole("menuitem", { name: "Delete Hello" })).toBeVisible();
  await noSeriousViolation(page);
  await page.keyboard.press("Escape");
  await expect(page.getByRole("menuitem", { name: "Delete Hello" })).toBeHidden();
  await page.getByRole("button", { name: "New entry" }).click();
  const dialog = page.getByRole("dialog");
  await expect(dialog.getByLabel("Title", { exact: true })).toBeFocused();
  await noSeriousViolation(page);
  await page.keyboard.press("Escape");
  await expect(dialog).toBeHidden();
});
