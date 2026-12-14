import type { Editor } from "@tiptap/core";
import { Fragment, type Node as PMNode } from "@tiptap/pm/model";
import {
  NodeSelection,
  Selection,
  TextSelection,
  type EditorState,
  type Transaction,
} from "@tiptap/pm/state";
import type { BlockAction, BlockTarget } from "./block-actions";
import { selectBlocks } from "./block-range";

// Lot A: duplicate, insert before and after, copy and remove, modelled on the WordPress block editor.
// Every transaction checks the change against the schema (ProseMirror content expressions, derived
// from x-rubrel.content), so a container never ends up with too many or too few children.

const ID = "id";

// A copy of a block whose identified nodes have no id: the unique-id extension gives them new ones.
// Clearing them here matters: it only renews an id that is duplicated within the changed range. The
// HTML anchor is cleared too: it must stay unique on the page, so a copy never keeps it.
export function withoutIds(node: PMNode): PMNode {
  const content: PMNode[] = [];
  node.content.forEach((child) => content.push(child.isText ? child : withoutIds(child)));
  const attrs = {
    ...node.attrs,
    ...(ID in node.attrs && { [ID]: null }),
    ...("anchor" in node.attrs && { anchor: null }),
  };
  return node.type.create(attrs, Fragment.from(content), node.marks);
}

export const blockNode = (state: EditorState, block: BlockTarget) => state.doc.nodeAt(block.start);
const parentOf = (state: EditorState, block: BlockTarget) => state.doc.resolve(block.start).parent;

// Keeps a selected node selected, or the cursor at the same place, after the block moved by `offset`.
function follow(tr: Transaction, state: EditorState, offset: number): Transaction {
  const { selection } = state;
  return tr.setSelection(
    selection instanceof NodeSelection
      ? NodeSelection.create(tr.doc, selection.from + offset)
      : TextSelection.create(tr.doc, selection.anchor + offset, selection.head + offset),
  );
}

// The duplicate goes right after the block, with new ids, and takes the selection, as in Gutenberg.
// Several selected blocks are duplicated together, after the last one, and the copies are selected.
export function duplicateTransaction(state: EditorState, block: BlockTarget): Transaction | null {
  const parent = parentOf(state, block);
  const count = block.count ?? 1;
  const copies: PMNode[] = [];
  let end = block.start;
  for (let index = block.index; index < block.index + count; index++) {
    const node = parent.child(index);
    copies.push(withoutIds(node));
    end += node.nodeSize;
  }
  const after = block.index + count;
  if (!parent.canReplace(after, after, Fragment.from(copies))) return null;
  const tr = state.tr.insert(end, copies);
  if (!block.count) return follow(tr, state, block.size);
  const last = end + copies.slice(0, -1).reduce((size, node) => size + node.nodeSize, 0);
  const selection = selectBlocks(tr, end, last);
  return selection ? tr.setSelection(selection) : tr;
}

// The block a container takes by default at that place: a paragraph where text is allowed, a new
// column in columns. Returns null when the container is full.
function emptyBlock(state: EditorState, block: BlockTarget, index: number): PMNode | null {
  const parent = parentOf(state, block);
  const { paragraph } = state.schema.nodes;
  const type =
    paragraph && parent.canReplaceWith(index, index, paragraph)
      ? paragraph
      : parent.contentMatchAt(index).defaultType;
  return type && parent.canReplaceWith(index, index, type) ? type.createAndFill() : null;
}

// Inserts an empty block before or after the current one and puts the cursor in it.
export function insertTransaction(
  state: EditorState,
  block: BlockTarget,
  where: "before" | "after",
): Transaction | null {
  const after = where === "after";
  const node = emptyBlock(state, block, block.index + (after ? 1 : 0));
  if (!node) return null;
  const pos = after ? block.start + block.size : block.start;
  const tr = state.tr.insert(pos, node);
  return tr.setSelection(Selection.near(tr.doc.resolve(pos + 1)));
}

// Removes the block; the last block of a container becomes an empty paragraph instead, so the
// document stays valid. The cursor goes to the end of the previous block, or the next one.
// Several selected blocks (block.count) are removed together.
export function removeTransaction(state: EditorState, block: BlockTarget): Transaction | null {
  const parent = parentOf(state, block);
  const last = block.index + (block.count ?? 1);
  let end = block.start;
  for (let index = block.index; index < last; index++) end += parent.child(index).nodeSize;
  let tr: Transaction;
  if (parent.canReplace(block.index, last, Fragment.empty)) {
    tr = state.tr.delete(block.start, end);
  } else {
    const empty = state.schema.nodes.paragraph?.create();
    if (!empty || !parent.canReplace(block.index, last, Fragment.from(empty))) return null;
    tr = state.tr.replaceWith(block.start, end, empty);
  }
  return tr.setSelection(Selection.near(tr.doc.resolve(block.start), block.index > 0 ? -1 : 1));
}

// Runs a transaction made from the current state, then gives the text its focus back.
export function dispatch(editor: Editor, tr: Transaction | null): boolean {
  if (!tr) return false;
  // Focus first, at once: a focus that comes later (from the menu) lets the browser put its caret
  // back, and a selected container (a new section) would lose its selection.
  editor.view.focus();
  editor.view.dispatch(tr.scrollIntoView());
  // The unique-id extension then gives new nodes their ids, which loses a selected new node.
  if (tr.selection instanceof NodeSelection) editor.commands.setNodeSelection(tr.selection.from);
  return true;
}

type Make = (state: EditorState, block: BlockTarget) => Transaction | null;

// An action backed by a transaction: enabled exactly when the transaction is possible.
export function transactionAction(action: Omit<BlockAction, "enabled" | "run">, make: Make): BlockAction {
  return {
    ...action,
    enabled: ({ editor, block }) => make(editor.state, block) !== null,
    run: ({ editor, block }) => dispatch(editor, make(editor.state, block)),
  };
}

export const EDIT_BLOCK_ACTIONS: readonly BlockAction[] = [
  transactionAction(
    {
      id: "block.duplicate",
      label: "editor.action.duplicate",
      icon: "copy-plus",
      group: "edit",
      shortcut: "Mod-Shift-d",
      range: true,
    },
    duplicateTransaction,
  ),
  transactionAction(
    {
      id: "block.insertBefore",
      label: "editor.action.insertBefore",
      icon: "arrow-up",
      group: "insert",
      shortcut: "Mod-Alt-t",
    },
    (state, block) => insertTransaction(state, block, "before"),
  ),
  transactionAction(
    {
      id: "block.insertAfter",
      label: "editor.action.insertAfter",
      icon: "arrow-down",
      group: "insert",
      shortcut: "Mod-Alt-y",
    },
    (state, block) => insertTransaction(state, block, "after"),
  ),
  transactionAction(
    {
      id: "block.remove",
      label: "editor.action.remove",
      icon: "trash-2",
      group: "remove",
      shortcut: "Shift-Alt-z",
      aliases: ["Access-z"],
      range: true,
    },
    removeTransaction,
  ),
];
