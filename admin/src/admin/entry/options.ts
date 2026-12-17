import { collectionPath, request, type Collection, type Entry } from "../api";

// The entries of a collection a form may point to, by name.

// The most recently changed entries of each target; more than these wait for a search box.
const LIMIT = 100;

// How many terms lie above one, in a classification sorted as a tree (F-CONT-06).
export function depthsOf(entries: Entry[]) {
  const parents = new Map(entries.map((e) => [e.id, String(e.data?.parent ?? "")]));
  return (id: string) => {
    let depth = 0;
    for (let up = parents.get(id); up && parents.has(up) && depth < 10; up = parents.get(up)) depth++;
    return depth;
  };
}

// The terms of a classification come in the order the site gives them, a tree indented (F-CONT-06); the
// entries of any other collection by their last change.
export async function entryChoices(handle: string) {
  const path = collectionPath(handle);
  const collection = await request<Collection>("GET", path);
  const has = (key: string) => collection.model?.blueprints.some((b) => b.fields.some((f) => f.key === key));
  const terms = collection.classification && collection.sort !== "date";
  const tree = terms && collection.sort === "tree" && has("parent");
  const query = new URLSearchParams({
    fields: ["slug", ...(has("title") ? ["title"] : []), ...(tree ? ["parent"] : [])].join(","),
    ...(terms ? {} : { sort: "-updated_at" }),
    "page[size]": String(LIMIT),
  });
  const { entries } = await request<{ entries: Entry[] }>("GET", `${path}/entries?${query}`);
  const depth = tree ? depthsOf(entries) : () => 0;
  return {
    collection,
    entries: entries.map((e) => ({ entry: e, name: String(e.data?.title || e.slug), depth: depth(e.id) })),
  };
}
