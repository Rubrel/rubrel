import { expect, test, type Page } from "@playwright/test";
import { openEntryTab } from "./entry-tab";
import { entryOf, fakeApi } from "./admin-api";
import { noSeriousViolation } from "./axe";

// Spec: ADR-0086, the surfaces that float over the admin pass axe in both schemes, wide and narrow.
const PHONE = 390;

const overlays: { name: string; only?: number; open: (page: Page) => Promise<void> }[] = [
  {
    name: "navigation sheet",
    only: PHONE,
    open: async (page) => {
      await page.getByRole("button", { name: "Open the menu" }).click();
      await expect(page.getByRole("dialog").getByRole("link", { name: "Media" })).toBeVisible();
    },
  },
  {
    name: "row menu",
    open: async (page) => {
      await page.getByRole("button", { name: "Actions for Hello" }).click();
      await expect(page.getByRole("menuitem", { name: "Delete Hello" })).toBeVisible();
    },
  },
  {
    name: "leave confirmation",
    open: async (page) => {
      await page.getByRole("link", { name: "Hello" }).click();
      await openEntryTab(page);
      await page.getByLabel("Summary").fill("Short");
      await expect(page.getByText("Not saved")).toBeVisible();
      await page.getByRole("link", { name: "Back to Articles" }).click();
      await expect(page.getByRole("alertdialog")).toBeVisible();
    },
  },
];

for (const scheme of ["light", "dark"] as const) {
  for (const width of [1280, PHONE]) {
    for (const overlay of overlays.filter((item) => (item.only ?? width) === width)) {
      test(`the ${overlay.name} passes axe at ${width}px (${scheme})`, async ({ page }) => {
        await page.emulateMedia({ colorScheme: scheme });
        await page.setViewportSize({ width, height: 800 });
        await fakeApi(page, { entries: [entryOf("Hello")], failSaves: 500 });
        await page.goto("/admin/#/collections/articles");
        await overlay.open(page);
        await noSeriousViolation(page);
      });
    }
  }
}
