import AxeBuilder from "@axe-core/playwright";
import { expect, test, type Page } from "@playwright/test";
import { editor, group } from "./styles-helpers";

// Spec: ADR-0042, milestone 8 of docs/specs/Block-styles.md: the Advanced section (anchor, classes).
async function insertGroup(page: Page) {
  await page.keyboard.type("/group");
  await page.keyboard.press("Enter");
  await page.getByRole("button", { name: "Edit Group settings" }).click();
  const inspector = page.getByRole("complementary", { name: "Group settings" });
  await inspector.getByText("Advanced", { exact: true }).click();
  return inspector;
}

test("anchor and classes are validated and written only when valid", async ({ page }) => {
  await page.goto("/?demo=empty");
  await editor(page).click();
  const inspector = await insertGroup(page);
  const anchor = inspector.getByLabel("HTML anchor");
  const classes = inspector.getByLabel("Additional CSS classes");

  await anchor.fill("Intro");
  await expect(anchor).toHaveAttribute("aria-invalid", "true");
  await expect(inspector.getByText(/lowercase letters, digits and hyphens, starting/i).last()).toBeVisible();
  await expect(group(page)).not.toHaveAttribute("data-anchor");
  await anchor.fill("intro");
  await expect(anchor).not.toHaveAttribute("aria-invalid");
  await expect(group(page)).toHaveAttribute("data-anchor", "intro");

  await classes.fill("promo rubrel-x");
  await expect(classes).toHaveAttribute("aria-invalid", "true");
  await classes.fill("promo  cta");
  await expect(group(page)).toHaveAttribute("data-class-name", "promo cta");
  await expect(group(page)).toHaveClass(/promo/);

  await anchor.fill("");
  await expect(group(page)).not.toHaveAttribute("data-anchor");
  const results = await new AxeBuilder({ page }).include(".rubrel-inspector").analyze();
  expect(results.violations.filter((v) => v.impact === "serious" || v.impact === "critical")).toEqual([]);
});

test("an anchor is unique on the page: a second block refuses it", async ({ page }) => {
  await page.goto("/?demo=empty");
  await editor(page).click();
  const first = await insertGroup(page);
  await first.getByLabel("HTML anchor").fill("intro");
  await expect(group(page).first()).toHaveAttribute("data-anchor", "intro");

  // A second group (nested here) cannot take the same anchor.
  await group(page).first().locator("p").first().click();
  await page.keyboard.type("/group");
  await page.keyboard.press("Enter");
  await expect(editor(page).locator('[data-block="group"]')).toHaveCount(2);
  await page.getByRole("button", { name: "Edit Group settings" }).click();
  const second = page.getByRole("complementary", { name: "Group settings" });
  // The section stays open from one block to the next: the paragraph in between has it too.
  await expect(second.getByLabel("HTML anchor")).toBeVisible();
  await second.getByLabel("HTML anchor").fill("intro");
  await expect(second.getByLabel("HTML anchor")).toHaveAttribute("aria-invalid", "true");
  await expect(second.getByText("Another block on this page already uses this anchor.")).toBeVisible();
  await expect(editor(page).locator('[data-anchor="intro"]')).toHaveCount(1);
});
