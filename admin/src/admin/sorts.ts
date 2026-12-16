import type { AdminKey } from "./messages";

// The sortings a collection may have (F-CONT-01), and the words that name them.
export const SORTS: Record<string, AdminKey> = {
  date: "collections.sort.date",
  manual: "collections.sort.manual",
  tree: "collections.sort.tree",
};
