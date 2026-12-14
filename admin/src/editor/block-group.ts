import { NodeRange } from "@tiptap/pm/model";
import { NodeSelection, Selection, type EditorState, type Transaction } from "@tiptap/pm/state";
import { findWrapping } from "@tiptap/pm/transform";
import type { BlockAction, BlockTarget } from "./block-actions";
import { blockNode, transactionAction } from "./block-edit";

// Lot A: group and ungroup. Both keep the existing nodes, so the blocks keep their ids; only the
// new section gets one.

// The block type a group wraps its blocks in.
export const GROUP_TYPE = "section";
// Containers whose children can be put back in their parent.
const UNGROUPABLE = new Set(["section", "group"]);

// Wraps sibling blocks `from` to `to` (inclusive, indexes in their container; the current block
// by default, or a multi-selection) into a section, if the schema allows it there.
export function groupTransaction(
  state: EditorState,
  block: BlockTarget,
  from = block.index,
  to = block.index,
): Transaction | null {
  const $start = state.doc.resolve(block.start);
  const parent = $start.parent;
  const type = state.schema.nodes[GROUP_TYPE];
  if (!type || from < 0 || to >= parent.childCount) return null;
  const inside = $start.start();
  let start = inside;
  for (let index = 0; index < from; index++) start += parent.child(index).nodeSize;
  let end = start;
  for (let index = from; index <= to; index++) end += parent.child(index).nodeSize;
  const range = new NodeRange(state.doc.resolve(start), state.doc.resolve(end), $start.depth);
  const wrapping = findWrapping(range, type);
  if (!wrapping || wrapping.length !== 1) return null;
  const tr = state.tr.wrap(range, wrapping);
  // The new section is selected, as Gutenberg selects the new group.
  return tr.setSelection(NodeSelection.create(tr.doc, start));
}

// Puts a section's or group's children in its place, and the cursor in the first of them.
export function ungroupTransaction(state: EditorState, block: BlockTarget): Transaction | null {
  const node = blockNode(state, block);
  if (!node || !UNGROUPABLE.has(node.type.name) || node.childCount === 0) return null;
  // Containers are isolating, so ProseMirror's lift refuses them: the children are moved by hand.
  if (!state.doc.resolve(block.start).parent.canReplace(block.index, block.index + 1, node.content))
    return null;
  const tr = state.tr.replaceWith(block.start, block.start + block.size, node.content);
  return tr.setSelection(Selection.near(tr.doc.resolve(block.start)));
}

export const GROUP_BLOCK_ACTIONS: readonly BlockAction[] = [
  transactionAction(
    {
      id: "block.group",
      label: "editor.action.group",
      icon: "group",
      group: "transform",
      // Gutenberg's chord (⌘G), which browsers otherwise use for "find next".
      shortcut: "Mod-g",
      range: true,
    },
    (state, block) => groupTransaction(state, block, block.index, block.index + (block.count ?? 1) - 1),
  ),
  transactionAction(
    { id: "block.ungroup", label: "editor.action.ungroup", icon: "ungroup", group: "transform" },
    ungroupTransaction,
  ),
];
