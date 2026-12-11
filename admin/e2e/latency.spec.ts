import { expect, test, type Page } from "@playwright/test";

// Spec: ADR-0037 spike criterion 7: a 200-block page with nested columns stays fluid.
// Latency is measured inside the page, from each keydown to the next animation frame, so the
// test does not time Playwright's own round trips. Threshold: docs/specs/Harness.md (provisional).
const P95_BUDGET_MS = 50;
const KEYSTROKES = 200;
// Keystrokes typed before measuring: the first ones compile the code paths of typing (JIT) and
// create the list view rows' caches, which no later keystroke pays again.
const WARM_UP = 20;

// The editor preloads its lazy chunks when the browser is idle, with a 2 s deadline: while typing
// without a pause, the deadline fires mid-measurement and one frame pays for parsing them. That
// frame is real, but it happens once per page load, not per keystroke, so the budget is measured
// once they are in.
const LAZY_CHUNKS = [/\/assets\/controls-[^/]+\.js$/, /\/assets\/markdown-[^/]+\.js$/];

async function lazyChunksLoaded(page: Page) {
  const sources = LAZY_CHUNKS.map((pattern) => pattern.source);
  await expect
    .poll(() =>
      page.evaluate(
        (patterns) =>
          patterns.every((pattern) =>
            performance
              .getEntriesByType("resource")
              .some(
                (entry) =>
                  new RegExp(pattern).test(entry.name) &&
                  (entry as PerformanceResourceTiming).responseEnd > 0,
              ),
          ),
        sources,
      ),
    )
    .toBe(true);
}

async function typingLatency(page: Page, title: string) {
  const editor = page.getByRole("textbox", { name: "Content" });
  // The middle of the page, inside a column inside a section.
  await editor.locator('[data-block="column"] p', { hasText: "Left column 10" }).click();
  await page.keyboard.press("End");
  await lazyChunksLoaded(page);
  for (let i = 0; i < WARM_UP; i++) {
    await page.keyboard.type("w");
  }
  // The warm-up's last frames pass before the first measured keystroke.
  await page.evaluate(() => new Promise((done) => requestAnimationFrame(() => requestAnimationFrame(done))));
  await page.evaluate(() => {
    const samples: number[] = [];
    (window as unknown as { latency: number[] }).latency = samples;
    document.addEventListener(
      "keydown",
      (event) => {
        const start = event.timeStamp;
        requestAnimationFrame(() => samples.push(performance.now() - start));
      },
      true,
    );
  });

  for (let i = 0; i < KEYSTROKES; i++) {
    await page.keyboard.type("x");
  }

  // Let the frames of the last keystrokes happen before reading.
  await page.evaluate(() => new Promise((done) => requestAnimationFrame(() => requestAnimationFrame(done))));
  const samples = await page.evaluate(() => (window as unknown as { latency: number[] }).latency);
  expect(samples).toHaveLength(KEYSTROKES);
  const sorted = [...samples].sort((a, b) => a - b);
  const p95 = sorted[Math.floor(sorted.length * 0.95)] ?? Infinity;
  const median = sorted[Math.floor(sorted.length / 2)] ?? Infinity;
  test.info().annotations.push({
    type: "latency",
    description: `median ${median.toFixed(1)} ms, p95 ${p95.toFixed(1)} ms`,
  });
  console.log(
    `${title}: median ${median.toFixed(1)} ms, p95 ${p95.toFixed(1)} ms (${samples.length} samples)`,
  );
  expect(p95).toBeLessThan(P95_BUDGET_MS);
}

test("typing in a column of a 200-block page stays under the latency budget", async ({ page }) => {
  await page.goto("/?demo=large");
  await expect(page.getByRole("textbox", { name: "Content" }).locator('[data-block="section"]')).toHaveCount(
    20,
  );
  await typingLatency(page, "editor input latency");
});

// The list view follows the document while it is typed in: it must not cost a frame.
test("typing with the document overview open stays under the latency budget", async ({ page }) => {
  await page.goto("/?demo=large");
  await expect(page.getByRole("textbox", { name: "Content" }).locator('[data-block="section"]')).toHaveCount(
    20,
  );
  await page.getByRole("button", { name: "Document overview", exact: true }).click();
  await expect(page.getByRole("tree", { name: "Document blocks" }).getByRole("treeitem")).toHaveCount(301);
  await typingLatency(page, "editor input latency, document overview open");
});
