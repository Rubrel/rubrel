import { expect, test, type Page } from "@playwright/test";
import { fakeApi } from "./admin-api";
import { noSeriousViolation } from "./axe";

// Spec: F-SEO-03, ADR-0085: the agent traffic section of "Search and agents": visits, policies, defaults.
// The Go tests cover the real routes; this fakes them in memory.

const AT = "2026-12-15T09:00:00Z";

type Written = { route: string; body: unknown };

async function open(page: Page, checking = true) {
  await fakeApi(page, { signedIn: true });
  const writes: Written[] = [];
  const rules: Record<string, unknown>[] = [
    { id: "r1", name: "Model crawler", origin: "", token: "GPTBot", policy: "block", rate: 0 },
  ];
  await page.route("**/api/v1/admin/agent-traffic**", (route) => {
    const request = route.request();
    const { pathname, search } = new URL(request.url());
    const path = pathname.replace("/api/v1/admin/agent-traffic", "");
    if (request.method() === "GET") {
      return route.fulfill({
        json: {
          agents: rules,
          checking,
          days: Number(new URLSearchParams(search).get("days")),
          settings: { default_policy: "allow", default_rate: 60, retention_days: 30 },
          traffic: [
            {
              agent: "https://bot.example",
              class: "verified",
              decision: "served",
              reason: "",
              requests: 12,
              last_seen: AT,
            },
            {
              agent: "https://bot.example",
              class: "verified",
              decision: "throttled",
              reason: "",
              requests: 3,
              last_seen: AT,
            },
            {
              agent: "GPTBot",
              class: "claimed",
              decision: "blocked",
              reason: "not-checked",
              requests: 40,
              last_seen: AT,
            },
            { agent: "", class: "human", decision: "served", reason: "", requests: 900, last_seen: AT },
          ],
        },
      });
    }
    writes.push({ route: `${request.method()} ${path}`, body: request.postDataJSON() });
    if (request.method() === "DELETE") rules.length = 0;
    return route.fulfill(request.method() === "DELETE" ? { status: 204 } : { json: { id: "r2" } });
  });
  await page.goto("/admin/#/seo");
  await expect(page.getByRole("heading", { name: "Agent traffic" })).toBeVisible();
  await expect(page.getByRole("rowheader", { name: "Model crawler" })).toBeVisible();
  return writes;
}

for (const theme of ["light", "dark"] as const) {
  test(`the agent traffic section has no serious or critical axe violation (${theme})`, async ({ page }) => {
    await open(page);
    await page.getByRole("button", { name: "Add a policy" }).click();
    await expect(page.getByLabel("Directory origin")).toBeVisible();
    if (theme === "dark") await page.evaluate(() => document.documentElement.classList.add("dark"));
    await noSeriousViolation(page);
  });
}

test("the section does not scroll sideways at 390 px", async ({ page }) => {
  await page.setViewportSize({ width: 390, height: 800 });
  await open(page);
  await page.getByRole("button", { name: "Add a policy" }).click();
  expect(
    await page.evaluate(() => document.documentElement.scrollWidth - window.innerWidth),
  ).toBeLessThanOrEqual(0);
});

test("the visits are told by agent and by outcome, and the ones not verified say why", async ({ page }) => {
  await open(page);
  const verified = page.getByRole("row", { name: /https:\/\/bot\.example/ });
  await expect(verified).toContainText("Verified");
  await expect(verified).toContainText("12");
  await expect(page.getByRole("row", { name: /GPTBot/ }).first()).toContainText("no signature sent");
  await expect(page.getByRole("row", { name: /Visitors/ })).toContainText("900");
});

test("a policy is made for a verified agent from the keyboard, with a limit", async ({ page }) => {
  const writes = await open(page);
  await page.getByRole("button", { name: "Set a policy for https://bot.example" }).press("Enter");
  await expect(page.getByLabel("Directory origin")).toHaveValue("https://bot.example");
  await page.getByRole("form", { name: "Add a policy" }).getByLabel("Policy").selectOption("limit");
  await page.getByLabel("Requests a minute").fill("30");
  await page.getByRole("button", { name: "Save policy" }).press("Enter");
  await expect.poll(() => writes.length).toBe(1);
  expect(writes[0]).toEqual({
    route: "POST /agents",
    body: {
      name: "https://bot.example",
      origin: "https://bot.example",
      token: "",
      policy: "limit",
      rate: 30,
    },
  });
});

test("a policy is changed and deleted, and the defaults are saved", async ({ page }) => {
  const writes = await open(page);
  await page.getByRole("button", { name: "Edit the policy of Model crawler" }).click();
  await page.getByRole("form", { name: "Edit policy" }).getByLabel("Policy").selectOption("allow");
  await page.getByRole("button", { name: "Save policy" }).click();
  await page.getByRole("button", { name: "Delete the policy of Model crawler" }).click();
  await page.getByRole("alertdialog").getByRole("button", { name: "Continue" }).click();
  await expect(page.getByText("No policy yet.")).toBeVisible();
  await page.getByLabel("Keep the visits for (days)").fill("14");
  await page.getByRole("button", { name: "Save defaults" }).click();
  await expect(page.getByText("Defaults saved.")).toBeVisible();
  expect(writes.map((w) => w.route)).toEqual(["PUT /agents/r1", "DELETE /agents/r1", "PUT /settings"]);
  expect(writes[2]?.body).toEqual({ default_policy: "allow", default_rate: 60, retention_days: 14 });
});

test("a server that cannot check signatures says so", async ({ page }) => {
  await open(page, false);
  await expect(page.getByText("Signatures are not checked")).toBeVisible();
});
