import { expect, test } from "@playwright/test";
import { fakeApi } from "./admin-api";
import { noSeriousViolation } from "./axe";
import { photoOf, PIXEL } from "./media-api";

// Spec: F-MED-01, F-MED-03, F-MED-05, F-MED-06, ADR-0049: the media library of the admin.

const screens = [
  { name: "media library", hash: "#/media" },
  { name: "file details", hash: "#/media/a1" },
];

for (const { name, hash } of screens) {
  // Both themes, then WCAG 1.4.10: no horizontal scrolling down to 320 px.
  test(`${name} has no serious axe violation and reflows`, async ({ page }) => {
    await fakeApi(page);
    await page.goto(`/admin/${hash}`);
    await expect(page.getByText("harbour.png").first()).toBeVisible();
    await page.waitForLoadState("networkidle");
    await noSeriousViolation(page);
    await page.evaluate(() => document.documentElement.classList.add("dark"));
    await noSeriousViolation(page);
    await page.setViewportSize({ width: 320, height: 640 });
    const overflow = () => page.evaluate(() => document.documentElement.scrollWidth - window.innerWidth);
    await expect.poll(overflow).toBeLessThanOrEqual(0);
  });
}

test("files are uploaded by choosing or pasting them, and a refused one says why", async ({ page }) => {
  const api = await fakeApi(page, { assets: [] });
  await page.goto("/admin/#/media");
  await expect(page.getByText("No file matches.")).toBeVisible();
  const chooser = page.waitForEvent("filechooser");
  await page.getByRole("button", { name: "Upload files" }).press("Enter");
  await (
    await chooser
  ).setFiles([
    { name: "boat.png", mimeType: "image/png", buffer: PIXEL },
    { name: "logo.svg", mimeType: "image/svg+xml", buffer: Buffer.from("<svg/>") },
  ]);
  await expect(page.getByText("boat.png uploaded")).toBeVisible();
  await expect(page.getByText("logo.svg: this file type is not accepted")).toBeVisible();
  // The list shows what was just uploaded.
  await expect(page.getByRole("button", { name: "boat.png" })).toBeVisible();
  await page.evaluate(() => {
    const data = new DataTransfer();
    data.items.add(new File(["x"], "pasted.png", { type: "image/png" }));
    document.dispatchEvent(new ClipboardEvent("paste", { clipboardData: data }));
  });
  await expect(page.getByRole("button", { name: "pasted.png" })).toBeVisible();
  expect(api.assets.map((a) => a.filename)).toEqual(["pasted.png", "boat.png"]);
});

test("a file with the content of another says so, and the library can show only those", async ({ page }) => {
  await fakeApi(page);
  await page.goto("/admin/#/media");
  await expect(page.getByRole("button", { name: "harbour.png" })).toBeVisible();
  const chooser = page.waitForEvent("filechooser");
  await page.getByRole("button", { name: "Upload files" }).press("Enter");
  await (await chooser).setFiles([{ name: "harbour copy.png", mimeType: "image/png", buffer: PIXEL }]);
  await expect(page.getByText("harbour copy.png uploaded. It has the same content as 1 other")).toBeVisible();
  await expect(page.getByRole("button", { name: /harbour copy.png/ })).toContainText("Duplicate");
  await page.getByLabel("Duplicates only").check();
  await expect(page.getByRole("button", { name: "harbour.png", exact: true })).toBeHidden();
  await expect(page.getByRole("button", { name: /harbour copy.png/ })).toBeVisible();
});

test("a file is described, framed and cropped from the keyboard", async ({ page }) => {
  const api = await fakeApi(page);
  await page.goto("/admin/#/media");
  await page.getByRole("button", { name: "harbour.png" }).press("Enter");
  await page.getByLabel("Alternative text").fill("Boats in a harbour");
  await page.getByLabel("Credit").fill("Ada");
  await page.getByLabel("Rights end on").fill("2027-01-31");
  await page.getByRole("button", { name: "Save details" }).press("Enter");
  await expect(page.getByText("Saved.")).toBeVisible();
  expect(api.assets[0]).toMatchObject({ alt: "Boats in a harbour", credit: "Ada", expires_on: "2027-01-31" });

  await page.getByRole("slider", { name: "Horizontal position" }).press("End");
  await page.getByRole("button", { name: "Save focal point" }).press("Enter");
  await expect.poll(() => api.assets[0]?.focal_point).toEqual({ x: 1, y: 0.5 });

  await page.getByLabel("Width (pixels)").fill("300");
  await page.getByRole("button", { name: "Save crop" }).press("Enter");
  await expect.poll(() => api.assets[0]?.crops?.square).toMatchObject({ width: 300, height: 300 });
  await page.getByRole("button", { name: "Use the automatic crop" }).press("Enter");
  await expect.poll(() => api.assets[0]?.crops).toEqual({});
});

test("deleting a used file names its entries and asks again", async ({ page }) => {
  const used = {
    ...photoOf("a1", "harbour.png"),
    usages: [{ collection: "articles", entry_id: "e1", slug: "first", title: "Hello", published: true }],
  };
  const api = await fakeApi(page, { assets: [used] });
  await page.goto("/admin/#/media/a1");
  await expect(page.getByRole("link", { name: "Hello" })).toBeVisible();
  await page.getByRole("button", { name: "Delete file" }).press("Enter");
  await expect(page.getByRole("alert")).toContainText("Entries use this file.");
  await expect(page.getByRole("button", { name: "Cancel" })).toBeFocused();
  await page.getByRole("button", { name: "Delete anyway" }).click();
  await expect(page.getByText("No file matches.")).toBeVisible();
  expect(api.writes).toContain("DELETE /assets/a1");
});
