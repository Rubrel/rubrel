import { expect, test, type Page } from "@playwright/test";
import { fakeAccess, LINK } from "./admin-access-api";
import { fakeApi } from "./admin-api";
import { noSeriousViolation } from "./axe";

// Spec: F-USR-02, ADR-0097: signing in with the provider of the site, and linking one's account to it. The
// provider is a page of the test; core/auth/sso tests what it answers.

const PROVIDER = "https://id.example.test/authorize";

const provider = (page: Page) =>
  page.route(`${PROVIDER}*`, (route) =>
    route.fulfill({ contentType: "text/html", body: "<title>Acme</title><h1>Acme</h1>" }),
  );

const signedOut = async (page: Page, sso = "Acme") => {
  const site = await fakeApi(page, { signedIn: false });
  const access = await fakeAccess(page);
  access.sso = sso;
  await provider(page);
  return site;
};

const start = async (page: Page) => {
  await page.route("**/api/v1/auth/sso/start", (route) =>
    route.fulfill({ json: { url: `${PROVIDER}?state=in.s`, handle: "h" } }),
  );
  await page.goto("about:blank"); // so that the page loads again
  await page.goto("/admin/#/profile");
  await page.getByRole("button", { name: "Sign in with Acme" }).press("Enter");
  await expect(page.getByRole("heading", { name: "Acme" })).toBeVisible();
};

test("a site without a provider does not offer one", async ({ page }) => {
  await signedOut(page, "");
  const asked = page.waitForResponse("**/auth/methods");
  await page.goto("/admin/");
  await asked;
  await expect(page.getByRole("button", { name: "I have a sign-in or recovery code" })).toBeVisible();
  await expect(page.getByRole("button", { name: /^Sign in with (?!a )/ })).toHaveCount(0);
});

test("the provider signs in, back where one was, and its code leaves the address", async ({ page }) => {
  const site = await signedOut(page);
  const sent: unknown[] = [];
  await page.route("**/api/v1/auth/sso", (route) => {
    sent.push(route.request().postDataJSON());
    site.signedIn = true;
    return route.fulfill({ status: 204 });
  });
  await start(page);
  await page.goto("/admin/?code=c&state=in.s");
  await expect(page.getByRole("heading", { name: "Your profile" })).toBeVisible();
  expect(new URL(page.url()).search).toBe("");
  expect(sent).toEqual([{ state: "in.s", code: "c", handle: "h" }]);
  expect(await page.evaluate(() => sessionStorage.length)).toBe(0);
});

test("an account with a second factor gives its code after the provider", async ({ page }) => {
  const site = await signedOut(page);
  await page.route("**/api/v1/auth/sso", (route) => route.fulfill({ json: { challenge: "a-challenge" } }));
  let sent: unknown;
  await page.route("**/api/v1/auth/second-factor", (route) => {
    sent = route.request().postDataJSON();
    site.signedIn = true;
    return route.fulfill({ status: 204 });
  });
  await start(page);
  await page.goto("/admin/?code=c&state=in.s");
  await page.getByLabel("Authenticator or recovery code").fill("123456");
  await page.keyboard.press("Enter");
  await expect(page.getByRole("heading", { name: "Your profile" })).toBeVisible();
  expect(sent).toEqual({ challenge: "a-challenge", code: "123456" });
});

test("a refusal, a cancellation and an answer nobody asked for say so", async ({ page }) => {
  await page.setViewportSize({ width: 320, height: 800 });
  await signedOut(page);
  const alert = page.getByRole("alert");
  let calls = 0;
  await page.route("**/api/v1/auth/sso", (route) => {
    calls++;
    return route.fulfill({ status: 403, json: { detail: "No account of this site is linked to yours." } });
  });
  await page.goto("/admin/?code=stolen&state=in.other");
  await expect(alert).toContainText("This answer of the sign-in service is not for this tab");
  expect(calls).toBe(0);
  await start(page);
  await page.goto("/admin/?error=access_denied&error_description=Click+here&state=in.s");
  await expect(alert).toHaveText("The sign-in service did not let you in, or you cancelled.");
  expect(calls).toBe(0);
  await start(page);
  await page.goto("/admin/?code=c&state=in.s");
  await expect(alert).toContainText("No account of this site is linked to yours.");
  await noSeriousViolation(page);
  expect(
    await page.evaluate(() => document.documentElement.scrollWidth - window.innerWidth),
  ).toBeLessThanOrEqual(0);
  await expect(page.getByRole("button", { name: "Sign in with Acme" })).toBeEnabled();
});

test("one's own account is linked after a confirmation, then unlinked", async ({ page }) => {
  await fakeApi(page);
  const access = await fakeAccess(page);
  await provider(page);
  access.sso = "Acme";
  access.stale = true;
  await page.goto("/admin/#/profile");
  const section = page.getByRole("region", { name: "Single sign-on" });
  await section.getByRole("button", { name: "Link with Acme" }).click();
  await page
    .getByRole("dialog", { name: "Confirm it is you" })
    .getByLabel("API token, code or password")
    .fill("rbl_pat_fake");
  await page.keyboard.press("Enter");
  await expect(page.getByRole("heading", { name: "Acme" })).toBeVisible();
  await page.goto("/admin/?code=c&state=link.s");
  await expect(section.getByText("id.example.test, never used")).toBeVisible();
  await expect(section.getByRole("button", { name: "Link with Acme" })).toHaveCount(0);
  await section.getByRole("button", { name: "Unlink ada@acme.test" }).click();
  await page.getByRole("alertdialog").getByRole("button", { name: "Continue" }).click();
  await expect(section.getByRole("button", { name: "Link with Acme" })).toBeVisible();
  expect(access.writes).toEqual([
    { route: "POST sso/start", body: {} },
    { route: "POST sso", body: { state: "link.s", code: "c", handle: "h" } },
    { route: "DELETE users/me/identities/i1", body: null },
  ]);
});

test("the link of another account is only removed", async ({ page }) => {
  await fakeApi(page);
  const access = await fakeAccess(page);
  access.sso = "Acme";
  access.identities = [LINK];
  await page.goto("/admin/#/users/u2");
  const section = page.getByRole("region", { name: "Single sign-on" });
  await expect(section.getByRole("button", { name: "Unlink ada@acme.test" })).toBeVisible();
  access.identities = [];
  await page.reload();
  await expect(page.getByRole("region", { name: "Sessions" })).toBeVisible();
  await expect(section).toHaveCount(0);
});
