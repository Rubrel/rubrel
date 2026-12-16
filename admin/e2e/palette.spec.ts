import { expect, test, type Page } from "@playwright/test";
import { ARTICLES, entryOf, fakeApi, SESSION } from "./admin-api";
import { noSeriousViolation } from "./axe";

// Spec: F-RECH-01 (command palette), F-AIDE-01 (contextual help), ADR 0056.

const palette = (page: Page) => page.getByRole("dialog", { name: "Command palette" });
const input = (page: Page) => page.getByRole("combobox");

async function open(page: Page, hash = "#/collections", initial = {}) {
  const api = await fakeApi(page, { entries: [entryOf("Harbour notes")], ...initial });
  await page.goto(`/admin/${hash}`);
  await expect(
    page.getByRole("button", { name: hash.endsWith("e1") ? "Editor options" : "Help" }),
  ).toBeVisible();
  return api;
}

test("F-RECH-01: content, screens and actions are reached from the keyboard", async ({ page }) => {
  await open(page);
  await expect(page.getByRole("main").getByRole("link", { name: "Articles" })).toBeVisible();
  await page.keyboard.press("ControlOrMeta+k");
  await expect(input(page)).toBeFocused();
  await expect(page.getByRole("option", { name: "Open Articles" })).toBeVisible();

  await input(page).fill("harbour not");
  await expect(page.getByRole("option", { name: /Harbour notes/ })).toBeVisible();
  await page.keyboard.press("Enter");
  await expect(page).toHaveURL(/#\/collections\/articles\/e1$/);
  await expect(palette(page)).toBeHidden();
  await expect(page.getByRole("textbox", { name: "Title" })).toHaveValue("Harbour notes");
});

test("F-RECH-01: the arrows move through the results, round the ends", async ({ page }) => {
  await open(page);
  await page.keyboard.press("ControlOrMeta+k");
  await expect(page.getByRole("option", { name: "Open Articles" })).toBeVisible();
  const selected = page.getByRole("option", { selected: true });
  await expect(selected).toHaveText("Harbour notesArticles");
  await page.keyboard.press("ArrowUp");
  await expect(selected).toHaveText("Sign out");
  await expect(selected).toBeInViewport();
  await page.keyboard.press("ArrowDown");
  await expect(selected).toHaveText("Harbour notesArticles");
});

test("F-RECH-01: a new entry's title takes the focus", async ({ page }) => {
  await open(page);
  await page.getByRole("button", { name: /^Search/ }).click();
  await input(page).fill("new entry");
  await expect(page.getByRole("option", { name: "New entry in Articles" })).toBeVisible();
  await page.keyboard.press("Enter");
  await expect(page.getByRole("form", { name: "New entry" }).getByLabel("Title")).toBeFocused();
});

test("F-RECH-01: the palette offers only what the session may do", async ({ page }) => {
  await open(page, "#/collections", { collections: [{ ...ARTICLES, can_create: false }] });
  const may = Object.fromEntries(Object.keys(SESSION.permissions).map((name) => [name, false]));
  await page.route("**/api/v1/session", (route) => route.fulfill({ json: { ...SESSION, permissions: may } }));
  await page.reload();
  await expect(page.getByRole("button", { name: "Help" })).toBeVisible();
  await page.keyboard.press("ControlOrMeta+k");
  await expect(page.getByRole("option", { name: "Open Articles" })).toBeVisible();
  await expect(page.getByRole("option")).toHaveText([
    "Harbour notesArticles",
    "Collections",
    "Your profile",
    "Open Articles",
    "Keyboard shortcuts and help",
    "Sign out",
  ]);
});

test("F-RECH-01: Escape closes the palette and gives the focus back", async ({ page }) => {
  await open(page);
  const button = page.getByRole("button", { name: /^Search/ });
  await button.press("Enter");
  await expect(input(page)).toBeFocused();
  await page.keyboard.press("Escape");
  await expect(palette(page)).toBeHidden();
  await expect(button).toBeFocused();
});

test("F-RECH-01: in the editor's text the chord adds a link; elsewhere it opens the palette", async ({
  page,
}) => {
  await open(page, "#/collections/articles/e1");
  await page.getByRole("textbox", { name: "Content" }).getByText("First words").selectText();
  await page.keyboard.press("ControlOrMeta+k");
  await expect(page.getByRole("textbox", { name: /link|address|URL/i })).toBeFocused();
  await expect(palette(page)).toBeHidden();
  await page.keyboard.press("Escape");

  await page.getByRole("textbox", { name: "Title" }).focus();
  await page.keyboard.press("ControlOrMeta+k");
  await expect(input(page)).toBeFocused();
  await page.keyboard.press("Escape");

  await page.getByRole("button", { name: "Search and commands" }).click();
  await expect(input(page)).toBeFocused();
});

test("F-AIDE-01: each screen explains itself, with this platform's keys", async ({ page }) => {
  await open(page, "#/collections/articles");
  await page.keyboard.press("ControlOrMeta+/");
  const help = page.getByRole("dialog", { name: "Help" });
  await expect(help).toContainText("The entries of this collection");
  const apple = await page.evaluate(() => /Mac/.test(navigator.platform));
  await expect(help.locator("kbd").first()).toHaveText(apple ? "⌘K" : "Ctrl+K");
  await page.keyboard.press("Escape");
  await expect(help).toBeHidden();
});

for (const scheme of ["light", "dark"] as const) {
  test(`palette and help pass axe and stay inside a phone's screen (${scheme})`, async ({ page }) => {
    await page.setViewportSize({ width: 390, height: 640 });
    await open(page);
    if (scheme === "dark") await page.evaluate(() => document.documentElement.classList.add("dark"));
    await page.keyboard.press("ControlOrMeta+k");
    await input(page).fill("harbour");
    await expect(page.getByRole("option", { name: /Harbour notes/ })).toBeVisible();
    await noSeriousViolation(page);
    await expect(palette(page)).toBeInViewport({ ratio: 1 });
    await page.keyboard.press("Escape");
    await page.getByRole("button", { name: "Help" }).click();
    const help = page.getByRole("dialog", { name: "Help" });
    await expect(help).toBeInViewport({ ratio: 1 });
    await noSeriousViolation(page);
  });
}

test("F-RECH-01: the editor's top bar keeps the palette and its options on a 390px screen", async ({
  page,
}) => {
  await page.setViewportSize({ width: 390, height: 640 });
  await open(page, "#/collections/articles/e1");
  for (const name of ["Search and commands", "Editor options"]) {
    await expect(page.getByRole("button", { name })).toBeInViewport({ ratio: 1 });
  }
});
