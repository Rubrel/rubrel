import { Icon } from "./Icon";
import type { Editor } from "@tiptap/core";
import { lazy, Suspense, useId, useRef, useState } from "react";
import { t } from "../i18n";
import type { BlockActions } from "./block-actions";
import type { BlockRegistry } from "./registry";

// Lot A: the "Options" menu button at the end of the block toolbar (WAI-ARIA menu button). The menu itself
// is a lazy chunk, fetched as soon as the pointer or the focus reaches the button.
const loadMenu = () => import("./BlockMenuList");
const BlockMenuList = lazy(loadMenu);

export function BlockMenu(props: { editor: Editor; registry: BlockRegistry; actions: BlockActions }) {
  const [open, setOpen] = useState(false);
  const button = useRef<HTMLButtonElement>(null);
  const id = useId();
  const close = (focusButton: boolean) => {
    setOpen(false);
    if (focusButton) button.current?.focus();
  };
  return (
    <div className="relative">
      <button
        ref={button}
        type="button"
        id={`${id}-button`}
        className="flex size-8 items-center justify-center rounded-sm text-foreground hover:bg-accent"
        aria-label={t("editor.menu.options")}
        title={t("editor.menu.options")}
        aria-haspopup="menu"
        aria-expanded={open}
        aria-controls={open ? `${id}-menu` : undefined}
        onPointerEnter={loadMenu}
        onFocus={loadMenu}
        onMouseDown={(event) => event.preventDefault()}
        // The arrow keys stay the block toolbar's: the menu opens with Enter, Space or a click.
        onClick={() => (open ? close(true) : setOpen(true))}
      >
        <Icon name="ellipsis-vertical" size={18} />
      </button>
      {open && (
        <Suspense fallback={null}>
          <BlockMenuList {...props} id={id} anchor={{ button }} close={close} />
        </Suspense>
      )}
    </div>
  );
}

// Where a block menu opened from outside the toolbar shows, and where the focus goes back.
export type BlockMenuRequest = { x: number; y: number; returnFocus: () => void };

// The block menu at a point: a right-click on a block or a list view row, or Shift+F10 (K3, G32,
// G47). It acts on the editor's selection, which the caller sets to the block first.
export function BlockContextMenu(props: {
  editor: Editor;
  registry: BlockRegistry;
  actions: BlockActions;
  request: BlockMenuRequest | null;
  onClose: () => void;
}) {
  const { request, onClose, ...menuProps } = props;
  const id = useId();
  if (!request) return null;
  return (
    <Suspense fallback={null}>
      <BlockMenuList
        {...menuProps}
        id={id}
        anchor={{ x: request.x, y: request.y }}
        close={(focusBack) => {
          onClose();
          if (focusBack) request.returnFocus();
        }}
      />
    </Suspense>
  );
}
