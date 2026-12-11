import type { Editor } from "@tiptap/core";
import { useEditorState } from "@tiptap/react";
import type { ReactNode } from "react";
import { t } from "../i18n";
import { ariaShortcut, formatShortcut } from "./block-actions";
import type { PanelDefinition } from "./panels";

const buttonClass =
  "flex h-8 min-w-8 items-center justify-center gap-1 rounded-sm px-2 text-sm hover:bg-accent disabled:opacity-40 disabled:hover:bg-transparent aria-pressed:bg-accent";

export function BarButton(props: {
  label: string;
  shortcut?: string;
  pressed?: boolean;
  controls?: string;
  disabled?: boolean;
  onClick: () => void;
  children: ReactNode;
}) {
  const title = props.shortcut ? `${props.label} (${formatShortcut(props.shortcut)})` : props.label;
  return (
    <button
      type="button"
      className={buttonClass}
      aria-label={props.label}
      aria-pressed={props.pressed}
      aria-controls={props.controls}
      aria-keyshortcuts={props.shortcut ? ariaShortcut(props.shortcut) : undefined}
      title={title}
      disabled={props.disabled}
      // Keep the editor's selection: undo and panels act on it.
      onMouseDown={(event) => event.preventDefault()}
      onClick={props.onClick}
    >
      {props.children}
    </button>
  );
}

// Top bar of the editor, like Gutenberg's header: panel toggles on the left, history next to them.
// Features add a panel in panels.ts or an item here; they never edit another feature's item.
export function TopBar(props: {
  editor: Editor;
  panels: readonly PanelDefinition[];
  open: string | null;
  panelId: string;
  onToggle: (id: string) => void;
  // Lot A: more items at the end of the bar (the keyboard shortcuts help).
  children?: ReactNode;
}) {
  const { editor, panels, open } = props;
  const history = useEditorState({
    editor,
    selector: ({ editor: current }) => ({ undo: current.can().undo(), redo: current.can().redo() }),
    equalityFn: (a, b) => b !== null && a.undo === b.undo && a.redo === b.redo,
  });
  return (
    <div
      role="toolbar"
      aria-label={t("editor.topBar.label")}
      className="rubrel-top-bar flex flex-wrap items-center gap-0.5 border-b border-border bg-card p-1"
    >
      {panels.map((panel) => (
        <BarButton
          key={panel.id}
          label={t(panel.label)}
          shortcut={panel.shortcut}
          pressed={open === panel.id}
          controls={open === panel.id ? props.panelId : undefined}
          onClick={() => props.onToggle(panel.id)}
        >
          <span aria-hidden="true">{panel.icon}</span>
        </BarButton>
      ))}
      <BarButton
        label={t("editor.topBar.undo")}
        shortcut="Mod-z"
        disabled={!history.undo}
        onClick={() => editor.chain().focus().undo().run()}
      >
        <span aria-hidden="true">↶</span>
      </BarButton>
      <BarButton
        label={t("editor.topBar.redo")}
        shortcut="Mod-Shift-z"
        disabled={!history.redo}
        onClick={() => editor.chain().focus().redo().run()}
      >
        <span aria-hidden="true">↷</span>
      </BarButton>
      {props.children}
    </div>
  );
}
