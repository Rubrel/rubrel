import { expect, test, type Page } from "@playwright/test";

// Spec: ADR-0037 (inspector generated from the block's JSON Schema).
const editor = (page: Page) => page.getByRole("textbox", { name: "Content" });

test("the inspector edits the selected block's props", async ({ page }) => {
  await page.goto("/?demo=empty");
  await editor(page).click();
  await page.keyboard.type("/hero");
  await page.keyboard.press("Enter");

  const hero = editor(page).locator('[data-block="hero"]');
  await hero.click();
  const inspector = page.getByRole("complementary", { name: "Hero settings" });
  await expect(inspector).toBeVisible();

  // The headline is typed in the hero itself (ADR 0040); the other props are in the inspector.
  await editor(page).getByRole("textbox", { name: "Headline" }).fill("Build with earth");
  await inspector.getByLabel("Full width").check();
  // The introduction is typed in the hero too, and keeps the schema's description.
  await expect(editor(page).getByRole("textbox", { name: "Introduction" })).toHaveAccessibleDescription(
    "One or two sentences under the headline.",
  );

  await expect(hero).toHaveAttribute("data-headline", "Build with earth");
  await expect(hero).toHaveAttribute("data-full-width", "true");
  await expect(hero).toContainText("Build with earth");

  // A field of the inspector is described by its schema's description.
  await editor(page).locator("p").last().click();
  await page.keyboard.type("/spacer");
  await page.keyboard.press("Enter");
  await expect(
    page.getByRole("complementary", { name: "Spacer settings" }).getByLabel("Height"),
  ).toHaveAccessibleDescription("A step of the theme's spacing scale.");
});
