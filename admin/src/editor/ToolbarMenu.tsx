import { useEffect, useId, useRef, useState, type KeyboardEvent, type ReactNode } from "react";
import { ariaShortcut, formatShortcut } from "./block-actions";
import { itemFor } from "./roving";

export type ToolbarMenuItem = {
  id: string;
  label: string;
  // Shown as a check: the block's current type, the current alignment, an active mark.
  checked?: boolean;
  shortcut?: string;
  icon?: ReactNode;
  onSelect: () => void;
};

const triggerClass =
  "flex h-8 items-center justify-center gap-1 rounded-sm px-1.5 text-sm text-foreground hover:bg-accent aria-expanded:bg-accent";
const itemClass =
  "flex w-full items-center gap-2 rounded-sm px-2 py-1.5 text-start text-sm hover:bg-accent focus:bg-accent focus:outline-none";

// A dropdown of the block toolbar (WAI-ARIA menu button): the block type switcher, alignment and
// "more formatting". Enter, Space or ArrowDown open it on its first or checked item; arrows, Home
// and End move; Escape closes it and returns to its button; choosing an item closes it.
export function ToolbarMenu(props: {
  label: string;
  // The trigger's visible content; the label is its accessible name.
  children: ReactNode;
  // Read when the menu opens, so what it lists costs nothing while editors type.
  items: () => ToolbarMenuItem[];
  // Shown, disabled, when no item applies.
  empty?: string;
  // menuitemradio for one-of choices (block type, alignment), menuitemcheckbox for toggles.
  kind: "radio" | "checkbox";
}) {
  const [open, setOpen] = useState(false);
  const button = useRef<HTMLButtonElement>(null);
  const menu = useRef<HTMLDivElement>(null);
  const id = useId();

  useEffect(() => {
    if (!open) return;
    const items = [...(menu.current?.querySelectorAll<HTMLElement>("[role^=menuitem]") ?? [])];
    (items.find((item) => item.getAttribute("aria-checked") === "true") ?? items[0])?.focus();
    const outside = (event: PointerEvent) => {
      const target = event.target as Node;
      if (!menu.current?.contains(target) && !button.current?.contains(target)) setOpen(false);
    };
    window.addEventListener("pointerdown", outside, { capture: true });
    return () => window.removeEventListener("pointerdown", outside, { capture: true });
  }, [open]);

  const close = (focusButton: boolean) => {
    setOpen(false);
    if (focusButton) button.current?.focus();
  };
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
  const items = open ? props.items() : [];

  return (
    <div className="relative">
      <button
        ref={button}
        type="button"
        className={triggerClass}
        aria-label={props.label}
        title={props.label}
        aria-haspopup="menu"
        aria-expanded={open}
        aria-controls={open ? `${id}-menu` : undefined}
        onMouseDown={(event) => event.preventDefault()}
        onClick={() => (open ? close(true) : setOpen(true))}
        onKeyDown={(event) => {
          if (event.key === "ArrowDown" && !open) {
            event.preventDefault();
            event.stopPropagation();
            setOpen(true);
          }
        }}
      >
        {props.children}
        <span aria-hidden="true" className="text-xs text-muted-foreground">
          ▾
        </span>
      </button>
      {open && (
        <div
          ref={menu}
          id={`${id}-menu`}
          role="menu"
          aria-label={props.label}
          className="absolute top-full left-0 z-50 mt-1 flex min-w-44 flex-col gap-0.5 rounded-sm border border-border bg-card p-1 shadow-md"
          onKeyDown={onMenuKey}
        >
          {items.length === 0 && (
            <div
              role="menuitem"
              tabIndex={-1}
              aria-disabled="true"
              className={`${itemClass} text-muted-foreground`}
            >
              {props.empty}
            </div>
          )}
          {items.map((item) => (
            <button
              key={item.id}
              type="button"
              role={role}
              tabIndex={-1}
              aria-checked={item.checked === true}
              aria-keyshortcuts={item.shortcut ? ariaShortcut(item.shortcut) : undefined}
              className={itemClass}
              onMouseDown={(event) => event.preventDefault()}
              onClick={() => {
                close(false);
                item.onSelect();
              }}
            >
              <span aria-hidden="true" className="w-4 text-center">
                {item.checked ? "✓" : item.icon}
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
      )}
    </div>
  );
}
