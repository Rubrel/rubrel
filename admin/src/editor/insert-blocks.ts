import type { Editor } from "@tiptap/core";
import { Fragment, type Node, type ResolvedPos } from "@tiptap/pm/model";
import { NodeSelection, TextSelection, type EditorState, type Transaction } from "@tiptap/pm/state";
import { locateBlock } from "./move-block";
import type { BlockRegistry } from "./registry";
import { firstTextblock } from "./text-cursor";
import type { BlockDocument } from "./types";

// "current": next to the block the toolbar shows; "end": at the end of the document.
export type InsertAt = "current" | "end";

// A copy without block ids, so the unique-id extension gives every inserted block a new one.
export function withoutIds(block: BlockDocument): BlockDocument {
  const copy: BlockDocument = { ...block };
  if (block.attrs)
    copy.attrs = Object.fromEntries(Object.entries(block.attrs).filter(([key]) => key !== "id"));
  if (block.content) copy.content = block.content.map(withoutIds);
  return copy;
}

const isEmptyParagraph = (node: Node | null) => node?.type.name === "paragraph" && node.content.size === 0;

// Whether the fragment can replace `replaced` children of the parent from this position.
function fits($pos: ResolvedPos, replaced: number, fragment: Fragment): boolean {
  const index = $pos.index();
  return $pos.parent.canReplace(index, index + replaced, fragment);
}

// Where inserted blocks go, like Gutenberg: in place of an empty paragraph; otherwise after the
// block, inside its container when the container accepts them, else after the container.
export function insertionRange(
  state: EditorState,
  registry: BlockRegistry,
  fragment: Fragment,
  at: InsertAt = "current",
): { from: number; to: number } | null {
  const { doc } = state;
  const last = doc.lastChild;
  const block =
    at === "end"
      ? last && { start: doc.content.size - last.nodeSize, size: last.nodeSize }
      : locateBlock(state, registry);
  if (!block) return null;
  if (isEmptyParagraph(doc.nodeAt(block.start)) && fits(doc.resolve(block.start), 1, fragment)) {
    return { from: block.start, to: block.start + block.size };
  }
  let $pos = doc.resolve(block.start + block.size);
  while (!fits($pos, 0, fragment)) {
    if ($pos.depth === 0) return null;
    $pos = doc.resolve($pos.after());
  }
  return { from: $pos.pos, to: $pos.pos };
}

// Inserts blocks (one block or a pattern) and puts the cursor in the first inserted text block, or
// selects the inserted block when it has no text (a theme block, a divider). Content the editor
// schema rejects throws, with ProseMirror's reason.
export function insertTransaction(
  state: EditorState,
  registry: BlockRegistry,
  content: readonly BlockDocument[],
  at: InsertAt = "current",
): Transaction | null {
  const nodes = content.map((block) => state.schema.nodeFromJSON(withoutIds(block)));
  nodes.forEach((node) => node.check());
  const fragment = Fragment.fromArray(nodes);
  const range = insertionRange(state, registry, fragment, at);
  if (!range) return null;
  const tr = state.tr.replaceWith(range.from, range.to, fragment);
  const text = firstTextblock(tr.doc, range.from, range.from + fragment.size);
  tr.setSelection(
    text === null ? NodeSelection.create(tr.doc, range.from) : TextSelection.create(tr.doc, text),
  );
  return tr.scrollIntoView();
}

export function insertBlocks(
  editor: Editor,
  registry: BlockRegistry,
  content: readonly BlockDocument[],
  at: InsertAt = "current",
): boolean {
  const tr = insertTransaction(editor.state, registry, content, at);
  if (tr) editor.view.dispatch(tr);
  editor.view.focus();
  return tr !== null;
}
