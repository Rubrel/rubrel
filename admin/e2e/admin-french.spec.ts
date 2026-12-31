import { expect, test, type Page } from "@playwright/test";
import { en } from "../src/i18n/en";
import { messages } from "../src/i18n/fr-admin";
import { editor } from "../src/i18n/fr-editor";
import { content } from "../src/i18n/content-fr";
import { signingIn } from "../src/i18n/signing-in-fr";
import { fakeAccess } from "./admin-access-api";
import { ARTICLES, entryOf, fakeApi, SESSION } from "./admin-api";
import { noSeriousViolation } from "./axe";

// Spec: F-I18N-01, ADR 0103: the admin in French, for a browser that asks for it or a person who chose it.

test.use({ locale: "fr-FR" });

async function open(page: Page, hash: string, signedIn = true) {
  const model = {
    blueprints: [{ key: "default", fields: [{ key: "title", type: "text", label: "Title" }] }],
  };
  const collections = [{ ...ARTICLES, model, definition: model }];
  await fakeApi(page, { signedIn, collections, entries: [entryOf("Harbour notes")] });
  await fakeAccess(page);
  await page.route("**/api/v1/field-sets", (route) => route.fulfill({ json: { field_sets: [] } }));
  if (hash === "#/extensions") {
    await page.route("**/api/v1/session", (route) =>
      route.fulfill({
        json: { ...SESSION, permissions: { ...SESSION.permissions, manage_extensions: true } },
      }),
    );
  }
  await page.route("**/api/v1/admin/extensions", (route) => route.fulfill({ json: EXTENSIONS }));
  await page.goto(`/admin/${hash}`);
}

const EXTENSIONS = {
  modules: [
    {
      id: "house",
      name: "House rules",
      description: "Checks what goes online.",
      version: "1.2.0",
      core: false,
      state: "pending",
      restart: true,
      failures: 2,
      accepted_at: "2026-12-30T09:00:00Z",
      capabilities: [
        { id: "task:sweep", kind: "task", target: "sweep", accepted: false },
        { id: "listen:entry", kind: "listen", target: "entry", accepted: true },
      ],
    },
  ],
  points: [{ kind: "intercept", id: "entry.publish", doc: "Putting an entry online." }],
};

// What the admin says in English: its messages whose French differs. A word both languages spell alike,
// or that the content or a role of these tests holds, says nothing.
const CONTENT = new Set(["Title", "Content", "Editor", "Summary"]);
const translated = [
  ...Object.entries(messages),
  ...Object.entries(signingIn),
  ...Object.entries(content),
  ...Object.entries(en).map(([key, text]) => [text, editor[key as keyof typeof en]] as const),
];
const ENGLISH = translated.filter(([text, french]) => text !== french && !CONTENT.has(text)).map(([t]) => t);

const said = (page: Page) =>
  page.evaluate(() => {
    const texts: string[] = [];
    const walk = document.createTreeWalker(document.body, NodeFilter.SHOW_TEXT);
    while (walk.nextNode()) texts.push(walk.currentNode.textContent?.trim() ?? "");
    for (const element of document.querySelectorAll("[aria-label], [title], [placeholder]")) {
      for (const name of ["aria-label", "title", "placeholder"]) texts.push(element.getAttribute(name) ?? "");
    }
    return texts;
  });

const screens = [
  { name: "home", hash: "#/home", ready: "Travaux récents" },
  { name: "collections", hash: "#/collections", ready: "Nouvelle collection" },
  { name: "entries", hash: "#/collections/articles", ready: "Nouvelle entrée" },
  { name: "entry", hash: "#/collections/articles/e1", ready: "Publier" },
  { name: "fields", hash: "#/fields/articles", ready: "Ajouter un champ" },
  { name: "media", hash: "#/media", ready: "Téléverser des fichiers" },
  { name: "general settings", hash: "#/settings/general", ready: "Nom du site" },
  { name: "AI usage", hash: "#/settings/ai", ready: "Réponses de l’IA" },
  { name: "users", hash: "#/users", ready: "Ajouter un compte" },
  { name: "role", hash: "#/roles/editor", ready: "Entrées, par collection" },
  { name: "audit log", hash: "#/audit", ready: "Lignes plus anciennes" },
  { name: "extension points", hash: "#/extensions", ready: "Peut refuser une opération" },
  { name: "profile", hash: "#/profile", ready: "Langue de l’interface" },
];

for (const screen of screens) {
  test(`${screen.name} speaks French, passes axe and fits a phone`, async ({ page }) => {
    await open(page, screen.hash);
    await expect(page.getByText(screen.ready).first()).toBeVisible();
    await page.waitForLoadState("networkidle");
    await expect(page.locator("html")).toHaveAttribute("lang", "fr");
    expect((await said(page)).filter((text) => ENGLISH.includes(text))).toEqual([]);
    if (process.env.SHOTS) await page.screenshot({ path: `${process.env.SHOTS}/${screen.name}.png` });
    await noSeriousViolation(page);
    await page.setViewportSize({ width: 320, height: 800 });
    expect(
      await page.evaluate(() => document.documentElement.scrollWidth - window.innerWidth),
    ).toBeLessThanOrEqual(0);
  });
}

test("the sign-in screen speaks the browser's language", async ({ page }) => {
  await open(page, "", false);
  await expect(page.getByRole("heading", { name: "Se connecter" })).toBeVisible();
  await noSeriousViolation(page);
});

test("a person chooses the language of the admin, and it stays", async ({ page }) => {
  await open(page, "#/profile");
  const french = page.getByRole("button", { name: "Français" });
  await expect(french).toHaveAttribute("aria-pressed", "true");
  await page.getByRole("button", { name: "English" }).press("Enter");
  await expect(page.getByRole("heading", { name: "Your profile" })).toBeVisible();
  await expect(page.locator("html")).toHaveAttribute("lang", "en");
  await page.goto("/admin/#/users");
  await page.reload();
  await expect(page.getByRole("heading", { name: "Users" })).toBeVisible();
});

test("without its French, the admin opens in English and says so", async ({ page }) => {
  await page.route("**/assets/fr-*.js", (route) => route.abort());
  await open(page, "#/users");
  await expect(page.getByRole("heading", { name: "Users" })).toBeVisible();
  await expect(page.locator("html")).toHaveAttribute("lang", "en");
});
