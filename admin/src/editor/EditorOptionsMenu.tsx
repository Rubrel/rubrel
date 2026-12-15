import type { Editor } from "@tiptap/core";
import { useEffect, useRef, type KeyboardEvent, type RefObject } from "react";
import { t } from "../i18n";
import { formatShortcut } from "./block-actions";
import { copyAllBlocks } from "./block-clipboard";
import type { BlockRegistry } from "./registry";
import { boxOf, useFloating } from "./floating";
import { itemFor } from "./roving";
import { HELP_SHORTCUTS } from "./shortcuts-help";
import { MODES } from "./modes-module";
import type { View } from "./ModeItems";

// The top bar's options menu (lazy chunk), Gutenberg's three dots. It holds what exists today: the
// keyboard shortcuts help and copying the whole entry as Markdown. View modes and preferences come
// with K9.

const itemClass =
  "flex w-full items-center gap-2 rounded-sm px-2 py-1.5 text-start text-sm hover:bg-accent focus:bg-accent focus:outline-none";

export default function EditorOptionsMenu(props: {
  editor: Editor;
  registry: BlockRegistry;
  onHelp: () => void;
  view: View;
  onView: (view: View) => void;
  onPreferences: () => void;
  id: string;
  button: RefObject<HTMLButtonElement | null>;
  close: (focusButton: boolean) => void;
}) {
  const { editor, registry, close, button } = props;
  const modes = MODES.use();
  const menu = useRef<HTMLDivElement>(null);
  useFloating(menu, () => boxOf(button.current), { align: "end" });
  const items = () => [...(menu.current?.querySelectorAll<HTMLElement>("[role^=menuitem]") ?? [])];

  useEffect(() => {
    items()[0]?.focus();
    const outside = (event: PointerEvent) => {
      const target = event.target as Node;
      if (!menu.current?.contains(target) && !button.current?.contains(target)) close(false);
    };
    window.addEventListener("pointerdown", outside, { capture: true });
    return () => window.removeEventListener("pointerdown", outside, { capture: true });
  }, [button, close]);

  const onKeyDown = (event: KeyboardEvent<HTMLDivElement>) => {
    if (event.key === "Escape") return close(true);
    if (event.key === "Tab") return close(false);
    const list = items();
    const target = itemFor(
      list,
      list.indexOf(document.activeElement as HTMLElement),
      event.key,
      "ArrowUp",
      "ArrowDown",
      true,
    );
    if (target) {
      event.preventDefault();
      target.focus();
    }
  };
  // The focus goes back to the menu's button first, so a dialog opened from the menu gives it back
  // there when it closes.
  const choose = (run: () => void) => () => {
    close(true);
    run();
  };

  return (
    <div
      ref={menu}
      id={props.id}
      role="menu"
      aria-label={t("editor.topBar.options")}
      className="w-64 rounded-sm border border-border bg-popover p-1 text-popover-foreground shadow-overlay"
      onKeyDown={onKeyDown}
    >
      {modes && (
        <modes.default
          view={props.view}
          onView={(view) => {
            close(true);
            props.onView(view);
          }}
          onPreferences={choose(props.onPreferences)}
        />
      )}
      <div role="group" aria-label={t("editor.topBar.tools")}>
        <button
          type="button"
          role="menuitem"
          tabIndex={-1}
          className={itemClass}
          onClick={choose(props.onHelp)}
        >
          <span className="flex-1">{t("editor.shortcuts.title")}</span>
          <kbd aria-hidden="true" className="font-sans text-xs text-muted-foreground">
            {formatShortcut(HELP_SHORTCUTS[0] ?? "")}
          </kbd>
        </button>
        <button
          type="button"
          role="menuitem"
          tabIndex={-1}
          className={itemClass}
          onClick={choose(() => copyAllBlocks(editor, registry))}
        >
          <span className="flex-1">{t("editor.topBar.copyAll")}</span>
        </button>
      </div>
    </div>
  );
}
