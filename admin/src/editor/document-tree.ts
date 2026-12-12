import type { Node as PMNode } from "@tiptap/pm/model";
import { NodeSelection, type EditorState, type Transaction } from "@tiptap/pm/state";
import { AddMarkStep, RemoveMarkStep, ReplaceStep } from "@tiptap/pm/transform";
import { isBlockContainer } from "./block-range";
import { summary } from "./nodes";
import type { BlockRegistry } from "./registry";

// The document as a tree of blocks, for the list view. A block is what the block toolbar moves: a child of
// the page or of a registered container. Lists, quotes and code blocks are leaves, like Gutenberg.
// Rows are keyed by the block's stable id and located by their path (child indexes from the page),
// which typing never changes: the tree is derived again only when the structure changes.
export type TreeNode = {
  key: string;
  type: string;
  path: readonly number[];
  // 1 for the page's own blocks (aria-level).
  level: number;
  container: boolean;
  // The block carries styles of its own (a style or a block style, ADR 0042): the list view marks it.
  styled: boolean;
  children: TreeNode[];
};

type Visit = (node: PMNode, path: readonly number[], level: number, container: boolean) => void;

function walk(parent: PMNode, registry: BlockRegistry, visit: Visit, path: number[] = [], level = 1) {
  parent.forEach((node, _offset, index) => {
    const here = [...path, index];
    const container = isBlockContainer(node, registry);
    visit(node, here, level, container);
    if (container) walk(node, registry, visit, here, level + 1);
  });
}

// Whether a block has styles: a stored style (null when empty) or a block style.
const isStyled = (node: PMNode): boolean => !!(node.attrs.style ?? node.attrs.variant);

// A block's key: its id, or its place in the document while it has none.
export const keyOf = (id: unknown, path: readonly number[]) =>
  typeof id === "string" && id !== "" ? id : `@${path.join(".")}`;

export function deriveBlockTree(doc: PMNode, registry: BlockRegistry): TreeNode[] {
  const roots: TreeNode[] = [];
  const byPath = new Map<string, TreeNode>();
  walk(doc, registry, (node, path, level, container) => {
    const item: TreeNode = {
      key: keyOf(node.attrs.id, path),
      type: node.type.name,
      styled: isStyled(node),
      path,
      level,
      container,
      children: [],
    };
    byPath.set(path.join("."), item);
    const parent = byPath.get(path.slice(0, -1).join("."));
    (path.length === 1 || !parent ? roots : parent.children).push(item);
  });
  return roots;
}

// What the tree shows, without text: equal keys mean the same rows in the same places.
export function structureKey(doc: PMNode, registry: BlockRegistry): string {
  const parts: string[] = [];
  walk(doc, registry, (node, path, level) =>
    parts.push(`${level}:${node.type.name}:${keyOf(node.attrs.id, path)}${isStyled(node)}`),
  );
  return parts.join("|");
}

// Whether a transaction only changed text or marks inside text blocks, the common case while
// typing. Conservative: any other step counts as a possible structure change.
export function changesTextOnly(tr: Transaction): boolean {
  return tr.steps.every((step, index) => {
    if (step instanceof AddMarkStep || step instanceof RemoveMarkStep) return true;
    if (!(step instanceof ReplaceStep)) return false;
    const doc = tr.docs[index];
    if (!doc) return false;
    const { from, to, slice } = step;
    const $from = doc.resolve(from);
    if (!$from.parent.inlineContent || !$from.sameParent(doc.resolve(to))) return false;
    if (slice.openStart !== 0 || slice.openEnd !== 0) return false;
    let inline = true;
    slice.content.forEach((node) => {
      inline &&= node.isInline;
    });
    return inline;
  });
}

const EXCERPT_LENGTH = 48;

