import type { Editor } from "@tiptap/core";
import { Fragment, useEffect, useRef, type KeyboardEvent, type RefObject } from "react";
import { t, type MessageKey } from "../i18n";
import {
  actionContext,
  actionLabel,
  ariaShortcut,
  formatShortcut,
  runBlockAction,
  type BlockAction,
  type BlockActionGroup,
  type BlockActions,
} from "./block-actions";
import type { BlockRegistry } from "./registry";
import { itemFor } from "./roving";

// Lot A: the "Options" menu (lazy chunk). It lists the block actions of every group but the block
// toolbar's own buttons and the transforms (in the block type switcher, as in Gutenberg), by group.
// Actions that do not apply are shown disabled, so the menu keeps its shape. The actions are checked
// when it opens, not on every key.
const GROUPS: [BlockActionGroup, MessageKey][] = [
  ["edit", "editor.menu.edit"],
  ["insert", "editor.menu.insert"],
  ["remove", "editor.menu.remove"],
];

const itemClass =
  "flex w-full items-center gap-2 rounded-sm px-2 py-1.5 text-start text-sm hover:bg-accent focus:bg-accent focus:outline-none aria-disabled:opacity-40";

type Props = {
  editor: Editor;
  registry: BlockRegistry;
  actions: BlockActions;
  id: string;
  button: RefObject<HTMLButtonElement | null>;
  // Closes the menu; with true, the focus goes back to the button.
  close: (focusButton: boolean) => void;
};

export default function BlockMenuList({ editor, registry, actions, id, button, close }: Props) {
  const menu = useRef<HTMLDivElement>(null);
  const items = () => [...(menu.current?.querySelectorAll<HTMLElement>("[role=menuitem]") ?? [])];

  // Opening (Enter, Space or a click on the button) focuses the first item.
  useEffect(() => {
    items()[0]?.focus();
  }, []);

  const choose = (action: BlockAction, enabled: boolean) => {
    if (!enabled) return;
    close(false);
    runBlockAction(action, editor, registry);
  };
  const onKeyDown = (event: KeyboardEvent<HTMLDivElement>) => {
    // The block toolbar around the menu has its own arrow keys and Escape.
    event.stopPropagation();
    if (event.key === "Escape") return close(true);
    if (event.key === "Tab") return close(false);
    const list = items();
    const index = list.indexOf(document.activeElement as HTMLElement);
    const target = itemFor(list, index, event.key, "ArrowUp", "ArrowDown", true);
    if (target) {
      event.preventDefault();
      target.focus();
    }
  };

  const context = actionContext(editor, registry);
  const sections = context
    ? GROUPS.map(([group, label]) => ({
        group,
        label,
        items: actions
          .list()
          .filter((action) => action.group === group)
          .map((action) => ({ action, enabled: action.enabled(context) }))
          .filter((item) => group !== "transform" || item.enabled),
      })).filter((section) => section.items.length > 0)
    : [];

  return (
    <div
      ref={menu}
      id={`${id}-menu`}
      role="menu"
      aria-labelledby={`${id}-button`}
      className="absolute start-full top-0 z-50 ms-1 w-64 rounded-sm border border-border bg-popover p-1 text-popover-foreground shadow-sm"
      onKeyDown={onKeyDown}
      // Closes when the focus goes elsewhere in the page, once it has landed (the window losing
      // the focus, to another tab or app, leaves the menu open).
      onBlur={() =>
        setTimeout(() => {
          const [list, to] = [menu.current, document.activeElement];
          // A menu closed meanwhile (Escape) has no element left to check.
          if (list && !list.contains(to) && to !== button.current) close(false);
        })
      }
    >
      {sections.map((section, index) => (
        <Fragment key={section.group}>
          {index > 0 && <div role="separator" className="my-1 border-t border-border" />}
          <div role="group" aria-label={t(section.label)}>
            {section.items.map(({ action, enabled }) => (
              <button
                key={action.id}
                type="button"
                role="menuitem"
                tabIndex={-1}
                className={itemClass}
                aria-disabled={!enabled || undefined}
                aria-keyshortcuts={action.shortcut ? ariaShortcut(action.shortcut) : undefined}
                onClick={() => choose(action, enabled)}
              >
                <span aria-hidden="true" className="w-4 text-center">
                  {action.icon}
                </span>
                <span className="flex-1">{actionLabel(action, context)}</span>
                {action.shortcut && (
                  <kbd aria-hidden="true" className="font-sans text-xs text-muted-foreground">
                    {formatShortcut(action.shortcut)}
                  </kbd>
                )}
              </button>
            ))}
          </div>
        </Fragment>
      ))}
    </div>
  );
}
