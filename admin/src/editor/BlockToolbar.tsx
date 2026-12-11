import type { Editor } from "@tiptap/core";
import { useEditorState } from "@tiptap/react";
import { useEffect, useState, type KeyboardEvent, type ReactNode } from "react";
import { createPortal } from "react-dom";
import { t } from "../i18n";
import { blockLabel } from "./block-label";
import {
  actionContext,
  actionLabel,
  actionTitle,
  ariaShortcut,
  runBlockAction,
  type BlockActions,
} from "./block-actions";
import { startBlockDrag } from "./drag-block";
import { BlockMenu } from "./BlockMenu";
import { locateBlock } from "./move-block";
import type { BlockRegistry } from "./registry";
import { itemFor, rememberFocus, toolbarItems, useRovingTabStops } from "./roving";

const buttonClass =
  "flex size-8 items-center justify-center rounded-sm text-foreground hover:bg-accent disabled:opacity-40 disabled:hover:bg-transparent";

type Current = {
  start: number;
  type: string;
  // Blocks around the current one, outermost first: the path editors climb to select a container.
  path: { pos: number; type: string }[];
};

function currentBlock(editor: Editor, registry: BlockRegistry): Current | null {
  const block = locateBlock(editor.state, registry);
  if (!block) return null;
  const $start = editor.state.doc.resolve(block.start);
  const node = $start.nodeAfter;
  if (!node) return null;
  const path = [];
  for (let depth = 1; depth <= $start.depth; depth++) {
    path.push({ pos: $start.before(depth), type: $start.node(depth).type.name });
  }
  path.push({ pos: block.start, type: node.type.name });
  return {
    start: block.start,
    type: node.type.name,
    path,
  };
}

function useCurrentBlock(editor: Editor, registry: BlockRegistry): Current | null {
  return useEditorState({
    editor,
    selector: ({ editor: current }) => currentBlock(current, registry),
    equalityFn: (a, b) => JSON.stringify(a) === JSON.stringify(b),
  });
}

// The controls need a host inside the editor's own container: the unique-id extension treats drags
// that start there as moves (ids kept) and any other drag as a paste (new ids). A dedicated host
// keeps React away from the nodes Tiptap manages.
function useEditorHost(editor: Editor, className: string): HTMLElement | null {
  const [host, setHost] = useState<HTMLElement | null>(null);
  useEffect(() => {
    const element = document.createElement("div");
    element.className = className;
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
  }, [editor, className]);
  return host;
}

// Keeps the rail level with the top of the current block, inside the editor's left gutter so it
// never covers text. On a block taller than the screen it slides down with the page until the
// block's end, so it stays within reach. Positions are read in an animation frame, never while a
// key is handled, to keep typing fast.
function useRailPosition(editor: Editor, rail: HTMLElement | null, start: number | null) {
  useEffect(() => {
    if (!rail) return;
    let frame = 0;
    const place = () => {
      frame = 0;
      const host = rail.parentElement?.parentElement;
      const dom = start === null || editor.isDestroyed ? null : editor.view.nodeDOM(start);
      if (!host || !(dom instanceof HTMLElement)) {
        rail.style.visibility = "hidden";
        return;
      }
      const box = host.getBoundingClientRect();
      const block = dom.getBoundingClientRect();
      const height = rail.offsetHeight;
      const top = block.top - box.top;
      const reachable = Math.min(-box.top + 8, block.bottom - box.top - height);
      // Never below the text area, nor under the block path stuck to the bottom of the screen.
      const path = host.querySelector(".rubrel-path-host")?.getBoundingClientRect();
      const floor = Math.min(editor.view.dom.getBoundingClientRect().bottom, path ? path.top : Infinity);
      rail.style.transform = `translateY(${Math.min(Math.max(top, reachable), floor - box.top - height)}px)`;
      rail.style.visibility = "visible";
    };
    const schedule = () => {
      if (!frame) frame = requestAnimationFrame(place);
    };
    schedule();
    editor.on("transaction", schedule);
    window.addEventListener("scroll", schedule, { capture: true, passive: true });
    window.addEventListener("resize", schedule, { passive: true });
    const observer = new ResizeObserver(schedule);
    observer.observe(editor.view.dom);
    return () => {
      cancelAnimationFrame(frame);
      editor.off("transaction", schedule);
      window.removeEventListener("scroll", schedule, { capture: true });
      window.removeEventListener("resize", schedule);
      observer.disconnect();
    };
  }, [editor, rail, start]);
}

function ToolButton(props: {
  label: string;
  title?: string;
  shortcut?: string;
  onClick: () => void;
  disabled?: boolean;
  children: ReactNode;
}) {
  return (
    <button
      type="button"
      className={buttonClass}
      aria-label={props.label}
      aria-keyshortcuts={props.shortcut ? ariaShortcut(props.shortcut) : undefined}
      title={props.title ?? props.label}
      disabled={props.disabled}
      // Keep the editor's selection: a mouse press on a control must not blur the editor.
      onMouseDown={(event) => event.preventDefault()}
      onClick={props.onClick}
    >
      {props.children}
    </button>
  );
}

