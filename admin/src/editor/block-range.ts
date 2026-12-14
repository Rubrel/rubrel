import { Extension } from "@tiptap/core";
import { Fragment, type Node as PMNode, type ResolvedPos } from "@tiptap/pm/model";
import {
  NodeSelection,
  Plugin,
  PluginKey,
  Selection,
  TextSelection,
  type EditorState,
} from "@tiptap/pm/state";
import { Decoration } from "@tiptap/pm/view";
import type { BlockAction } from "./block-actions";
import type { BlockRegistry } from "./registry";

// Several sibling blocks selected at once (Gutenberg's multi-selection). The model is the native
// text selection: when it starts in one block and ends in another, the blocks it spans inside
// their closest common container form the range. Shift+click and Shift+arrows extend it as text
// selections always did; typing, copy and paste keep their native behavior; the range is drawn
// with decorations and the block actions read it from here. No custom Selection class: undo,
// collaboration and clipboard code see a plain TextSelection.
export type BlockRange = {
  // Document positions before the first block and after the last one.
  from: number;
  to: number;
  // Depth of the container the blocks sit in (0 for the page).
  depth: number;
  parent: PMNode;
  // Index of the first block in the container, and one past the last.
  startIndex: number;
  endIndex: number;
};

// A container blocks can be moved in: the page, or a registered block with content.
// A node whose children are blocks: the page, or a registered block whose content is "blocks" or
// a list of block types. Tables (rows and cells) and buttons (inline label) hold no blocks.
export function isBlockContainer(node: PMNode, registry: BlockRegistry): boolean {
  if (node.type.name === "doc") return true;
  const content = registry.get(node.type.name)?.["x-rubrel"].content;
  return content === "blocks" || typeof content === "object";
}

function rangeBetween($from: ResolvedPos, $to: ResolvedPos, registry: BlockRegistry): BlockRange | null {
  const range = $from.blockRange($to, (node) => isBlockContainer(node, registry));
  if (!range || range.endIndex - range.startIndex < 2) return null;
  return {
    from: range.start,
    to: range.end,
    depth: range.depth,
    parent: range.parent,
    startIndex: range.startIndex,
    endIndex: range.endIndex,
  };
}

// The blocks the selection spans, when there are at least two; null for a cursor, a selection
// inside one block or a selected node. Lot A's group action wraps exactly this range.
export function selectedBlockRange(state: EditorState, registry: BlockRegistry): BlockRange | null {
  const { selection } = state;
  if (selection.empty || selection instanceof NodeSelection) return null;
  return rangeBetween(selection.$from, selection.$to, registry);
}

// Positions of each block of the range, in order.
export function blocksOfRange(range: BlockRange): { pos: number; node: PMNode }[] {
  const blocks = [];
  let pos = range.from;
  for (let index = range.startIndex; index < range.endIndex; index++) {
    const node = range.parent.child(index);
    blocks.push({ pos, node });
    pos += node.nodeSize;
  }
  return blocks;
}

// Selects the sibling blocks from the one at `first` to the one at `last` (list view, Shift+click),
// as a text selection from the start of the first to the end of the last. Text positions only:
// a block without text at either end (a theme block) is left out of the range at that end.
export function selectBlocks(state: Pick<EditorState, "doc">, first: number, last: number): Selection | null {
  const [a, b] = first <= last ? [first, last] : [last, first];
  const end = b + (state.doc.nodeAt(b)?.nodeSize ?? 0);
  const start = Selection.findFrom(state.doc.resolve(a), 1, true);
  const stop = Selection.findFrom(state.doc.resolve(end), -1, true);
  if (!start || !stop || stop.from < start.from) return null;
  return first <= last
    ? TextSelection.create(state.doc, start.from, stop.from)
    : TextSelection.create(state.doc, stop.from, start.from);
}

export function rangeDecorations(range: BlockRange): Decoration[] {
  return blocksOfRange(range).map(({ pos, node }) =>
    Decoration.node(pos, pos + node.nodeSize, { class: "rubrel-current-block rubrel-range-block" }),
  );
}

// Removes the blocks of the range. When they are all the container's children and it may not be
// empty, the smallest valid content takes their place (an empty paragraph on the page).
export function removeBlockRangeTransaction(state: EditorState, registry: BlockRegistry) {
  const range = selectedBlockRange(state, registry);
  if (!range) return null;
  const { parent, startIndex, endIndex } = range;
  let fill = Fragment.empty;
  if (!parent.canReplace(startIndex, endIndex)) {
    const made = parent.type.contentMatch.fillBefore(Fragment.empty, true);
    if (!made || !parent.canReplace(startIndex, endIndex, made)) return null;
    fill = made;
  }
  const tr = state.tr.replaceWith(range.from, range.to, fill);
  return tr.setSelection(Selection.near(tr.doc.resolve(range.from))).scrollIntoView();
}

// Actions on a range of blocks. Moving a range is the core move up and down (move-block.ts).
export const RANGE_BLOCK_ACTIONS: readonly BlockAction[] = [
  {
    id: "blocks.remove",
    label: "editor.range.remove",
    icon: "trash-2",
    group: "toolbar",
    contextual: true,
    range: true,
    enabled: ({ editor, registry }) => removeBlockRangeTransaction(editor.state, registry) !== null,
    run: ({ editor, registry }) => {
      const tr = removeBlockRangeTransaction(editor.state, registry);
      if (!tr) return false;
      editor.view.dispatch(tr);
      editor.commands.focus();
      return true;
    },
  },
];

// Escape collapses a range back to the cursor, where the selection's head is.
export function blockRangeExtension(registry: BlockRegistry) {
  return Extension.create({
    name: "blockRange",
    addProseMirrorPlugins() {
      return [
        new Plugin({
          key: new PluginKey("blockRange"),
          props: {
            handleKeyDown(view, event) {
              if (event.key !== "Escape" || !selectedBlockRange(view.state, registry)) return false;
              const { $head } = view.state.selection;
              view.dispatch(view.state.tr.setSelection(TextSelection.near($head)));
              return true;
            },
          },
        }),
      ];
    },
  });
}
