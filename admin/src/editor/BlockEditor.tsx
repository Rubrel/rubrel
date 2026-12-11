import type { JSONContent } from "@tiptap/core";
import { EditorContent, useEditor } from "@tiptap/react";
import { editingExtensions } from "./extensions";
import type { BlockDocument, BlockEditorProps } from "./types";

// The only component that mounts Tiptap. Loaded lazily (see lazy.tsx) to keep the admin entry small.
export default function BlockEditor({ value, onChange, label }: BlockEditorProps) {
  const editor = useEditor({
    extensions: editingExtensions(),
    content: value as JSONContent,
    immediatelyRender: false,
    editorProps: {
      attributes: {
        role: "textbox",
        "aria-multiline": "true",
        "aria-label": label,
        class:
          "rubrel-editor min-h-48 rounded-sm border border-border bg-card p-4 focus:outline-2 focus:outline-ring",
      },
    },
    onUpdate: ({ editor: current }) => onChange(current.getJSON() as BlockDocument),
  });

  return <EditorContent editor={editor} />;
}
