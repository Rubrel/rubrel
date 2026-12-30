import schema from "../../../../core/content/related.schema.json";
import { collectionPath, entryPath, request, type Entry } from "../api";

// Spec: F-RECH-03, ADR-0093: what an editor decides about the entries related to one, as it is stored
// under data._related, and what the server proposes.

export type Choices = { pinned: string[]; excluded: string[] };

export type Related = {
  id: string;
  title?: string;
  slug: string;
  online: boolean;
  reason: "pinned" | "terms" | "similar";
  // The ID that was pinned: this entry may be a translation of it.
  pinned_id?: string;
  shared_terms?: number;
};

const LIMITS = {
  pinned: schema.properties.pinned.maxItems,
  excluded: schema.properties.excluded.maxItems,
};

export const full = (choices: Choices, list: keyof Choices) => choices[list].length >= LIMITS[list];

export const choicesOf = (stored: unknown): Choices => ({
  pinned: [],
  excluded: [],
  ...(stored as Partial<Choices> | undefined),
});

// An empty list is not stored.
export const stored = (choices: Choices) =>
  Object.fromEntries(Object.entries(choices).filter(([, ids]) => ids.length > 0));

export const without = (choices: Choices, id: string): Choices => ({
  pinned: choices.pinned.filter((other) => other !== id),
  excluded: choices.excluded.filter((other) => other !== id),
});

// Adds an entry at the end of a list; it is in one list at most.
export function put(choices: Choices, list: keyof Choices, id: string): Choices {
  const rest = without(choices, id);
  return { ...rest, [list]: [...rest[list], id] };
}

export function moved({ pinned, excluded }: Choices, id: string, by: 1 | -1): Choices {
  const at = pinned.indexOf(id);
  const next = pinned.filter((other) => other !== id);
  next.splice(at + by, 0, id);
  return { pinned: next, excluded };
}

export type Names = Record<string, string>;

export type Found = { names: Names; suggestions: Related[] };

// What the saved entry shows, and the names of the entries it hides. Those that are gone, or that the
// reader may not see, have no name.
export async function find(
  collection: string,
  id: string,
  hidden: string[],
  titled: boolean,
): Promise<Found> {
  const [{ entries }, named] = await Promise.all([
    request<{ entries: Related[] }>("GET", `${entryPath(collection, id)}/related?limit=20`),
    hidden.length > 0
      ? request<{ entries: Entry[] }>(
          "GET",
          `${collectionPath(collection)}/entries?${namesQuery(hidden, titled)}`,
        )
      : { entries: [] },
  ]);
  const names: Names = {};
  for (const e of named.entries) names[e.id] = String(e.data?.title || e.slug);
  for (const e of entries) names[e.pinned_id ?? e.id] = e.title || e.slug;
  return { names, suggestions: entries.filter((e) => e.reason !== "pinned") };
}

const namesQuery = (ids: string[], titled: boolean) =>
  new URLSearchParams({
    fields: titled ? "slug,title" : "slug",
    filter: JSON.stringify({ id: { in: ids } }),
    "page[size]": "100",
  });
