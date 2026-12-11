import type { Editor } from "@tiptap/core";
import { useEditorState } from "@tiptap/react";
import { useCallback, useEffect, useState } from "react";
import { isEditingLink, setLinkEditing } from "./formatting";
import { LinkPopover } from "./LinkPopover";
import type { BlockRegistry } from "./registry";

const GAP = 8;

// Puts a floating element above the selection, or below it when there is no room above: it never
// covers the selected text. It follows the selection, never the pointer, so the mouse can travel
// to it. Layout is read in an animation frame only, never while a key is handled.
function useFollowSelection(editor: Editor, element: HTMLElement | null) {
  useEffect(() => {
    if (!element) return;
    let frame = 0;
    const place = () => {
      frame = 0;
      if (editor.isDestroyed) return;
      const { from, to } = editor.state.selection;
      const start = editor.view.coordsAtPos(from);
      const end = editor.view.coordsAtPos(to);
      const above = Math.min(start.top, end.top) - element.offsetHeight - GAP;
      const y = above >= GAP ? above : Math.max(start.bottom, end.bottom) + GAP;
      const x = Math.max(GAP, Math.min(start.left, window.innerWidth - element.offsetWidth - GAP));
      element.style.transform = `translate(${Math.round(x)}px, ${Math.round(y)}px)`;
      // Transparent, not hidden, until placed: the link field can take focus at once.
      element.style.opacity = "1";
    };
    const schedule = () => {
      frame ||= requestAnimationFrame(place);
    };
    const events = ["scroll", "resize"] as const;
    schedule();
    editor.on("transaction", schedule);
    events.forEach((name) => window.addEventListener(name, schedule, { capture: true, passive: true }));
    return () => {
      cancelAnimationFrame(frame);
      editor.off("transaction", schedule);
      events.forEach((name) => window.removeEventListener(name, schedule, { capture: true }));
    };
  }, [editor, element]);
}

// The link popover, next to the selected text. The formatting buttons themselves are in the block
// toolbar (TextControls), as in Gutenberg.
export function FormatToolbar({ editor, registry }: { editor: Editor; registry: BlockRegistry }) {
  const editingLink = useEditorState({
    editor,
    selector: ({ editor: current }) => isEditingLink(current.state),
  });
  const closeLink = useCallback(() => setLinkEditing(editor, false), [editor]);
  const [floating, setFloating] = useState<HTMLDivElement | null>(null);
  useFollowSelection(editor, editingLink ? floating : null);
  if (!editingLink) return null;
  return (
    <div ref={setFloating} className="rubrel-format fixed top-0 left-0 z-40 opacity-0">
      <LinkPopover editor={editor} registry={registry} close={closeLink} />
    </div>
  );
}
