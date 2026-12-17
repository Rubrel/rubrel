import { collectionPath, request, type Collection, type Entry } from "../api";
import { languageTag } from "../languages/locales";
import { shapeOf, type EntryShape, type Model } from "../model";
import { nameOf } from "./name";

// The latest entries across the first collections, for the home screen and the palette. It asks the API
// the same questions the lists do (ADR 0060).

export type Recent = { collection: Collection; entry: Entry; name: string };

const byUpdate = (a: Recent, b: Recent) => (b.entry.updated_at ?? "").localeCompare(a.entry.updated_at ?? "");

export type Shaped = { collection: Collection; shape: EntryShape };

// The collections of content, menus, global content and classifications left aside (terms are not work in
// progress), each with its fields.
export async function shapedCollections(): Promise<Shaped[]> {
  const { collections } = await request<{ collections: Collection[] }>("GET", "/collections");
  return Promise.all(
    collections
      .filter((c) => !c.kind && !c.classification)
      .slice(0, 6)
      .map(async (c) => {
        const collection = await request<Collection>("GET", collectionPath(c.handle));
        return { collection, shape: shapeOf(collection.model as Model) };
      }),
  );
}

export async function latest(of: Shaped[], size: number, filter?: object): Promise<Recent[]> {
  const found = await Promise.all(
    of.map(async ({ collection, shape }) => {
      const query = new URLSearchParams({
        fields: ["slug", "locale", "status", "updated_at", ...(shape.title ? ["title"] : [])].join(","),
        sort: "-updated_at",
        "page[size]": String(size),
        ...(filter ? { filter: JSON.stringify(filter) } : {}),
      });
      const { entries } = await request<{ entries: Entry[] }>(
        "GET",
        `${collectionPath(collection.handle)}/entries?${query}`,
      );
      return entries.map((entry) => ({ collection, entry, name: nameOf(shape, entry) }));
    }),
  );
  const shown = found.flat().sort(byUpdate).slice(0, size);
  // The versions of a page in two languages often have one title: the language then follows it.
  const language = languageTag(shown.map((r) => r.entry));
  return shown.map((r) => ({ ...r, name: r.name + language(r.entry) }));
}

// The classifications, whose terms are added from the home screen too.
export async function termCollections(): Promise<Collection[]> {
  const { collections } = await request<{ collections: Collection[] }>("GET", "/collections");
  return collections.filter((c) => !c.kind && c.classification);
}
