// A menu as it is edited: a tree of links, moved with buttons. Each link keeps a key of its own, so
// that the screen follows it wherever it goes.

export const DEPTH = 3; // core/content/menu.schema.json

export type Link = {
  key: number;
  label: string;
  url: string;
  // The linked entry's ID, "" for none chosen yet; absent for an address.
  entry?: string;
  children: Link[];
};

export type Stored = { label?: string; url?: string; entry?: string; children?: Stored[] };

let last = 0;

export const newLink = (stored: Stored = {}): Link => ({
  key: ++last,
  label: stored.label ?? "",
  url: stored.url ?? "",
  entry: stored.entry,
  children: (stored.children ?? []).map(newLink),
});

export const toStored = (links: Link[]): Stored[] =>
  links.map(({ label, url, entry, children }) => ({
    ...(label ? { label } : {}),
    ...(entry === undefined ? { url } : { entry }),
    ...(children.length ? { children: toStored(children) } : {}),
  }));

// Where a link is: the lists from the top down to its own, and its place in each.
type Step = { list: Link[]; index: number };

function find(list: Link[], key: number): Step[] | undefined {
  for (const [index, link] of list.entries()) {
    if (link.key === key) return [{ list, index }];
    const below = find(link.children, key);
    if (below) return [{ list, index }, ...below];
  }
  return undefined;
}

const height = (link: Link): number => 1 + Math.max(0, ...link.children.map(height));

// "2.1": the first link under the second one.
export const positionOf = (links: Link[], key: number) =>
  (find(links, key) ?? []).map((step) => step.index + 1).join(".");

export type Move = "up" | "down" | "indent" | "outdent" | "remove" | "child";

export function allowed(links: Link[], key: number): Record<Move, boolean> {
  const steps = find(links, key) ?? [];
  const depth = steps.length;
  const { list, index } = steps[depth - 1] as Step;
  const link = list[index] as Link;
  return {
    up: index > 0,
    down: index < list.length - 1,
    indent: index > 0 && depth - 1 + height(link) < DEPTH,
    outdent: depth > 1,
    remove: true,
    child: depth < DEPTH,
  };
}

// The tree after a move, which must be allowed.
export function moved(links: Link[], key: number, move: Move): Link[] {
  const next = structuredClone(links);
  const steps = find(next, key) as Step[];
  const { list, index } = steps[steps.length - 1] as Step;
  const link = list[index] as Link;
  if (move === "child") {
    link.children.push(newLink());
    return next;
  }
  list.splice(index, 1);
  if (move === "up") list.splice(index - 1, 0, link);
  if (move === "down") list.splice(index + 1, 0, link);
  if (move === "indent") list[index - 1]?.children.push(link);
  if (move === "outdent") {
    const parent = steps[steps.length - 2] as Step;
    parent.list.splice(parent.index + 1, 0, link);
  }
  return next;
}

export const changed = (links: Link[], key: number, patch: Partial<Link>): Link[] =>
  links.map((link) =>
    link.key === key ? { ...link, ...patch } : { ...link, children: changed(link.children, key, patch) },
  );

// The link that takes the focus when one is removed: the next one, the previous one, or the parent.
export function neighbour(links: Link[], key: number): number | undefined {
  const steps = find(links, key) as Step[];
  const { list, index } = steps[steps.length - 1] as Step;
  const parent = steps[steps.length - 2];
  return (list[index + 1] ?? list[index - 1] ?? parent?.list[parent.index])?.key;
}

// "/data/items/1/children/0/url" is about link "2.1".
export function problemPosition(pointer: string): string | undefined {
  const indexes = [...pointer.matchAll(/\/(?:items|children)\/(\d+)/g)];
  return indexes.length ? indexes.map((found) => Number(found[1]) + 1).join(".") : undefined;
}
