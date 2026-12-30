import { expect, test, type Page } from "@playwright/test";
import { fakeAccess } from "./admin-access-api";
import { fakeApi, SESSION } from "./admin-api";
import { noSeriousViolation } from "./axe";

// Spec: F-USR-02, ADR-0096: the second factor of a sign-in, how one is added, and who needs it.

const profile = async (page: Page) => {
  await fakeApi(page);
  const access = await fakeAccess(page);
  await page.goto("/admin/#/profile");
  await expect(page.getByRole("heading", { name: "Authenticator app" })).toBeVisible();
  return access;
};

test("an authenticator app is added with its first code, and its recovery codes are shown once", async ({
  page,
}) => {
  const access = await profile(page);
  await page.getByRole("button", { name: "Add an authenticator app" }).press("Enter");
  await expect(page.getByRole("img", { name: /^QR code/ })).toBeVisible();
  await expect(page.getByText("JBSW Y3DP EHPK 3PXP JBSW Y3DP EHPK 3PXP")).toBeVisible();

  const code = page.getByLabel("Six-digit code");
  await expect(code).toBeFocused();
  await code.fill("000000");
  await page.keyboard.press("Enter");
  await expect(page.getByText("This code was not accepted.")).toBeVisible();
  await code.fill("123456");
  await page.keyboard.press("Enter");

  const codes = page.getByRole("dialog", { name: "Recovery codes" });
  await expect(codes).toContainText("rbi_second");
  await codes.getByRole("button", { name: "Done" }).click();
  await expect(page.getByText("rbi_second")).toHaveCount(0);
  await expect(page.getByText("JBSW Y3DP")).toHaveCount(0);
  await expect(page.getByText("Recovery codes left: 10")).toBeVisible();
  await expect(page.getByRole("button", { name: "Replace the app" })).toBeVisible();
  expect(access.writes.map((w) => w.route)).toEqual([
    "POST second-factor/confirm",
    "POST second-factor/confirm",
  ]);
});

// Apart from the tests above and below: Firefox crashes when axe runs here (browser-gaps.ts).
for (const due of [false, true]) {
  test(`adding an app has no serious or critical axe violation (${due ? "due" : "profile"})`, async ({
    page,
  }) => {
    await fakeApi(page);
    await fakeAccess(page);
    await page.route("**/api/v1/session", (route) =>
      route.fulfill({ json: { ...SESSION, second_factor_due: due } }),
    );
    await page.goto("/admin/#/profile");
    await page.getByRole("button", { name: "Add an authenticator app" }).click();
    await expect(page.getByRole("img", { name: /^QR code/ })).toBeVisible();
    await noSeriousViolation(page);
  });
}

test("the app is removed after a confirmation with a code", async ({ page }) => {
  await fakeApi(page);
  const access = await fakeAccess(page);
  access.factor = { since: "2026-12-14T09:00:00Z", recovery_codes: 3, required: false };
  await page.goto("/admin/#/profile");
  await expect(page.getByText("Recovery codes left: 3")).toBeVisible();
  access.stale = true;
  await page.getByRole("button", { name: "Remove the app" }).click();
  await page.getByRole("alertdialog").getByRole("button", { name: "Continue" }).click();
  await page
    .getByRole("dialog", { name: "Confirm it is you" })
    .getByLabel("API token or authenticator code")
    .fill("123 456");
  await page.keyboard.press("Enter");
  await expect(page.getByText("No authenticator app.")).toBeVisible();
  expect(access.writes).toEqual([
    { route: "POST reauth/code", body: { code: "123 456" } },
    { route: "DELETE users/me/second-factor", body: null },
  ]);
});

test("a token then a code sign in; a wrong code and starting again are possible", async ({ page }) => {
  const site = await fakeApi(page, { signedIn: false });
  await fakeAccess(page);
  await page.route("**/api/v1/session", (route) =>
    route.request().method() === "POST"
      ? route.fulfill({ json: { challenge: "a-challenge" } })
      : route.fallback(),
  );
  const sent: unknown[] = [];
  await page.route("**/api/v1/auth/second-factor", (route) => {
    const body = route.request().postDataJSON() as { code: string };
    sent.push(body);
    if (body.code !== "123456")
      return route.fulfill({ status: 403, json: { detail: "This code was not accepted." } });
    site.signedIn = true;
    return route.fulfill({ status: 204 });
  });
  await page.goto("/admin/");
  const token = page.getByLabel("API token");
  await token.fill("good-token");
  await page.keyboard.press("Enter");

  const code = page.getByLabel("Authenticator or recovery code");
  await expect(code).toBeFocused();
  await expect(token).toHaveCount(0);
  await noSeriousViolation(page);
  await page.getByRole("button", { name: "Start again" }).click();
  await token.fill("good-token");
  await page.keyboard.press("Enter");

  await code.fill("000000");
  await page.keyboard.press("Enter");
  await expect(page.getByRole("alert")).toContainText("This code was not accepted.");
  await code.fill("123456");
  await page.keyboard.press("Enter");
  await expect(page.getByRole("heading", { name: "Home" })).toBeVisible();
  expect(sent).toEqual([
    { challenge: "a-challenge", code: "000000" },
    { challenge: "a-challenge", code: "123456" },
  ]);
});

test("an account that needs a second factor adds one before anything else", async ({ page }) => {
  await page.setViewportSize({ width: 320, height: 800 });
  await fakeApi(page);
  const access = await fakeAccess(page);
  await page.route("**/api/v1/session", (route) =>
    route.fulfill({ json: { ...SESSION, second_factor_due: access.factor.since === null } }),
  );
  await page.goto("/admin/#/users");
  await expect(page.getByRole("heading", { name: "Protect your account" })).toBeVisible();
  await expect(page.getByRole("navigation")).toHaveCount(0);
  await page.getByRole("button", { name: "Add an authenticator app" }).click();
  await expect(page.getByRole("img", { name: /^QR code/ })).toBeVisible();
  expect(
    await page.evaluate(() => document.documentElement.scrollWidth - window.innerWidth),
  ).toBeLessThanOrEqual(0);
  await page.getByLabel("Six-digit code").fill("123456");
  await page.keyboard.press("Enter");
  // The admin opens once the recovery codes were seen.
  await page.getByRole("dialog", { name: "Recovery codes" }).getByRole("button", { name: "Done" }).click();
  await expect(page.getByRole("heading", { name: "Users" })).toBeVisible();
});

test("a role is made to need a second factor", async ({ page }) => {
  await fakeApi(page);
  const access = await fakeAccess(page);
  await page.goto("/admin/#/roles/editor");
  const choice = page.getByLabel("Second factor");
  await expect(choice.locator("option:checked")).toHaveText("Follow the default: optional");
  await choice.selectOption("Required");
  await page.getByRole("button", { name: "Save the requirement" }).click();
  await expect(page.getByRole("status").getByText("Saved.")).toBeVisible();
  expect(access.writes).toEqual([{ route: "PUT roles/editor/second-factor", body: { required: true } }]);
  await page.goto("/admin/#/roles/ai_agent");
  await expect(page.getByRole("heading", { name: "AI agent" })).toBeVisible();
  await expect(choice).toHaveCount(0);
});
