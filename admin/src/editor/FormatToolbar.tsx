import type { Editor } from "@tiptap/core";
import type { Transaction } from "@tiptap/pm/state";
import { useEditorState } from "@tiptap/react";
import { useCallback, useEffect, useState } from "react";
import { isEditingLink, linkAtCaret, setLinkEditing } from "./formatting";
import { CONTROLS } from "./controls-module";
import type { BlockRegistry } from "./registry";

const GAP = 8;

// Puts a floating element below the selection, or above it when there is no room below: it never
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
      // Below the text, away from the block toolbar above the block; above it at the screen's foot.
      const below = Math.max(start.bottom, end.bottom) + GAP;
      const above = Math.min(start.top, end.top) - element.offsetHeight - GAP;
      const y = below + element.offsetHeight <= window.innerHeight - GAP || above < GAP ? below : above;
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

// A caret placed in a link (a click, the arrow keys), not typed there, shows the link's preview.
// Its address, or null: a new address (the caret moved to another link) shows that link.
function useLinkPreview(editor: Editor): string | null {
  const [preview, setPreview] = useState<string | null>(null);
  useEffect(() => {
    const onTransaction = ({ transaction }: { transaction: Transaction }) => {
      if (transaction.docChanged) setPreview(null);
      else if (transaction.selectionSet) setPreview(linkAtCaret(editor.state));
    };
    const onBlur = () => setPreview(null);
    editor.on("transaction", onTransaction);
    editor.on("blur", onBlur);
    return () => {
      editor.off("transaction", onTransaction);
      editor.off("blur", onBlur);
    };
  }, [editor]);
  return preview;
}

// The link popover, next to the selected text, or the preview of the link under the caret. The
// formatting buttons themselves are in the block toolbar (TextControls), as in Gutenberg.
export function FormatToolbar({ editor, registry }: { editor: Editor; registry: BlockRegistry }) {
  const editingLink = useEditorState({
    editor,
    selector: ({ editor: current }) => isEditingLink(current.state),
  });
  const preview = useLinkPreview(editor);
  const closeLink = useCallback(() => setLinkEditing(editor, false), [editor]);
  const [floating, setFloating] = useState<HTMLDivElement | null>(null);
  const controls = CONTROLS.use();
  useFollowSelection(editor, editingLink || preview !== null ? floating : null);
  if ((!editingLink && preview === null) || !controls) return null;
  const { LinkPopover, LinkPreview } = controls;
  return (
    <div ref={setFloating} className="rubrel-format fixed top-0 left-0 z-40 opacity-0">
      {editingLink ? (
        <LinkPopover editor={editor} registry={registry} close={closeLink} />
      ) : (
        <LinkPreview
          editor={editor}
          registry={registry}
          href={preview ?? ""}
          edit={() => setLinkEditing(editor, true)}
        />
      )}
    </div>
  );
}
