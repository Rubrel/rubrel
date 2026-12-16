import { collectionPath, request, type Collection, type Entry } from "../api";

// The entries of a collection a form may point to, by name.

// The most recently changed entries of each target; more than these wait for a search box.
const LIMIT = 100;

export async function entryChoices(handle: string) {
  const path = collectionPath(handle);
  const collection = await request<Collection>("GET", path);
  const titled = collection.model?.blueprints.some((b) => b.fields.some((f) => f.key === "title"));
  const query = new URLSearchParams({
    fields: titled ? "slug,title" : "slug",
    sort: "-updated_at",
    "page[size]": String(LIMIT),
  });
  const { entries } = await request<{ entries: Entry[] }>("GET", `${path}/entries?${query}`);
  return { collection, entries: entries.map((e) => ({ entry: e, name: String(e.data?.title || e.slug) })) };
}