// A short text for the row: the block's text, or a theme block's first text prop.
export function blockExcerpt(node: PMNode, registry: BlockRegistry): string {
  const schema = registry.get(node.type.name);
  if (schema && !node.isAtom) return "";
  const text = (
    schema ? summary(schema, node.attrs) : node.textBetween(0, node.content.size, " ", " ")
  ).trim();
  return text.length > EXCERPT_LENGTH ? `${text.slice(0, EXCERPT_LENGTH - 1).trimEnd()}…` : text;
}

export function blockExcerpts(doc: PMNode, registry: BlockRegistry): Map<string, string> {
  const excerpts = new Map<string, string>();
  walk(doc, registry, (node, path, _level, container) => {
    if (!container) excerpts.set(keyOf(node.attrs.id, path), blockExcerpt(node, registry));
  });
  return excerpts;
}

export function countBlocks(doc: PMNode, registry: BlockRegistry): number {
  let count = 0;
  walk(doc, registry, () => count++);
  return count;
}

// Document position before the block at `path`, or null when the path no longer exists.
export function posAtPath(doc: PMNode, path: readonly number[]): number | null {
  let pos = 0;
  let node = doc;
  for (const [depth, index] of path.entries()) {
    if (index >= node.childCount) return null;
    if (depth > 0) pos += 1;
    for (let i = 0; i < index; i++) pos += node.child(i).nodeSize;
    node = node.child(index);
  }
  return pos;
}

export type TreeRow = { node: TreeNode; setSize: number; posInSet: number; parent: string | null };

// Rows on screen, in order: the children of collapsed containers are hidden.
export function visibleRows(tree: readonly TreeNode[], collapsed: ReadonlySet<string>): TreeRow[] {
  const rows: TreeRow[] = [];
  const add = (nodes: readonly TreeNode[], parent: string | null) =>
    nodes.forEach((node, index) => {
      rows.push({ node, setSize: nodes.length, posInSet: index + 1, parent });
      if (node.container && !collapsed.has(node.key)) add(node.children, node.key);
    });
  add(tree, null);
  return rows;
}

// The containers to collapse so that only the branch of `key` stays open (Gutenberg's Alt+L in the
// list view): every container but the ancestors of that block and the block itself.
export function collapseOthers(tree: readonly TreeNode[], key: string): Set<string> {
  const collapsed = new Set<string>();
  const visit = (nodes: readonly TreeNode[]): boolean => {
    let onPath = false;
    for (const node of nodes) {
      const inside = node.key === key || visit(node.children);
      if (node.container && !inside) collapsed.add(node.key);
      onPath ||= inside;
    }
    return onPath;
  };
  visit(tree);
  return collapsed;
}

const startsWith = (path: readonly number[], prefix: readonly number[]) =>
  prefix.length <= path.length && prefix.every((index, depth) => path[depth] === index);

// Moves the block at `from` before or after the block at `to` (list view drag and drop), as one
// transaction: the same node is deleted and inserted, so its id and its children's ids are kept.
// Null when the schema does not allow the block there or when nothing would change.
export function moveBlockToTransaction(
  state: EditorState,
  from: readonly number[],
  to: readonly number[],
  side: "before" | "after",
): Transaction | null {
  const { doc } = state;
  if (startsWith(to, from)) return null;
  const start = posAtPath(doc, from);
  const target = posAtPath(doc, to);
  const node = start === null ? null : doc.nodeAt(start);
  const targetNode = target === null ? null : doc.nodeAt(target);
  if (start === null || target === null || !node || !targetNode) return null;
  const at = side === "before" ? target : target + targetNode.nodeSize;
  if (at === start || at === start + node.nodeSize) return null;

  const $at = doc.resolve(at);
  if (!$at.parent.canReplaceWith($at.index(), $at.index(), node.type)) return null;
  const $start = doc.resolve(start);
  const sameParent = $start.sameParent($at);
  if (!sameParent && !$start.parent.canReplace($start.index(), $start.index() + 1)) return null;

  const tr = state.tr.delete(start, start + node.nodeSize);
  const insert = tr.mapping.map(at);
  tr.insert(insert, node);
  return tr.setSelection(NodeSelection.create(tr.doc, insert)).scrollIntoView();
}