// Arrow keys, Home and End move between a toolbar's buttons (WAI-ARIA toolbar pattern, one tab
// stop: roving.ts); Escape returns to the text.
function toolbarKeys(editor: Editor, previous: string, next: string) {
  return (event: KeyboardEvent<HTMLElement>) => {
    if (event.key === "Escape") {
      editor.commands.focus();
      return;
    }
    const buttons = toolbarItems(event.currentTarget);
    const index = buttons.indexOf(document.activeElement as HTMLButtonElement);
    const target = itemFor(buttons, index, event.key, previous, next);
    if (target) {
      event.preventDefault();
      target.focus();
    }
  };
}

// Ids of the actions that apply to the current block, so the rail redraws when that changes.
function useEnabledActions(editor: Editor, registry: BlockRegistry, actions: BlockActions): string[] {
  return useEditorState({
    editor,
    selector: ({ editor: current }) => {
      const context = actionContext(current, registry);
      return context
        ? actions
            .list()
            // The menu's actions are checked when it opens, not on every keystroke.
            .filter((action) => action.group === "rail" && action.enabled(context))
            .map((action) => action.id)
        : [];
    },
    equalityFn: (a, b) => b !== null && a.join() === b.join(),
  });
}

// Tools of the current block, next to it in the editor's gutter. It follows the selection (a click
// or the keyboard), never the pointer, so moving the mouse to it cannot make it move or vanish.
// Its buttons are the "rail" block actions; Alt+F10 moves focus to it.
export function BlockToolbar(props: { editor: Editor; registry: BlockRegistry; actions: BlockActions }) {
  const { editor, registry, actions } = props;
  const host = useEditorHost(editor, "rubrel-rail-host");
  const [rail, setRail] = useState<HTMLDivElement | null>(null);
  const block = useCurrentBlock(editor, registry);
  const enabled = useEnabledActions(editor, registry, actions);
  useRailPosition(editor, rail, block?.start ?? null);
  useRovingTabStops(rail);

  useEffect(() => {
    const onKey = (event: globalThis.KeyboardEvent) => {
      if (event.altKey && event.key === "F10") {
        event.preventDefault();
        rail?.querySelector<HTMLButtonElement>('button[tabindex="0"]')?.focus();
      }
    };
    const dom = editor.view.dom;
    dom.addEventListener("keydown", onKey);
    return () => dom.removeEventListener("keydown", onKey);
  }, [editor, rail]);

  if (!host) return null;
  const label = block ? blockLabel(block.type, registry) : t("editor.toolbar.none");
  const context = actionContext(editor, registry);

  return createPortal(
    <div
      ref={setRail}
      role="toolbar"
      aria-orientation="vertical"
      aria-label={t("editor.toolbar.label", { block: label })}
      className="rubrel-rail flex flex-col gap-0.5 rounded-sm border border-border bg-card p-0.5 shadow-sm"
      onKeyDown={toolbarKeys(editor, "ArrowUp", "ArrowDown")}
      onFocus={rememberFocus}
    >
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
      {actions
        .list()
        .filter((action) => action.group === "rail")
        .filter((action) => !action.contextual || enabled.includes(action.id))
        .map((action) => (
          <ToolButton
            key={action.id}
            label={actionLabel(action, context)}
            title={actionTitle(action, context)}
            shortcut={action.shortcut}
            onClick={() => runBlockAction(action, editor, registry)}
            disabled={!enabled.includes(action.id)}
          >
            <span aria-hidden="true">{action.icon}</span>
          </ToolButton>
        ))}
      {block && <BlockMenu editor={editor} registry={registry} actions={actions} />}
    </div>,
    host,
  );
}

// Path from the page to the current block, at the bottom of the editor and always visible: each
// step selects that block, which is how editors reach a column or a section from the text inside.
export function BlockPath({ editor, registry }: { editor: Editor; registry: BlockRegistry }) {
  const host = useEditorHost(editor, "rubrel-path-host");
  const block = useCurrentBlock(editor, registry);
  const [bar, setBar] = useState<HTMLDivElement | null>(null);
  useRovingTabStops(bar);
  if (!host) return null;
  return createPortal(
    <div
      ref={setBar}
      role="toolbar"
      aria-label={t("editor.path.label")}
      className="flex min-h-9 flex-wrap items-center gap-0.5 border-t border-border bg-card px-2 py-1 text-sm"
      onKeyDown={toolbarKeys(editor, "ArrowLeft", "ArrowRight")}
      onFocus={rememberFocus}
    >
      {block ? (
        block.path.map((step, index) => (
          <span key={step.pos} className="flex items-center gap-0.5">
            {index > 0 && (
              <span aria-hidden="true" className="text-muted-foreground">
                ›
              </span>
            )}
            <button
              type="button"
              className="rounded-sm px-1.5 py-0.5 hover:bg-accent aria-[current=true]:font-medium"
              aria-current={index === block.path.length - 1 ? "true" : undefined}
              aria-label={t("editor.path.select", { block: blockLabel(step.type, registry) })}
              onMouseDown={(event) => event.preventDefault()}
              onClick={() => editor.chain().focus().setNodeSelection(step.pos).run()}
            >
              {blockLabel(step.type, registry)}
            </button>
          </span>
        ))
      ) : (
        <span className="px-1.5 text-muted-foreground">{t("editor.toolbar.none")}</span>
      )}
    </div>,
    host,
  );
}
