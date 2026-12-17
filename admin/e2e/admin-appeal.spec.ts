import { expect, test, type Locator, type Page } from "@playwright/test";
import { fakeAccess } from "./admin-access-api";
import { entryOf, fakeApi, SESSION } from "./admin-api";
import { noSeriousViolation } from "./axe";
import { photoOf } from "./media-api";

// Spec: F-CONT-01, F-MED-01, ADR-0086, ADR-0089: what a screen shows before and after there is content,
// how states read in both themes, and movement only for those who accept it.

const STATES = ["draft", "in_review", "scheduled", "published", "archived"].map((status, i) => ({
  ...entryOf(`Entry ${i + 1}`),
  id: `e${i + 1}`,
  slug: `entry-${i + 1}`,
  status,
}));

const animationOf = (page: Page) =>
  page
    .locator(".admin-main > *")
    .first()
    .evaluate((node) => getComputedStyle(node).animationName);

for (const scheme of ["light", "dark"] as const) {
  test(`the home, a list of every status and an empty list pass axe (${scheme})`, async ({ page }) => {
    await page.emulateMedia({ colorScheme: scheme, reducedMotion: "reduce" });
    const api = await fakeApi(page, { entries: [...STATES] });
    await page.goto("/admin/#/home");
    await expect(page.getByText("Here is where your work stands.")).toBeVisible();
    await expect(page.getByRole("heading", { name: "Recent work" })).toBeVisible();
    await noSeriousViolation(page);
    await page.goto("/admin/#/collections/articles");
    await page.getByRole("checkbox", { name: "Select Entry 2" }).click();
    await expect(page.getByRole("region", { name: "Selected entries" })).toBeVisible();
    await noSeriousViolation(page);
    api.entries.length = 0;
    await page.reload();
    await expect(page.getByRole("button", { name: "Write the first entry" })).toBeVisible();
    await noSeriousViolation(page);
  });
}

test("an empty list offers the step that fills it", async ({ page }) => {
  await fakeApi(page, { entries: [] });
  await page.goto("/admin/#/collections/articles");
  await page.getByRole("button", { name: "Write the first entry" }).press("Enter");
  await expect(page.getByRole("dialog", { name: "New entry" })).toBeVisible();
});

test("a search is offered for keeping once there is one", async ({ page }) => {
  await fakeApi(page);
  await page.goto("/admin/#/media");
  await expect(page.getByRole("button", { name: "harbour.png" })).toBeVisible();
  await expect(page.getByRole("button", { name: "Save this search" })).toHaveCount(0);
  await page.getByLabel("Search", { exact: true }).fill("harbour");
  await expect(page.getByRole("button", { name: "Save this search" })).toBeVisible();
});

test("screens rise into place, and stay still when motion is reduced", async ({ page }) => {
  await page.emulateMedia({ reducedMotion: "no-preference" });
  await fakeApi(page);
  await page.goto("/admin/#/collections");
  await expect(page.getByRole("table")).toBeVisible();
  expect(await animationOf(page)).toBe("admin-rise");
  await page.emulateMedia({ reducedMotion: "reduce" });
  expect(await animationOf(page)).toBe("none");
});

test("on a phone a row keeps its menu on the screen", async ({ page }) => {
  await page.setViewportSize({ width: 390, height: 844 });
  await fakeApi(page, { entries: [...STATES] });
  await page.goto("/admin/#/collections/articles");
  await expect(page.getByRole("button", { name: "Actions for Entry 1" })).toBeInViewport({ ratio: 1 });
});

test("an account named by its email is greeted without the domain", async ({ page }) => {
  await fakeApi(page);
  await page.route("**/api/v1/session", (route) =>
    route.fulfill({ json: { ...SESSION, user: { ...SESSION.user, name: "ada@example.com" } } }),
  );
  await page.goto("/admin/#/home");
  await expect(page.getByText(/^Good (morning|afternoon|evening), ada\./)).toBeVisible();
});

const MENU = { id: "c-header", handle: "header", name: "Header", kind: "menu" };

test("a menu's tile opens wherever it is pressed", async ({ page }) => {
  await fakeApi(page, { collections: [MENU] as never });
  await page.goto("/admin/#/menus");
  const tile = page.locator(".admin-singles > li").first();
  const box = await tile.boundingBox();
  if (!box) throw new Error("no tile");
  await page.mouse.click(box.x + box.width - 12, box.y + box.height / 2);
  await expect(page).toHaveURL(/#\/menus\/header$/);
});

test("a file's page sets its details beside the picture on a wide screen only", async ({ page }) => {
  await fakeApi(page, { assets: [photoOf("a1", "harbour.png")] });
  const picture = page.locator(".media-detail .media-thumbnail").first();
  const details = page.getByLabel("Alternative text");
  await page.setViewportSize({ width: 1280, height: 800 });
  await page.goto("/admin/#/media/a1");
  await expect(details).toBeVisible();
  await expect(page.getByRole("link", { name: "All files" })).toBeVisible();
  const xOf = async (part: Locator) => (await part.boundingBox())?.x ?? Number.NaN;
  const left = async () => ({ picture: await xOf(picture), details: await xOf(details) });
  const wide = await left();
  expect(wide.details).toBeGreaterThan(wide.picture + 300);
  await page.setViewportSize({ width: 390, height: 844 });
  const narrow = await left();
  expect(narrow.details).toBeLessThan(narrow.picture + 50);
});

for (const scheme of ["light", "dark"] as const) {
  test(`a confirmation over the list passes axe (${scheme})`, async ({ page, browserName }) => {
    // Base UI gives its focus guards an unnamed button role in WebKit only, which axe reports.
    test.skip(browserName === "webkit", "focus guards of the dialog library");
    await page.emulateMedia({ colorScheme: scheme, reducedMotion: "reduce" });
    await fakeApi(page, { entries: [...STATES] });
    await page.goto("/admin/#/collections/articles");
    await page.getByRole("button", { name: "Actions for Entry 1" }).click();
    await page.getByRole("menuitem", { name: "Publish" }).click();
    await expect(page.getByRole("alertdialog")).toBeVisible();
    await noSeriousViolation(page);
  });
}

for (const width of [1280, 1920]) {
  test(`every screen starts at one left edge, title and content alike, at ${width}px`, async ({ page }) => {
    await page.setViewportSize({ width, height: 900 });
    await fakeApi(page, { collections: [MENU] as never });
    await fakeAccess(page);
    const edges = new Set<number>();
    for (const hash of ["#/users", "#/roles", "#/profile", "#/menus"]) {
      await page.goto(`/admin/${hash}`);
      const title = page.locator("[data-screen-title]").first();
      await expect(title).toBeVisible();
      const content = page.locator("main :is(form, [data-slot=table-container], .admin-singles)").first();
      await expect(content).toBeVisible();
      const x = async (node: Locator) => Math.round((await node.boundingBox())?.x ?? Number.NaN);
      // A table's own rule sits a pixel outside its first cell.
      expect(Math.abs((await x(content)) - (await x(title))), `content of ${hash}`).toBeLessThanOrEqual(1);
      edges.add(await x(title));
    }
    expect([...edges], "left edges").toHaveLength(1);
  });
}
