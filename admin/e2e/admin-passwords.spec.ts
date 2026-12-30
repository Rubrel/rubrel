import { expect, test, type Page } from "@playwright/test";
import { fakeAccess } from "./admin-access-api";
import { fakeApi, SESSION } from "./admin-api";
import { noSeriousViolation } from "./axe";

// Spec: F-USR-02, ADR-0097: signing in with a password where the site has them, choosing one, and the switch.

const FAKE = "a fake password for tests";

const signedOut = async (page: Page, passwords: boolean) => {
  const site = await fakeApi(page, { signedIn: false });
  const access = await fakeAccess(page);
  access.passwords = passwords;
  const asked = page.waitForResponse("**/auth/methods");
  await page.goto("/admin/");
  await asked;
  await expect(page.getByRole("button", { name: "I have a sign-in or recovery code" })).toBeVisible();
  return site;
};

test("a site without passwords does not offer them", async ({ page }) => {
  await signedOut(page, false);
  await expect(page.getByRole("button", { name: "Sign in with a password" })).toHaveCount(0);
});

test("an email and a password sign in; a refusal says nothing about the account", async ({ page }) => {
  const site = await signedOut(page, true);
  const sent: unknown[] = [];
  await page.route("**/api/v1/auth/password", (route) => {
    const body = route.request().postDataJSON() as { password: string };
    sent.push(body);
    if (body.password !== FAKE)
      return route.fulfill({
        status: 403,
        json: { detail: "This email and password were not accepted." },
      });
    site.signedIn = true;
    return route.fulfill({ status: 204 });
  });
  await page.getByRole("button", { name: "Sign in with a password" }).press("Enter");
  const email = page.getByLabel("Email");
  await expect(email).toBeFocused();
  await noSeriousViolation(page);
  await email.fill("ada@example.com");
  const password = page.getByLabel("Password", { exact: true });
  await password.fill("wrong");
  await page.keyboard.press("Enter");
  await expect(page.getByRole("alert")).toContainText("This email and password were not accepted.");
  await password.fill(FAKE);
  await page.keyboard.press("Enter");
  await expect(page.getByRole("heading", { name: "Home" })).toBeVisible();
  expect(sent).toEqual([
    { email: "ada@example.com", password: "wrong" },
    { email: "ada@example.com", password: FAKE },
  ]);
});

test("a code chooses a new password, and the second factor is still asked for", async ({ page }) => {
  await page.setViewportSize({ width: 320, height: 800 });
  await signedOut(page, true);
  let sent: unknown;
  await page.route("**/api/v1/auth/password/reset", (route) => {
    sent = route.request().postDataJSON();
    return route.fulfill({ json: { challenge: "a-challenge" } });
  });
  await page.getByRole("button", { name: "Sign in with a password" }).click();
  await page.getByRole("button", { name: "Choose a password with a code" }).click();
  const code = page.getByLabel("Sign-in or recovery code");
  await expect(code).toBeFocused();
  await noSeriousViolation(page);
  expect(
    await page.evaluate(() => document.documentElement.scrollWidth - window.innerWidth),
  ).toBeLessThanOrEqual(0);
  await code.fill(" rbi_fake ");
  await page.getByLabel("New password").fill(FAKE);
  await page.keyboard.press("Enter");
  await expect(page.getByLabel("Authenticator or recovery code")).toBeFocused();
  expect(sent).toEqual({ code: "rbi_fake", password: FAKE });
});

test("one's own password is chosen after a confirmation, then removed", async ({ page }) => {
  await fakeApi(page);
  const access = await fakeAccess(page);
  access.passwords = true;
  access.stale = true;
  await page.goto("/admin/#/profile");
  const section = page.getByRole("region", { name: "Password" });
  await expect(section.getByText("No password.")).toBeVisible();
  await section.getByLabel("New password").fill(FAKE);
  await section.getByRole("button", { name: "Set the password" }).click();
  await page
    .getByRole("dialog", { name: "Confirm it is you" })
    .getByLabel("API token, code or password")
    .fill("an older fake password");
  await page.keyboard.press("Enter");
  await expect(section.getByRole("status")).toHaveText("Password set.");
  await expect(section.getByLabel("New password")).toHaveValue("");
  await section.getByRole("button", { name: "Remove the password" }).click();
  await page.getByRole("alertdialog").getByRole("button", { name: "Continue" }).click();
  await expect(section.getByText("No password.")).toBeVisible();
  expect(access.writes).toEqual([
    { route: "POST reauth/password", body: { password: "an older fake password" } },
    { route: "PUT password", body: { password: FAKE } },
    { route: "DELETE users/me/password", body: null },
  ]);
});

// Apart from the test above: Firefox crashes when axe runs here (browser-gaps.ts).
test("the profile with a password has no serious or critical axe violation", async ({ page }) => {
  await fakeApi(page);
  const access = await fakeAccess(page);
  access.passwords = true;
  access.password = "2026-12-14T09:00:00Z";
  await page.goto("/admin/#/profile");
  await expect(page.getByRole("button", { name: "Remove the password" })).toBeVisible();
  await noSeriousViolation(page);
});

test("who manages the settings turns passwords on under the roles", async ({ page }) => {
  await fakeApi(page);
  const access = await fakeAccess(page);
  await page.goto("/admin/#/roles");
  const choice = page.getByRole("checkbox", { name: "Let people sign in with a password" });
  await expect(choice).not.toBeChecked();
  await choice.click();
  await expect(choice).toBeChecked();
  await noSeriousViolation(page);
  expect(access.writes).toEqual([{ route: "PUT sign-in", body: { passwords: true } }]);
});

test("someone who does not manage the settings has no such choice", async ({ page }) => {
  await fakeApi(page);
  await fakeAccess(page);
  await page.route("**/api/v1/session", (route) =>
    route.fulfill({
      json: { ...SESSION, permissions: { ...SESSION.permissions, manage_settings: false } },
    }),
  );
  await page.goto("/admin/#/roles");
  await expect(page.getByRole("heading", { name: "Roles", exact: true })).toBeVisible();
  await expect(page.getByRole("status").first()).toBeAttached();
  await expect(page.getByRole("checkbox", { name: /password/ })).toHaveCount(0);
});
