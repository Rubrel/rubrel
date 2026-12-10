import type { JSONContent } from "@tiptap/core";
import { EditorContent, useEditor } from "@tiptap/react";
import { useMemo } from "react";
import { editingExtensions } from "./extensions";
import { Inspector } from "./Inspector";
import { createMenuStore, slashMenu } from "./slash-menu";
import { SlashMenu } from "./SlashMenu";
import type { BlockDocument, BlockEditorProps } from "./types";

// The only component that mounts Tiptap. Loaded lazily (see lazy.tsx) to keep the admin entry small.
export default function BlockEditor({ value, onChange, label, registry }: BlockEditorProps) {
  const store = useMemo(() => createMenuStore(), []);
  const extensions = useMemo(
    () => [...editingExtensions(registry), slashMenu(registry, store)],
    [registry, store],
  );
  const editor = useEditor(
    {
      extensions,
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
    },
    [extensions],
  );

  return (
    <div className="grid gap-4 lg:grid-cols-[minmax(0,1fr)_18rem]">
      <EditorContent editor={editor} />
      {editor && <Inspector editor={editor} registry={registry} />}
      <SlashMenu store={store} editorElement={editor ? (editor.view.dom as HTMLElement) : null} />
    </div>
  );
}
