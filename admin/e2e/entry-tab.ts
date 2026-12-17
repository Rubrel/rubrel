import type { Page } from "@playwright/test";

// The editor's sidebar keeps the entry's fields, its search and sharing and its templates on a tab of
// its own. On a narrow screen (under 48rem) the sidebar is closed until it is asked for.
export async function openEntryTab(page: Page) {
  const tab = page.getByRole("tab", { name: /^Entry/ });
  const narrow = (page.viewportSize()?.width ?? 1280) < 768;
  if (narrow) await page.getByRole("button", { name: "Settings", exact: true }).click();
  await tab.waitFor();
  if ((await tab.getAttribute("aria-selected")) !== "true") await tab.click();
}
