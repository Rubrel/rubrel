import type { Editor } from "@tiptap/core";
import { NodeSelection, Selection } from "@tiptap/pm/state";
import { useEffect, useState } from "react";
import type { BlockMenuRequest } from "./BlockMenu";

// K3 (G32): a right-click on a block opens its block menu, as Gutenberg does, and so does Shift+F10
// (or the context menu key) in the text. Shift+right-click keeps the browser's own menu (spelling,
// the browser's copy and paste).
export function useBlockContextMenu(editor: Editor | null) {
  const [request, setRequest] = useState<BlockMenuRequest | null>(null);
  useEffect(() => {
    if (!editor) return;
    const { view } = editor;
    const returnFocus = () => view.focus();
    // The block under the pointer becomes the current one, unless it is already in the selection
    // (a multi-selection stays whole). The browser has already put the caret in text it clicked.
    const selectAt = (x: number, y: number) => {
      const hit = view.posAtCoords({ left: x, top: y });
      const { selection, doc } = view.state;
      if (!hit || (hit.pos >= selection.from && hit.pos <= selection.to)) return;
      const node = hit.inside >= 0 ? doc.nodeAt(hit.inside) : null;
      const target =
        node?.isAtom && NodeSelection.isSelectable(node)
          ? NodeSelection.create(doc, hit.inside)
          : Selection.near(doc.resolve(hit.pos));
      view.dispatch(view.state.tr.setSelection(target));
    };
    const atCaret = () => {
      const { top, bottom, left } = view.coordsAtPos(view.state.selection.from);
      return { x: left, y: Math.max(top, bottom) };
    };
    const onContextMenu = (event: MouseEvent) => {
      if (event.shiftKey) return;
      event.preventDefault();
      // A context menu key gives no pointer position: the menu opens at the caret.
      const fromKey = event.clientX === 0 && event.clientY === 0;
      if (!fromKey) selectAt(event.clientX, event.clientY);
      setRequest({ ...(fromKey ? atCaret() : { x: event.clientX, y: event.clientY }), returnFocus });
    };
    const onKeyDown = (event: KeyboardEvent) => {
      if (event.key !== "F10" || !event.shiftKey || event.altKey || event.ctrlKey || event.metaKey) return;
      event.preventDefault();
      setRequest({ ...atCaret(), returnFocus });
    };
    view.dom.addEventListener("contextmenu", onContextMenu);
    view.dom.addEventListener("keydown", onKeyDown);
    return () => {
      view.dom.removeEventListener("contextmenu", onContextMenu);
      view.dom.removeEventListener("keydown", onKeyDown);
    };
  }, [editor]);
  return [request, setRequest] as const;
}
