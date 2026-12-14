import { undo, redo } from "@tiptap/pm/history";
import { NodeSelection, Selection } from "@tiptap/pm/state";
import { editingStarted, startEditing } from "./current-block";
import { INLINE_EDIT } from "./inline-text";
import type { RegionHost } from "./theme-views";

// What the editable regions of a block, plain and rich, do to the editor's document.

export function caretToEnd(element: HTMLElement) {
  const range = document.createRange();
  range.selectNodeContents(element);
  range.collapse(false);
  const selection = getSelection();
  selection?.removeAllRanges();
  selection?.addRange(range);
}

export function selectBlock(host: RegionHost): number | undefined {
  const pos = host.getPos();
  if (pos === undefined) return undefined;
  const { state } = host.view;
  const there = state.selection instanceof NodeSelection && state.selection.from === pos;
  if (!there || !editingStarted(state)) {
    const tr = there ? state.tr : state.tr.setSelection(NodeSelection.create(state.doc, pos));
    host.view.dispatch(startEditing(tr));
  }
  return pos;
}

export function commit(host: RegionHost, prop: string, value: unknown) {
  const pos = host.getPos();
  const node = pos === undefined ? null : host.view.state.doc.nodeAt(pos);
  if (pos === undefined || !node || JSON.stringify(node.attrs[prop]) === JSON.stringify(value)) return;
  const tr = host.view.state.tr.setNodeMarkup(pos, undefined, { ...node.attrs, [prop]: value });
  host.view.dispatch(tr.setMeta(INLINE_EDIT, pos));
}

// Enter: the next region of the block, then out of the block, to what follows it.
export function next(host: RegionHost, element: HTMLElement) {
  const regions = [
    ...(element.closest("[data-block]")?.querySelectorAll<HTMLElement>("[data-rubrel-region]") ?? []),
  ];
  const following = regions[regions.indexOf(element) + 1];
  if (following) {
    following.focus();
    caretToEnd(following);
    return;
  }
  const pos = selectBlock(host);
  const node = pos === undefined ? null : host.view.state.doc.nodeAt(pos);
  if (pos === undefined || !node) return;
  const { state } = host.view;
  const after = Selection.findFrom(state.doc.resolve(pos + node.nodeSize), 1);
  if (after) host.view.dispatch(state.tr.setSelection(after).scrollIntoView());
  host.view.focus();
}

// Escape: back to the block itself, selected, with the editor's keys.
export function leave(host: RegionHost) {
  selectBlock(host);
  host.view.focus();
}

export function history(host: RegionHost, action: "undo" | "redo") {
  (action === "undo" ? undo : redo)(host.view.state, host.view.dispatch);
}
