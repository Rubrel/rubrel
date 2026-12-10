import type { Editor } from "@tiptap/core";
import { DragHandle } from "@tiptap/extension-drag-handle-react";
import { NodeSelection } from "@tiptap/pm/state";
import { useRef } from "react";
import { t } from "../i18n";

const buttonClass =
  "flex h-6 w-6 items-center justify-center rounded-sm text-muted-foreground hover:bg-accent hover:text-accent-foreground";

// Handle shown next to the hovered block: drag the grip, or use the buttons, which give a
// single-pointer alternative to dragging (WCAG 2.2, 2.5.7). Keyboard: Alt+Shift+Up/Down.
export function BlockHandle({ editor }: { editor: Editor }) {
  const hovered = useRef<number | null>(null);

  const move = (direction: "up" | "down") => {
    if (hovered.current === null) return;
    const selection = NodeSelection.create(editor.state.doc, hovered.current);
    editor.chain().setNodeSelection(selection.from).moveBlock(direction).focus().run();
  };

  return (
    <DragHandle
      editor={editor}
      nested
      onNodeChange={({ pos, node }) => {
        hovered.current = node ? pos : null;
      }}
    >
      <div className="flex items-center gap-0.5 pr-1">
        <button
          type="button"
          className={buttonClass}
          aria-label={t("editor.handle.up")}
          onClick={() => move("up")}
        >
          <span aria-hidden="true">↑</span>
        </button>
        <button
          type="button"
          className={buttonClass}
          aria-label={t("editor.handle.down")}
          onClick={() => move("down")}
        >
          <span aria-hidden="true">↓</span>
        </button>
        <button
          type="button"
          className={`${buttonClass} cursor-grab`}
          aria-label={t("editor.handle.drag")}
          data-drag-handle
        >
          <span aria-hidden="true">⠿</span>
        </button>
      </div>
    </DragHandle>
  );
}
