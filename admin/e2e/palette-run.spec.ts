import { expect, test, type Page } from "@playwright/test";
import { entryOf, fakeApi } from "./admin-api";
import { noSeriousViolation } from "./axe";

// Spec: F-RECH-01, F-IA-06, ADR 0056: the palette runs the capabilities the server lists for this person,
// on the entry that is open. The Go tests cover the permissions (core/api/palette_test.go).

const dialog = (page: Page) => page.getByRole("dialog", { name: "Command palette" });

const listed = (id: string, title: string, required: string[], destructive = false) => ({
  id: `articles.${id}`,
  title,
  required,
  read_only: false,
  destructive,
});

// The entry's commands come from the server after the palette opens: Enter waits for the one it is for.
async function runTyped(page: Page, word: string) {
  await page.getByRole("combobox").fill(word);
  await expect(page.getByRole("option", { selected: true })).toContainText(new RegExp(word, "i"));
  await page.keyboard.press("Enter");
}

async function open(page: Page, answers: Record<string, { status: number; json: unknown }> = {}) {
  await fakeApi(page, { entries: [entryOf("Harbour notes")] });
  const runs: unknown[] = [];
  await page.route("**/api/v1/palette/**", (route) => {
    const request = route.request();
    if (request.method() === "GET") {
      return route.fulfill({
        json: {
          capabilities: [
            listed("submit", "Send to review", ["id"]),
            listed("publish", "Publish", ["id", "revision"]),
            listed("duplicate", "Duplicate", ["id"]),
            listed("trash", "Move to trash", ["id"], true),
            listed("schedule", "Schedule", ["id", "revision", "publish_at"]),
            { ...listed("listRevisions", "List revisions", ["id"]), read_only: true },
          ],
        },
      });
    }
    const body = request.postDataJSON() as { capability: string };
    runs.push(body);
    const answer = answers[body.capability] ?? {
      status: 200,
      json: { capability: body.capability, result: { id: "e1" } },
    };
    return route.fulfill(answer);
  });
  await page.goto("/admin/#/collections/articles/e1");
  await expect(page.getByRole("button", { name: "Editor options" })).toBeVisible();
  await page.keyboard.press("ControlOrMeta+k");
  return runs;
}

test("F-RECH-01: the entry's commands are the ones the server lists, and running one says so", async ({
  page,
}) => {
  const runs = await open(page);
  // Only what needs no more than the entry, and no read: no schedule (it needs a date), no revision list.
  await expect(
    page.getByRole("option", { name: /^(Send to review|Publish|Duplicate|Move to trash)/ }),
  ).toHaveText([
    "Send to reviewThis entry",
    "PublishThis entry",
    "DuplicateThis entry",
    "Move to trashThis entry",
  ]);
  await expect(page.getByRole("option", { name: /Schedule|List revisions/ })).toHaveCount(0);

  await runTyped(page, "publish");
  await expect(dialog(page).getByRole("status")).toHaveText("Done: Publish.");
  expect(runs).toEqual([
    { capability: "articles.publish", input: { id: "e1", revision: 1 }, confirm: false },
  ]);
  // The screen reads the entry again once the palette is closed.
  const loaded = page.waitForEvent("load");
  await page.keyboard.press("Escape");
  await loaded;
});

test("F-RECH-01: a refusal of the server is told, and nothing is reloaded", async ({ page }) => {
  await open(page, {
    "articles.submit": {
      status: 403,
      json: { title: "Forbidden", status: 403, code: "forbidden", detail: "You may not do this." },
    },
  });
  await runTyped(page, "review");
  await expect(dialog(page).getByRole("status")).toHaveText("You may not do this.");
  await page.keyboard.press("Escape");
  await expect(page.getByRole("dialog", { name: "Command palette" })).toBeHidden();
  await expect(page.getByRole("textbox", { name: "Title" })).toHaveValue("Harbour notes");
});

test("F-RECH-01: a destructive command asks first, with the safe choice focused", async ({ page }) => {
  const runs = await open(page);
  await runTyped(page, "trash");
  await expect(dialog(page).getByRole("status")).toHaveText("Move to trash: are you sure?");
  await expect(page.getByRole("button", { name: "Cancel" })).toBeFocused();
  expect(runs).toEqual([]);
  await noSeriousViolation(page);

  await page.getByRole("button", { name: "Cancel" }).click();
  await expect(page.getByRole("dialog", { name: "Command palette" })).toBeHidden();
  expect(runs).toEqual([]);

  await page.keyboard.press("ControlOrMeta+k");
  await expect(page.getByRole("option", { name: /Move to trash/ })).toBeVisible();
  await runTyped(page, "trash");
  await page.getByRole("button", { name: "Confirm" }).click();
  await expect(dialog(page).getByRole("status")).toHaveText("Done: Move to trash.");
  expect(runs).toEqual([{ capability: "articles.trash", input: { id: "e1" }, confirm: true }]);
});

test("F-RECH-01: the confirmation fits a phone's screen", async ({ page }) => {
  await page.setViewportSize({ width: 390, height: 640 });
  await open(page);
  await runTyped(page, "trash");
  await expect(page.getByRole("dialog", { name: "Command palette" })).toBeInViewport({ ratio: 1 });
  await noSeriousViolation(page);
});
