import { expect, test, type Locator } from "@playwright/test";
import { entryOf, fakeApi } from "./admin-api";
import { noSeriousViolation } from "./axe";

// Spec: F-SEO-01, F-SEO-02, ADR-0051: the search and sharing panel of an entry, and the settings and
// redirects screen.

test("an entry's title for search engines is saved with it", async ({ page }) => {
  const api = await fakeApi(page, { entries: [entryOf("Hello")] });
  await page.goto("/admin/#/collections/articles/e1");
  await page.getByText("Search and sharing").click();
  await page.getByLabel("Title for search engines").fill("Chosen title");
  await page.getByLabel("Description").fill("Shown in results.");
  await page.getByLabel("Hide from search engines").check();
  await expect(page.getByText("Saved", { exact: true })).toBeVisible();
  expect(api.entries[0]?.data.seo).toEqual({
    title: "Chosen title",
    description: "Shown in results.",
    noindex: true,
  });
  await noSeriousViolation(page);
  // An emptied value goes back to the default: it is not stored.
  await page.getByLabel("Hide from search engines").uncheck();
  await page.getByLabel("Title for search engines").fill("");
  await expect.poll(() => api.entries[0]?.data.seo).toEqual({ description: "Shown in results." });
});

test("the general settings are saved from the keyboard, languages included", async ({ page }) => {
  const api = await fakeApi(page);
  await page.goto("/admin/#/collections");
  await page.getByRole("link", { name: "General", exact: true }).press("Enter");
  await expect(page.getByRole("heading", { name: "General", level: 1 })).toBeFocused();
  await page.getByLabel("Site name").fill("My site");
  await page.getByLabel("Site description").fill("About it.");
  await page.getByRole("button", { name: "Save general settings" }).press("Enter");
  await expect(page.getByText("General settings saved.")).toBeVisible();
  expect(api.settings).toMatchObject({ title: "My site", description: "About it." });
});

test("a screen saves its own settings and keeps what the others saved", async ({ page }) => {
  const api = await fakeApi(page);
  await page.goto("/admin/#/settings/ai");
  await page.getByLabel("AI training").selectOption({ label: "Allowed" });
  await page.getByLabel("Search", { exact: true }).selectOption({ label: "No preference" });
  await page.getByRole("button", { name: "Save AI usage" }).press("Enter");
  await expect(page.getByText("AI usage saved.")).toBeVisible();
  expect(api.settings).toMatchObject({
    llms_txt: true,
    content_signals: { search: "", ai_input: "", ai_train: "yes" },
  });

  // The server replaces the whole object: the name saved on the other screen must not be lost.
  await page.getByRole("link", { name: "General", exact: true }).click();
  await page.getByLabel("Site name").fill("My site");
  await page.getByRole("button", { name: "Save general settings" }).click();
  await expect(page.getByText("General settings saved.")).toBeVisible();
  expect(api.settings).toMatchObject({
    title: "My site",
    llms_txt: true,
    content_signals: { search: "", ai_input: "", ai_train: "yes" },
  });
  await page.getByRole("link", { name: "AI usage" }).click();
  await page.getByLabel("Publish llms.txt").uncheck();
  await page.getByRole("button", { name: "Save AI usage" }).click();
  await expect(page.getByText("AI usage saved.")).toBeVisible();
  expect(api.settings).toMatchObject({ title: "My site", llms_txt: false });
});

test("the old address of the screen opens the general settings", async ({ page }) => {
  await fakeApi(page);
  await page.goto("/admin/#/seo");
  await expect(page.getByRole("heading", { name: "General", level: 1 })).toBeVisible();
  await expect(page).toHaveURL(/#\/settings\/general$/);
  await expect(page.getByRole("link", { name: "General", exact: true })).toHaveAttribute(
    "aria-current",
    "page",
  );
});

test("the site's settings are four screens of the Site group", async ({ page }) => {
  await fakeApi(page);
  await page.goto("/admin/#/settings/general");
  const nav = page.getByRole("navigation");
  for (const name of ["General", "Redirects", "AI usage", "Agent traffic"]) {
    await expect(nav.getByRole("link", { name, exact: true })).toBeVisible();
  }
  await expect(nav.getByRole("link", { name: "Search and agents" })).toHaveCount(0);
});

test("a redirect is added and deleted from the keyboard", async ({ page }) => {
  const api = await fakeApi(page);
  await page.goto("/admin/#/collections");
  await page.getByRole("link", { name: "Redirects", exact: true }).press("Enter");
  await expect(page.getByRole("heading", { name: "Redirects", level: 1 })).toBeFocused();

  await page.getByLabel("Old address").fill("/gone");
  await page.getByLabel("New address").fill("https://elsewhere.example");
  await page.keyboard.press("Enter");
  await expect(page.getByRole("alert")).toHaveText("Both addresses must be paths of this site.");
  await page.getByLabel("New address").fill("/articles/first");
  await page.getByLabel("Kind").selectOption("302");
  await page.keyboard.press("Enter");
  await expect(page.getByRole("rowheader", { name: "/gone" })).toBeVisible();
  expect(api.redirects).toContainEqual(expect.objectContaining({ from: "/gone", status: 302 }));

  await page.getByRole("button", { name: "Delete the redirect from /old" }).press("Enter");
  await expect(page.getByRole("rowheader", { name: "/old" })).toHaveCount(0);
  await expect(page.getByRole("heading", { name: "Redirects", level: 1 })).toBeFocused();
  await page.getByRole("button", { name: "Delete the redirect from /gone" }).press("Enter");
  await expect(page.getByText("No redirect yet.")).toBeVisible();
});

// The page-shell rule (ADR 0086): every settings screen starts at the sidebar's edge, title and content alike.
for (const settings of ["general", "redirects", "ai", "traffic"]) {
  test(`the ${settings} settings start at one left edge and do not scroll sideways`, async ({ page }) => {
    await fakeApi(page);
    await page.setViewportSize({ width: 1600, height: 900 });
    await page.goto(`/admin/#/settings/${settings}`);
    const title = page.locator("[data-screen-title]").first();
    const content = page.locator("main :is(form, [data-slot=table-container])").first();
    await expect(content).toBeVisible();
    const x = async (node: Locator) => Math.round((await node.boundingBox())?.x ?? Number.NaN);
    expect(Math.abs((await x(content)) - (await x(title)))).toBeLessThanOrEqual(1);
    await page.setViewportSize({ width: 390, height: 800 });
    expect(await page.evaluate(() => document.documentElement.scrollWidth - innerWidth)).toBeLessThanOrEqual(
      0,
    );
  });
}
