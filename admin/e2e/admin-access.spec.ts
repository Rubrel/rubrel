import { expect, test, type Page } from "@playwright/test";
import { fakeAccess } from "./admin-access-api";
import { fakeApi } from "./admin-api";
import { noSeriousViolation } from "./axe";

// Spec: F-USR-01, F-USR-02, F-USR-03, ADR-0052: accounts, roles, credentials and the log in the admin.

async function open(page: Page, hash: string, signedIn = true) {
  await fakeApi(page, { signedIn });
  const access = await fakeAccess(page);
  await page.goto(`/admin/${hash}`);
  return access;
}

const screens = [
  { name: "users", hash: "#/users", ready: "Add an account" },
  { name: "account", hash: "#/users/u2", ready: "Old phone" },
  { name: "profile", hash: "#/profile", ready: "Old phone" },
  { name: "roles", hash: "#/roles", ready: "Technical administrator" },
  { name: "role editor", hash: "#/roles/editor", ready: "Entries, by collection" },
  { name: "audit log", hash: "#/audit", ready: "accounts.disable" },
];

for (const screen of screens) {
  for (const theme of ["light", "dark"] as const) {
    test(`${screen.name} has no serious or critical axe violation (${theme})`, async ({ page }) => {
      await open(page, screen.hash);
      await expect(page.getByText(screen.ready).first()).toBeVisible();
      await page.waitForLoadState("networkidle");
      if (theme === "dark") await page.evaluate(() => document.documentElement.classList.add("dark"));
      await noSeriousViolation(page);
    });
  }

  test(`${screen.name} does not scroll sideways at 320 px`, async ({ page }) => {
    await page.setViewportSize({ width: 320, height: 800 });
    await open(page, screen.hash);
    await expect(page.getByText(screen.ready).first()).toBeVisible();
    await page.waitForLoadState("networkidle");
    expect(
      await page.evaluate(() => document.documentElement.scrollWidth - window.innerWidth),
    ).toBeLessThanOrEqual(0);
  });
}

test("a person is invited and the code is shown once", async ({ page }) => {
  const access = await open(page, "#/users");
  await page.getByLabel("Name", { exact: true }).fill("Linus");
  await page.getByLabel("Email").fill("linus@example.com");
  await page.getByRole("checkbox", { name: "Editor" }).check();
  await page.getByRole("button", { name: "Add account" }).press("Enter");

  const dialog = page.getByRole("dialog", { name: "Sign-in code" });
  await expect(dialog).toContainText("rbi_shownonce");
  await noSeriousViolation(page);
  await dialog.getByRole("button", { name: "Done" }).press("Enter");
  await expect(page.getByText("rbi_shownonce")).toHaveCount(0);
  expect(access.writes).toEqual([
    {
      route: "POST users",
      body: { name: "Linus", email: "linus@example.com", agent: false, roles: ["editor"] },
    },
  ]);
});

test("a sensitive action asks who you are, then carries on", async ({ page }) => {
  const access = await open(page, "#/users/u2");
  access.stale = true;
  await page.getByRole("button", { name: "Disable account" }).click();
  await page.getByRole("alertdialog").getByRole("button", { name: "Continue" }).click();

  const confirm = page.getByRole("dialog", { name: "Confirm it is you" });
  await noSeriousViolation(page);
  await confirm.getByLabel("API token").fill("good-token");
  await page.keyboard.press("Enter");

  await expect(page.getByRole("button", { name: "Enable account" })).toBeVisible();
  expect(access.writes.map((w) => w.route)).toEqual(["POST users/u2/disable"]);
});

test("a token is created with a scope, shown once, and revoked", async ({ page }) => {
  const access = await open(page, "#/profile");
  await page.getByRole("form", { name: "New token" }).getByLabel("Name").fill("CI");
  await page.getByRole("checkbox", { name: "Articles" }).check();
  await page.getByRole("checkbox", { name: "Read only" }).check();
  await page.getByLabel("Allowed networks").fill("192.0.2.0/24, 198.51.100.0/24");
  await page.getByRole("button", { name: "Create token" }).click();

  const dialog = page.getByRole("dialog", { name: "Your new token" });
  await expect(dialog).toContainText("rbl_pat_shownonce");
  await dialog.getByRole("button", { name: "Done" }).click();
  await expect(page.getByText("rbl_pat_shownonce")).toHaveCount(0);
  expect(access.writes[0]?.body).toMatchObject({
    kind: "pat",
    name: "CI",
    collections: ["articles"],
    actions: ["read"],
    networks: ["192.0.2.0/24", "198.51.100.0/24"],
  });

  await page.getByRole("button", { name: "Revoke Laptop" }).click();
  await page.getByRole("alertdialog").getByRole("button", { name: "Continue" }).click();
  await page.getByRole("button", { name: /^End the session/ }).click();
  await expect
    .poll(() => access.writes.slice(1).map((w) => w.route))
    .toEqual(["DELETE tokens/t1", "DELETE users/me/sessions/s2"]);
});

