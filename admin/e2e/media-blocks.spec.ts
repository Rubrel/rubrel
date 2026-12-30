import { expect, test, type Page } from "@playwright/test";
import { entryOf, fakeApi } from "./admin-api";
import { noSeriousViolation } from "./axe";
import { photoOf, PIXEL, uploaded } from "./media-api";

// Spec: F-MED-01, F-MED-03, ADR-0049: image and file blocks in the admin's editor.

const harbour = () => ({ ...photoOf("a1", "harbour.png"), alt: "Boats in a harbour" });

async function openEntry(page: Page) {
  const api = await fakeApi(page, { entries: [entryOf("Hello")], assets: [harbour()] });
  await page.goto("/admin/#/collections/articles/e1");
  await page.getByText("First words").click();
  await page.keyboard.press("End");
  return api;
}

const saved = (api: Awaited<ReturnType<typeof openEntry>>) =>
  JSON.stringify((api.entries[0]?.data.body as { content?: unknown })?.content);

test("an image is chosen from the library, described and kept accessible", async ({ page }) => {
  const api = await openEntry(page);
  await page.keyboard.press("Enter");
  await page.keyboard.type("/image");
  await page.getByRole("option", { name: "Image" }).first().click();
  const block = page.locator('.rubrel-editor [data-block="image"]');
  await block.getByRole("button", { name: "Choose image" }).click();
  const dialog = page.getByRole("dialog", { name: "Choose an image" });
  await expect(dialog.getByRole("button", { name: "harbour.png" })).toBeVisible();
  await noSeriousViolation(page);
  await dialog.getByRole("button", { name: "harbour.png" }).press("Enter");
  // The file's alternative text comes with it.
  await expect(block.getByRole("img", { name: "Boats in a harbour" })).toBeVisible();
  await expect.poll(() => saved(api)).toContain('"asset":"a1","alt":"Boats in a harbour"');

  // The settings reach it from the keyboard; an image left without a description says so.
  await page.getByLabel("Alternative text").fill("");
  await expect(block.getByText("Alternative text missing")).toBeVisible();
  await noSeriousViolation(page);
  await page.getByLabel("Decorative").check();
  await expect(block.getByText("Alternative text missing")).toBeHidden();
  await page.getByRole("button", { name: "Replace image" }).last().click();
  // The dialog opens a moment later: Escape before that would close nothing.
  await expect(dialog).toBeVisible();
  await page.keyboard.press("Escape");
  await expect(page.getByRole("dialog", { name: "Choose an image" })).toHaveCount(0);
});

// A paste or a drop of files on the page, as the browser delivers it.
const deliver = (page: Page, type: "paste" | "drop", names: string[]) =>
  page.evaluate(
    ({ type, names }) => {
      const data = new DataTransfer();
      for (const name of names) {
        const types: Record<string, string> = {
          pdf: "application/pdf",
          mp4: "video/mp4",
          mp3: "audio/mpeg",
        };
        const mime = types[name.split(".").pop() ?? ""] ?? "image/png";
        data.items.add(new File(["x"], name, { type: mime }));
      }
      const target = document.querySelector(".rubrel-editor p") as HTMLElement;
      const box = target.getBoundingClientRect();
      target.dispatchEvent(
        type === "paste"
          ? new ClipboardEvent("paste", { clipboardData: data, bubbles: true, cancelable: true })
          : new DragEvent("drop", {
              dataTransfer: data,
              bubbles: true,
              cancelable: true,
              clientX: box.left + 5,
              clientY: box.top + 5,
            }),
      );
    },
    { type, names },
  );

test("files pasted or dropped on the page are uploaded into blocks", async ({ page }) => {
  const api = await openEntry(page);
  await deliver(page, "paste", ["pasted.png"]);
  await expect(page.locator('.rubrel-editor [data-block="image"] img')).toHaveCount(1);
  await deliver(page, "drop", ["report.pdf", "logo.svg"]);
  await expect(page.locator('.rubrel-editor [data-block="file"]')).toContainText("report.pdf");
  await expect(page.getByText("logo.svg was not uploaded: this file type is not accepted")).toBeVisible();
  expect(api.assets.map((a) => a.filename)).toEqual(["report.pdf", "pasted.png", "harbour.png"]);
  await expect.poll(() => saved(api)).toContain('"type":"file"');
  // Focused and pressed in one step: a late redraw of the editor cannot come between the two.
  const chooser = page.waitForEvent("filechooser");
  await page.getByRole("button", { name: "Upload from this device" }).first().press("Enter");
  await (await chooser).setFiles({ name: "boat.png", mimeType: "image/png", buffer: PIXEL });
  await expect.poll(() => api.assets.length).toBe(4);
});

