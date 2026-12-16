import type { Editor } from "@tiptap/core";
import { useEditorState } from "@tiptap/react";
import { useEffect, useState, type KeyboardEvent, type ReactNode } from "react";
import { createPortal } from "react-dom";
import { plural, t } from "../i18n";
import { blockIcon, blockLabel } from "./block-label";
import { Icon } from "./Icon";
import {
  actionContext,
  actionLabel,
  actionTitle,
  ariaShortcut,
  formatShortcut,
  runBlockAction,
  type BlockAction,
  type BlockActions,
} from "./block-actions";
import { startBlockDrag, startBlocksDrag } from "./drag-block";
import { blockSpan } from "./block-clipboard";
import { APPENDER_EVENT } from "./block-appender";
import { BlockMenu } from "./BlockMenu";
import { TRANSFORM_TARGETS } from "./block-transform";
import { CONTROLS } from "./controls-module";
import { ToolbarMenu } from "./ToolbarMenu";
import { locateBlock } from "./move-block";
import { usePreferences } from "./preferences";
import { w } from "./words";
import { clearCurrentBlock, editingStarted } from "./current-block";
import type { BlockRegistry } from "./registry";
import { itemFor, rememberFocus, toolbarItems, useRovingTabStops } from "./roving";

const buttonClass =
  "flex size-8 items-center justify-center rounded-sm text-foreground hover:bg-accent disabled:opacity-40 disabled:hover:bg-transparent";

type Current = {
  start: number;
  type: string;
  // A heading's level, shown by the block type switcher ("Heading 2").
  level: number | null;
  // Blocks around the current one, outermost first: the path editors climb to select a container.
  path: { pos: number; type: string }[];
  // Number of blocks of a multi-selection (block-range.ts).
  count?: number;
  // Whether the block sits in a row, where it moves left and right.
  row: boolean;
};

function currentBlock(editor: Editor, registry: BlockRegistry): Current | null {
  const block = editingStarted(editor.state) && locateBlock(editor.state, registry);
  if (!block) return null;
  const $start = editor.state.doc.resolve(block.start);
  const node = $start.nodeAfter;
  if (!node) return null;
  const path = [];
  for (let depth = 1; depth <= $start.depth; depth++) {
    path.push({
      pos: $start.before(depth),
      type: $start.node(depth).type.name,
    });
  }
  path.push({ pos: block.start, type: node.type.name });
  return {
    start: block.start,
    type: node.type.name,
    level: typeof node.attrs.level === "number" ? node.attrs.level : null,
    path,
    count: block.count,
    row: !block.count && inRow(editor, path.at(-2)),
  };
}

// Whether the block sits in a row: columns, or buttons side by side.
function inRow(editor: Editor, parent: { pos: number } | undefined): boolean {
  const node = parent ? editor.state.doc.nodeAt(parent.pos) : null;
  return (
    node?.type.name === "columns" || (node?.type.name === "buttons" && node.attrs.orientation !== "vertical")
  );
}

// Several blocks selected: the toolbar says how many, and offers what applies to all of them.
function toolbarLabel(block: Current | null, registry: BlockRegistry): string {
  if (block?.count) return plural("editor.range.count", block.count);
  return block ? blockLabel(block.type, registry) : t("editor.toolbar.none");
}

// The switcher's icon: the block's, a heading's with its level (not for several blocks).
const switcherIcon = (block: Current, registry: BlockRegistry) =>
  blockIcon(block.type, registry, block.count ? null : block.level);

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

// The "+" disc's size (editor.css); its target is 24 px around it.
const PLUS_DISC = 16;

// The middle of the gap under a block, up to the next block. Under the last block of its parent
// (a column's last paragraph) the disc goes just below it, into the container's padding.
function gapUnder(dom: HTMLElement): number {
  const bottom = dom.getBoundingClientRect().bottom;
  const next = dom.nextElementSibling;
  const gap =
    next instanceof HTMLElement && next.matches("[data-id]")
      ? next.getBoundingClientRect().top - bottom
      : NaN;
  return bottom + (gap >= 0 ? gap : PLUS_DISC) / 2;
}

function placePlus(plus: HTMLElement, dom: HTMLElement, box: DOMRect) {
  const block = dom.getBoundingClientRect();
  const px = block.left - box.left + block.width / 2 - plus.offsetWidth / 2;
  const py = gapUnder(dom) - box.top - plus.offsetHeight / 2;
  plus.style.transform = `translate(${Math.round(px)}px, ${Math.round(py)}px)`;
  plus.style.visibility = "visible";
}

