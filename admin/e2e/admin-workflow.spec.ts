import { expect, test, type Page } from "@playwright/test";
import { openEntryTab } from "./entry-tab";
import { ARTICLES, entryOf, fakeApi, saveElsewhere, type FakeApi } from "./admin-api";
import { noSeriousViolation } from "./axe";
import { photoOf } from "./media-api";

// Spec: F-EDIT-03, F-EDIT-04, F-EDIT-06, F-USR-01, ADR-0044, ADR-0047: publishing, the history, saves
// that meet someone else's, read-only fields and the theme's blocks in the admin.

async function open(page: Page, initial: Partial<FakeApi> = {}) {
  const api = await fakeApi(page, { entries: [entryOf("Hello")], ...initial });
  await page.goto("/admin/#/collections/articles/e1");
  await expect(page.getByRole("textbox", { name: "Content" })).toBeVisible();
  return api;
}

const title = (page: Page) => page.getByRole("textbox", { name: "Title" });

test("an entry is published from the revision on screen", async ({ page }) => {
  const api = await open(page);
  await title(page).fill("Hello readers");
  await page.getByRole("button", { name: "Publish", exact: true }).click();
  const dialog = page.getByRole("dialog", { name: "Publishing and history" });
  await expect(dialog).toContainText("This entry is not online.");
  await noSeriousViolation(page);
  await dialog.getByRole("button", { name: "Publish now" }).click();
  await expect(dialog).toContainText("This entry is online.");
  expect(api.entries[0]?.published_revision).toBe(2);
  expect(api.entries[0]?.data.title).toBe("Hello readers");

  // Writing again changes the draft only, and the dialog says so.
  await dialog.getByRole("button", { name: "Close" }).click();
  await title(page).fill("Hello again");
  await expect(page.getByText("Saved", { exact: true })).toBeVisible();
  await page.getByRole("button", { name: "Publish", exact: true }).click();
  await expect(dialog).toContainText("your latest changes are not published");
});

test("someone who may not publish is not offered to", async ({ page }) => {
  await open(page, { collections: [{ ...ARTICLES, can_publish: false }] });
  await page.getByRole("button", { name: "Publish", exact: true }).click();
  const dialog = page.getByRole("dialog");
  await expect(dialog.getByRole("button", { name: "Send to review" })).toBeVisible();
  await expect(dialog.getByRole("button", { name: "Publish now" })).toHaveCount(0);
  await expect(dialog).toContainText("needs a permission your role does not have");
});

test("revisions are compared and restored", async ({ page }) => {
  const api = await open(page);
  // "Saved" is also what the page says before the edit is sent: it counts once the save has been answered.
  const saved = page.waitForResponse(
    (response) => response.request().method() === "PUT" && response.url().endsWith("/entries/e1"),
  );
  await title(page).fill("Second title");
  expect((await saved).ok()).toBe(true);
  await expect(page.getByText("Saved", { exact: true })).toBeVisible();
  expect(api.entries[0]?.data.title).toBe("Second title");
  await page.getByRole("button", { name: "Publish", exact: true }).click();
  const dialog = page.getByRole("dialog");
  await dialog.getByRole("button", { name: "Show revisions" }).press("Enter");
  // The button is gone: the keyboard goes on from the first revision, not from the top of the dialog.
  await expect(dialog.getByRole("listitem").filter({ hasText: "Revision 2" })).toBeFocused();
  await dialog.getByRole("button", { name: "Compare revision 1 with the current one" }).press("Enter");
  await expect(dialog.getByRole("row", { name: "title Hello Second title" })).toBeVisible();
  await noSeriousViolation(page);
  await dialog.getByRole("button", { name: "Restore revision 1" }).press("Enter");
  await page.getByRole("alertdialog").getByRole("button", { name: "Continue" }).click();
  await expect(title(page)).toHaveValue("Hello");
  expect(api.entries[0]?.data.title).toBe("Hello");
});

// A save that meets someone else's: the text stays, and the person chooses.
async function conflict(page: Page) {
  const api = await open(page);
  saveElsewhere(api, { title: "Theirs" });
  await title(page).fill("Mine");
  const notice = page.getByRole("alert").filter({ hasText: "Someone else saved this entry" });
  await expect(notice).toBeVisible();
  await expect(title(page)).toHaveValue("Mine");
  expect(api.entries[0]?.data.title).toBe("Theirs");
  return { api, notice };
}

