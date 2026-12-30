import { expect, test, type Page } from "@playwright/test";
import { fakeApi } from "./admin-api";
import { aiProvider, aiUse, fakeUse } from "./ai-api";
import { noSeriousViolation } from "./axe";

// Spec: F-IA-01, F-IA-04, ADR-0098: who does each task, the monthly limits, what was used, the jobs.

const job = {
  id: "j1",
  task: "entry.summary",
  target: "entries/pages/1",
  provider: "Claude",
  model: "claude-haiku-5-5",
  status: "queued",
  reason: "The provider asks to slow down (429).",
  created_at: "2026-12-15T09:00:00Z",
};
const used = [
  { task: "image.alt", calls: 12, input_tokens: 20_000, output_tokens: 1000, cost_micros: 25_000 },
  { task: "entry.summary", calls: 1, input_tokens: 900, output_tokens: 100, cost_micros: 1000 },
];

async function open(page: Page, use = aiUse()) {
  await fakeApi(page, { signedIn: true });
  await page.route("**/api/v1/admin/ai/providers", (route) =>
    route.fulfill({
      json: { providers: [aiProvider], kinds: [], classes: ["text", "media"], can_store_keys: true },
    }),
  );
  const writes = await fakeUse(page, use);
  await page.goto("/admin/#/settings/providers");
  await expect(page.getByRole("heading", { name: "Use this month" })).toBeVisible();
  return writes;
}

for (const theme of ["light", "dark"] as const) {
  test(`the AI tasks and limits have no serious or critical axe violation (${theme})`, async ({ page }) => {
    await open(page, { ...aiUse(), use: used, jobs: [job] });
    await page.getByRole("combobox", { name: "Summary for search engines" }).selectOption("Claude");
    await page.getByText("Options", { exact: true }).click();
    await expect(page.getByLabel("Effort")).toBeVisible();
    if (theme === "dark") await page.evaluate(() => document.documentElement.classList.add("dark"));
    await noSeriousViolation(page);
  });
}

test("the AI tasks and limits do not scroll sideways at 320 px", async ({ page }) => {
  await page.setViewportSize({ width: 320, height: 800 });
  await open(page, { ...aiUse(), use: used, jobs: [job] });
  expect(
    await page.evaluate(() => document.documentElement.scrollWidth - window.innerWidth),
  ).toBeLessThanOrEqual(0);
});

test("a task is given to a provider, with a limit and its prices", async ({ page }) => {
  const writes = await open(page);
  await expect(page.getByLabel("Tokens a month")).toHaveValue("1000000");
  await expect(page.getByRole("heading", { name: "Prices" })).toHaveCount(0);
  await page.getByRole("combobox", { name: "Summary for search engines" }).selectOption("Claude");
  await page.getByText("Options", { exact: true }).press("Enter");
  await page.getByLabel("Tokens a month for this task").fill("5000");
  await page.getByLabel("claude-haiku-5-5, sent").fill("0.1");
  await page.getByLabel("claude-haiku-5-5, received").fill("0.5");
  await page.getByLabel("Tokens a month", { exact: true }).fill("");
  await page.getByLabel("Amount a month").fill("10.5");
  await page.getByRole("button", { name: "Save tasks and limits" }).press("Enter");
  await expect(page.getByText("Saved.")).toBeVisible();
  expect(writes).toEqual([
    {
      route: "PUT /settings",
      body: {
        version: 0,
        settings: {
          currency: "EUR",
          limit: { tokens: null, amount: 10.5 },
          prices: { "claude-haiku-5-5": { input: 0.1, output: 0.5 } },
          tasks: {
            "entry.summary": {
              provider: "p1",
              model: "",
              max_tokens: 0,
              temperature: null,
              effort: "",
              limit: { tokens: 5000, amount: null },
            },
          },
        },
      },
    },
  ]);
});

test("the use adds up, and a waiting job is cancelled", async ({ page }) => {
  const writes = await open(page, { ...aiUse(), use: used, jobs: [job] });
  await expect(page.getByRole("row", { name: "Total 13 22,000 0.026 EUR" })).toBeVisible();
  await expect(page.getByText("The provider asks to slow down (429).")).toBeVisible();
  await page
    .getByRole("button", { name: "Cancel “Summary for search engines” for entries/pages/1" })
    .press("Enter");
  await expect(page.getByText("No job yet.")).toBeVisible();
  expect(writes).toEqual([{ route: "DELETE /jobs/j1", body: null }]);
});

test("the site stops telling what AI wrote", async ({ page }) => {
  await open(page);
  const box = page.getByRole("checkbox", { name: "Tell on public pages what AI wrote" });
  await expect(box).toBeChecked();
  const saved = page.waitForRequest((r) => r.method() === "PUT" && r.url().endsWith("/seo/settings"));
  await box.press("Space");
  expect((await saved).postDataJSON()).toMatchObject({ hide_ai_marks: true, llms_txt: true });
  await expect(box).not.toBeChecked();
});
