import { expect, test, type Page } from "@playwright/test";

// Spec: ADR-0037 (inspector generated from the block's JSON Schema).
const editor = (page: Page) => page.getByRole("textbox", { name: "Content" });

test("the inspector edits the selected block's props", async ({ page }) => {
  await page.goto("/");
  await expect(page.getByRole("complementary", { name: "Block settings" })).toContainText("Select a block");
  await editor(page).click();
  await page.keyboard.type("/hero");
  await page.keyboard.press("Enter");

  const hero = editor(page).locator('[data-block="hero"]');
  await hero.click();
  const inspector = page.getByRole("complementary", { name: "Hero settings" });
  await expect(inspector).toBeVisible();

  await inspector.getByLabel("Headline").fill("Build with earth");
  await inspector.getByLabel("Tone").selectOption("ink");
  await inspector.getByLabel("Full width").check();
  await expect(inspector.getByLabel("Introduction")).toHaveAccessibleDescription(
    "One or two sentences under the headline.",
  );

  await expect(hero).toHaveAttribute("data-headline", "Build with earth");
  await expect(hero).toHaveAttribute("data-tone", "ink");
  await expect(hero).toHaveAttribute("data-full-width", "true");
  await expect(hero).toContainText("Build with earth");
});