test("a conflicting save keeps the text, which can then replace theirs", async ({ page }) => {
  const { api, notice } = await conflict(page);
  await notice.getByRole("button", { name: "Compare the two versions" }).click();
  await expect(notice.getByRole("row", { name: "title Mine Theirs" })).toBeVisible();
  await noSeriousViolation(page);
  // Typing on does not save over theirs.
  await title(page).fill("Mine too");
  await page.waitForTimeout(1500);
  expect(api.entries[0]?.data.title).toBe("Theirs");
  await notice.getByRole("button", { name: "Keep my version" }).click();
  await expect(page.getByText("Saved", { exact: true })).toBeVisible();
  expect(api.entries[0]?.data.title).toBe("Mine too");
});

test("loading their version first keeps the text in the history", async ({ page }) => {
  const { api, notice } = await conflict(page);
  await notice.getByRole("button", { name: "Load their version" }).click();
  await expect(title(page)).toHaveValue("Theirs");
  expect(api.revisions.get(99)).toMatchObject({ title: "Mine" });
  expect(api.entries[0]?.data.title).toBe("Theirs");
});

test("a read-only field and a read-only text cannot be changed, and are not sent", async ({ page }) => {
  const api = await open(page, {
    collections: [{ ...ARTICLES, read_only_fields: ["summary", "body"] }],
  });
  await openEntryTab(page);
  await expect(page.getByLabel("Summary")).toBeDisabled();
  await expect(page.getByRole("textbox", { name: "Content" })).toHaveAttribute("contenteditable", "false");
  await expect(page.getByRole("button", { name: "Block inserter" })).toHaveCount(0);
  await title(page).fill("Retitled");
  await expect(page.getByText("Saved", { exact: true })).toBeVisible();
  expect(api.entries[0]?.data.title).toBe("Retitled");
});

test("the theme's blocks are drawn in the admin with its styles", async ({ page }) => {
  const hero = { type: "hero", attrs: { id: "h1", headline: "A hero in the admin" } };
  await open(page, { theme: "demo", entries: [entryOf("Hello", { type: "doc", content: [hero] })] });
  const drawn = page.getByRole("textbox", { name: "Content" }).getByText("A hero in the admin");
  await expect(drawn).toBeVisible();
  // The demo theme's display face, from the files the site serves.
  await expect.poll(() => drawn.evaluate((node) => getComputedStyle(node).fontFamily)).toContain("Bodoni");
});

test("a read-only theme block takes no text either", async ({ page }) => {
  const hero = { type: "hero", attrs: { id: "h1", headline: "Fixed headline" } };
  await open(page, {
    theme: "demo",
    collections: [{ ...ARTICLES, read_only_fields: ["body"] }],
    entries: [entryOf("Hello", { type: "doc", content: [hero] })],
  });
  const content = page.getByRole("textbox", { name: "Content" });
  await content.getByText("Fixed headline").click();
  await page.keyboard.type("changed ");
  await page.waitForTimeout(500);
  await expect(content).toContainText("Fixed headline");
  await expect(content).not.toContainText("changed");
});

// F-MED-06: publishing warns about images without an alternative text, and does not block.
test("publishing warns about images without an alternative text", async ({ page }) => {
  const image = (attrs: object) => ({ type: "image", attrs: { id: crypto.randomUUID(), ...attrs } });
  const body = {
    type: "doc",
    content: [image({ asset: "a1" }), image({ asset: "a1", decorative: true })],
  };
  await page.setViewportSize({ width: 390, height: 800 });
  const api = await open(page, { entries: [entryOf("Hello", body)] });
  await page.getByRole("button", { name: "Publish", exact: true }).click();
  const dialog = page.getByRole("dialog", { name: "Publishing and history" });
  await expect(dialog.getByRole("status").filter({ hasText: "alternative text: 1." })).toBeVisible();
  await noSeriousViolation(page);
  await page.emulateMedia({ colorScheme: "dark" });
  await page.evaluate(() => document.documentElement.classList.add("dark"));
  await noSeriousViolation(page);
  await dialog.getByRole("button", { name: "Publish now" }).click();
  await expect(dialog).toContainText("This entry is online.");
  expect(api.entries[0]?.published_revision).toBeTruthy();
});

test("publishing says nothing of images the library describes", async ({ page }) => {
  const body = { type: "doc", content: [{ type: "image", attrs: { id: "i1", asset: "a1" } }] };
  const asset = { ...photoOf("a1", "harbour.png"), alt: "A harbour" };
  await open(page, { entries: [entryOf("Hello", body)], assets: [asset] });
  await page.getByRole("button", { name: "Publish", exact: true }).click();
  const dialog = page.getByRole("dialog", { name: "Publishing and history" });
  await page.waitForLoadState("networkidle");
  await expect(dialog).not.toContainText("without alternative text");
});
