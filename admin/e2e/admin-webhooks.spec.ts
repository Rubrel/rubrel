import { expect, test, type Page, type Route } from "@playwright/test";
import { fakeApi } from "./admin-api";
import { noSeriousViolation } from "./axe";

// Spec: ADR-0077: the webhooks screen: list, form, secret shown once, test, log. The Go tests cover
// the real routes; this fakes them in memory.

const AT = "2026-12-15T09:00:00Z";

type Written = { route: string; body: unknown };

async function fakeWebhooks(page: Page) {
  const writes: Written[] = [];
  const hooks: Record<string, unknown>[] = [
    {
      id: "w1",
      name: "Site rebuild",
      url: "https://hooks.example.org/build",
      events: ["entry.published", "entry.unpublished"],
      collections: [],
      enabled: true,
      secret_prefix: "rbl_whk_abcd",
    },
  ];
  const handle = (route: Route) => {
    const request = route.request();
    const { pathname } = new URL(request.url());
    const path = pathname.replace("/api/v1/admin/webhooks", "");
    const method = request.method();
    if (method === "GET" && path === "") {
      return route.fulfill({
        json: {
          webhooks: hooks,
          ready: true,
          events: ["entry.created", "entry.updated", "entry.published", "entry.unpublished", "entry.deleted"],
        },
      });
    }
    if (method === "GET") {
      const deliveries = [
        {
          id: "d1",
          event: "entry.published",
          status: "delivered",
          attempts: 1,
          response_status: 204,
          error: "",
          created_at: AT,
        },
        {
          id: "d2",
          event: "entry.deleted",
          status: "pending",
          attempts: 2,
          response_status: 503,
          error: "the receiver answered 503",
          created_at: AT,
        },
      ];
      return route.fulfill({ json: { deliveries } });
    }
    writes.push({ route: `${method} ${path}`, body: request.postDataJSON() });
    if (method === "POST" && path === "")
      return route.fulfill({ json: { id: "w2", secret: "rbl_whk_shownonce" } });
    if (path.endsWith("/secret")) return route.fulfill({ json: { secret: "rbl_whk_second" } });
    return route.fulfill({ status: 204 });
  };
  await page.route("**/api/v1/admin/webhooks**", handle);
  return writes;
}

async function open(page: Page) {
  await fakeApi(page, { signedIn: true });
  const writes = await fakeWebhooks(page);
  await page.goto("/admin/#/webhooks");
  await expect(page.getByRole("heading", { name: "Webhooks" })).toBeVisible();
  await expect(page.getByText("Site rebuild")).toBeVisible();
  return writes;
}

for (const theme of ["light", "dark"] as const) {
  test(`the webhooks screen has no serious or critical axe violation (${theme})`, async ({ page }) => {
    await open(page);
    await page.getByRole("button", { name: "Show the log of Site rebuild" }).click();
    await expect(page.getByText("the receiver answered 503")).toBeVisible();
    await page.getByRole("button", { name: "New webhook" }).click();
    await expect(page.getByLabel("Receiver URL")).toBeVisible();
    if (theme === "dark") await page.evaluate(() => document.documentElement.classList.add("dark"));
    await noSeriousViolation(page);
  });
}

test("the webhooks screen does not scroll sideways at 320 px", async ({ page }) => {
  await page.setViewportSize({ width: 320, height: 800 });
  await open(page);
  await page.getByRole("button", { name: "New webhook" }).click();
  await expect(page.getByLabel("Receiver URL")).toBeVisible();
  expect(
    await page.evaluate(() => document.documentElement.scrollWidth - window.innerWidth),
  ).toBeLessThanOrEqual(0);
});

test("a webhook is made with the keyboard and its secret is shown once", async ({ page }) => {
  const writes = await open(page);
  await page.getByRole("button", { name: "New webhook" }).press("Enter");
  await page.getByLabel("Name", { exact: true }).fill("Search index");
  await page.getByLabel("Receiver URL").fill("https://search.example.org/hook");
  await page.getByRole("checkbox", { name: "entry.published" }).check();
  await page.getByLabel("Collections").fill("articles, pages");
  await page.getByRole("button", { name: "Create webhook" }).press("Enter");

  const dialog = page.getByRole("dialog", { name: "Signing secret" });
  await expect(dialog).toContainText("rbl_whk_shownonce");
  await dialog.getByRole("button", { name: "Done" }).press("Enter");
  await expect(page.getByText("rbl_whk_shownonce")).toHaveCount(0);
  expect(writes).toEqual([
    {
      route: "POST ",
      body: {
        name: "Search index",
        url: "https://search.example.org/hook",
        events: ["entry.published"],
        enabled: true,
        collections: ["articles", "pages"],
      },
    },
  ]);
});

test("a test is sent, a secret is made again and a webhook is deleted", async ({ page }) => {
  const writes = await open(page);
  await page.getByRole("button", { name: "Send a test to Site rebuild" }).click();
  await expect(page.getByText("A test was queued.")).toBeVisible();
  await page.getByRole("button", { name: "Make a new secret for Site rebuild" }).click();
  await page.getByRole("alertdialog").getByRole("button", { name: "Continue" }).click();
  await expect(page.getByRole("dialog", { name: "Signing secret" })).toContainText("rbl_whk_second");
  await page.getByRole("button", { name: "Done" }).click();
  await page.getByRole("button", { name: "Delete Site rebuild" }).click();
  await page.getByRole("alertdialog").getByRole("button", { name: "Continue" }).click();
  expect(writes.map((w) => w.route)).toEqual(["POST /w1/test", "POST /w1/secret", "DELETE /w1"]);
});
