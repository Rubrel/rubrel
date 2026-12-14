import type { Editor } from "@tiptap/core";
import { NodeSelection, TextSelection } from "@tiptap/pm/state";
import {
  memo,
  useEffect,
  useId,
  useLayoutEffect,
  useMemo,
  useRef,
  useState,
  type DragEvent,
  type KeyboardEvent,
} from "react";
import { t } from "../i18n";
import { matchesShortcut } from "./block-actions";
import { blockIcon, blockLabel } from "./block-label";
import { Icon } from "./Icon";
import { selectBlocks } from "./block-range";
import type { Overview } from "./DocumentOverview";
import {
  blockExcerpts,
  collapseOthers,
  moveBlockToTransaction,
  posAtPath,
  visibleRows,
  type TreeNode,
  type TreeRow,
} from "./document-tree";
import { COLLAPSE_OTHERS } from "./editor-chords";
import type { PanelProps } from "./panels";
import type { BlockRegistry } from "./registry";

type Side = "before" | "after";
type Drop = { key: string; side: Side } | null;

type RowProps = {
  row: TreeRow;
  label: string;
  icon: string;
  excerpt: string;
  selected: boolean;
  focusable: boolean;
  expanded: boolean;
  drop: Side | null;
  events: { current: RowEvents };
};

// Row handlers take the row's key: rows skipped by the memo may hold an outdated path.
type RowEvents = {
  click: (key: string, shift: boolean) => void;
  toggle: (key: string) => void;
  dragStart: (key: string, event: DragEvent) => void;
  dragOver: (key: string, event: DragEvent) => void;
  drop: (key: string, event: DragEvent) => void;
  dragEnd: () => void;
  // Opens the block menu for this row's block at a point of the screen.
  menu: (key: string, at: { x: number; y: number }) => void;
};

// What a row shows of its tree node; its path is not shown, so a structure change elsewhere in
// the document (a new paragraph above it) does not render it again.
const sameRow = (a: TreeRow, b: TreeRow) =>
  a.node.key === b.node.key &&
  a.node.type === b.node.type &&
  a.node.level === b.node.level &&
  a.node.container === b.node.container &&
  a.setSize === b.setSize &&
  a.posInSet === b.posInSet;

const sameProps = (a: RowProps, b: RowProps) =>
  sameRow(a.row, b.row) &&
  a.label === b.label &&
  a.icon === b.icon &&
  a.excerpt === b.excerpt &&
  a.selected === b.selected &&
  a.focusable === b.focusable &&
  a.expanded === b.expanded &&
  a.drop === b.drop &&
  a.events === b.events;

// One row of the tree. Memoized: while typing, only rows whose excerpt or selection changed
// render again. Handlers go through a ref so they never break the memo.
const Row = memo(function Row({
  row,
  label,
  icon,
  excerpt,
  selected,
  focusable,
  expanded,
  drop,
  events,
}: RowProps) {
  const { node } = row;
  // The row is named by its label and excerpt only, not by its options button ("Paragraph Two").
  const id = `rubrel-tree-${node.key}`;
  return (
    <li
      role="treeitem"
      aria-labelledby={excerpt ? `${id}-label ${id}-excerpt` : `${id}-label`}
      data-key={node.key}
      aria-level={node.level}
      aria-setsize={row.setSize}
      aria-posinset={row.posInSet}
      aria-expanded={node.container ? expanded : undefined}
      aria-selected={selected}
      tabIndex={focusable ? 0 : -1}
      draggable
      className={`rubrel-tree-row flex cursor-default items-center gap-1 rounded-sm py-0.5 pe-1 text-sm hover:bg-accent aria-selected:bg-accent ${drop ? `rubrel-tree-drop-${drop}` : ""}`}
      style={{ paddingInlineStart: `${(node.level - 1) * 0.75}rem` }}
      onClick={(event) => events.current.click(node.key, event.shiftKey)}
      onDragStart={(event) => events.current.dragStart(node.key, event)}
      onDragOver={(event) => events.current.dragOver(node.key, event)}
      onDrop={(event) => events.current.drop(node.key, event)}
      onDragEnd={() => events.current.dragEnd()}
      onContextMenu={(event) => {
        if (event.shiftKey) return;
        event.preventDefault();
        events.current.menu(node.key, { x: event.clientX, y: event.clientY });
      }}
    >
      <span
        aria-hidden="true"
        className="flex size-5 shrink-0 items-center justify-center text-muted-foreground"
        onClick={(event) => {
          if (!node.container) return;
          event.stopPropagation();
          events.current.toggle(node.key);
        }}
      >
        {node.container && <Icon name={expanded ? "chevron-down" : "chevron-right"} size={14} />}
      </span>
      <Icon name={icon} size={16} />
      <span id={`${id}-label`} className="shrink-0 font-medium">
        {label}
      </span>
      {/* A space between the words for the checks that read the visible text (axe). */}
      {excerpt && " "}
      {excerpt && (
        <span id={`${id}-excerpt`} className="min-w-0 truncate text-muted-foreground">
          {excerpt}
        </span>
      )}
      {/* The row's action: Tab from the row reaches it (the tree stays one tab stop, so Shift+Tab
          from the text still lands on the row), Enter or Space opens the block menu, ArrowLeft or
          Escape goes back to the row. Shift+F10 on the row opens the same menu. */}
      <button
        type="button"
        tabIndex={-1}
        onKeyDown={(event) => {
          if (event.key === "ArrowLeft" || event.key === "Escape") {
            event.preventDefault();
            event.stopPropagation();
            (event.currentTarget.closest("[role=treeitem]") as HTMLElement | null)?.focus();
            return;
          }
          // The tree's keys (Enter edits the block, arrows browse) belong to the row, not to its
          // button; Shift+F10 and the context menu key open the menu from either.
          if (!isMenuKey(event)) {
            event.stopPropagation();
          }
        }}
        aria-label={t("editor.listView.options", { block: label })}
        className="rubrel-tree-options ms-auto flex size-6 shrink-0 items-center justify-center rounded-sm hover:bg-background"

        onClick={(event) => {
          event.stopPropagation();
          const box = event.currentTarget.getBoundingClientRect();
          events.current.menu(node.key, { x: box.left, y: box.bottom });
        }}
      >
        <Icon name="ellipsis-vertical" size={16} />
      </button>
    </li>
  );
}, sameProps);