test("a role keeps what the grid does not show", async ({ page }) => {
  const access = await open(page, "#/roles/editor");
  await page.getByLabel("Articles: Edit").selectOption("own");
  await page.getByLabel("Media: Read").selectOption("all");
  await page.getByLabel("Articles: Summary").selectOption("hidden");
  await page.getByRole("button", { name: "Save role" }).click();
  await expect(page.getByRole("status").getByText("Saved.")).toBeVisible();
  expect(access.writes[0]?.body).toMatchObject({
    grants: [
      { permission: "terms:tags.read", scope: "all" },
      { permission: "entries:articles.update", scope: "own" },
      { permission: "assets.read", scope: "all" },
    ],
    field_rules: [{ collection: "articles", field: "summary", access: "hidden" }],
  });
});

test("the log is filtered and read further", async ({ page }) => {
  const access = await open(page, "#/audit");
  await page.getByRole("button", { name: "Older lines" }).click();
  await expect(page.getByRole("cell", { name: "session.signIn" })).toBeVisible();
  await page.getByLabel("Category").selectOption("accounts");
  await page.getByLabel("Who").fill("ada");
  await page.getByRole("checkbox", { name: "Refused only" }).check();
  await page.getByRole("button", { name: "Filter" }).click();
  await expect.poll(() => access.queries.at(-1)).toBe("?actor=ada&category=accounts&refused=true");
});

test("a sign-in code opens the admin and gives a token to keep", async ({ page }) => {
  await open(page, "", false);
  await page.getByRole("button", { name: "I have a sign-in or recovery code" }).click();
  await page.getByLabel("Sign-in or recovery code").fill("rbi_code");
  await page.keyboard.press("Enter");
  const dialog = page.getByRole("dialog", { name: "Your new token" });
  await expect(dialog).toContainText("good-token");
  await dialog.getByRole("button", { name: "Done" }).click();
  await expect(page.getByRole("heading", { name: "Home" })).toBeVisible();
});

// Chromium's virtual authenticator stands for a device with a screen lock.
async function authenticator(page: Page) {
  const cdp = await page.context().newCDPSession(page);
  await cdp.send("WebAuthn.enable");
  await cdp.send("WebAuthn.addVirtualAuthenticator", {
    options: {
      protocol: "ctap2",
      transport: "internal",
      hasResidentKey: true,
      hasUserVerification: true,
      isUserVerified: true,
    },
  });
}

test("a passkey is added, then confirms who you are and signs in", async ({ page }) => {
  await authenticator(page);
  const access = await open(page, "#/profile");
  await page.getByRole("form", { name: "New passkey" }).getByLabel("Name").fill("Phone");
  await page.getByRole("button", { name: "Add a passkey" }).click();
  const codes = page.getByRole("dialog", { name: "Recovery codes" });
  await expect(codes).toContainText("rbi_second");
  await noSeriousViolation(page);
  await codes.getByRole("button", { name: "Done" }).click();
  await expect(page.getByText("rbi_second")).toHaveCount(0);

  access.stale = true;
  await page.getByRole("button", { name: "Remove the passkey Laptop key" }).click();
  await page.getByRole("alertdialog").getByRole("button", { name: "Continue" }).click();
  await page.getByRole("button", { name: "Use a passkey" }).click();
  await expect
    .poll(() => access.writes.map((w) => w.route))
    .toEqual(["POST passkeys", "POST reauth/passkey", "DELETE users/me/passkeys/p1"]);
  expect(access.writes[0]?.body).toMatchObject({
    ceremony: "handle",
    name: "Phone",
    credential: { type: "public-key" },
  });

  await fakeApi(page, { signedIn: false });
  const after = await fakeAccess(page);
  await page.reload();
  await noSeriousViolation(page);
  await page.getByRole("button", { name: "Sign in with a passkey" }).click();
  await expect.poll(() => after.writes.map((w) => w.route)).toEqual(["POST passkey"]);
});

// ADR-0053: collections made before the default grants are named, and nothing is granted.
test("the roles screen names the collections no role gives access to", async ({ page }) => {
  await open(page, "#/roles");
  const notice = page.getByRole("status").filter({ hasText: "No role gives people access" });
  await expect(notice).toContainText("Articles");
  await noSeriousViolation(page);
});
