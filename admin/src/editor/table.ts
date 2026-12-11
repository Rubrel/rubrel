import { Extension, Node, type Editor } from "@tiptap/core";
import { Fragment, type Node as PMNode } from "@tiptap/pm/model";
import {
  NodeSelection,
  Selection,
  TextSelection,
  type EditorState,
  type Transaction,
} from "@tiptap/pm/state";
import { TABLE_CELL, TABLE_ROW } from "./table-content";

// A light table for the table block (content "table" in its schema): rows of cells holding
// formatted text. No cell selection, merging or resizing, which would need prosemirror-tables and
// about 11.5 kB more in the editor chunk; editors get what Gutenberg's table block offers.

export const TableRow = Node.create({
  name: TABLE_ROW,
  content: `${TABLE_CELL}+`,
  parseHTML: () => [{ tag: "tr" }],
  renderHTML: () => ["tr", 0],
});

export const TableCell = Node.create({
  name: TABLE_CELL,
  content: "inline*",
  // Backspace or Delete at the edge of a cell never merges it with its neighbour.
  isolating: true,
  // Spreadsheets paste cells holding paragraphs: their text joins the cell.
  parseHTML: () => [
    { tag: "td" },
    { tag: "th" },
    { tag: "p", context: `${TABLE_CELL}/`, skip: true, priority: 60 },
  ],
  renderHTML: () => ["td", 0],
});

const isTable = (node: PMNode) => node.type.contentMatch.defaultType?.name === TABLE_ROW;

export type TableAt = {
  pos: number;
  node: PMNode;
  // Cell of the cursor, or null when the whole table is selected.
  cell: { row: number; column: number } | null;
};

// The table around the selection: the selected table, or the table holding the cursor.
export function tableAt(state: EditorState): TableAt | null {
  const { selection } = state;
  if (selection instanceof NodeSelection && isTable(selection.node)) {
    return { pos: selection.from, node: selection.node, cell: null };
  }
  const { $from } = selection;
  for (let depth = $from.depth; depth >= 0; depth--) {
    const node = $from.node(depth);
    if (!isTable(node)) continue;
    const inCell = $from.depth >= depth + 2;
    return {
      pos: $from.before(depth),
      node,
      cell: inCell ? { row: $from.index(depth), column: $from.index(depth + 1) } : null,
    };
  }
  return null;
}

const matrix = (table: PMNode) => {
  const rows: PMNode[][] = [];
  table.forEach((row) => {
    const cells: PMNode[] = [];
    row.forEach((cell) => cells.push(cell));
    rows.push(cells);
  });
  return rows;
};

export const tableSize = (table: PMNode) => {
  const rows = matrix(table);
  return { rows: rows.length, columns: Math.max(0, ...rows.map((cells) => cells.length)) };
};

// Position of the text of a cell, from the table's position.
function cellRange(tablePos: number, table: PMNode, row: number, column: number) {
  let pos = tablePos + 1;
  for (let r = 0; r < row; r++) pos += table.child(r).nodeSize;
  const rowNode = table.child(row);
  pos += 1;
  const index = Math.min(column, rowNode.childCount - 1);
  for (let c = 0; c < index; c++) pos += rowNode.child(c).nodeSize;
  return { from: pos + 1, to: pos + rowNode.child(index).nodeSize - 1 };
}

// Replaces the table with new rows in one step (one undo), then puts the cursor in `focus`, or
// keeps the table selected when the cursor was not in it.
function rebuild(state: EditorState, at: TableAt, rows: PMNode[][], focus: { row: number; column: number }) {
  const rowType = state.schema.nodes[TABLE_ROW];
  if (!rowType) return null;
  const table = at.node.copy(Fragment.from(rows.map((cells) => rowType.create(null, cells))));
  const tr = state.tr.replaceWith(at.pos, at.pos + at.node.nodeSize, table);
  if (!at.cell) return tr.setSelection(NodeSelection.create(tr.doc, at.pos));
  const range = cellRange(at.pos, table, focus.row, focus.column);
  return tr.setSelection(TextSelection.create(tr.doc, range.to)).scrollIntoView();
}

const emptyCell = (state: EditorState) => state.schema.nodes[TABLE_CELL]?.create();

export type Side = "before" | "after";

export function addRow(state: EditorState, side: Side, column?: number): Transaction | null {
  const at = tableAt(state);
  const cell = emptyCell(state);
  if (!at || !cell) return null;
  const rows = matrix(at.node);
  const { columns } = tableSize(at.node);
  const row = at.cell ? at.cell.row + (side === "after" ? 1 : 0) : rows.length;
  rows.splice(
    row,
    0,
    Array.from({ length: columns }, () => cell),
  );
  return rebuild(state, at, rows, { row, column: column ?? at.cell?.column ?? 0 });
}

