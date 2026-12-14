import { ApiError, entryPath, request, type Entry } from "./api";
import { createAutosave } from "./autosave";

// Spec: F-EDIT-03, F-EDIT-04, ADR-0044: one entry being edited. Every save names the revision it was
// made from, so that it never overwrites what someone else saved meanwhile: saving stops, the text stays
// on screen and the person decides.

export type Draft = { slug: string; data: Record<string, unknown> };

export function createEntrySession(collection: string, opened: Entry, readOnly: string[] = []) {
  const path = entryPath(collection, opened.id);
  // The entry as the server last described it, and, during a conflict, the version saved by someone else.
  let view: { entry: Entry; theirs?: Entry } = { entry: opened };
  const listeners = new Set<() => void>();
  const show = (next: typeof view) => {
    view = next;
    listeners.forEach((listener) => listener());
  };
  // Read-only fields are not sent: the server keeps their stored value (ADR 0013).
  const writable = ({ slug, data }: Draft) => ({
    slug,
    data: Object.fromEntries(Object.entries(data).filter(([key]) => !readOnly.includes(key))),
  });

  // A refusal because the entry moved on opens the conflict; any other one is left to the caller.
  const check = async (error: unknown) => {
    if (!(error instanceof ApiError) || error.status !== 409) return;
    const theirs = await request<Entry>("GET", path);
    if (theirs.revision === view.entry.revision) return;
    autosave.hold();
    show({ entry: view.entry, theirs });
  };

  const autosave = createAutosave<Draft>(
    { slug: opened.slug ?? "", data: opened.data ?? {} },
    async (value) => {
      try {
        const body = { ...writable(value), revision: view.entry.revision };
        show({ entry: await request<Entry>("PUT", path, body) });
      } catch (error) {
        await check(error);
        throw error;
      }
    },
  );

  return {
    path,
    autosave,
    view: () => view,
    subscribe(listener: () => void) {
      listeners.add(listener);
      return () => void listeners.delete(listener);
    },
    // A change of workflow state. False when the draft could not be saved first.
    async act(method: "POST" | "DELETE", action: string, body?: (revision?: number) => object) {
      if (!(await autosave.flush())) return false;
      try {
        show({ entry: await request<Entry>(method, path + action, body?.(view.entry.revision)) });
        return true;
      } catch (error) {
        await check(error);
        throw error;
      }
    },
    // My text replaces theirs, which stays in the history.
    async keepMine() {
      if (!view.theirs) return;
      show({ entry: view.theirs });
      autosave.release();
      await autosave.flush();
    },
    // Theirs stays; my text is first kept in the history as an autosave.
    async setMineAside() {
      await request("PUT", `${path}/autosave`, {
        ...writable(autosave.value()),
        revision: view.entry.revision,
      });
      autosave.discard();
    },
  };
}

export type EntrySession = ReturnType<typeof createEntrySession>;
