import { expect, test, type Page } from "@playwright/test";
import { entryOf, fakeApi } from "./admin-api";
import { noSeriousViolation } from "./axe";
import { photoOf } from "./media-api";

// Spec: ADR-0037, K5 of docs/specs/Editor-Gutenberg-parity.md (G49 to G51, C10, C11, E8, E12): the
// level of a heading in the settings, enum titles and folded groups from the block's schema.
const editor = (page: Page) => page.getByRole("textbox", { name: "Content" });

test("a heading's level is chosen in the settings, its text and id kept", async ({ page }) => {
  await page.goto("/?demo=empty");
  await editor(page).click();
  await page.keyboard.type("## Words");
  await page.keyboard.press("Space");
  const heading = editor(page).locator("h2");
  const id = await heading.getAttribute("data-id");
  const levels = page.getByRole("radiogroup", { name: "Level" });
  await expect(levels.getByRole("radio", { name: "Heading 2" })).toBeChecked();
  await levels.getByRole("radio", { name: "Heading 4" }).click();
  await expect(editor(page).locator("h4")).toHaveAttribute("data-id", id ?? "missing");
  await expect(levels.getByRole("radio", { name: "Heading 4" })).toBeChecked();
  // The arrows choose, as in every group of joined buttons.
  await levels.getByRole("radio", { name: "Heading 4" }).press("ArrowRight");
  await expect(editor(page).locator("h5")).toHaveCount(1);
  await page.setViewportSize({ width: 390, height: 800 });
  await noSeriousViolation(page);
});

test("enum titles and groups come from the schema", async ({ page }) => {
  await fakeApi(page, { entries: [entryOf("Hello")], assets: [photoOf("a1", "harbour.png")] });
  await page.goto("/admin/#/collections/articles/e1");
  await page.getByText("First words").click();
  await page.keyboard.press("End");
  await page.keyboard.press("Enter");
  await page.keyboard.type("/image");
  await page.getByRole("option", { name: "Image" }).first().click();
  const inspector = page.getByRole("complementary", { name: "Image settings" });
  await expect(inspector.getByRole("radio", { name: "Wide, 16:9" })).toBeVisible();
  // Alternative text and Decorative are folded together under Accessibility.
  const group = inspector.getByRole("button", { name: "Accessibility" });
  await expect(group).toHaveAttribute("aria-expanded", "true");
  await expect(inspector.getByLabel("Alternative text")).toBeVisible();
  await group.click();
  await expect(inspector.getByLabel("Alternative text")).toBeHidden();
  await group.click();
  await expect(inspector.getByLabel("Alternative text")).toBeVisible();
});