export function removeRow(state: EditorState): Transaction | null {
  const at = tableAt(state);
  if (!at || at.node.childCount <= 1) return null;
  const rows = matrix(at.node);
  const row = at.cell?.row ?? rows.length - 1;
  rows.splice(row, 1);
  return rebuild(state, at, rows, { row: Math.min(row, rows.length - 1), column: at.cell?.column ?? 0 });
}

export function addColumn(state: EditorState, side: Side): Transaction | null {
  const at = tableAt(state);
  const cell = emptyCell(state);
  if (!at || !cell) return null;
  const rows = matrix(at.node);
  const column = at.cell ? at.cell.column + (side === "after" ? 1 : 0) : tableSize(at.node).columns;
  rows.forEach((cells) => cells.splice(Math.min(column, cells.length), 0, cell));
  return rebuild(state, at, rows, { row: at.cell?.row ?? 0, column });
}

export function removeColumn(state: EditorState): Transaction | null {
  const at = tableAt(state);
  const cell = emptyCell(state);
  const { columns } = at ? tableSize(at.node) : { columns: 0 };
  if (!at || !cell || columns <= 1) return null;
  const rows = matrix(at.node);
  const column = at.cell?.column ?? columns - 1;
  rows.forEach((cells) => {
    if (column < cells.length) cells.splice(column, 1);
    if (cells.length === 0) cells.push(cell);
  });
  return rebuild(state, at, rows, { row: at.cell?.row ?? 0, column: Math.max(0, column - 1) });
}

// Tab and Shift-Tab move between cells and select the text of the next one; Tab in the last cell
// adds a row. The arrow keys leave the table (moveVertically), so the keyboard is never trapped in it.
export function moveToCell(state: EditorState, direction: 1 | -1): Transaction | null {
  const at = tableAt(state);
  if (!at?.cell) return null;
  const rows = matrix(at.node);
  let { row, column } = at.cell;
  column += direction;
  if (column < 0) {
    row -= 1;
    column = (rows[row]?.length ?? 1) - 1;
  } else if (column >= (rows[row]?.length ?? 0)) {
    row += 1;
    column = 0;
  }
  if (row < 0) return state.tr;
  if (row >= rows.length) return addRow(state, "after", 0);
  const range = cellRange(at.pos, at.node, row, column);
  return state.tr.setSelection(TextSelection.create(state.doc, range.from, range.to)).scrollIntoView();
}

// ArrowUp and ArrowDown on the first or last line of a cell go to the cell above or below, and
// from the first or last row out of the table. With nothing beyond, the gap cursor plugin takes over.
function moveVertically(editor: Editor, direction: 1 | -1): boolean {
  const { state, view } = editor;
  const at = tableAt(state);
  if (!at?.cell || !view.endOfTextblock(direction > 0 ? "down" : "up")) return false;
  const row = at.cell.row + direction;
  let selection: Selection | null;
  if (row >= 0 && row < at.node.childCount) {
    const range = cellRange(at.pos, at.node, row, at.cell.column);
    selection = TextSelection.create(state.doc, direction > 0 ? range.from : range.to);
  } else {
    const $outside = state.doc.resolve(direction > 0 ? at.pos + at.node.nodeSize : at.pos);
    selection = Selection.findFrom($outside, direction, true) ?? Selection.findFrom($outside, direction);
  }
  if (!selection) return false;
  view.dispatch(state.tr.setSelection(selection).scrollIntoView());
  return true;
}

function run(editor: Editor, tr: Transaction | null): boolean {
  if (!tr) return false;
  editor.view.dispatch(tr);
  return true;
}

const inCell = (editor: Editor) => editor.state.selection.$from.parent.type.name === TABLE_CELL;

export const TableKeys = Extension.create({
  name: "tableKeys",
  // Ahead of list indentation and the default Enter, which would split the cell.
  priority: 1000,
  addKeyboardShortcuts() {
    return {
      ArrowDown: () => moveVertically(this.editor, 1),
      ArrowUp: () => moveVertically(this.editor, -1),
      Tab: () => inCell(this.editor) && run(this.editor, moveToCell(this.editor.state, 1)),
      "Shift-Tab": () => inCell(this.editor) && run(this.editor, moveToCell(this.editor.state, -1)),
      // A new line inside the cell, as in Gutenberg's table.
      // setHardBreak refuses isolating nodes, so the break is inserted directly.
      Enter: () => inCell(this.editor) && this.editor.commands.insertContent({ type: "hardBreak" }),
    };
  },
});

export const tableExtensions = [TableRow, TableCell, TableKeys];
