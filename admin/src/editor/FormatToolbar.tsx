import type { Editor } from "@tiptap/core";
import type { Transaction } from "@tiptap/pm/state";
import { useEditorState } from "@tiptap/react";
import { useCallback, useEffect, useRef, useState } from "react";
import { isEditingLink, linkAtCaret, setLinkEditing } from "./formatting";
import { CONTROLS } from "./controls-module";
import { useFloating } from "./floating";
import type { BlockRegistry } from "./registry";

// The box of the selected text, which the link popover goes under (or above), never over.
function selectionBox(editor: Editor) {
  if (editor.isDestroyed) return undefined;
  const { from, to } = editor.state.selection;
  const start = editor.view.coordsAtPos(from);
  const end = editor.view.coordsAtPos(to);
  return {
    top: Math.min(start.top, end.top),
    bottom: Math.max(start.bottom, end.bottom),
    left: start.left,
    right: start.left,
  };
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
  const floating = useRef<HTMLDivElement>(null);
  const controls = CONTROLS.use();
  useFloating(floating, () => selectionBox(editor), { gap: 8 });
  if ((!editingLink && preview === null) || !controls) return null;
  const { LinkPopover, LinkPreview } = controls;
  return (
    <div ref={floating} className="rubrel-format">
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
