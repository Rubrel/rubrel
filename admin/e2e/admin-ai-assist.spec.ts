import { expect, test, type Page } from "@playwright/test";
import { ARTICLES, entryOf, fakeApi } from "./admin-api";
import { fakeAssist } from "./ai-api";
import { noSeriousViolation } from "./axe";
import { openEntryTab } from "./entry-tab";
import { photoOf } from "./media-api";

// Spec: F-IA-02, F-IA-04, F-IA-09, F-MED-04, ADR-0099: a person asks AI for a text, compares it with the
// one that is there, and decides.

const NEW = "How cats choose what they eat.";
const proposal = (page: Page) =>
  page.getByRole("group", { name: "Suggested summary for search engines" }).last();

async function openEntry(page: Page) {
  const first = entryOf("Hello");
  const api = await fakeApi(page, { collections: [ARTICLES], entries: [first] });
  const data = () => api.entries[0]?.data ?? {};
  const ai = await fakeAssist(page, "entry.summary", { summary: "" }, { summary: NEW }, () => {
    Object.assign(data(), { seo: { description: NEW }, _ai: { marks: [{ on: "seo.description" }] } });
  });
  await page.goto("/admin/#/collections/articles/e1");
  await expect(page.getByRole("textbox", { name: "Content" })).toBeVisible();
  await openEntryTab(page);
  return { data, ...ai };
}

test("a summary is asked for, approved, and marked until a person rewrote it", async ({ page }) => {
  const { data, calls } = await openEntry(page);
  await page.getByRole("button", { name: "Suggest a summary for search engines" }).press("Enter");
  await expect(page.getByText("Waiting for the model…")).toBeVisible();
  await expect(proposal(page).getByText("Empty", { exact: true })).toBeVisible();
  await expect(proposal(page).getByText(NEW)).toBeVisible();
  expect(data().seo).toBeUndefined(); // nothing changes before the approval
  await proposal(page).getByRole("button", { name: "Use this text" }).press("Enter");
  await openEntryTab(page);
  await expect(page.getByText("⁂ Written by AI: summary for search engines")).toBeVisible();
  expect(calls).toEqual(["POST /assist", "POST /suggestions/s1/approval"]);

  await page.getByRole("button", { name: "I rewrote it" }).press("Enter");
  await expect(page.getByText("⁂ Written by AI")).toHaveCount(0);
  await expect.poll(() => data()._ai).toEqual({ marks: [] });
});

for (const theme of ["light", "dark"] as const) {
  test(`a suggestion has no serious or critical axe violation (${theme})`, async ({ page }) => {
    await openEntry(page);
    await page.getByRole("button", { name: "Suggest a summary for search engines" }).click();
    await expect(proposal(page)).toBeVisible();
    if (theme === "dark") await page.evaluate(() => document.documentElement.classList.add("dark"));
    await noSeriousViolation(page);
  });
}

test("a translation shows each text it changes, without its tags, and is approved at once", async ({
  page,
}) => {
  const api = await fakeApi(page, { collections: [ARTICLES], entries: [entryOf("Hello")] });
  const texts = (...all: string[]) => ({ texts: all.map((text, i) => ({ id: String(i + 1), text })) });
  const { calls } = await fakeAssist(
    page,
    "entry.translation",
    texts("Hello", "The <1>first</1> day", "OK"),
    texts("Bonjour", "Le <1>premier</1> jour", "OK"),
    () => Object.assign(api.entries[0]?.data ?? {}, { title: "Bonjour" }),
  );
  await page.goto("/admin/#/collections/articles/e1");
  await openEntryTab(page);
  await page
    .getByRole("button", { name: "Translate the texts into the language of this entry" })
    .press("Enter");
  const group = page.getByRole("group", { name: "Suggested translation" }).last();
  await expect(group.getByText("Le premier jour")).toBeVisible();
  await expect(group.getByText("OK", { exact: true })).toHaveCount(0);
  await group.getByRole("button", { name: "Use these texts" }).press("Enter");
  await expect(page.getByRole("textbox", { name: "Title" })).toHaveValue("Bonjour");
  expect(calls).toEqual(["POST /assist", "POST /suggestions/s1/approval"]);
});

