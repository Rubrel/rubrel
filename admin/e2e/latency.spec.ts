import { expect, test } from "@playwright/test";

// Spec: ADR-0037 spike criterion 7: a 200-block page with nested columns stays fluid.
// Latency is measured inside the page, from each keydown to the next animation frame, so the
// test does not time Playwright's own round trips. Threshold: docs/specs/Harness.md (provisional).
const P95_BUDGET_MS = 50;
const KEYSTROKES = 120;

test("typing in a column of a 200-block page stays under the latency budget", async ({ page }) => {
  await page.goto("/?demo=large");
  const editor = page.getByRole("textbox", { name: "Content" });
  await expect(editor.locator('[data-block="section"]')).toHaveCount(20);

  // The middle of the page, inside a column inside a section.
  await editor.locator('[data-block="column"] p', { hasText: "Left column 10" }).click();
  await page.keyboard.press("End");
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
    `editor input latency: median ${median.toFixed(1)} ms, p95 ${p95.toFixed(1)} ms (${samples.length} samples)`,
  );
  expect(p95).toBeLessThan(P95_BUDGET_MS);
});
