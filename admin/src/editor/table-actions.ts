import type { EditorState, Transaction } from "@tiptap/pm/state";
import type { MessageKey } from "../i18n";
import { addColumn, addRow, removeColumn, removeRow } from "./table";

// The row and column actions of a table, for the inspector's controls and the toolbar's menu.
export type Action = { key: MessageKey; run: (state: EditorState) => Transaction | null };

export const ROWS: Action[] = [
  { key: "editor.table.rowBefore", run: (state) => addRow(state, "before") },
  { key: "editor.table.rowAfter", run: (state) => addRow(state, "after") },
  { key: "editor.table.rowRemove", run: removeRow },
];
export const COLUMNS: Action[] = [
  { key: "editor.table.columnBefore", run: (state) => addColumn(state, "before") },
  { key: "editor.table.columnAfter", run: (state) => addColumn(state, "after") },
  { key: "editor.table.columnRemove", run: removeColumn },
];
