import { useCallback, useId, useRef, useState, type ReactNode } from "react";
import { CONTROLS } from "./controls-module";

export type ToolbarMenuItem = {
  id: string;
  label: string;
  // Shown as a check: the block's current type, the current alignment, an active mark.
  checked?: boolean;
  shortcut?: string;
  icon?: ReactNode;
  // A plain command ("Reset all"), not a choice: role menuitem, no checked state.
  action?: boolean;
  onSelect: () => void;
};

const triggerClass =
  "flex h-8 items-center justify-center gap-1 rounded-sm px-1.5 text-sm text-foreground hover:bg-accent aria-expanded:bg-accent";

// A dropdown of the block toolbar (WAI-ARIA menu button): the block type switcher, alignment and
// "more formatting". Enter, Space or ArrowDown open it on its first or checked item; arrows, Home
// and End move; Escape closes it and returns to its button; choosing an item closes it. The open
// menu is in the lazy controls chunk (ToolbarMenuList), preloaded while the editor is idle.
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
  // Without the caret after the trigger's content (an options button, which is an icon).
  bare?: boolean;
}) {
  const [open, setOpen] = useState(false);
  const button = useRef<HTMLButtonElement>(null);
  const id = useId();
  const controls = CONTROLS.use();
  const close = useCallback((focusButton: boolean) => {
    setOpen(false);
    if (focusButton) button.current?.focus();
  }, []);
  const shown = open && controls;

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
        aria-controls={shown ? `${id}-menu` : undefined}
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
        {!props.bare && (
          <span aria-hidden="true" className="text-xs text-muted-foreground">
            ▾
          </span>
        )}
      </button>
      {shown && (
        <controls.ToolbarMenuList
          id={id}
          label={props.label}
          items={props.items()}
          empty={props.empty}
          kind={props.kind}
          button={button}
          close={close}
        />
      )}
    </div>
  );
}
