import { expect, test, type Page } from "@playwright/test";
import { fakeApi, SESSION } from "./admin-api";
import { noSeriousViolation } from "./axe";

// Spec: F-EXT-02, F-EXT-03, ADR-0100: the modules, what they do, and accepting them. The Go tests cover
// the real routes; this fakes them in memory.

const CAPABILITIES = [
  { id: "intercept:entry.publish", kind: "intercept", target: "entry.publish" },
  { id: "task:sweep", kind: "task", target: "sweep" },
];

const module = (more: object) => ({
  description: "Checks what goes online.",
  version: "1.2.0",
  core: false,
  state: "pending",
  restart: false,
  failures: 0,
  accepted_at: null,
  capabilities: CAPABILITIES.map((c) => ({ ...c, accepted: false })),
  ...more,
});

async function open(page: Page) {
  await fakeApi(page, { signedIn: true });
  await page.route("**/api/v1/session", (route) =>
    route.fulfill({
      json: { ...SESSION, permissions: { ...SESSION.permissions, manage_extensions: true } },
    }),
  );
  const writes: { route: string; body: unknown }[] = [];
  let accepted = false;
  await page.route("**/api/v1/admin/extensions**", (route) => {
    const request = route.request();
    if (request.method() !== "GET") {
      const id = new URL(request.url()).pathname.split("/").at(-1);
      writes.push({ route: `${request.method()} ${id}`, body: request.postDataJSON() });
      accepted = request.method() === "PUT";
      return route.fulfill({ status: 204 });
    }
    const house = accepted
      ? {
          state: "active",
          accepted_at: "2026-12-30T09:00:00Z",
          failures: 2,
          capabilities: CAPABILITIES.map((c) => ({ ...c, accepted: true })),
        }
      : {};
    return route.fulfill({
      json: {
        modules: [
          module({ id: "built-in", name: "Built in", core: true, state: "active", capabilities: [] }),
          module({ id: "house", name: "House rules", ...house }),
        ],
        points: [{ kind: "intercept", id: "entry.publish", doc: "Putting an entry online." }],
      },
    });
  });
  await page.goto("/admin/#/extensions");
  await expect(page.getByRole("heading", { name: "Extension points", level: 1 })).toBeVisible();
  await expect(page.getByRole("heading", { name: "House rules" })).toBeVisible();
  return writes;
}

for (const theme of ["light", "dark"] as const) {
  test(`the extension points screen has no serious or critical axe violation (${theme})`, async ({
    page,
  }) => {
    await open(page);
    if (theme === "dark") await page.evaluate(() => document.documentElement.classList.add("dark"));
    await noSeriousViolation(page);
  });
}

test("the screen does not scroll sideways at 390 px", async ({ page }) => {
  await page.setViewportSize({ width: 390, height: 800 });
  await open(page);
  expect(
    await page.evaluate(() => document.documentElement.scrollWidth - window.innerWidth),
  ).toBeLessThanOrEqual(0);
});

test("a module is accepted for what the page shows, then stopped, from the keyboard", async ({ page }) => {
  const writes = await open(page);
  const house = page.getByRole("listitem").filter({ hasText: "House rules" });
  await expect(house).toContainText("Waiting for acceptance");
  await expect(house).toContainText("Can refuse an operation: entry.publish (not accepted yet)");
  const confirm = page.getByRole("alertdialog").getByRole("button", { name: "Continue" });
  await page.getByRole("button", { name: "Accept House rules" }).press("Enter");
  await confirm.press("Enter");
  await expect(house).toContainText("Running");
  await expect(house).toContainText("Failures on this server since it started: 2.");
  await page.getByRole("button", { name: "Stop House rules" }).press("Enter");
  await confirm.press("Enter");
  await expect(house).toContainText("Waiting for acceptance");
  expect(writes).toEqual([
    { route: "PUT house", body: { capabilities: ["intercept:entry.publish", "task:sweep"] } },
    { route: "DELETE house", body: null },
  ]);
});

test("a module of the core cannot be stopped, and the points are listed", async ({ page }) => {
  await open(page);
  await expect(page.getByRole("listitem").filter({ hasText: "Built in" })).toContainText("always on");
  await expect(page.getByRole("button", { name: /Built in/ })).toHaveCount(0);
  await expect(page.getByRole("row", { name: /Putting an entry online/ })).toContainText("entry.publish");
});

test("the screen is not offered without the permission", async ({ page }) => {
  await fakeApi(page, { signedIn: true });
  await page.goto("/admin/#/extensions");
  await expect(page.getByRole("heading", { name: "Collections", level: 1 })).toBeVisible();
  await expect(page.getByRole("link", { name: "Extension points" })).toHaveCount(0);
});
