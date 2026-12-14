import { expect, test } from "@playwright/test";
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

test("the settings are saved and a redirect added and deleted from the keyboard", async ({ page }) => {
  const api = await fakeApi(page);
  await page.goto("/admin/#/collections");
  await page.getByRole("link", { name: "Search and agents" }).press("Enter");
  await expect(page.getByRole("heading", { name: "Search and agents" })).toBeFocused();

  await page.getByLabel("Site name").fill("My site");
  await page.getByLabel("AI training").selectOption({ label: "Allowed" });
  await page.getByLabel("Search", { exact: true }).selectOption({ label: "No preference" });
  await page.getByRole("button", { name: "Save settings" }).press("Enter");
  await expect(page.getByText("Settings saved.")).toBeVisible();
  expect(api.settings).toMatchObject({
    title: "My site",
    llms_txt: true,
    content_signals: { search: "", ai_input: "", ai_train: "yes" },
  });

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
  await expect(page.getByRole("heading", { name: "Redirects" })).toBeFocused();
  await page.getByRole("button", { name: "Delete the redirect from /gone" }).press("Enter");
  await expect(page.getByText("No redirect yet.")).toBeVisible();
});
