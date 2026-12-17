import { collectionPath, entryPath, request, type Collection } from "../api";

// Spec: F-CONT-06: a classification is a collection of terms that other collections point to with a
// reference field; one sorted as a tree gives each term a parent. What the admin shows differently.

export const isTerms = (c: Pick<Collection, "classification">) => c.classification === true;

export const isTreeOfTerms = (c: Pick<Collection, "classification" | "sort">) =>
  isTerms(c) && c.sort === "tree";

// The most terms counted at once: a classification holding more says "100+".
const MOST = 100;

// How many terms a classification holds, and whether there are more than that.
export async function countTerms(handle: string): Promise<{ count: number; more: boolean }> {
  const { entries, page } = await request<{ entries: unknown[]; page?: { next?: string } }>(
    "GET",
    `${collectionPath(handle)}/entries?${new URLSearchParams({ fields: "slug", "page[size]": String(MOST) })}`,
  );
  return { count: entries.length, more: !!page?.next };
}

// How many entries point to a term: the entries it is used in, and those the person may not read.
export async function termUsage(handle: string, id: string): Promise<number> {
  const { usages, hidden } = await request<{ usages: unknown[]; hidden?: number }>(
    "GET",
    `${entryPath(handle, id)}/references`,
  );
  return usages.length + (hidden ?? 0);
}

// The usage of each term of a list, asked a few at a time and only for a list short enough to ask for.
const MOST_USAGES = 50;
const AT_ONCE = 6;

export async function usagesOf(
  handle: string,
  ids: string[],
  found: (id: string, count: number) => void,
  stopped: () => boolean,
) {
  const queue = ids.slice(0, MOST_USAGES);
  const worker = async () => {
    for (let id = queue.shift(); id !== undefined && !stopped(); id = queue.shift()) {
      try {
        found(id, await termUsage(handle, id));
      } catch {
        // A count that cannot be had stays unknown.
      }
    }
  };
  await Promise.all(Array.from({ length: AT_ONCE }, worker));
}
