import { collectionPath, request, type Collection, type Entry } from "../api";
import type { EntryShape } from "../model";

// The pages of an entry list, read by the list and by its term filter.

const PAGE_SIZE = 20;

export type Page = { entries: Entry[]; page: { next?: string } };

// A collection sorted by hand or as a tree is listed in the order its editors gave (ADR 0078).
export function pageOf(
  { handle, sort }: Collection,
  shape: EntryShape,
  after?: string,
  filter?: string,
): Promise<Page> {
  const fields = ["slug", "status", "updated_at", ...(shape.title ? ["title"] : [])];
  const query = new URLSearchParams({
    fields: fields.join(","),
    ...(sort === "date" ? { sort: "-updated_at" } : {}),
    "page[size]": String(PAGE_SIZE),
    ...(after ? { "page[after]": after } : {}),
    ...(filter ? { filter } : {}),
  });
  return request<Page>("GET", `${collectionPath(handle)}/entries?${query}`);
}
