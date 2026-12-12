import type { BlockDocument } from "./types";

// Node types inside a table block (content "table"). They are parts of the table, not blocks: no
// id, no inspector, no block toolbar of their own, like list items in a list.
export const TABLE_ROW = "tableRow";
export const TABLE_CELL = "tableCell";

// A new table: a header row and one row of data, two columns, as Gutenberg suggests.
const NEW_TABLE = { rows: 2, columns: 2 };

export function emptyRows(rows = NEW_TABLE.rows, columns = NEW_TABLE.columns): BlockDocument[] {
  return Array.from({ length: rows }, () => ({
    type: TABLE_ROW,
    content: Array.from({ length: columns }, () => ({ type: TABLE_CELL })),
  }));
}
