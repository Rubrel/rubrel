// Spec: F-EDIT-04, the autosave half: saves a draft once typing pauses, one request at a time, and says
// where things stand. A failed save keeps the changes: the next edit, or a retry, sends them again.

export type SaveState =
  { status: "saved" } | { status: "unsaved" | "saving" } | { status: "failed"; error: unknown };

export const AUTOSAVE_DELAY_MS = 1000;

// Two documents are the same whatever the order of their keys: the server stores JSON as JSONB, which
// reorders them.
export function canonical(value: unknown): string {
  return JSON.stringify(value, (_, v) =>
    v && typeof v === "object" && !Array.isArray(v)
      ? Object.fromEntries(Object.entries(v).sort(([a], [b]) => (a < b ? -1 : 1)))
      : v,
  );
}

export function createAutosave<T>(initial: T, save: (value: T) => Promise<unknown>) {
  let latest = initial;
  let stored = canonical(initial);
  let state: SaveState = { status: "saved" };
  let timer: ReturnType<typeof setTimeout> | undefined;
  let running: Promise<void> | undefined;
  let held = false;
  const listeners = new Set<() => void>();

  const publish = (next: SaveState) => {
    state = next;
    listeners.forEach((listener) => listener());
  };
  const dirty = () => canonical(latest) !== stored;

  // Saves until the server holds what is on screen, or a save fails.
  const run = async () => {
    while (!held && dirty()) {
      const value = latest;
      publish({ status: "saving" });
      try {
        await save(value);
      } catch (error) {
        publish({ status: "failed", error });
        return;
      }
      stored = canonical(value);
    }
    if (!held) publish({ status: "saved" });
  };

  // True once nothing is left to save.
  const flush = async () => {
    clearTimeout(timer);
    running ??= run().finally(() => {
      running = undefined;
    });
    await running;
    return !dirty();
  };

  return {
    flush,
    change(value: T) {
      latest = value;
      clearTimeout(timer);
      if (held) return;
      if (!dirty() && !running) return publish({ status: "saved" });
      if (!running) publish({ status: "unsaved" });
      timer = setTimeout(() => void flush(), AUTOSAVE_DELAY_MS);
    },
    // Stops saving, keeping what is typed, until a person has settled a conflict.
    hold: () => void (held = true),
    release: () => void (held = false),
    // Gives the unsaved changes up.
    discard() {
      stored = canonical(latest);
      publish({ status: "saved" });
    },
    dirty,
    value: () => latest,
    state: () => state,
    subscribe(listener: () => void) {
      listeners.add(listener);
      return () => void listeners.delete(listener);
    },
  };
}

export type Autosave<T> = ReturnType<typeof createAutosave<T>>;
