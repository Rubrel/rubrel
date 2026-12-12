import AxeBuilder from "@axe-core/playwright";
import { expect, test, type Page } from "@playwright/test";
import { editor } from "./styles-helpers";

// Spec: docs/specs/Rendering.md milestone 2, ADR-0041 (theme blocks in the canvas), C3 of the parity review.
const headline = (page: Page) => editor(page).getByRole("textbox", { name: "Headline" });
const label = (page: Page) => editor(page).getByRole("textbox", { name: "Button label" });

async function insertHero(page: Page, query = "demo=empty") {
  await page.goto(`/?${query}`);
  await editor(page).click();
  await page.keyboard.type("/hero");
  await page.keyboard.press("Enter");
  return editor(page).locator('[data-block="hero"]');
}

test("the hero shows as the theme renders it, without the editor's frame", async ({ page }) => {
  const hero = await insertHero(page);
  const section = hero.locator("section.hero");
  await expect(section).toBeVisible();
  await expect(hero).toHaveClass(/rubrel-block-rendered/);
  await expect(hero).toHaveCSS("border-top-style", "none");
  // The theme's stylesheet applies to the component: a column of flex items with the theme's padding.
  await expect(section).toHaveCSS("display", "flex");
  // The theme's sizes apply, not the editor's styles for its own headings and links (40px is the
  // theme's `xl` at this width; the editor's title-2 is smaller).
  await expect(section.locator("h2")).toHaveCSS("font-size", "40px");

  await hero.click();
  const inspector = page.getByRole("complementary", { name: "Hero settings" });
  await headline(page).fill("Build with earth");
  await inspector.getByLabel("Introduction").fill("Raw and local.");
  await expect(section.locator("h2")).toHaveText("Build with earth");
  await expect(section.locator("p")).toHaveText("Raw and local.");
  // Props keep reaching the frame's data attributes (the other editor code reads them).
  await expect(hero).toHaveAttribute("data-headline", "Build with earth");
  await headline(page).fill("Build with clay");
  await expect(hero).toHaveAttribute("data-headline", "Build with clay");
  await expect(section.locator("h2")).toHaveText("Build with clay");
});

test("the theme's styles stay inside the canvas, in a layer below the admin's", async ({ page }) => {
  await insertHero(page);
  const outside = await page.evaluate(() => {
    const element = document.createElement("div");
    element.className = "hero";
    document.body.append(element);
    const { display } = getComputedStyle(element);
    element.remove();
    return display;
  });
  expect(outside).toBe("block");
  const rules = await page.evaluate(() => {
    const sheet = [...document.styleSheets].find(
      (s) => s.ownerNode instanceof HTMLElement && "rubrelTheme" in s.ownerNode.dataset,
    );
    return [...(sheet?.cssRules ?? [])].map((rule) => rule.constructor.name);
  });
  expect(rules).toContain("CSSLayerBlockRule");
});

test("a link in a rendered block does not navigate", async ({ page }) => {
  const hero = await insertHero(page);
  await hero.click();
  const inspector = page.getByRole("complementary", { name: "Hero settings" });
  await label(page).fill("Visit");
  await inspector.getByLabel("Button link").fill("https://example.test/visit");
  const link = hero.getByRole("link", { name: "Visit" });
  await expect(link).toHaveAttribute("href", "https://example.test/visit");
  // The admin's link style (primary colour, underline) does not reach the theme's link.
  await expect(link).toHaveCSS("text-decoration-line", "none");
  await expect(link).toHaveAttribute("tabindex", "-1");
  await link.click();
  expect(page.url()).toContain("/?demo=empty");
});

test("a block whose component throws falls back to its summary", async ({ page }) => {
  const errors: string[] = [];
  page.on("console", (message) => message.type() === "error" && errors.push(message.text()));
  const hero = await insertHero(page, "demo=empty&theme=broken");
  await hero.click();
  const inspector = page.getByRole("complementary", { name: "Hero settings" });
  await expect(inspector.getByLabel("Headline")).toBeVisible();
  await inspector.getByLabel("Headline").fill("Still editable");
  await expect(hero.locator(".rubrel-block-summary")).toHaveText("Still editable");
  await expect(hero).not.toHaveClass(/rubrel-block-rendered/);
  await expect(hero).toHaveCSS("border-top-style", "dashed");
  expect(errors.some((text) => text.includes("failed to render"))).toBe(true);
});

test("a canvas with a rendered hero passes axe", async ({ page }) => {
  const hero = await insertHero(page);
  await hero.click();
  const inspector = page.getByRole("complementary", { name: "Hero settings" });
  await headline(page).fill("Build with earth");
  await inspector.getByLabel("Introduction").fill("Raw and local.");
  await label(page).fill("Visit");
  await inspector.getByLabel("Button link").fill("https://example.test/visit");
  const results = await new AxeBuilder({ page }).include(".rubrel-canvas").analyze();
  expect(results.violations.filter((v) => v.impact === "serious" || v.impact === "critical")).toEqual([]);
});
