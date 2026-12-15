// The order of a collection sorted by hand or as a tree (F-CONT-01, F-CONT-06), as it is edited: rows in
// display order, moved with buttons. Pure functions, so every move is tested without a screen.

import type { Collection } from "../api";

export type Row = { id: string; name: string; parent: string };

export type Move = "up" | "down" | "indent" | "outdent";

// What a move does to the server: the sibling list to place, and a new parent when it changes.
export type Plan = { rows: Row[]; siblings: string[]; parent?: string };

// A parent that is not in the list (it is gone, or hidden from the caller) makes a root.
export function normalized(rows: Row[], tree: boolean): Row[] {
  const known = new Set(rows.map((row) => row.id));
  return rows.map((row) => ({
    ...row,
    parent: tree && known.has(row.parent) ? row.parent : "",
  }));
}

const siblingsOf = (rows: Row[], parent: string) => rows.filter((row) => row.parent === parent);

// Depth first: a row, then its children, each level in the order of the array.
export function arranged(rows: Row[]): Row[] {
  const out: Row[] = [];
  const visit = (parent: string) =>
    siblingsOf(rows, parent).forEach((row) => {
      out.push(row);
      visit(row.id);
    });
  visit("");
  return out;
}

export function depthOf(rows: Row[], id: string): number {
  let depth = 0;
  for (let row = rows.find((r) => r.id === id); row?.parent; row = rows.find((r) => r.id === row?.parent)) {
    depth++;
  }
  return depth;
}

export function allowed(rows: Row[], id: string, tree: boolean): Record<Move, boolean> {
  const row = rows.find((r) => r.id === id);
  if (!row) return { up: false, down: false, indent: false, outdent: false };
  const siblings = siblingsOf(rows, row.parent);
  const at = siblings.findIndex((s) => s.id === id);
  return {
    up: at > 0,
    down: at < siblings.length - 1,
    indent: tree && at > 0,
    outdent: tree && row.parent !== "",
  };
}

// The rows after a move, which must be allowed, with what to tell the server. Siblings keep the order
// they have in the array; the moved row is placed explicitly.
export function planned(rows: Row[], id: string, move: Move): Plan {
  const row = rows.find((r) => r.id === id) as Row;
  const siblings = siblingsOf(rows, row.parent).map((s) => s.id);
  const at = siblings.indexOf(id);
  let parent = row.parent;
  let order: string[];
  if (move === "up" || move === "down") {
    order = siblings.filter((s) => s !== id);
    order.splice(at + (move === "up" ? -1 : 1), 0, id);
  } else if (move === "indent") {
    parent = siblings[at - 1] as string;
    order = [...siblingsOf(rows, parent).map((s) => s.id), id];
  } else {
    const above = rows.find((r) => r.id === row.parent) as Row;
    parent = above.parent;
    order = siblingsOf(rows, parent).map((s) => s.id);
    order.splice(order.indexOf(above.id) + 1, 0, id);
  }
  // The slots of the siblings of the new parent are refilled in the new order.
  const changed = rows.map((r) => (r.id === id ? { ...r, parent } : r));
  const group = order.map((s) => changed.find((r) => r.id === s) as Row);
  let slot = 0;
  const next = arranged(changed.map((r) => (r.parent === parent ? (group[slot++] as Row) : r)));
  return {
    rows: next,
    siblings: order,
    ...(parent === row.parent ? {} : { parent }),
  };
}

// "2 of 5": where a row stands among its siblings.
export function placeOf(rows: Row[], id: string): { number: number; count: number } {
  const row = rows.find((r) => r.id === id) as Row;
  const siblings = siblingsOf(rows, row.parent);
  return {
    number: siblings.findIndex((s) => s.id === id) + 1,
    count: siblings.length,
  };
}

// A tree is a collection sorted as one whose "parent" field points to itself.
export const isTree = (c: Collection) =>
  c.sort === "tree" &&
  !!c.model?.blueprints.some((b) =>
    b.fields.some(
      (f) => f.key === "parent" && f.type === "reference" && !f.multiple && f.to?.[0] === c.handle,
    ),
  );
