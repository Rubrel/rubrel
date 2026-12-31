import { readFileSync } from "node:fs";
import { expect, test, type Page } from "@playwright/test";
import { noSeriousViolation } from "./axe";

// Spec: F-EDIT-01, ADR-0102: a video of another site, as the public page shows it. The page has the markup of
// the golden "embeds", the script Go adds, the demo theme's rules and the policy of a page with one player.

const PLAYER = "https://player.example";
const read = (path: string) => readFileSync(new URL(`../../${path}`, import.meta.url), "utf8");

async function openPage(page: Page, player = `${PLAYER}/1?autoplay=1`) {
  const asked: string[] = [];
  await page.route("https://*.example/**", (route) => {
    asked.push(route.request().url());
    return route.fulfill({
      contentType: "text/html",
      body: "<!doctype html><html lang=en><title>Player</title><p>Playing</p>",
    });
  });
  await page.route("**/embed-page", (route) =>
    route.fulfill({
      contentType: "text/html",
      headers: {
        "Content-Security-Policy": `default-src 'none'; style-src 'nonce-n'; script-src 'nonce-n'; img-src 'self'; frame-src ${PLAYER}`,
      },
      body: `<!doctype html><html lang="en"><head><title>A page</title><style nonce="n">${read("themes/demo/blocks.css")}</style></head>
<body><main><h1>A page</h1><figure class="rubrel-block rubrel-block-embed" data-block="embed" data-ratio="wide">
<div class="rubrel-embed-player" data-rubrel-player="${player}" hidden><button type="button"><span>Our tour</span></button></div>
<figcaption><a href="https://video.example/1" rel="noopener noreferrer">Our tour (Example)</a></figcaption></figure></main>
<script nonce="n">${read("core/render/player.js")}</script></body></html>`,
    }),
  );
  await page.goto("/embed-page");
  return asked;
}

test("nothing is asked of the provider before a click, then its player is framed and held", async ({
  page,
}) => {
  const asked = await openPage(page);
  const play = page.getByRole("button", { name: "Our tour" });
  await expect(play).toBeVisible();
  await expect(page.getByRole("link", { name: "Our tour (Example)" })).toBeVisible();
  await noSeriousViolation(page);
  await page.waitForLoadState("networkidle");
  expect(asked).toEqual([]);

  const before = await page.locator(".rubrel-embed-player").boundingBox();
  await play.focus();
  await page.keyboard.press("Enter");
  const frame = page.locator("iframe");
  await expect(page.frameLocator("iframe").getByText("Playing")).toBeVisible();
  expect(asked).toEqual([`${PLAYER}/1?autoplay=1`]);
  await expect(frame).toHaveAccessibleName("Our tour");
  await expect(frame).toHaveAttribute("sandbox", "allow-scripts allow-same-origin allow-presentation");
  await expect(frame).toHaveAttribute("referrerpolicy", "strict-origin-when-cross-origin");
  await expect(frame).toBeFocused();
  // The page does not move, and the way to the provider's page stays.
  expect(await page.locator(".rubrel-embed-player").boundingBox()).toEqual(before);
  await expect(page.getByRole("link", { name: "Our tour (Example)" })).toBeVisible();
});

test("the policy refuses a player that is not of the page's providers", async ({ page }) => {
  const asked = await openPage(page, "https://evil.example/1");
  await page.getByRole("button", { name: "Our tour" }).click();
  await expect(page.locator("iframe")).toBeVisible();
  await page.waitForLoadState("networkidle");
  expect(asked).toEqual([]);
});

test.describe("without scripts", () => {
  test.use({ javaScriptEnabled: false });
  test("the link is all there is", async ({ page }) => {
    await openPage(page);
    await expect(page.getByRole("link", { name: "Our tour (Example)" })).toBeVisible();
    await expect(page.getByRole("button", { includeHidden: true })).toBeHidden();
  });
});
