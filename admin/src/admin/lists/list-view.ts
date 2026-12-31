import type { EntryShape } from "../model";

// How a person looks at a list: a word, a status, the terms chosen, a language and an order. The last view of each
// collection is kept for the visit, so that coming back from an entry finds the list as it was left;
// views saved by name are kept in this browser.

export type View = { query: string; status: string; sort: string; terms: string; locale: string };

export const EVERYTHING: View = { query: "", status: "", sort: "", terms: "", locale: "" };

export const sameView = (a: View, b: View) =>
  (Object.keys(EVERYTHING) as (keyof View)[]).every((key) => a[key] === b[key]);

// The filter of ADR 0011 a view asks for: the conditions of one object all apply.
export function filterOf(view: View, shape: EntryShape): string | undefined {
  const conditions = {
    ...(view.terms ? (JSON.parse(view.terms) as Record<string, unknown>) : {}),
    ...(view.locale ? { locale: view.locale } : {}),
    ...(view.status ? { status: view.status } : {}),
    ...(view.query.trim() ? { [shape.title?.key ?? "slug"]: { contains: view.query.trim() } } : {}),
  };
  return Object.keys(conditions).length ? JSON.stringify(conditions) : undefined;
}

export type SavedView = View & { name: string };

// Storage can be full, blocked or hold something else: a list without its memory still works.
function read<T>(store: () => Storage, key: string, missing: T): T {
  try {
    return (JSON.parse(store().getItem(key) ?? "null") as T) ?? missing;
  } catch {
    return missing;
  }
}

function write(store: () => Storage, key: string, value: unknown) {
  try {
    store().setItem(key, JSON.stringify(value));
  } catch {
    // Kept in memory only, then.
  }
}

const lastKey = (handle: string) => `rubrel.view.${handle}`;
const savedKey = (handle: string) => `rubrel.views.${handle}`;

export const lastView = (handle: string): View => ({
  ...EVERYTHING,
  ...read<Partial<View>>(() => sessionStorage, lastKey(handle), {}),
});

export const rememberView = (handle: string, view: View) =>
  write(() => sessionStorage, lastKey(handle), view);

export function savedViews(handle: string): SavedView[] {
  const found = read<unknown>(() => localStorage, savedKey(handle), []);
  // A view saved before a filter existed says nothing about it.
  return Array.isArray(found) ? (found as SavedView[]).map((view) => ({ ...EVERYTHING, ...view })) : [];
}

export const keepViews = (handle: string, views: SavedView[]) =>
  write(() => localStorage, savedKey(handle), views);
