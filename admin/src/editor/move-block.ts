import { Extension } from "@tiptap/core";
import { NodeSelection, TextSelection, type EditorState, type Transaction } from "@tiptap/pm/state";
import { selectedBlockRange } from "./block-range";
import type { BlockRegistry } from "./registry";
import { holdsBlocks } from "./schema";

declare module "@tiptap/core" {
  interface Commands<ReturnType> {
    moveBlock: {
      // Moves the current block before its previous sibling or after its next one, inside
      // the same container. The keyboard and button alternative to dragging (WCAG 2.5.7).
      moveBlock: (direction: "up" | "down") => ReturnType;
    };
  }
}

// `count` is set when several sibling blocks are selected (block-range.ts): the located block is the
// first of them, and the actions that support ranges act on all of them.
type Located = { start: number; size: number; index: number; parentDepth: number; count?: number };

// The block to move: a selected node, or the innermost ancestor of the cursor whose parent is
// the document or a registered container (a paragraph in a column, a whole list in the page).
export function locateBlock(state: EditorState, registry: BlockRegistry): Located | null {
  const { selection } = state;
  if (selection instanceof NodeSelection) {
    const $pos = selection.$from;
    return {
      start: selection.from,
      size: selection.node.nodeSize,
      index: $pos.index(),
      parentDepth: $pos.depth,
    };
  }
  const range = selectedBlockRange(state, registry);
  if (range) {
    return {
      start: range.from,
      size: range.parent.child(range.startIndex).nodeSize,
      index: range.startIndex,
      parentDepth: range.depth,
      count: range.endIndex - range.startIndex,
    };
  }
  const { $from } = selection;
  for (let depth = $from.depth; depth > 0; depth--) {
    const parent = $from.node(depth - 1);
    if (depth === 1 || holdsBlocks(registry.get(parent.type.name))) {
      return {
        start: $from.before(depth),
        size: $from.node(depth).nodeSize,
        index: $from.index(depth - 1),
        parentDepth: depth - 1,
      };
    }
  }
  return null;
}

export function moveBlockTransaction(
  state: EditorState,
  registry: BlockRegistry,
  direction: "up" | "down",
): Transaction | null {
  const block = locateBlock(state, registry);
  if (!block) return null;
  const parent = state.selection.$from.node(block.parentDepth);
  const count = block.count ?? 1;
  const siblingIndex = direction === "up" ? block.index - 1 : block.index + count;
  const sibling = siblingIndex >= 0 && siblingIndex < parent.childCount ? parent.child(siblingIndex) : null;
  if (!sibling) return null;

  // A range of blocks moves as one piece.
  let size = 0;
  for (let index = block.index; index < block.index + count; index++) size += parent.child(index).nodeSize;
  const node = state.doc.slice(block.start, block.start + size).content;
  const target = direction === "up" ? block.start - sibling.nodeSize : block.start + sibling.nodeSize;
  const tr = state.tr.delete(block.start, block.start + size).insert(target, node);
  // Everything in the moved blocks shifts by the same amount, so the selection keeps its shape.
  const delta = target - block.start;
  const { anchor, head } = state.selection;
  const selection =
    state.selection instanceof NodeSelection
      ? NodeSelection.create(tr.doc, target)
      : TextSelection.between(tr.doc.resolve(anchor + delta), tr.doc.resolve(head + delta));
  return tr.setSelection(selection).scrollIntoView();
}

export function moveBlockExtension(registry: BlockRegistry) {
  return Extension.create({
    name: "moveBlock",
    addCommands() {
      return {
        moveBlock:
          (direction) =>
          ({ state, dispatch }) => {
            const tr = moveBlockTransaction(state, registry, direction);
            if (!tr) return false;
            dispatch?.(tr);
            return true;
          },
      };
    },
  });
}
