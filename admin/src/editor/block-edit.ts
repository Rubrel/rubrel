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

// Lot A: duplicate, insert before and after, copy and remove, modelled on the WordPress block editor.
// Every transaction checks the change against the schema (ProseMirror content expressions, derived
// from x-rubrel.content), so a container never ends up with too many or too few children.

const ID = "id";

// A copy of a block whose identified nodes have no id: the unique-id extension gives them new ones.
// Clearing them here matters: it only renews an id that is duplicated within the changed range.
export function withoutIds(node: PMNode): PMNode {
  const content: PMNode[] = [];
  node.content.forEach((child) => content.push(child.isText ? child : withoutIds(child)));
  const attrs = ID in node.attrs ? { ...node.attrs, [ID]: null } : node.attrs;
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
export function duplicateTransaction(state: EditorState, block: BlockTarget): Transaction | null {
  const node = blockNode(state, block);
  const copy = node && withoutIds(node);
  if (!copy || !parentOf(state, block).canReplaceWith(block.index + 1, block.index + 1, copy.type))
    return null;
  return follow(state.tr.insert(block.start + block.size, copy), state, block.size);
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

// Puts the block on the clipboard as ProseMirror writes a copy: pasting it creates the same block,
// and the unique-id extension gives the pasted nodes new ids.
export function copyBlock(editor: Editor, block: BlockTarget): boolean {
  const slice = editor.state.doc.slice(block.start, block.start + block.size);
  const { dom, text } = editor.view.serializeForClipboard(slice);
  const blob = (type: string, data: string) => new Blob([data], { type });
  void navigator.clipboard
    ?.write([
      new ClipboardItem({
        "text/html": blob("text/html", dom.innerHTML),
        "text/plain": blob("text/plain", text),
      }),
    ])
    .catch(() => undefined);
  editor.commands.focus();
  return true;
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
  {
    id: "block.copy",
    label: "editor.action.copy",
    icon: "⧉",
    group: "edit",
    enabled: () => true,
    run: ({ editor, block }) => copyBlock(editor, block),
  },
  transactionAction(
    {
      id: "block.duplicate",
      label: "editor.action.duplicate",
      icon: "⿻",
      group: "edit",
      shortcut: "Mod-Shift-d",
    },
    duplicateTransaction,
  ),
  transactionAction(
    {
      id: "block.insertBefore",
      label: "editor.action.insertBefore",
      icon: "↥",
      group: "insert",
      shortcut: "Mod-Alt-t",
    },
    (state, block) => insertTransaction(state, block, "before"),
  ),
  transactionAction(
    {
      id: "block.insertAfter",
      label: "editor.action.insertAfter",
      icon: "↧",
      group: "insert",
      shortcut: "Mod-Alt-y",
    },
    (state, block) => insertTransaction(state, block, "after"),
  ),
  transactionAction(
    {
      id: "block.remove",
      label: "editor.action.remove",
      icon: "⌫",
      group: "remove",
      shortcut: "Shift-Alt-z",
      aliases: ["Access-z"],
      range: true,
    },
    removeTransaction,
  ),
];