test("the terms to add are named, and nothing is offered in their place when none fits", async ({ page }) => {
  await fakeApi(page, { collections: [ARTICLES], entries: [entryOf("Hello")] });
  const { state, calls } = await fakeAssist(
    page,
    "entry.terms",
    { terms: [] },
    {
      terms: [
        { id: "t1", name: "News" },
        { id: "t2", name: "Sport" },
      ],
    },
    () => undefined,
  );
  await page.goto("/admin/#/collections/articles/e1");
  await openEntryTab(page);
  await page.getByRole("button", { name: "Suggest terms" }).press("Enter");
  const group = page.getByRole("group", { name: "Suggested terms to add" }).last();
  await expect(group.getByText("News, Sport")).toBeVisible();
  await expect(group.getByText("Now", { exact: true })).toHaveCount(0);
  await group.getByRole("button", { name: "Add these terms" }).press("Enter");
  await expect(group).toHaveCount(0);
  expect(calls).toEqual(["POST /assist", "POST /suggestions/s1/approval"]);

  state.suggestions = [
    { id: "s2", task: "entry.terms", provider: "Claude", before: {}, after: { terms: [] } },
  ];
  await page.reload();
  await openEntryTab(page);
  await expect(group.getByText("No change to suggest.")).toBeVisible();
  await expect(group.getByRole("button")).toHaveText(["Dismiss"]);
});

test("the alternative text of an image is dismissed, then approved, at 320 px", async ({ page }) => {
  await page.setViewportSize({ width: 320, height: 800 });
  const harbour = photoOf("a1", "harbour.png");
  await fakeApi(page, { assets: [harbour] });
  const ai = await fakeAssist(page, "image.alt", { alt: "" }, { alt: "Boats in a harbour" }, () => {
    harbour.alt = "Boats in a harbour";
  });
  await page.goto("/admin/#/media/a1");
  const ask = page.getByRole("button", { name: "Suggest alternative text" });
  await ask.press("Enter");
  await page.getByRole("button", { name: "Dismiss" }).press("Enter");
  await expect(page.getByRole("button", { name: "Dismiss" })).toHaveCount(0);
  await ask.press("Enter");
  await expect(page.getByText("Boats in a harbour")).toBeVisible();
  expect(
    await page.evaluate(() => document.documentElement.scrollWidth - window.innerWidth),
  ).toBeLessThanOrEqual(0);
  await page.getByRole("button", { name: "Use this text" }).press("Enter");
  await expect(page.getByText("⁂ AI wrote the alternative text.")).toBeVisible();
  await expect(page.getByLabel("Alternative text")).toHaveValue("Boats in a harbour");
  expect(ai.calls).toEqual([
    "POST /assist",
    "DELETE /suggestions/s1",
    "POST /assist",
    "POST /suggestions/s1/approval",
  ]);
});

test("a request that failed says why, and a site without AI shows nothing", async ({ page }) => {
  await fakeApi(page, { assets: [photoOf("a1", "harbour.png")] });
  const { state } = await fakeAssist(page, "image.alt", {}, {}, () => undefined);
  state.jobs = [{ task: "image.alt", status: "failed", reason: "The monthly limit is reached." }];
  await page.goto("/admin/#/media/a1");
  await expect(page.getByText("The last request failed. The monthly limit is reached.")).toBeVisible();
  Object.assign(state, { tasks: [], jobs: [], suggestions: [] });
  await page.reload();
  await expect(page.getByLabel("Alternative text")).toBeVisible();
  await expect(page.getByText("AI suggestions")).toHaveCount(0);
});