// Puts the toolbar just above the current block, like Gutenberg's. When the block's top scrolls out
// of the screen, the toolbar sticks to the top of the screen until the block's end, so it stays
// within reach on long blocks. It never goes below the text area. It
// follows the selection, never the pointer. Positions are read in an animation frame, never while a
// key is handled, to keep typing fast.
// The "+" under the block is placed in the same frame, in the gap between the block and the next
// one (K7), so it does not cover their text.
function useToolbarPosition(
  editor: Editor,
  bar: HTMLElement | null,
  plus: HTMLElement | null,
  start: number | null,
  hidden: boolean,
  docked: boolean,
) {
  useEffect(() => {
    if (!bar) return;
    let frame = 0;
    const place = () => {
      frame = 0;
      const host = bar.parentElement?.parentElement;
      const dom = start === null || editor.isDestroyed ? null : editor.view.nodeDOM(start);
      if (hidden || !host || !(dom instanceof HTMLElement)) {
        bar.style.visibility = "hidden";
        if (plus) plus.style.visibility = "hidden";
        return;
      }
      const box = host.getBoundingClientRect();
      const block = dom.getBoundingClientRect();
      if (plus) placePlus(plus, dom, box);
      const height = bar.offsetHeight;
      const above = block.top - box.top - height - GAP;
      // The top of the visible area: the canvas when the editor scrolls in one, else the screen.
      const top = host.closest(".rubrel-canvas")?.getBoundingClientRect().top ?? 0;
      const onScreen = Math.min(Math.max(above, top - box.top + GAP), block.bottom - box.top - height);
      const floor = editor.view.dom.getBoundingClientRect().bottom;
      const y = Math.min(Math.max(above, onScreen), floor - box.top - height);
      // Top toolbar mode (K9): the bar stays at the top of the visible page, not above the block.
      const x = docked ? 0 : Math.max(0, Math.min(block.left - box.left, box.width - bar.offsetWidth));
      const at = docked ? top - box.top : y;
      bar.style.transform = `translate(${Math.round(x)}px, ${Math.round(at)}px)`;
      bar.style.visibility = "visible";
    };
    const schedule = () => {
      if (!frame) frame = requestAnimationFrame(place);
    };
    schedule();
    editor.on("transaction", schedule);
    window.addEventListener("scroll", schedule, {
      capture: true,
      passive: true,
    });
    window.addEventListener("resize", schedule, { passive: true });
    const observer = new ResizeObserver(schedule);
    observer.observe(editor.view.dom);
    observer.observe(bar);
    return () => {
      cancelAnimationFrame(frame);
      editor.off("transaction", schedule);
      window.removeEventListener("scroll", schedule, { capture: true });
      window.removeEventListener("resize", schedule);
      observer.disconnect();
    };
  }, [editor, bar, plus, start, hidden, docked]);
}

const GAP = 6;
const TYPING_KEYS = new Set(["Backspace", "Delete", "Enter"]);

