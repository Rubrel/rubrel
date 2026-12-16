import { expect, test, type Page, type Route } from "@playwright/test";
import { fakeApi } from "./admin-api";
import { noSeriousViolation } from "./axe";

// Spec: ADR-0084: the WordPress import screen: a file or an address, a dry run, a run, the report. The Go
// tests cover the real routes and the import; this fakes them in memory.

const REPORT = {
  counts: {
    "item:post": { read: 4, imported: 2, existing: 0, skipped: 2, rework: 1 },
    media: { read: 2, imported: 2, existing: 0, skipped: 0, rework: 0 },
  },
  collections: [{ from: "post", handle: "posts", action: "would create" }],
  lines: [
    {
      outcome: "rework",
      kind: "item:post",
      source_id: "10",
      title: "Hello, garden",
      reason: "the block acme/slider has no equivalent",
    },
    {
      outcome: "skipped",
      kind: "item:post",
      source_id: "40",
      title: "Old draft",
      reason: "its status is trash",
    },
  ],
  dropped_lines: 3,
  flagged: { "block:acme/slider": 1 },
  authors: ["editor"],
  phase: "done",
};

type Written = { route: string; body: unknown };

async function fakeImport(page: Page, past = false) {
  const writes: Written[] = [];
  let polls = 0;
  const run = (status: string, dry: boolean) => ({
    id: "r1",
    status,
    dry_run: dry,
    error: "",
    report: status === "running" ? { ...REPORT, counts: {}, lines: [], phase: "items" } : REPORT,
  });
  const handle = (route: Route) => {
    const request = route.request();
    const path = new URL(request.url()).pathname.replace("/api/v1/admin/import", "");
    const method = request.method();
    if (method === "GET" && path === "/runs") {
      return route.fulfill({
        json: { runs: past ? [run("done", false)] : [], limits: { max_file: 536870912 } },
      });
    }
    if (method === "GET") return route.fulfill({ json: run(++polls < 2 ? "running" : "done", true) });
    if (path === "/files") {
      writes.push({ route: "POST /files", body: request.postData() });
      return route.fulfill({ json: { file: "f".repeat(32), size: 12 } });
    }
    writes.push({ route: "POST /runs", body: request.postDataJSON() });
    return route.fulfill({
      json: run("running", Boolean((request.postDataJSON() as { dry_run: boolean }).dry_run)),
    });
  };
  await page.route("**/api/v1/admin/import/**", handle);
  return writes;
}

async function open(page: Page, past = false) {
  await fakeApi(page, { signedIn: true });
  const writes = await fakeImport(page, past);
  await page.goto("/admin/#/import");
  await expect(page.getByRole("heading", { name: "Import from WordPress" })).toBeVisible();
  return writes;
}

for (const theme of ["light", "dark"] as const) {
  test(`the import screen has no serious or critical axe violation (${theme})`, async ({ page }) => {
    await open(page, true);
    await expect(page.getByText("the block acme/slider has no equivalent")).toBeVisible();
    if (theme === "dark") await page.evaluate(() => document.documentElement.classList.add("dark"));
    await noSeriousViolation(page);
  });
}

test("the import screen does not scroll sideways at 390 px", async ({ page }) => {
  await page.setViewportSize({ width: 390, height: 800 });
  await open(page, true);
  await expect(page.getByText("its status is trash")).toBeVisible();
  expect(
    await page.evaluate(() => document.documentElement.scrollWidth - window.innerWidth),
  ).toBeLessThanOrEqual(0);
});

test("a file is tried with a dry run, then imported, and the report says what is left", async ({ page }) => {
  const writes = await open(page);
  await page.getByLabel("Export file", { exact: true }).setInputFiles({
    name: "export.xml",
    mimeType: "application/xml",
    buffer: Buffer.from("<rss></rss>"),
  });
  await page.getByLabel("Files").selectOption("all");
  await page.getByRole("button", { name: "Try it: dry run" }).press("Enter");
  await expect(page.getByText("Dry run done: nothing was written.")).toBeVisible();
  await expect(page.getByRole("cell", { name: "4" }).first()).toBeVisible();
  await expect(page.getByText("the block acme/slider has no equivalent")).toBeVisible();
  await expect(page.getByText("3 more lines are not shown.")).toBeVisible();
  await expect(page.getByText("posts: would create")).toBeVisible();
  await page.getByRole("button", { name: "Import as drafts" }).press("Enter");
  await expect
    .poll(() => writes.map((w) => w.route))
    .toEqual(["POST /files", "POST /runs", "POST /files", "POST /runs"]);
  expect(writes[1].body).toMatchObject({
    kind: "wxr",
    file: "f".repeat(32),
    dry_run: true,
    create_collections: true,
    skip_redirects: false,
    media: "all",
  });
  expect(writes[3].body).toMatchObject({ dry_run: false });
});

test("a site's address is imported through its REST API", async ({ page }) => {
  const writes = await open(page);
  await page.getByRole("radio", { name: "The site's REST API" }).check();
  await page.getByLabel("Site address").fill("https://old.example.org");
  await page.getByLabel("Redirect the old addresses to the new ones").uncheck();
  await page.getByRole("button", { name: "Try it: dry run" }).click();
  await expect(page.getByText("Dry run done: nothing was written.")).toBeVisible();
  expect(writes).toEqual([
    {
      route: "POST /runs",
      body: {
        kind: "rest",
        url: "https://old.example.org",
        dry_run: true,
        create_collections: true,
        skip_redirects: true,
        media: "referenced",
      },
    },
  ]);
});
