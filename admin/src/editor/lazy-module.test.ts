import { describe, expect, it, vi } from "vitest";
import { lazyModule, preloadWhenIdle } from "./lazy-module";

// Spec: ADR-0037, K0 of docs/specs/Editor-Gutenberg-parity.md (controls in a lazy chunk).
describe("lazyModule", () => {
  it("imports once however often it is loaded", async () => {
    const importer = vi.fn(async () => ({ value: 1 }));
    const module = lazyModule(importer);
    const [a, b] = await Promise.all([module.load(), module.load()]);
    expect(a).toBe(b);
    await module.load();
    expect(importer).toHaveBeenCalledTimes(1);
  });

  it("tries again after a failed import", async () => {
    const importer = vi
      .fn<() => Promise<{ value: number }>>()
      .mockRejectedValueOnce(new Error("offline"))
      .mockResolvedValueOnce({ value: 2 });
    const module = lazyModule(importer);
    await expect(module.load()).rejects.toThrow("offline");
    await expect(module.load()).resolves.toEqual({ value: 2 });
    expect(importer).toHaveBeenCalledTimes(2);
  });

  it("gives the module outside React once loaded, and nothing before", async () => {
    const module = lazyModule(async () => ({ value: 3 }));
    expect(module.get()).toBeUndefined();
    await module.load();
    expect(module.get()).toEqual({ value: 3 });
  });

  it("preloads when idle, and not after being cancelled", async () => {
    vi.useFakeTimers();
    const importer = vi.fn(async () => ({}));
    const cancelled = vi.fn(async () => ({}));
    preloadWhenIdle(lazyModule(importer));
    preloadWhenIdle(lazyModule(cancelled))();
    await vi.runAllTimersAsync();
    expect(importer).toHaveBeenCalledTimes(1);
    expect(cancelled).not.toHaveBeenCalled();
    vi.useRealTimers();
  });
});
