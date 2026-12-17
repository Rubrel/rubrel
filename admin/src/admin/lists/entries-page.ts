import { collectionPath, request, type Collection, type Entry } from "../api";
import type { EntryShape } from "../model";

// The pages of an entry list. The server does the narrowing and the sorting (ADR 0011), so every page of
// the list obeys them, not only the ones already here.

const PAGE_SIZE = 20;
const TERMS_PAGE_SIZE = 100;

export type Page = { entries: Entry[]; page: { next?: string } };

export type PageQuery = { after?: string; filter?: string; sort?: string };

// A collection sorted by hand or as a tree is listed in the order its editors gave (ADR 0078).
export function pageOf(
  { handle, sort: mode, classification }: Collection,
  shape: EntryShape,
  { after, filter, sort }: PageQuery = {},
): Promise<Page> {
  // A tree of terms is drawn from each term's parent, and holds more of them in a page.
  const tree = mode === "tree" && !!classification;
  const fields = [
    "slug",
    "locale",
    "status",
    "updated_at",
    ...(shape.title ? ["title"] : []),
    ...(tree ? ["parent"] : []),
  ];
  const order = sort ?? (mode === "date" ? "-updated_at" : "");
  const query = new URLSearchParams({
    fields: fields.join(","),
    ...(order ? { sort: order } : {}),
    "page[size]": String(classification ? TERMS_PAGE_SIZE : PAGE_SIZE),
    ...(after ? { "page[after]": after } : {}),
    ...(filter ? { filter } : {}),
  });
  return request<Page>("GET", `${collectionPath(handle)}/entries?${query}`);
}
