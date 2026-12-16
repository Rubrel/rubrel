import { collectionPath, entryPath, request } from "../api";
import { useLoad } from "../load";

// Spec: F-CONT-08: where an entry is used, as the API tells it.

export type Usage = {
  entries: { collection: string; id: string; slug: string; title?: string }[];
  others: number;
};

export function useUsage(collection: string, id: string) {
  const path = entryPath(collection, id);
  return useLoad(`${collectionPath(collection)} ${id}`, () => request<Usage>("GET", `${path}/references`));
}

export const countOf = (usage: Usage) => usage.entries.length + usage.others;
