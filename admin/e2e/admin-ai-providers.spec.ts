import { expect, test, type Page } from "@playwright/test";
import { fakeApi } from "./admin-api";
import { noSeriousViolation } from "./axe";

// Spec: F-IA-05, ADR-0098, ADR-0099: the AI providers screen: address, key, agreement, connection test.
// The Go tests cover the real routes; this fakes them in memory.

const ADDRESS = "https://api.anthropic.com";
const AGREED = { classes: ["text"], given_by: "Ada", given_at: "2026-12-15T09:00:00Z" };

type Provider = Record<string, unknown> & { id: string };

async function open(page: Page, providers: Provider[] = [], canStore = true) {
  await fakeApi(page, { signedIn: true });
  const writes: { route: string; body: unknown }[] = [];
  await page.route("**/api/v1/admin/ai/providers**", (route) => {
    const request = route.request();
    if (request.method() === "GET") {
      return route.fulfill({
        json: {
          providers,
          can_store_keys: canStore,
          classes: ["text", "media"],
          kinds: [
            { kind: "anthropic", name: "Anthropic", base_url: ADDRESS, model: "claude-haiku-5-5" },
            { kind: "openai", name: "OpenAI-compatible", base_url: "https://api.openai.com/v1", model: "" },
          ],
        },
      });
    }
    const path = new URL(request.url()).pathname.replace("/api/v1/admin/ai/providers", "");
    const body: unknown = request.postDataJSON();
    writes.push({ route: `${request.method()} ${path}`, body });
    if (path === "") {
      providers.push({ id: "p1", ...(body as object), key: "none", key_hint: "", consent: null });
      return route.fulfill({ json: { id: "p1" } });
    }
    const one = providers[0];
    if (path.endsWith("/test")) return route.fulfill({ json: { models: ["model-a", "model-b"] } });
    if (one && path.endsWith("/key")) {
      Object.assign(
        one,
        request.method() === "PUT" ? { key: "stored", key_hint: "wxyz" } : { key: "none", key_hint: "" },
      );
    } else if (one && path.endsWith("/consent")) {
      one.consent = request.method() === "PUT" ? AGREED : null;
    } else if (request.method() === "DELETE") {
      providers.length = 0;
    }
    return route.fulfill({ status: 204 });
  });
  await page.goto("/admin/#/settings/providers");
  await expect(page.getByRole("heading", { name: "AI providers", level: 1 })).toBeVisible();
  return writes;
}

const configured = (): Provider => ({
  id: "p1",
  name: "Claude",
  kind: "anthropic",
  base_url: ADDRESS,
  model: "claude-haiku-5-5",
  key: "stored",
  key_hint: "wxyz",
  consent: AGREED,
});

for (const theme of ["light", "dark"] as const) {
  test(`the AI providers screen has no serious or critical axe violation (${theme})`, async ({ page }) => {
    await open(page, [configured()]);
    await page.getByRole("button", { name: "Change what may be sent to Claude" }).click();
    await page.getByRole("button", { name: "Add a provider" }).click();
    await expect(page.getByLabel("Address", { exact: true })).toBeVisible();
    if (theme === "dark") await page.evaluate(() => document.documentElement.classList.add("dark"));
    await noSeriousViolation(page);
  });
}

test("the AI providers screen does not scroll sideways at 320 px", async ({ page }) => {
  await page.setViewportSize({ width: 320, height: 800 });
  await open(page, [configured()]);
  await page.getByRole("button", { name: "Edit Claude" }).click();
  await expect(page.getByLabel("Address", { exact: true })).toBeVisible();
  expect(
    await page.evaluate(() => document.documentElement.scrollWidth - window.innerWidth),
  ).toBeLessThanOrEqual(0);
});

test("a provider is off until someone agrees, with the keyboard, to what is sent", async ({ page }) => {
  const writes = await open(page);
  await expect(page.getByText("This site sends nothing to any AI service.")).toBeVisible();
  await page.getByRole("button", { name: "Add a provider" }).press("Enter");
  await expect(page.getByLabel("Address", { exact: true })).toHaveValue(ADDRESS);
  await page.getByRole("button", { name: "Add provider" }).press("Enter");
  await expect(page.getByText("Not given: nothing is sent.")).toBeVisible();
  await expect(page.getByRole("button", { name: "Test the connection to Anthropic" })).toHaveCount(0);

  await page.getByRole("button", { name: "Set the key of Anthropic" }).press("Enter");
  await page.getByLabel("API key", { exact: true }).fill("not-a-real-key");
  await page.getByRole("button", { name: "Save key" }).press("Enter");
  await expect(page.getByText("Stored, ends in wxyz")).toBeVisible();

  await page
    .getByRole("button", { name: "Review and agree to what may be sent to Anthropic" })
    .press("Enter");
  // Nothing is ticked in advance: an agreement is given, not left standing.
  await expect(page.getByRole("checkbox", { name: "Text of entries" })).not.toBeChecked();
  await page.getByRole("checkbox", { name: "Text of entries" }).press("Space");
  await page.getByRole("button", { name: "Agree and turn on" }).press("Enter");
  await expect(page.getByText(/Text of entries\. Given by Ada on/)).toBeVisible();
  expect(writes).toEqual([
    {
      route: "POST ",
      body: { name: "Anthropic", kind: "anthropic", base_url: ADDRESS, model: "claude-haiku-5-5" },
    },
    { route: "PUT /p1/key", body: { key: "not-a-real-key" } },
    { route: "PUT /p1/consent", body: { base_url: ADDRESS, classes: ["text"] } },
  ]);
});

test("a provider is tested, turned off at once, and deleted", async ({ page }) => {
  const writes = await open(page, [configured()]);
  await page.getByRole("button", { name: "Test the connection to Claude" }).click();
  await expect(page.getByText("Claude answered. Models: model-a, model-b.")).toBeVisible();
  await page.getByRole("button", { name: "Turn off Claude" }).click();
  await expect(page.getByText("Not given: nothing is sent.")).toBeVisible();
  for (const name of ["Remove the key of Claude", "Delete Claude"]) {
    await page.getByRole("button", { name }).click();
    await page.getByRole("alertdialog").getByRole("button", { name: "Continue" }).click();
    await expect(page.getByRole("button", { name })).toHaveCount(0);
  }
  expect(writes.map((w) => w.route)).toEqual([
    "POST /p1/test",
    "DELETE /p1/consent",
    "DELETE /p1/key",
    "DELETE /p1",
  ]);
});

test("another protocol brings its own address, and a typed one stays", async ({ page }) => {
  await open(page, [], false);
  await expect(page.getByText("API keys cannot be stored here")).toBeVisible();
  await page.getByRole("button", { name: "Add a provider" }).click();
  await page.getByLabel("Name", { exact: true }).fill("Ours");
  await page.getByLabel("Protocol").selectOption("OpenAI-compatible");
  await expect(page.getByLabel("Address", { exact: true })).toHaveValue("https://api.openai.com/v1");
  await expect(page.getByLabel("Name", { exact: true })).toHaveValue("Ours");
  await expect(page.getByLabel("Model")).toHaveValue("");
});
