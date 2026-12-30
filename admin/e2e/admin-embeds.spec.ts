import { expect, test } from "@playwright/test";
import { entryOf, fakeApi } from "./admin-api";
import { noSeriousViolation } from "./axe";

// Spec: F-EDIT-01, ADR-0102: the providers an administrator turns on, and an embed in the editor.

test("an administrator turns a provider on with the keyboard", async ({ page }) => {
  const api = await fakeApi(page);
  await page.goto("/admin/#/settings/general");
  const form = page.getByRole("form", { name: "Embedded videos" });
  const vimeo = form.getByRole("checkbox", { name: "Vimeo" });
  await expect(vimeo).not.toBeChecked();
  await vimeo.press("Space");
  await form.getByRole("button", { name: "Save embedded videos" }).press("Enter");
  await expect(form.getByText("Embedded videos saved.")).toBeVisible();
  expect(api.embeds).toEqual(["vimeo"]);
  await vimeo.press("Space");
  await form.getByRole("button", { name: "Save embedded videos" }).press("Enter");
  await expect.poll(() => api.embeds).toEqual([]);
  await noSeriousViolation(page);
});

test("an embed says what visitors get, and takes the video's title", async ({ page }) => {
  const elsewhere: string[] = [];
  page.on("request", (request) => {
    if (!request.url().startsWith("http://127.0.0.1") && !request.url().startsWith("http://localhost"))
      elsewhere.push(request.url());
  });
  const api = await fakeApi(page, { entries: [entryOf("Hello")], embeds: ["vimeo"] });
  await page.goto("/admin/#/collections/articles/e1");
  await page.getByText("First words").click();
  await page.keyboard.press("End");
  await page.keyboard.press("Enter");
  await page.keyboard.type("/embed");
  await page.getByRole("option", { name: "Embed" }).first().click();
  const settings = page.getByRole("complementary", { name: "Embed settings" });
  const address = settings.getByRole("textbox", { name: "Address", exact: true });
  await address.fill("https://news.example/a");
  await expect(settings.getByText("This is not the address of a video")).toBeVisible();
  await address.fill("https://vimeo.com/76979871");
  await expect(settings.getByText("Vimeo. Visitors start the video on the page.")).toBeVisible();
  await settings.getByRole("button", { name: "Use the title “Our tour”" }).press("Enter");
  await expect(settings.getByRole("textbox", { name: "Title", exact: true })).toHaveValue("Our tour");
  await expect(settings.getByRole("button", { name: /Use the title/ })).toHaveCount(0);
  await expect
    .poll(() => JSON.stringify(api.entries.find((e) => e.id === "e1")?.data))
    .toContain('"url":"https://vimeo.com/76979871","title":"Our tour"');
  // The canvas names the video and never loads it.
  await expect(page.locator('.rubrel-editor [data-block="embed"]')).toContainText("Our tour");
  await expect(page.locator("iframe")).toHaveCount(0);
  expect(elsewhere).toEqual([]);
});

// A test of its own: Firefox crashes when axe runs here (browser-gaps.ts), and the one above runs there too.
test("the settings of an embed that is turned off have no violation", async ({ page }) => {
  const entry = entryOf("Hello");
  const attrs = { id: "v1", url: "https://vimeo.com/76979871", title: "Our tour" };
  entry.data.body = { type: "doc", content: [{ type: "embed", attrs }] };
  await fakeApi(page, { entries: [entry] });
  await page.goto("/admin/#/collections/articles/e1");
  await page.locator('.rubrel-editor [data-block="embed"]').click();
  await page.getByRole("tab", { name: "Block" }).click();
  await expect(page.getByText("Vimeo is turned off on this site. Visitors get a link.")).toBeVisible();
  await noSeriousViolation(page);
});
