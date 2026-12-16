import { CheckIcon } from "lucide-react";
import { useEffect, useRef, type KeyboardEvent, type RefObject } from "react";
import { ariaShortcut, formatShortcut } from "./block-actions";
import { boxOf, useFloating } from "./floating";
import { itemFor } from "./roving";
import type { ToolbarMenuItem } from "./ToolbarMenu";

const itemClass =
  "flex w-full items-center gap-2 rounded-sm px-2 py-1.5 text-start text-sm hover:bg-accent focus:bg-accent focus:outline-none";

// The open menu of a ToolbarMenu (lazy, in the controls chunk). It takes focus on its checked or
// first item; a press outside closes it.
export function ToolbarMenuList(props: {
  id: string;
  label: string;
  items: ToolbarMenuItem[];
  empty?: string;
  kind: "radio" | "checkbox";
  button: RefObject<HTMLButtonElement | null>;
  close: (focusButton: boolean) => void;
}) {
  const { button, close } = props;
  const menu = useRef<HTMLDivElement>(null);
  useFloating(menu, () => boxOf(button.current));

  useEffect(() => {
    const items = [...(menu.current?.querySelectorAll<HTMLElement>("[role^=menuitem]") ?? [])];
    (items.find((item) => item.getAttribute("aria-checked") === "true") ?? items[0])?.focus();
    const outside = (event: PointerEvent) => {
      const target = event.target as Node;
      if (!menu.current?.contains(target) && !button.current?.contains(target)) close(false);
    };
    window.addEventListener("pointerdown", outside, { capture: true });
    return () => window.removeEventListener("pointerdown", outside, { capture: true });
  }, [button, close]);

  const onMenuKey = (event: KeyboardEvent<HTMLDivElement>) => {
    // The toolbar around the menu has its own arrow keys and Escape.
    event.stopPropagation();
    if (event.key === "Escape") return close(true);
    if (event.key === "Tab") return close(false);
    const items = [...event.currentTarget.querySelectorAll<HTMLElement>("[role^=menuitem]")];
    const target = itemFor(
      items,
      items.indexOf(document.activeElement as HTMLElement),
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
  const role = props.kind === "radio" ? "menuitemradio" : "menuitemcheckbox";

  return (
    <div
      ref={menu}
      id={`${props.id}-menu`}
      role="menu"
      aria-label={props.label}
      className="flex min-w-44 flex-col gap-0.5 rounded-sm border border-border bg-card p-1 shadow-overlay"
      onKeyDown={onMenuKey}
    >
      {props.items.length === 0 && (
        <div
          role="menuitem"
          tabIndex={-1}
          aria-disabled="true"
          className={`${itemClass} text-muted-foreground`}
        >
          {props.empty}
        </div>
      )}
      {props.items.map((item) => (
        <button
          key={item.id}
          type="button"
          role={item.action ? "menuitem" : role}
          tabIndex={-1}
          aria-checked={item.action ? undefined : item.checked === true}
          aria-keyshortcuts={item.shortcut ? ariaShortcut(item.shortcut) : undefined}
          className={itemClass}
          onMouseDown={(event) => event.preventDefault()}
          onClick={() => {
            close(false);
            item.onSelect();
          }}
        >
          <span aria-hidden="true" className="flex w-4 justify-center">
            {item.checked ? <CheckIcon size={16} /> : item.icon}
          </span>
          <span className="flex-1">{item.label}</span>
          {item.shortcut && (
            <span aria-hidden="true" className="text-xs text-muted-foreground">
              {formatShortcut(item.shortcut)}
            </span>
          )}
        </button>
      ))}
    </div>
  );
}