// Gutenberg's typing mode: the toolbar steps aside while editors type, so it never sits on the line
// above, and comes back when the pointer moves, when the caret moves without typing (a click, the
// arrow keys) or with Alt+F10.
function useTypingMode(editor: Editor): [boolean, (typing: boolean) => void] {
  const [typing, setTyping] = useState(false);
  useEffect(() => {
    const dom = editor.view.dom;
    const onKey = (event: globalThis.KeyboardEvent) => {
      const printable = event.key.length === 1 && !event.metaKey && !event.ctrlKey && !event.altKey;
      if (printable || TYPING_KEYS.has(event.key)) setTyping(true);
    };
    const onMove = () => setTyping(false);
    const onTransaction = ({
      transaction,
    }: {
      transaction: { docChanged: boolean; selectionSet: boolean };
    }) => {
      if (transaction.selectionSet && !transaction.docChanged) setTyping(false);
    };
    dom.addEventListener("keydown", onKey);
    window.addEventListener("pointermove", onMove, { passive: true });
    editor.on("transaction", onTransaction);
    return () => {
      dom.removeEventListener("keydown", onKey);
      window.removeEventListener("pointermove", onMove);
      editor.off("transaction", onTransaction);
    };
  }, [editor]);
  return [typing, setTyping];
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

// Ids of the actions that apply to the current block, so the block toolbar redraws when that changes.
function useEnabledActions(editor: Editor, registry: BlockRegistry, actions: BlockActions): string[] {
  return useEditorState({
    editor,
    selector: ({ editor: current }) => {
      const context = actionContext(current, registry);
      return context
        ? actions
            .list()
            // The menu's actions are checked when it opens, not on every keystroke.
            .filter((action) => action.group === "toolbar" && action.enabled(context))
            .map((action) => action.id)
        : [];
    },
    equalityFn: (a, b) => b !== null && a.join() === b.join(),
  });
}

// Toolbar of the current block, above it like Gutenberg's: parent, block type and transforms, drag
// and moves, then the controls of that block (text formatting, alignment…), then the options menu.
// It follows the selection (a click or the keyboard), never the pointer, so moving the mouse to it
// cannot make it move or vanish; it steps aside while editors type. Alt+F10 moves focus to it.
export function BlockToolbar(props: { editor: Editor; registry: BlockRegistry; actions: BlockActions }) {
  const { editor, registry, actions } = props;
  const host = useEditorHost(editor, "rubrel-toolbar-host");
  const [bar, setBar] = useState<HTMLDivElement | null>(null);
  const [plus, setPlus] = useState<HTMLButtonElement | null>(null);
  const block = useCurrentBlock(editor, registry);
  const enabled = useEnabledActions(editor, registry, actions);
  // Read here, not in a child, so the roving tab stops are set again when the controls arrive.
  const controls = CONTROLS.use();
  const [typing, setTyping] = useTypingMode(editor);
  useToolbarPosition(editor, bar, plus, block?.start ?? null, typing, usePreferences().topToolbar);
  useRovingTabStops(bar);

  useEffect(() => {
    // Shown again before focus moves: a hidden toolbar cannot take focus.
    const show = () => {
      setTyping(false);
      if (bar) bar.style.visibility = "visible";
    };
    const onKey = (event: globalThis.KeyboardEvent) => {
      if (event.altKey && event.key === "F10") {
        event.preventDefault();
        show();
        bar?.querySelector<HTMLButtonElement>('button[tabindex="0"]')?.focus();
      } else if (event.key === "Tab" && !event.shiftKey && !event.defaultPrevented) {
        // Tab leaves the text for the toolbar, its next tab stop (unless the editor used it, e.g.
        // to indent a list item).
        show();
      }
    };
    const dom = editor.view.dom;
    dom.addEventListener("keydown", onKey);
    return () => dom.removeEventListener("keydown", onKey);
  }, [editor, bar, setTyping]);

  if (!host) return null;
  const range = block?.count;
  // The parent is for one block; drag and the options menu take a multi-selection too.
  const single = range ? null : block;
  const label = toolbarLabel(block, registry);
  const context = actionContext(editor, registry);
  const railAction = (id: string) => {
    const action = actions.get(id);
    if (!action || (action.contextual && !enabled.includes(action.id))) return null;
    return (
      <RailButton
        key={id}
        action={action}
        context={context}
        sideways={block?.row}
        disabled={!enabled.includes(id)}
        onRun={() => runBlockAction(action, editor, registry)}
      />
    );
  };
  const others = actions
    .list()
    .filter(
      (action) =>
        action.group === "toolbar" &&
        !["block.selectParent", "block.moveUp", "block.moveDown"].includes(action.id),
    )
    .map((action) => railAction(action.id));

  return createPortal(
    <>
      <div
        ref={setBar}
        role="toolbar"
        aria-orientation="horizontal"
        aria-label={range ? plural("editor.range.tools", range) : t("editor.toolbar.label", { block: label })}
        className="rubrel-block-toolbar flex items-center gap-0.5 rounded-sm border border-border bg-card p-0.5 shadow-overlay"
        onKeyDown={toolbarKeys(editor, "ArrowLeft", "ArrowRight")}
        onFocus={rememberFocus}
      >
        {single && single.path.length > 1 && (
          <>
            {railAction("block.selectParent")}
            <Divider />
          </>
        )}
        {block && (
          <BlockSwitcher
            editor={editor}
            registry={registry}
            actions={actions}
            icon={switcherIcon(block, registry)}
            // The visible name starts the accessible name (WCAG 2.5.3, label in name).
            name={block.type === "heading" && !range ? headingLabel(block.level) : label}
          />
        )}
        <DragHandle editor={editor} registry={registry} enabled={block !== null} range={range} />
        {railAction("block.moveUp")}
        {railAction("block.moveDown")}
        {others}
        {controls && <controls.BlockAndTextControls editor={editor} registry={registry} />}
        <Divider />
        {block && <BlockMenu editor={editor} registry={registry} actions={actions} />}
      </div>
      {block && (
        <AddBelow setButton={setPlus} editor={editor} registry={registry} actions={actions} label={label} />
      )}
    </>,
    host,
  );
}

// A button of the rail. The movers of blocks in a row go left and right (K6, C14), the same
// actions with other names and arrows.
function RailButton(props: {
  action: BlockAction;
  context: ReturnType<typeof actionContext>;
  // Blocks laid out in a row (the columns, buttons side by side) move left and right (K6, C14).
  sideways?: boolean;
  disabled: boolean;
  onRun: () => void;
}) {
  const { action, sideways } = props;
  const up = action.id === "block.moveUp";
  const side = sideways && (up || action.id === "block.moveDown");
  const name = side ? w(up ? "move.left" : "move.right") : undefined;
  return (
    <ToolButton
      label={name ?? actionLabel(action, props.context)}
      title={name ? `${name} (${formatShortcut(action.shortcut ?? "")})` : actionTitle(action, props.context)}
      shortcut={action.shortcut}
      onClick={props.onRun}
      disabled={props.disabled}
    >
      <Icon name={side ? (up ? "arrow-left" : "arrow-right") : action.icon} size={18} />
    </ToolButton>
  );
}

// The "+" under the current block, as in Gutenberg: it adds a block after this one, in the same
// container (a block in a column stays in the column). Where only one kind of block fits, a column
// in a row of columns, it adds that block at once (a new column), and is disabled when the row is
// full. It is for the mouse: from the keyboard, "/", the inserter panel and Mod-Alt-y do the same,
// so it is not a tab stop.
function AddBelow(props: {
  setButton: (element: HTMLButtonElement | null) => void;
  editor: Editor;
  registry: BlockRegistry;
  actions: BlockActions;
  label: string;
}) {
  const { editor, registry, actions, setButton } = props;
  const blockName = props.label;
  const sibling = useEditorState({
    editor,
    selector: ({ editor: current }) => {
      const context = actionContext(current, registry);
      if (!context) return null;
      const $start = current.state.doc.resolve(context.block.start);
      const paragraph = current.state.schema.nodes.paragraph;
      const index = $start.index();
      if (paragraph && $start.parent.canReplaceWith(index + 1, index + 1, paragraph)) return null;
      return { enabled: actions.get("block.insertAfter")?.enabled(context) ?? false };
    },
    equalityFn: (a, b) => a?.enabled === b?.enabled && (a === null) === (b === null),
  });
  const label = sibling
    ? t("editor.inserter.addSibling", { block: blockName })
    : t("editor.inserter.addBelow");
  return (
    <button
      ref={setButton}
      type="button"
      tabIndex={-1}
      // Outside the page's element but drawn over it: it takes the page's tokens (light on a theme's paper).
      data-theme={editor.view.dom.getAttribute("data-theme") ?? undefined}
      className="rubrel-add-below"
      aria-label={label}
      title={label}
      disabled={sibling?.enabled === false}
      onMouseDown={(event) => event.preventDefault()}
      onClick={(event) => {
        const action = actions.get("block.insertAfter");
        if (sibling && action) {
          runBlockAction(action, editor, registry);
          return;
        }
        editor.view.dom.dispatchEvent(new CustomEvent(APPENDER_EVENT, { detail: event.currentTarget }));
      }}
    >
      <span aria-hidden="true">+</span>
    </button>
  );
}

// Drags the current block, or every block of a multi-selection (drag-block.ts).
function DragHandle(props: { editor: Editor; registry: BlockRegistry; enabled: boolean; range?: number }) {
  const { editor, registry, enabled, range } = props;
  const label = range ? plural("editor.range.drag", range) : t("editor.toolbar.drag");
  return (
    <button
      type="button"
      draggable={enabled}
      disabled={!enabled}
      className={`${buttonClass} cursor-grab`}
      aria-label={label}
      title={label}
      onDragStart={(event) => {
        const located = locateBlock(editor.state, registry);
        if (!located) return;
        if (!located.count) {
          const node = editor.state.doc.nodeAt(located.start);
          const name = node ? blockLabel(node.type.name, registry) : "";
          return startBlockDrag(editor, located.start, event.dataTransfer, name);
        }
        const { to, count } = blockSpan(editor.state, located);
        startBlocksDrag(editor, located.start, to, event.dataTransfer, plural("editor.range.count", count));
      }}
    >
      <Icon name="grip-vertical" size={18} />
    </button>
  );
}

function Divider() {
  return <span aria-hidden="true" className="mx-0.5 h-5 w-px bg-border" />;
}

// The block type, which opens the transforms that apply (Gutenberg's block switcher). Transforms
// are checked when the menu opens, not on every keystroke.
function BlockSwitcher(props: {
  editor: Editor;
  registry: BlockRegistry;
  actions: BlockActions;
  name: string;
  icon: string;
}) {
  const { editor, registry, actions } = props;
  const transforms = () => {
    const context = actionContext(editor, registry);
    if (!context) return [];
    const node = context.block.count ? null : editor.state.doc.nodeAt(context.block.start);
    // The block types first, in their usual order, then the other transforms (group).
    const order = (id: string) => {
      const index = TRANSFORM_TARGETS.findIndex((target) => `block.transform.${target.id}` === id);
      return index === -1 ? TRANSFORM_TARGETS.length : index;
    };
    return actions
      .list()
      .filter((action) => action.group === "transform")
      .sort((a, b) => order(a.id) - order(b.id))
      .flatMap((action) => {
        const target = TRANSFORM_TARGETS.find((candidate) => `block.transform.${candidate.id}` === action.id);
        const current =
          target !== undefined &&
          node?.type.name === target.type &&
          (target.level === undefined || node.attrs.level === target.level);
        if (!current && !action.enabled(context)) return [];
        return [
          {
            id: action.id,
            label: actionLabel(action, context),
            checked: current,
            onSelect: () => runBlockAction(action, editor, registry),
          },
        ];
      });
  };
  const { name } = props;
  const text = (
    <>
      <Icon name={props.icon} size={18} />
      <span className="rubrel-switcher-name max-w-32 truncate px-1 text-sm font-medium">{name}</span>
    </>
  );
  // Every block has the switcher, as in Gutenberg: a section offers Ungroup, a column nothing yet.
  return (
    <ToolbarMenu
      label={t("editor.toolbar.transform", { block: name })}
      items={transforms}
      empty={t("editor.toolbar.noTransforms")}
      kind="radio"
    >
      {text}
    </ToolbarMenu>
  );
}

const headingLabel = (level: number | null) => {
  const target = TRANSFORM_TARGETS.find(
    (candidate) => candidate.type === "heading" && candidate.level === level,
  );
  return target ? t(target.label) : t("editor.block.heading");
};

// The block path, in the footer under the canvas as Gutenberg's: Document first (no block current:
// clearCurrentBlock), then the current block's ancestors and the block itself; each item selects
// its block. One tab stop; the arrow keys move along it.
export function BlockPath({ editor, registry }: { editor: Editor; registry: BlockRegistry }) {
  const block = useCurrentBlock(editor, registry);
  const shown = usePreferences().blockPath;
  const [bar, setBar] = useState<HTMLDivElement | null>(null);
  useRovingTabStops(bar);
  const steps = block?.path ?? [];
  // Editors may hide the path (K9, G9); its hooks run all the same.
  if (!shown) return null;
  return (
    <div
      ref={setBar}
      role="toolbar"
      aria-label={t("editor.path.label")}
      data-region=""
      className="rubrel-block-path"
      onKeyDown={toolbarKeys(editor, "ArrowLeft", "ArrowRight")}
      onFocus={rememberFocus}
    >
      <button
        type="button"
        className="rubrel-path-item"
        aria-current={steps.length === 0 ? "true" : undefined}
        onClick={() => clearCurrentBlock(editor)}
      >
        <Icon name="file-text" size={14} />
        {t("editor.path.document")}
      </button>
      {steps.map((step, index) => (
        <span key={step.pos} className="flex items-center">
          <span aria-hidden="true" className="rubrel-path-separator">
            ›
          </span>
          <button
            type="button"
            className="rubrel-path-item"
            aria-current={index === steps.length - 1 ? "true" : undefined}
            aria-label={t("editor.path.select", { block: blockLabel(step.type, registry) })}
            onMouseDown={(event) => event.preventDefault()}
            onClick={() => editor.chain().focus().setNodeSelection(step.pos).run()}
          >
            <Icon name={blockIcon(step.type, registry)} size={14} />
            {blockLabel(step.type, registry)}
          </button>
        </span>
      ))}
    </div>
  );
}