test("what is typed while the library closes is kept with the chosen image", async ({ page }) => {
  const api = await openEntry(page);
  await page.keyboard.press("Enter");
  await page.keyboard.type("/image");
  await page.getByRole("option", { name: "Image" }).first().click();
  // The block's own button: the inspector, once loaded, offers a second one.
  await page
    .locator('.rubrel-editor [data-block="image"]')
    .getByRole("button", { name: "Choose image" })
    .click();
  // In one step with the choice, ahead of the dialog's close event, which is queued.
  await page.getByRole("dialog").getByRole("button", { name: "harbour.png" }).waitFor();
  // The block's own tab of the sidebar is the one on show, with the field the text goes to.
  await expect(page.locator("[data-side-tab=block]")).toHaveAttribute("aria-selected", "true");
  await page.evaluate(() => {
    const dialog = document.querySelector("[role=dialog]") as HTMLElement;
    [...dialog.querySelectorAll("button")].find((b) => b.textContent?.includes("harbour.png"))?.click();
    const field = document.querySelector(
      ".rubrel-inspector [role=tabpanel]:not([hidden]) textarea",
    ) as HTMLTextAreaElement;
    Object.getOwnPropertyDescriptor(HTMLTextAreaElement.prototype, "value")?.set?.call(field, "A sunrise");
    field.dispatchEvent(new Event("input", { bubbles: true }));
  });
  await expect.poll(() => saved(api)).toContain('"asset":"a1"');
  await expect(page.getByLabel("Alternative text")).toHaveValue("A sunrise");
  expect(saved(api)).toContain('"alt":"A sunrise"');
});

// Spec: F-EDIT-01, ADR-0102: the players take a file of their kind, a still image and captions.
async function openVideo(page: Page) {
  const api = await openEntry(page);
  api.assets.push(uploaded("v1", "tour.mp4"), uploaded("c1", "tour.vtt"), uploaded("s1", "talk.mp3"));
  await page.keyboard.press("Enter");
  await page.keyboard.type("/video");
  await page.getByRole("option", { name: "Video" }).first().click();
  return api;
}

test("a video takes a file of its kind and shows the browser's player", async ({ page }) => {
  const api = await openVideo(page);
  const block = page.locator('.rubrel-editor [data-block="video"]');
  await block.getByRole("button", { name: "Choose video" }).click();
  const dialog = page.getByRole("dialog");
  await expect(dialog).toHaveAccessibleName("Choose a video");
  await expect(dialog.getByRole("button", { name: /^(tour|talk|harbour)\./ })).toHaveCount(1);
  await dialog.getByRole("button", { name: "tour.mp4" }).press("Enter");
  // It starts nothing by itself.
  const player = block.locator("video");
  await expect(player).toHaveAttribute("controls", "");
  await expect(player).toHaveJSProperty("autoplay", false);
  await expect(player).toHaveAccessibleName("tour.mp4");
  // axe reads the players in the test of dropped files, below: Firefox 159 crashes (a segmentation fault of its
  // own, with any block that holds a file) when axe runs right after a file was chosen in the dialog.
  await expect.poll(() => saved(api)).toContain('"asset":"v1"');
});

test("a video takes a still image and captions from its settings, with the keyboard", async ({ page }) => {
  const api = await openVideo(page);
  const settings = page.getByRole("complementary", { name: "Video settings" });
  const dialog = page.getByRole("dialog");
  const poster = settings.getByRole("group", { name: "Poster image" });
  await poster.getByRole("button", { name: "Choose image" }).press("Enter");
  await dialog.getByRole("button", { name: "harbour.png" }).press("Enter");
  await expect(poster.getByRole("button", { name: "Replace image" })).toBeVisible();
  const captions = settings.getByRole("group", { name: "Captions" });
  await captions.getByRole("button", { name: "Choose captions" }).press("Enter");
  await dialog.getByRole("button", { name: "tour.vtt" }).press("Enter");
  await expect.poll(() => saved(api)).toContain('"captions":"c1"');
  expect(saved(api)).toContain('"poster":"a1"');
  await noSeriousViolation(page);

  await poster.getByRole("button", { name: "Remove" }).press("Enter");
  await expect.poll(() => saved(api)).toContain('"poster":""');
  await expect(poster.getByRole("button", { name: "Remove" })).toHaveCount(0);
});

test("a video or a recording dropped on the page becomes its player", async ({ page }) => {
  const api = await openEntry(page);
  await deliver(page, "drop", ["tour.mp4", "talk.mp3"]);
  await expect(page.locator('.rubrel-editor [data-block="video"] video')).toHaveCount(1);
  await expect(page.locator('.rubrel-editor [data-block="audio"] audio')).toHaveCount(1);
  await expect.poll(() => saved(api)).toContain('"type":"audio"');
  await noSeriousViolation(page);
});
