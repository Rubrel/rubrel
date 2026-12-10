import type { Editor } from "@tiptap/core";
import { useEditorState } from "@tiptap/react";
import { useEffect, useRef, useState, type ReactNode } from "react";
import { createPortal } from "react-dom";
import { t } from "../i18n";
import { blockLabel } from "./block-label";
import { startBlockDrag } from "./drag-block";
import { locateBlock } from "./move-block";
import type { BlockRegistry } from "./registry";

const buttonClass =
  "flex h-8 min-w-8 items-center justify-center rounded-sm px-1.5 text-foreground hover:bg-accent disabled:opacity-40 disabled:hover:bg-transparent";

type Current = { start: number; type: string; hasParent: boolean; canUp: boolean; canDown: boolean };

function currentBlock(editor: Editor, registry: BlockRegistry): Current | null {
  const block = locateBlock(editor.state, registry);
  if (!block) return null;
  const $start = editor.state.doc.resolve(block.start);
  const node = $start.nodeAfter;
  if (!node) return null;
  return {
    start: block.start,
    type: node.type.name,
    hasParent: block.parentDepth > 0,
    canUp: block.index > 0,
    canDown: block.index < $start.node(block.parentDepth).childCount - 1,
  };
}

function ToolButton(props: { label: string; onClick: () => void; disabled?: boolean; children: ReactNode }) {
  return (
    <button
      type="button"
      className={buttonClass}
      aria-label={props.label}
      title={props.label}
      disabled={props.disabled}
      // Keep the editor's selection: a mouse press on the toolbar must not blur the editor.
      onMouseDown={(event) => event.preventDefault()}
      onClick={props.onClick}
    >
      {props.children}
    </button>
  );
}

// The toolbar needs a host inside the editor's own container: the unique-id extension treats drags
// that start there as moves (ids kept) and any other drag as a paste (new ids). A dedicated host
// keeps React away from the nodes Tiptap manages.
function useEditorHost(editor: Editor): HTMLElement | null {
  const [host, setHost] = useState<HTMLElement | null>(null);
  useEffect(() => {
    const element = document.createElement("div");
    element.className = "rubrel-toolbar-host";
    const attach = () => {
      const parent = editor.isDestroyed ? null : editor.view.dom.parentElement;
      if (parent && element.parentElement !== parent) {
        parent.appendChild(element);
        setHost(element);
      }
    };
    attach();
    editor.on("create", attach);
    return () => {
      editor.off("create", attach);
      element.remove();
    };
  }, [editor]);
  return host;
}

// Toolbar of the current block, docked at the top of the editor and sticky while scrolling. It is
// always in the same place and never covers the text; the block it acts on is outlined in the
// document. Keyboard: Alt+F10 moves focus to it, Escape returns to the text.
export function BlockToolbar({ editor, registry }: { editor: Editor; registry: BlockRegistry }) {
  const toolbar = useRef<HTMLDivElement>(null);
  const host = useEditorHost(editor);
  const block = useEditorState({
    editor,
    selector: ({ editor: current }) => currentBlock(current, registry),
    equalityFn: (a, b) => JSON.stringify(a) === JSON.stringify(b),
  });

  useEffect(() => {
    const onKey = (event: KeyboardEvent) => {
      if (event.altKey && event.key === "F10") {
        event.preventDefault();
        toolbar.current?.querySelector<HTMLButtonElement>("button:not(:disabled)")?.focus();
      }
    };
    const dom = editor.view.dom;
    dom.addEventListener("keydown", onKey);
    return () => dom.removeEventListener("keydown", onKey);
  }, [editor]);

  if (!host) return null;

  const selectParent = () => {
    if (!block) return;
    const $start = editor.state.doc.resolve(block.start);
    editor.chain().focus().setNodeSelection($start.before($start.depth)).run();
  };
  const move = (direction: "up" | "down") => editor.chain().focus().moveBlock(direction).run();

  const label = block ? blockLabel(block.type, registry) : t("editor.toolbar.none");
  return createPortal(
    <div
      ref={toolbar}
      role="toolbar"
      aria-label={t("editor.toolbar.label", { block: label })}
      className="flex items-center gap-0.5 border-b border-border bg-card p-1"
      onKeyDown={(event) => {
        if (event.key === "Escape") editor.commands.focus();
      }}
    >
      <span className="min-w-24 px-2 text-sm font-medium">{label}</span>
      <ToolButton label={t("editor.toolbar.parent")} onClick={selectParent} disabled={!block?.hasParent}>
        <span aria-hidden="true">⤒</span>
      </ToolButton>
      <button
        type="button"
        draggable={block !== null}
        disabled={!block}
        className={`${buttonClass} cursor-grab`}
        aria-label={t("editor.toolbar.drag")}
        title={t("editor.toolbar.drag")}
        onDragStart={(event) => block && startBlockDrag(editor, block.start, event.dataTransfer)}
      >
        <span aria-hidden="true">⠿</span>
      </button>
      <ToolButton label={t("editor.toolbar.up")} onClick={() => move("up")} disabled={!block?.canUp}>
        <span aria-hidden="true">↑</span>
      </ToolButton>
      <ToolButton label={t("editor.toolbar.down")} onClick={() => move("down")} disabled={!block?.canDown}>
        <span aria-hidden="true">↓</span>
      </ToolButton>
    </div>,
    host,
  );
}
