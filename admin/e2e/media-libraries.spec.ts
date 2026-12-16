import { expect, test } from "@playwright/test";
import { fakeApi } from "./admin-api";
import { noSeriousViolation } from "./axe";
import { photoOf, PIXEL } from "./media-api";

// Spec: F-MED-02, F-MED-05, F-MED-06, ADR-0090: libraries with their metadata, smart collections,
// similar images and the warning about rights.

test("files go to the chosen library, and a search of it is kept as a smart collection", async ({ page }) => {
  const api = await fakeApi(page);
  await page.goto("/admin/#/media");
  await page.getByLabel("Library", { exact: true }).selectOption("press");
  await expect(page.getByText("No file matches.")).toBeVisible();
  await expect(page.getByText("Files you add go to Press.")).toBeVisible();
  const chooser = page.waitForEvent("filechooser");
  await page.getByRole("button", { name: "Upload files" }).press("Enter");
  await (await chooser).setFiles([{ name: "boat.png", mimeType: "image/png", buffer: PIXEL }]);
  await expect(page.getByRole("button", { name: "boat.png" })).toBeVisible();
  expect(api.assets[0]).toMatchObject({ filename: "boat.png", library: "press" });

  await page.getByLabel("Name of the collection").fill("Press files");
  await page.getByRole("button", { name: "Save this search" }).press("Enter");
  await expect(page.getByText("Collection saved.")).toBeVisible();
  expect(api.shelves.searches[0]).toMatchObject({ name: "Press files", filter: { library: "press" } });

  await page.getByLabel("Library", { exact: true }).selectOption("");
  await expect(page.getByRole("button", { name: "harbour.png" })).toBeVisible();
  await page.getByLabel("Smart collection").selectOption({ label: "Press files" });
  await expect(page.getByRole("button", { name: "harbour.png" })).toBeHidden();
  await expect(page.getByLabel("Library", { exact: true })).toHaveValue("press");
  await page.getByRole("button", { name: "Delete this collection" }).press("Enter");
  await expect(page.getByLabel("Smart collection")).toBeHidden();
});

test("rights that are ending are announced on the media screen", async ({ page }) => {
  const ending = { ...photoOf("a2", "old.png"), rights: "expiring", expires_on: "2027-01-02" };
  await fakeApi(page, { assets: [photoOf("a1", "harbour.png"), ending] });
  await page.goto("/admin/#/media");
  await expect(page.getByText("Files whose rights have ended or end within 30 days: 1.")).toBeVisible();
  await page.getByRole("button", { name: "Show them" }).press("Enter");
  await expect(page.getByRole("button", { name: "harbour.png" })).toBeHidden();
  await expect(page.getByLabel("Rights ending only")).toBeChecked();
});

test("a file is moved to a library, given its metadata and compared with lookalikes", async ({ page }) => {
  const api = await fakeApi(page, { assets: [photoOf("a1", "harbour.png"), photoOf("a2", "smaller.png")] });
  await page.goto("/admin/#/media/a1");
  await expect(page.getByRole("link", { name: "smaller.png" })).toBeVisible();
  await page.getByLabel("Library", { exact: true }).selectOption("press");
  await page.getByRole("button", { name: "Move to this library" }).press("Enter");
  await page.getByLabel("Agency").fill("AFP");
  await page.getByRole("button", { name: "Save metadata" }).press("Enter");
  await expect.poll(() => api.assets[0]).toMatchObject({ library: "press", data: { agency: "AFP" } });
});

test("a library and its metadata fields are created from the keyboard", async ({ page }) => {
  const api = await fakeApi(page);
  await page.goto("/admin/#/media");
  await page.getByRole("link", { name: "Manage libraries" }).press("Enter");
  await page.getByLabel("Library to change").selectOption("");
  await page.getByLabel("Name", { exact: true }).fill("Brand assets");
  await page.getByRole("button", { name: "Add a field" }).press("Enter");
  await page.getByLabel("Label").fill("Campaign");
  await page.getByRole("button", { name: "Save library" }).press("Enter");
  await expect(page.getByText("Saved.")).toBeVisible();
  expect(api.shelves.libraries.at(-1)).toMatchObject({
    handle: "brand-assets",
    name: "Brand assets",
    fields: [{ key: "campaign", label: "Campaign", type: "text" }],
  });
});

for (const { name, hash, shown } of [
  { name: "media screen with libraries", hash: "#/media", shown: "Manage libraries" },
  { name: "file page with metadata", hash: "#/media/a1", shown: "Similar images" },
  { name: "libraries screen", hash: "#/media/libraries", shown: "Metadata fields" },
]) {
  test(`${name} has no serious axe violation and reflows`, async ({ page }) => {
    await fakeApi(page);
    await page.goto(`/admin/${hash}`);
    await expect(page.getByText(shown).first()).toBeVisible();
    await page.waitForLoadState("networkidle");
    await noSeriousViolation(page);
    await page.evaluate(() => document.documentElement.classList.add("dark"));
    await noSeriousViolation(page);
    await page.setViewportSize({ width: 320, height: 640 });
    const overflow = () => page.evaluate(() => document.documentElement.scrollWidth - window.innerWidth);
    await expect.poll(overflow).toBeLessThanOrEqual(0);
  });
}