// Shift+F10 and the context menu key open the block menu.
const isMenuKey = (event: KeyboardEvent) =>
  (event.key === "F10" && event.shiftKey) || event.key === "ContextMenu";

// Tab from a row goes to its options button, the row's one action; from there, Tab leaves the tree.
function tabIntoRow(event: KeyboardEvent<HTMLUListElement>): boolean {
  const target = event.target as HTMLElement;
  if (event.key !== "Tab" || event.shiftKey || target.role !== "treeitem") return false;
  const options = target.querySelector<HTMLElement>(".rubrel-tree-options");
  if (!options) return false;
  event.preventDefault();
  options.focus();
  return true;
}

const parentPath = (path: readonly number[]) => path.slice(0, -1).join(".");

function parents(tree: readonly TreeNode[]): Map<string, string> {
  const map = new Map<string, string>();
  const visit = (nodes: readonly TreeNode[]) =>
    nodes.forEach((node) => {
      node.children.forEach((child) => map.set(child.key, node.key));
      visit(node.children);
    });
  visit(tree);
  return map;
}

// Scrolls the tree, never the page, to show a row.
function reveal(container: HTMLElement | null, row: Element | null | undefined) {
  if (!container || !row) return;
  const box = container.getBoundingClientRect();
  const rect = row.getBoundingClientRect();
  if (rect.top < box.top) container.scrollTop -= box.top - rect.top;
  else if (rect.bottom > box.bottom) container.scrollTop += rect.bottom - box.bottom;
}

