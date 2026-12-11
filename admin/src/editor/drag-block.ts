import type { Editor } from "@tiptap/core";
import { NodeSelection } from "@tiptap/pm/state";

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
