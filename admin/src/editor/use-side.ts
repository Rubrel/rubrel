import type { Editor } from "@tiptap/core";
import { useEffect, useRef, useState } from "react";
import { editingStarted } from "./current-block";
import { OPEN_ENTRY_EVENT } from "./editor-chords";

// Spec: ADR-0037: the sidebar's two tabs, the entry's and the block's.
const SIDE_KEY = "rubrel.editor.side";
export type Side = "entry" | "block";

// The sidebar's tab as editors last chose it; the entry's, where none was chosen.
function startingSide(): Side {
  try {
    return localStorage.getItem(SIDE_KEY) === "block" ? "block" : "entry";
  } catch {
    return "entry";
  }
}

function rememberSide(side: Side) {
  try {
    localStorage.setItem(SIDE_KEY, side);
  } catch {
    // The choice is not kept.
  }
}

// Which tab is on show, and the ways the tab changes: by hand, with the caret, and at the host's request.
export function useSide(
  editor: Editor | null,
  hasEntry: boolean,
  open: boolean,
  setOpen: (open: boolean) => void,
) {
  const [side, setSide] = useState<Side>(startingSide);
  const chooseSide = (next: Side) => {
    setSide(next);
    rememberSide(next);
  };
  // Working in the text brings the block's tab, without moving the focus out of the text. The tab chosen
  // by hand is kept where the caret stays in its block, and while typing in the entry's fields.
  const caret = useRef<number | null>(null);
  useEffect(() => {
    if (!editor || !hasEntry) return;
    const follow = () => {
      const { selection } = editor.state;
      const block =
        editingStarted(editor.state) && selection.$from.depth > 0 ? selection.$from.before(1) : null;
      if (block === caret.current) return;
      caret.current = block;
      if (block !== null && !document.activeElement?.closest(".rubrel-entry-panel")) setSide("block");
    };
    editor.on("selectionUpdate", follow);
    return () => void editor.off("selectionUpdate", follow);
  }, [editor, hasEntry]);
  // Opens the sidebar on the entry's tab, then puts the focus on the first field that needs attention or
  // on the tab.
  const openEntry = (invalid: boolean) => {
    if (!hasEntry) return;
    if (!open) setOpen(true);
    setSide("entry");
    const focus = () => {
      const target =
        (invalid && document.querySelector<HTMLElement>(".rubrel-entry-panel [aria-invalid='true']")) ||
        document.querySelector<HTMLElement>("[data-side-tab='entry']");
      // A dialog that has just closed gives the focus back to its opener: the request comes after it.
      if (target && !document.activeElement?.closest(".rubrel-entry-panel")) target.focus();
    };
    // The sidebar and its fields come with the next renders.
    for (const delay of [0, 120, 300]) setTimeout(focus, delay);
  };
  const asked = useRef(openEntry);
  useEffect(() => {
    asked.current = openEntry;
  });
  useEffect(() => {
    if (!hasEntry) return;
    const onAsk = (event: Event) =>
      asked.current((event as CustomEvent<{ invalid?: boolean }>).detail?.invalid === true);
    window.addEventListener(OPEN_ENTRY_EVENT, onAsk);
    return () => window.removeEventListener(OPEN_ENTRY_EVENT, onAsk);
  }, [hasEntry]);
  return { side, chooseSide, openEntry };
}
