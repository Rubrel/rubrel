import { expect, test, type Page } from "@playwright/test";

// Spec: ADR-0048 (the inserter, `/` menu, patterns and inspector panels).
const editor = (page: Page) => page.getByRole("textbox", { name: "Content" });
const inspector = (page: Page, block: string) =>
  page.getByRole("complementary", { name: `${block} settings` });

async function openInserter(page: Page) {
  await page.goto("/");
  await editor(page).locator("p").first().click();
  await page
    .getByRole("toolbar", { name: "Editor tools" })
    .getByRole("button", { name: "Block inserter", exact: true })
    .click();
}

test("every block of the inserter has an icon; a tile's description is shown under the list", async ({
  page,
}) => {
  await openInserter(page);
  const tiles = page.getByRole("option");
  await expect(tiles.first()).toBeVisible();
  for (const tile of await tiles.all()) await expect(tile.locator("svg")).toHaveCount(1);
  const hero = page.getByRole("option", { name: "Hero" });
  await expect(hero.locator("svg.lucide-panel-top")).toHaveCount(1);
  await hero.hover();
  await expect(page.locator(".rubrel-about")).toContainText("Hero");
});

test("an empty search says so and can be cleared", async ({ page }) => {
  await openInserter(page);
  const search = page.getByRole("combobox", { name: "Search" });
  await search.fill("zzz");
  await expect(page.getByText("No matching block")).toBeVisible();
  await page.getByRole("button", { name: "Clear search" }).click();
  await expect(search).toHaveValue("");
  await expect(search).toBeFocused();
});

test("patterns are filtered by category; changing tab keeps the focus on the tabs", async ({ page }) => {
  await openInserter(page);
  await page.getByRole("tab", { name: "Blocks" }).focus();
  await page.keyboard.press("ArrowRight");
  await expect(page.getByRole("tab", { name: "Patterns" })).toBeFocused();

  const chips = page.getByRole("group", { name: "Pattern categories" });
  const cards = page.getByRole("option");
  await expect(cards.first()).toBeVisible();
  const all = await cards.count();
  await chips.getByRole("button", { name: "Banners" }).click();
  await expect(chips.getByRole("button", { name: "Banners" })).toHaveAttribute("aria-pressed", "true");
  expect(await cards.count()).toBeLessThan(all);
  await chips.getByRole("button", { name: "All", exact: true }).click();
  await expect(cards).toHaveCount(all);
});

test("the inspector names the block; its sections and Advanced open and close", async ({ page }) => {
  await page.goto("/?demo=empty");
  await editor(page).click();
  await page.keyboard.type("/group");
  await page.keyboard.press("Enter");
  await page.getByRole("button", { name: "Edit Group settings" }).click();
  const panel = inspector(page, "Group");
  await expect(panel.locator(".rubrel-block-card")).toContainText("Group");

  const advanced = panel.getByRole("button", { name: "Advanced" });
  await expect(advanced).toHaveAttribute("aria-expanded", "false");
  await advanced.click();
  await expect(panel.getByLabel("Additional CSS classes")).toBeVisible();

  await panel.getByRole("tab", { name: "Styles" }).click();
  const colour = panel.getByRole("button", { name: "Colour", exact: true });
  const swatches = panel.getByRole("radiogroup", { name: "Text colour" });
  await expect(swatches).toBeVisible();
  await colour.click();
  await expect(colour).toHaveAttribute("aria-expanded", "false");
  await expect(swatches).toBeHidden();
});

test("at 390px the type switcher keeps its name but shows only the icon", async ({ page }) => {
  await page.setViewportSize({ width: 390, height: 844 });
  await page.goto("/");
  await editor(page).locator("p").first().click();
  const switcher = page.getByRole("button", { name: /^Paragraph/ }).first();
  await expect(switcher).toBeVisible();
  expect((await switcher.boundingBox())?.width ?? 0).toBeLessThan(70);
});
