import { expect, test } from "@playwright/test";
import { openEntryTab } from "./entry-tab";
import { ARTICLES, doc, fakeApi, SESSION, type FakeApi } from "./admin-api";
import { noSeriousViolation } from "./axe";

// Spec: F-CONT-04, F-MED-01, F-USR-01: media fields chosen in the library, and a navigation that offers
// only what the session may open.

const fields = [
  { key: "title", type: "text", label: "Title", required: true },
  { key: "cover", type: "media", label: "Cover", accept: "image" },
  { key: "body", type: "blocks", label: "Content" },
];

const albums = {
  ...ARTICLES,
  handle: "albums",
  name: "Albums",
  model: { blueprints: [{ key: "default", fields }] },
};

test("a media field holds a file chosen in the library, and lets it go", async ({ page }) => {
  const api = await fakeApi(page, { collections: [albums] as FakeApi["collections"] });
  api.entries = [
    {
      id: "e1",
      slug: "sea",
      status: "draft",
      revision: 1,
      updated_at: "2026-12-14T09:00:00Z",
      data: { title: "Sea", body: doc("Words") },
    },
  ] as FakeApi["entries"];
  await page.goto("/admin/#/collections/albums/e1");
  await openEntryTab(page);
  await page.getByRole("button", { name: "Choose an image for Cover" }).click();
  await page.getByRole("button", { name: "harbour.png" }).click();
  await expect(page.getByRole("button", { name: "Remove harbour.png" })).toBeVisible();
  await expect.poll(() => api.entries[0]?.data.cover).toBe("a1");
  await noSeriousViolation(page);
  // The draft saved after it names no cover any more.
  const saved = page.waitForRequest((request) => request.method() === "PUT");
  await page.getByRole("button", { name: "Remove harbour.png" }).click();
  expect((await saved).postDataJSON().data).not.toHaveProperty("cover");
});

test("only the sections and actions the session holds are offered", async ({ page }) => {
  const reader = { ...ARTICLES, can_create: false, can_delete: false };
  await fakeApi(page, { collections: [reader] });
  await page.route("**/api/v1/session", (route) =>
    route.fulfill({
      json: {
        ...SESSION,
        permissions: {
          manage_schema: false,
          manage_styles: false,
          manage_settings: false,
          read_users: false,
          read_audit: false,
          manage_webhooks: false,
          manage_imports: false,
          read_media: false,
          delete_media: false,
        },
      },
    }),
  );
  await page.goto("/admin/#/collections/articles");
  const nav = page.getByRole("navigation", { name: "Main" });
  await expect(nav.getByRole("link")).toHaveText(["Home", "Collections", "Articles", "Your profile"]);
  await expect(page.getByRole("heading", { name: "Articles" })).toBeVisible();
  await expect(page.getByRole("button", { name: "Create draft" })).toHaveCount(0);
  await expect(page.getByRole("button", { name: /^Delete/ })).toHaveCount(0);
  // A section that is not offered does not open by its address either.
  await page.goto("/admin/#/media");
  await expect(page.getByRole("heading", { name: "Collections" })).toBeVisible();
});