// The list view: the document's blocks as a WAI-ARIA tree. Arrows browse, Space selects the block
// in the editor, Enter edits it, Shift extends the selection to sibling blocks, Alt+Shift+arrows
// move the block, drag and drop moves it elsewhere (ids kept). The tree follows the editor.
export function ListView({
  editor,
  registry,
  overview,
  openBlockMenu,
}: {
  editor: Editor;
  registry: BlockRegistry;
  overview: Overview;
  openBlockMenu: PanelProps["openBlockMenu"];
}) {
  const { tree, textVersion, selected } = overview;
  const [collapsed, setCollapsed] = useState<ReadonlySet<string>>(new Set());
  const [focusKey, setFocusKey] = useState<string | null>(null);
  const [drop, setDrop] = useState<Drop>(null);
  const container = useRef<HTMLUListElement>(null);
  const dragging = useRef<TreeRow | null>(null);
  // Key of the row a Shift selection extends from.
  const anchor = useRef<string | null>(null);
  const helpId = useId();

  const rows = useMemo(() => visibleRows(tree, collapsed), [tree, collapsed]);
  const rowByKey = useMemo(() => new Map(rows.map((row) => [row.node.key, row])), [rows]);
  const parentOf = useMemo(() => parents(tree), [tree]);
  const excerpts = useMemo(
    () => blockExcerpts(editor.state.doc, registry),
    // tree and textVersion: the document's structure or text changed.
    // eslint-disable-next-line react-hooks/exhaustive-deps
    [editor, registry, tree, textVersion],
  );
  const selectedSet = useMemo(() => new Set(selected.split(" ").filter(Boolean)), [selected]);
  const first = selected.split(" ")[0] ?? "";

  // The selected block stays visible: when the selection moves, its collapsed containers open
  // (adjusted during render, React's pattern for state derived from props) and the tree scrolls.
  const [shownFor, setShownFor] = useState(first);
  if (shownFor !== first) {
    setShownFor(first);
    const hidden: string[] = [];
    for (let key = parentOf.get(first); key; key = parentOf.get(key)) {
      if (collapsed.has(key)) hidden.push(key);
    }
    if (hidden.length > 0) setCollapsed(new Set([...collapsed].filter((key) => !hidden.includes(key))));
  }
  useEffect(() => {
    if (!first) return;
    const frame = requestAnimationFrame(() =>
      reveal(container.current, container.current?.querySelector(`[data-key="${CSS.escape(first)}"]`)),
    );
    return () => cancelAnimationFrame(frame);
  }, [first, rows]);

  const focusable = rows.some((row) => row.node.key === focusKey)
    ? focusKey
    : (rows.find((row) => selectedSet.has(row.node.key))?.node.key ?? rows[0]?.node.key ?? null);

  const focusRow = (key: string) => {
    setFocusKey(key);
    const element = container.current?.querySelector<HTMLElement>(`[data-key="${CSS.escape(key)}"]`);
    element?.focus();
    reveal(container.current, element);
  };

  // Puts focus back on a row after the document changed under it (moves keep its id).
  const refocus = (key: string) => requestAnimationFrame(() => focusRow(key));

  const selectRow = (row: TreeRow, edit: boolean) => {
    const { state } = editor;
    const pos = posAtPath(state.doc, row.node.path);
    const node = pos === null ? null : state.doc.nodeAt(pos);
    if (pos === null || !node) return;
    anchor.current = row.node.key;
    // Editing a text block puts the cursor at its end; otherwise the whole block is selected.
    const selection =
      edit && node.isTextblock
        ? TextSelection.create(state.doc, pos + node.nodeSize - 1)
        : NodeSelection.create(state.doc, pos);
    editor.view.dispatch(state.tr.setSelection(selection));
    if (edit) editor.commands.focus();
    // ProseMirror only scrolls to the selection when it has focus: the tree keeps it here.
    const dom = editor.view.nodeDOM(pos);
    if (dom instanceof HTMLElement) dom.scrollIntoView({ block: "nearest" });
  };

  // Shift: sibling blocks from the anchor row to this one become the selection. The anchor is the
  // last row selected from the tree while it stays selected; otherwise `origin`, the row the
  // keyboard comes from or the editor's selected block.
  const extendTo = (row: TreeRow, origin: TreeRow | undefined) => {
    const kept =
      anchor.current !== null && selectedSet.has(anchor.current) ? rowByKey.get(anchor.current) : undefined;
    const from = kept ?? origin;
    anchor.current = from?.node.key ?? null;
    const { state } = editor;
    if (!from || parentPath(from.node.path) !== parentPath(row.node.path)) return selectRow(row, false);
    const a = posAtPath(state.doc, from.node.path);
    const b = posAtPath(state.doc, row.node.path);
    const selection =
      a === null || b === null
        ? null
        : a === b
          ? NodeSelection.create(state.doc, a)
          : selectBlocks(state, a, b);
    if (selection) editor.view.dispatch(state.tr.setSelection(selection));
  };

  // Back to the text. A text block selected whole from the tree gets the cursor at its end
  // instead, so the next keystroke does not replace it.
  const backToText = () => {
    const { selection, doc, tr } = editor.state;
    if (selection instanceof NodeSelection && selection.node.isTextblock) {
      editor.view.dispatch(tr.setSelection(TextSelection.create(doc, selection.to - 1)));
    }
    editor.commands.focus();
  };

  const toggle = (row: TreeRow) =>
    setCollapsed((current) => {
      const next = new Set(current);
      if (!next.delete(row.node.key)) next.add(row.node.key);
      return next;
    });

  const move = (row: TreeRow, direction: "up" | "down") => {
    if (!selectedSet.has(row.node.key)) selectRow(row, false);
    if (editor.commands.moveBlock(direction)) refocus(row.node.key);
  };

  const sideOf = (event: DragEvent): Side => {
    const rect = event.currentTarget.getBoundingClientRect();
    return event.clientY < rect.top + rect.height / 2 ? "before" : "after";
  };

  const events = useRef<RowEvents>(null as unknown as RowEvents);
  // No dependency list: the handlers read this render's state.
  useLayoutEffect(() => {
    const withRow =
      <A extends unknown[]>(handler: (row: TreeRow, ...args: A) => void) =>
      (key: string, ...args: A) => {
        const row = rowByKey.get(key);
        if (row) handler(row, ...args);
      };
    events.current = {
      click: withRow((row, shift: boolean) => {
        setFocusKey(row.node.key);
        if (shift) extendTo(row, rowByKey.get(first));
        else selectRow(row, false);
      }),
      toggle: withRow(toggle),
      dragStart: withRow((row, event: DragEvent) => {
        dragging.current = row;
        event.dataTransfer.effectAllowed = "move";
        event.dataTransfer.setData("application/x-rubrel-block", row.node.key);
      }),
      dragOver: withRow((row, event: DragEvent) => {
        const source = dragging.current;
        if (!source) return;
        const side = sideOf(event);
        if (!moveBlockToTransaction(editor.state, source.node.path, row.node.path, side)) {
          if (drop) setDrop(null);
          return;
        }
        event.preventDefault();
        event.dataTransfer.dropEffect = "move";
        if (drop?.key !== row.node.key || drop.side !== side) setDrop({ key: row.node.key, side });
      }),
      drop: withRow((row, event: DragEvent) => {
        const source = dragging.current;
        if (!source) return;
        event.preventDefault();
        const tr = moveBlockToTransaction(editor.state, source.node.path, row.node.path, sideOf(event));
        if (tr) {
          editor.view.dispatch(tr);
          refocus(source.node.key);
        }
        dragging.current = null;
        setDrop(null);
      }),
      menu: withRow((row, at: { x: number; y: number }) => {
        if (!selectedSet.has(row.node.key)) selectRow(row, false);
        setFocusKey(row.node.key);
        const key = row.node.key;
        openBlockMenu({ ...at, returnFocus: () => focusRow(key) });
      }),
      dragEnd: () => {
        dragging.current = null;
        setDrop(null);
      },
    };
  });

  // Keys of the WAI-ARIA tree pattern, for the focused row at `index`.
  const treeKeys = (index: number, go: (target: TreeRow | undefined) => void): Record<string, () => void> => {
    const row = rows[index] as TreeRow;
    const { node } = row;
    const closed = collapsed.has(node.key);
    return {
      ArrowDown: () => go(rows[index + 1]),
      ArrowUp: () => go(rows[index - 1]),
      Home: () => go(rows[0]),
      End: () => go(rows[rows.length - 1]),
      ArrowRight: () => (node.container && closed ? toggle(row) : node.container && go(rows[index + 1])),
      ArrowLeft: () =>
        node.container && !closed
          ? toggle(row)
          : go(rows.find((candidate) => candidate.node.key === row.parent)),
      Enter: () => selectRow(row, true),
      " ": () => selectRow(row, false),
      Escape: () => backToText(),
    };
  };

  const onKeyDown = (event: KeyboardEvent<HTMLUListElement>) => {
    const index = rows.findIndex((row) => row.node.key === focusable);
    const row = rows[index];
    if (!row || tabIntoRow(event)) return;
    if (event.altKey && event.shiftKey && (event.key === "ArrowUp" || event.key === "ArrowDown")) {
      event.preventDefault();
      move(row, event.key === "ArrowUp" ? "up" : "down");
      return;
    }
    if (isMenuKey(event)) {
      event.preventDefault();
      const box = (event.target as HTMLElement).getBoundingClientRect();
      events.current.menu(row.node.key, { x: box.left + 24, y: box.bottom });
      return;
    }
    if (matchesShortcut(event, COLLAPSE_OTHERS)) {
      event.preventDefault();
      setCollapsed(collapseOthers(tree, row.node.key));
      return;
    }
    if (event.altKey || event.ctrlKey || event.metaKey) return;
    const go = (target: TreeRow | undefined) => {
      if (!target) return;
      focusRow(target.node.key);
      if (event.shiftKey) extendTo(target, row);
    };
    const action = treeKeys(index, go)[event.key];
    if (!action) return;
    event.preventDefault();
    action();
  };

  return (
    <div className="flex flex-col gap-2">
      <p id={helpId} className="text-sm text-muted-foreground">
        {t("editor.listView.help")}
      </p>
      <ul
        ref={container}
        role="tree"
        aria-label={t("editor.listView.label")}
        aria-describedby={helpId}
        aria-multiselectable="true"
        className="rubrel-tree flex flex-col overflow-auto"
        onKeyDown={onKeyDown}
      >
        {rows.map((row) => (
          <Row
            key={row.node.key}
            row={row}
            label={blockLabel(row.node.type, registry, row.node.styled)}
            icon={blockIcon(row.node.type, registry)}
            excerpt={excerpts.get(row.node.key) ?? ""}
            selected={selectedSet.has(row.node.key)}
            focusable={row.node.key === focusable}
            expanded={!collapsed.has(row.node.key)}
            drop={drop?.key === row.node.key ? drop.side : null}
            events={events}
          />
        ))}
      </ul>
    </div>
  );
}
