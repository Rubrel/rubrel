import { Extension } from "@tiptap/core";
import { NodeSelection, TextSelection, type EditorState, type Transaction } from "@tiptap/pm/state";
import type { BlockRegistry } from "./registry";

declare module "@tiptap/core" {
  interface Commands<ReturnType> {
    moveBlock: {
      // Moves the current block before its previous sibling or after its next one, inside
      // the same container. The keyboard and button alternative to dragging (WCAG 2.5.7).
      moveBlock: (direction: "up" | "down") => ReturnType;
    };
  }
}

type Located = { start: number; size: number; index: number; parentDepth: number };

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
  const { $from } = selection;
  for (let depth = $from.depth; depth > 0; depth--) {
    const parent = $from.node(depth - 1);
    if (depth === 1 || registry.get(parent.type.name)) {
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
  const siblingIndex = direction === "up" ? block.index - 1 : block.index + 1;
  const sibling = siblingIndex >= 0 && siblingIndex < parent.childCount ? parent.child(siblingIndex) : null;
  if (!sibling) return null;

  const node = state.doc.slice(block.start, block.start + block.size).content;
  const target = direction === "up" ? block.start - sibling.nodeSize : block.start + sibling.nodeSize;
  const tr = state.tr.delete(block.start, block.start + block.size).insert(target, node);
  const offset = state.selection.from - block.start;
  const selection =
    state.selection instanceof NodeSelection
      ? NodeSelection.create(tr.doc, target)
      : TextSelection.near(tr.doc.resolve(target + offset));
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
    addKeyboardShortcuts() {
      return {
        "Alt-Shift-ArrowUp": () => this.editor.commands.moveBlock("up"),
        "Alt-Shift-ArrowDown": () => this.editor.commands.moveBlock("down"),
      };
    },
  });
}
