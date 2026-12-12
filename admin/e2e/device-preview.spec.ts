import AxeBuilder from "@axe-core/playwright";
import { expect, test, type Page } from "@playwright/test";

// Spec: ADR-0041, docs/specs/Rendering.md milestone 11 (F-EDIT-06): the device preview. The demo has
// no server: `?preview=` names the address that mints links, played here.
async function open(page: Page, query: string) {
  await page.goto(`/?demo=empty${query}`);
  await page.getByRole("button", { name: "Device preview", exact: true }).click();
  return page.getByRole("region", { name: "Device preview" });
}

async function serve(page: Page, fail = false) {
  let minted = 0;
  // By path: the editor's own address carries "/demo-mint" in its query.
  await page.route(
    (url) => url.pathname === "/demo-mint",
    (route) => {
      minted++;
      return fail && minted === 1
        ? route.fulfill({ status: 409, body: "stale" })
        : route.fulfill({ json: { url: `/demo-page/${minted}`, expires_at: "2030-01-01T00:00:00Z" } });
    },
  );
  // The page answers its own width, as its media queries see it.
  await page.route("**/demo-page/*", (route) =>
    route.fulfill({
      contentType: "text/html",
      body: `<!doctype html><title>page</title><main></main><script>
        const show = () => (document.querySelector("main").textContent = innerWidth);
        addEventListener("resize", show);
        show();
      </script>`,
    }),
  );
}

test("without a site the panel says there is nothing to preview", async ({ page }) => {
  const panel = await open(page, "");
  await expect(panel.getByText("A saved entry on a site with a theme can be previewed here.")).toBeVisible();
  await expect(panel.locator("iframe")).toHaveCount(0);
});

test("the page is framed sandboxed, at each device's real width", async ({ page }) => {
  await serve(page);
  const panel = await open(page, "&preview=/demo-mint");
  const iframe = panel.locator("iframe");
  await expect(iframe).toHaveAttribute("sandbox", "allow-scripts");
  await expect(iframe).toHaveAttribute("referrerpolicy", "no-referrer");
  const inside = panel.frameLocator("iframe").locator("main");
  await expect(inside).toHaveText("390");
  await panel.getByRole("button", { name: "Tablet, 820 px" }).click();
  await expect(inside).toHaveText("820");
  await panel.getByRole("button", { name: "Desktop, 1280 px" }).click();
  await expect(inside).toHaveText("1280");
  // Scaled to the panel: it never overflows it.
  const [frameBox, panelBox] = await Promise.all([iframe.boundingBox(), panel.boundingBox()]);
  expect(frameBox?.width).toBeLessThanOrEqual(panelBox?.width ?? 0);
  const { violations } = await new AxeBuilder({ page }).exclude("iframe").analyze();
  expect(violations.filter((v) => v.impact === "serious" || v.impact === "critical")).toEqual([]);
});

test("the preview follows edits with a new link", async ({ page }) => {
  await serve(page);
  const panel = await open(page, "&preview=/demo-mint");
  await expect(panel.locator("iframe")).toHaveAttribute("src", "/demo-page/1");
  // The settings sidebar closed, the preview sits beside the page rather than over it.
  await page.getByRole("button", { name: "Close settings" }).click();
  await page.getByRole("textbox", { name: "Content" }).click();
  await page.keyboard.type("Hello");
  await expect(panel.locator("iframe")).toHaveAttribute("src", "/demo-page/2");
});

test("a failed link can be asked for again", async ({ page }) => {
  await serve(page, true);
  const panel = await open(page, "&preview=/demo-mint");
  await expect(panel.getByRole("alert")).toContainText("could not be loaded");
  await panel.getByRole("button", { name: "Try again" }).click();
  await expect(panel.locator("iframe")).toHaveAttribute("src", "/demo-page/2");
});

// Rendering.md section 7: the preview refreshes within a second of the last keystroke. Measured in the
// page, from the keystroke to the load of the new frame.
test("the preview refreshes within a second of the last keystroke", async ({ page }) => {
  await serve(page);
  const panel = await open(page, "&preview=/demo-mint");
  await expect(panel.locator("iframe")).toHaveAttribute("src", "/demo-page/1");
  await page.getByRole("button", { name: "Close settings" }).click();
  await page.getByRole("textbox", { name: "Content" }).click();
  await page.evaluate(() => {
    let typed = 0;
    document.addEventListener("keydown", (event) => (typed = event.timeStamp), true);
    document.addEventListener(
      "load",
      (event) => {
        if ((event.target as Element).matches("iframe[src='/demo-page/2']"))
          (window as unknown as { refresh: number }).refresh = performance.now() - typed;
      },
      true,
    );
  });
  await page.keyboard.type("Hello");
  const refresh = () => page.evaluate(() => (window as unknown as { refresh?: number }).refresh ?? null);
  await expect.poll(refresh).not.toBeNull();
  expect(await refresh()).toBeLessThan(1000);
});
