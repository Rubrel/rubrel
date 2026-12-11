import { Extension, type Editor } from "@tiptap/core";
import { NodeSelection, Plugin, PluginKey } from "@tiptap/pm/state";
import { dropPoint } from "@tiptap/pm/transform";
import { selectBlocks } from "./block-range";

// Starts dragging the block at `start` with ProseMirror's own drop handling: on drop, ProseMirror
// deletes the current selection (this block) and inserts it where the drop cursor shows.
export function startBlockDrag(editor: Editor, start: number, data: DataTransfer): void {
  const { view } = editor;
  const selection = NodeSelection.create(view.state.doc, start);
  view.dispatch(view.state.tr.setSelection(selection));
  data.effectAllowed = "move";
  data.setData("text/plain", selection.node.textContent);
  const dom = view.nodeDOM(start);
  if (dom instanceof HTMLElement) data.setDragImage(dom, 0, 0);
  view.dragging = { slice: selection.content(), move: true };
}

// Several selected blocks being dragged (K3, G40). ProseMirror would delete the selected text, which
// covers only part of the first and last blocks, so the drop handler below moves the whole blocks.
let draggedRange: { from: number; to: number } | null = null;

export function startBlocksDrag(editor: Editor, from: number, to: number, data: DataTransfer): void {
  const { view } = editor;
  const slice = view.state.doc.slice(from, to);
  data.effectAllowed = "move";
  data.setData("text/plain", slice.content.textBetween(0, slice.content.size, "\n\n"));
  const dom = view.nodeDOM(from);
  if (dom instanceof HTMLElement) data.setDragImage(dom, 0, 0);
  view.dragging = { slice, move: true };
  draggedRange = { from, to };
}

export const blockDragExtension = Extension.create({
  name: "blockDrag",
  addProseMirrorPlugins() {
    return [
      new Plugin({
        key: new PluginKey("blockDrag"),
        props: {
          handleDrop(view, event, slice, moved) {
            const range = draggedRange;
            draggedRange = null;
            if (!range || !moved) return false;
            const hit = view.posAtCoords({ left: event.clientX, top: event.clientY });
            const target = hit && dropPoint(view.state.doc, hit.pos, slice);
            // Dropped on the blocks themselves, or where they may not go: nothing moves.
            if (target === null || !hit || (target > range.from && target < range.to)) return true;
            const tr = view.state.tr.delete(range.from, range.to);
            const pos = tr.mapping.map(target);
            const $pos = tr.doc.resolve(pos);
            if (!$pos.parent.canReplace($pos.index(), $pos.index(), slice.content)) return true;
            tr.insert(pos, slice.content);
            const last = pos + slice.content.size - (slice.content.lastChild?.nodeSize ?? 0);
            const selection = selectBlocks(tr, pos, last);
            if (selection) tr.setSelection(selection);
            view.focus();
            view.dispatch(tr.setMeta("uiEvent", "drop"));
            return true;
          },
          handleDOMEvents: {
            dragend: () => {
              draggedRange = null;
              return false;
            },
          },
        },
      }),
    ];
  },
});
