import { format, type Values } from "../i18n";

// The words of the parity batches K4 to K9 (docs/specs/Editor-Gutenberg-parity.md), in catalogs of
// the editor's own: the admin's catalog (i18n/en.ts) is in the entry chunk, which has no room left.
// Each chunk that shows words keeps its own small catalog, made with `words`, so that a lazy chunk
// does not drag the others' into the editor chunk. English by default (ADR 0036).
export const words =
  <Key extends string>(catalog: Record<Key, string>) =>
  (key: Key, values?: Values) =>
    format(catalog[key], values);

// What the editor chunk itself says: the page's region and what the selection keys announce.
export const w = words({
  "region.canvas": "Editor content",
  "selected.block": "{block} selected",
  "move.left": "Move block left",
  "move.right": "Move block right",
});
export type WordKey = Parameters<typeof w>[0];
