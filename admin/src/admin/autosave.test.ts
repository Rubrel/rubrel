import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { AUTOSAVE_DELAY_MS, canonical, createAutosave } from "./autosave";

// Spec: F-EDIT-04, the autosave half.
describe("autosave", () => {
  beforeEach(() => void vi.useFakeTimers());
  afterEach(() => void vi.useRealTimers());

  const later = () => vi.advanceTimersByTimeAsync(AUTOSAVE_DELAY_MS);

  it("saves once typing pauses, and not what is already stored", async () => {
    const save = vi.fn(async () => undefined);
    const autosave = createAutosave({ a: 1, b: 2 }, save);
    autosave.change({ b: 2, a: 1 });
    await later();
    expect(save).not.toHaveBeenCalled();
    autosave.change({ a: 2, b: 2 });
    autosave.change({ a: 3, b: 2 });
    expect(autosave.state().status).toBe("unsaved");
    await later();
    expect(save.mock.calls).toEqual([[{ a: 3, b: 2 }]]);
    expect(autosave.state().status).toBe("saved");
  });

  it("sends one request at a time, then what changed meanwhile", async () => {
    const release: (() => void)[] = [];
    const save = vi.fn(() => new Promise<void>((resolve) => release.push(resolve)));
    const autosave = createAutosave(0, save);
    const states: string[] = [];
    autosave.subscribe(() => states.push(autosave.state().status));
    autosave.change(1);
    await later();
    autosave.change(2);
    await later();
    expect(save).toHaveBeenCalledTimes(1);
    const flushed = autosave.flush();
    release[0]?.();
    await vi.advanceTimersByTimeAsync(0);
    release[1]?.();
    expect(await flushed).toBe(true);
    expect(save).toHaveBeenLastCalledWith(2);
    expect(states).toEqual(["unsaved", "saving", "saving", "saved"]);
  });

  it("keeps the changes of a failed save for the next try", async () => {
    const error = new Error("offline");
    const save = vi.fn().mockRejectedValueOnce(error).mockResolvedValue(undefined);
    const autosave = createAutosave<string>("a", save);
    autosave.change("b");
    await later();
    expect(autosave.state()).toEqual({ status: "failed", error });
    expect(autosave.dirty()).toBe(true);
    expect(autosave.value()).toBe("b");
    expect(await autosave.flush()).toBe(true);
    expect(save).toHaveBeenLastCalledWith("b");
  });

  it("stops listening when asked", () => {
    const autosave = createAutosave(1, async () => undefined);
    const listener = vi.fn();
    autosave.subscribe(listener)();
    autosave.change(2);
    expect(listener).not.toHaveBeenCalled();
  });

  it("compares documents whatever the order of their keys", () => {
    expect(canonical({ b: [{ d: 1, c: 2 }], a: null })).toBe('{"a":null,"b":[{"c":2,"d":1}]}');
  });
});
