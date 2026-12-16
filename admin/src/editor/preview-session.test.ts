import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { PREVIEW_DELAY_MS, previewDevices, previewSession, type PreviewState } from "./preview-session";
import { DEFAULT_BREAKPOINTS } from "./styles/config";

// Spec: ADR-0041, docs/specs/Rendering.md milestone 11 (F-EDIT-06).
const link = (url: string) => ({ url, expires_at: "2026-12-12T12:00:00Z" });

function session(answers: Promise<{ url: string; expires_at: string }>[]) {
  const mint = vi.fn(() => answers.shift() ?? Promise.resolve(link("/preview/next")));
  const state: PreviewState = { loading: false, failed: false };
  const preview = previewSession(mint, (patch) => Object.assign(state, patch));
  return { mint, state, preview };
}

describe("preview link", () => {
  beforeEach(() => vi.useFakeTimers());
  afterEach(() => vi.useRealTimers());

  it("is asked for again once typing pauses, within a second", async () => {
    const { mint, preview } = session([]);
    preview.changed();
    await vi.advanceTimersByTimeAsync(PREVIEW_DELAY_MS - 1);
    preview.changed();
    await vi.advanceTimersByTimeAsync(PREVIEW_DELAY_MS - 1);
    expect(mint).not.toHaveBeenCalled();
    await vi.advanceTimersByTimeAsync(1);
    expect(mint).toHaveBeenCalledTimes(1);
    expect(PREVIEW_DELAY_MS).toBeLessThan(1000);
  });

  it("ignores the answer to a request made before a change", async () => {
    let answer: (value: ReturnType<typeof link>) => void = () => undefined;
    const { state, preview } = session([new Promise((resolve) => (answer = resolve))]);
    preview.refresh();
    preview.changed();
    answer(link("/preview/stale"));
    await vi.advanceTimersByTimeAsync(0);
    expect(state.url).toBeUndefined();
    await vi.advanceTimersByTimeAsync(PREVIEW_DELAY_MS);
    expect(state).toEqual({ url: "/preview/next", loading: false, failed: false });
  });

  it("takes no address but an http(s) one or a path", async () => {
    const { state, preview } = session([Promise.resolve(link("javascript:alert(1)"))]);
    preview.refresh();
    await vi.advanceTimersByTimeAsync(0);
    expect(state).toEqual({ loading: false, failed: true });
  });

  it("reports a failure and recovers on the next request", async () => {
    const failure = Promise.reject(new Error("409"));
    const { state, preview } = session([failure]);
    preview.refresh();
    await vi.advanceTimersByTimeAsync(0);
    expect(state.failed).toBe(true);
    preview.refresh();
    await vi.advanceTimersByTimeAsync(0);
    expect(state).toEqual({ url: "/preview/next", loading: false, failed: false });
  });

  it("asks for nothing and shows nothing once disposed", async () => {
    const { mint, state, preview } = session([]);
    preview.refresh();
    preview.changed();
    preview.dispose();
    await vi.advanceTimersByTimeAsync(PREVIEW_DELAY_MS);
    expect(mint).toHaveBeenCalledTimes(1);
    expect(state.url).toBeUndefined();
  });
});

// Spec: ADR-0043, Block-styles.md: one width per breakpoint, shared with the inspector's switcher.
describe("preview widths", () => {
  const widths = (breakpoints: Parameters<typeof previewDevices>[0]) =>
    previewDevices(breakpoints).map((d) => [d.name, d.width]);

  it("are phone, tablet and desktop with the default breakpoints", () => {
    expect(widths(DEFAULT_BREAKPOINTS)).toEqual([
      ["base", 390],
      ["md", 820],
      ["lg", 1280],
    ]);
  });

  it("fall in each breakpoint's range for other themes", () => {
    const own = [
      { name: "sm", minWidth: "360px" },
      { name: "xl", minWidth: "1440px" },
    ];
    expect(widths(own)).toEqual([
      ["base", 359],
      ["sm", 390],
      ["xl", 1440],
    ]);
  });
});
