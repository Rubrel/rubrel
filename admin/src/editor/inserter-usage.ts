import type { InserterGroup } from "./inserter-items";

// "Most used" blocks (K8, G42): how often each block was inserted from the inserter, kept in this
// browser. Storage may be refused (private mode, quota): the list is then empty, nothing else changes.
const KEY = "rubrel.editor.used";
// Blocks shown in the section, and counts kept.
const SHOWN = 6;

function read(): Record<string, number> {
  try {
    const stored: unknown = JSON.parse(localStorage.getItem(KEY) ?? "{}");
    return typeof stored === "object" && stored !== null ? (stored as Record<string, number>) : {};
  } catch {
    return {};
  }
}

export function recordUse(id: string) {
  try {
    const counts = read();
    counts[id] = (counts[id] ?? 0) + 1;
    localStorage.setItem(KEY, JSON.stringify(counts));
  } catch {
    // Not remembered.
  }
}

// The groups with a first one of the most used blocks, when there are any and nothing is searched.
export function withMostUsed<T extends { key: string }>(
  groups: InserterGroup<T>[],
  query: string,
  label: string,
): InserterGroup<T>[] {
  const counts = read();
  const used = groups
    .flatMap((group) => group.items)
    .filter((entry) => (counts[entry.key] ?? 0) > 0)
    .sort((a, b) => (counts[b.key] ?? 0) - (counts[a.key] ?? 0))
    .slice(0, SHOWN);
  return query.trim() === "" && used.length > 0 ? [{ id: "used", label, items: used }, ...groups] : groups;
}
