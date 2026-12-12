import { getSchema } from "@tiptap/core";
import type { Node as PMNode } from "@tiptap/pm/model";
import { EditorState, NodeSelection, TextSelection, type Transaction } from "@tiptap/pm/state";
import { describe, expect, it } from "vitest";
import { coreExtensions } from "./extensions";
import { createBlockRegistry } from "./registry";
import { addColumn, addRow, moveToCell, removeColumn, removeRow, tableAt } from "./table";

// Spec: ADR-0037; lot E of docs/specs/Editor-Gutenberg-parity.md (table rows, columns and keys).
const schema = getSchema(coreExtensions(createBlockRegistry()));

const grid = (rows: string[][]) =>
  schema.nodeFromJSON({
    type: "doc",
    content: [
      {
        type: "table",
        content: rows.map((cells) => ({
          type: "tableRow",
          content: cells.map((text) => ({
            type: "tableCell",
            content: text ? [{ type: "text", text }] : [],
          })),
        })),
      },
      { type: "paragraph" },
    ],
  });

// The position inside the cell holding `text`.
function stateIn(doc: PMNode, text: string): EditorState {
  let pos = -1;
  doc.descendants((node, at) => {
    if (pos < 0 && node.type.name === "tableCell" && node.textContent === text) pos = at + 1;
    return pos < 0;
  });
  return EditorState.create({ doc, selection: TextSelection.create(doc, pos) });
}

const texts = (state: EditorState | Transaction | null) => {
  const table = state?.doc.firstChild;
  const rows: string[][] = [];
  table?.forEach((row) => {
    const cells: string[] = [];
    row.forEach((cell) => cells.push(cell.textContent));
    rows.push(cells);
  });
  return rows;
};
const cursorCell = (tr: Transaction | null) => tr?.selection.$from.parent.textContent;

const doc = grid([
  ["a", "b"],
  ["c", "d"],
]);

describe("tableAt", () => {
  it("finds the cell of the cursor and the selected table", () => {
    expect(tableAt(stateIn(doc, "d"))?.cell).toEqual({ row: 1, column: 1 });
    const selected = EditorState.create({ doc, selection: NodeSelection.create(doc, 0) });
    expect(tableAt(selected)).toMatchObject({ pos: 0, cell: null });
  });
});

describe("rows and columns", () => {
  it("adds a row above or below the cursor, as wide as the table", () => {
    expect(texts(addRow(stateIn(doc, "a"), "after"))).toEqual([
      ["a", "b"],
      ["", ""],
      ["c", "d"],
    ]);
    expect(texts(addRow(stateIn(doc, "a"), "before"))).toEqual([
      ["", ""],
      ["a", "b"],
      ["c", "d"],
    ]);
  });

  it("adds a column before or after the cursor", () => {
    expect(texts(addColumn(stateIn(doc, "b"), "after"))).toEqual([
      ["a", "b", ""],
      ["c", "d", ""],
    ]);
    expect(texts(addColumn(stateIn(doc, "b"), "before"))).toEqual([
      ["a", "", "b"],
      ["c", "", "d"],
    ]);
  });

  it("removes the row and the column of the cursor, never the last one", () => {
    expect(texts(removeRow(stateIn(doc, "c")))).toEqual([["a", "b"]]);
    expect(texts(removeColumn(stateIn(doc, "a")))).toEqual([["b"], ["d"]]);
    expect(removeRow(stateIn(grid([["x", "y"]]), "x"))).toBeNull();
    expect(removeColumn(stateIn(grid([["x"], ["y"]]), "x"))).toBeNull();
  });

  it("acts at the end of a selected table and keeps it selected", () => {
    const tr = addRow(EditorState.create({ doc, selection: NodeSelection.create(doc, 0) }), "after");
    expect(texts(tr)).toEqual([
      ["a", "b"],
      ["c", "d"],
      ["", ""],
    ]);
    expect(tr?.selection).toBeInstanceOf(NodeSelection);
  });

  it("keeps ragged rows usable", () => {
    const ragged = grid([["a", "b"], ["c"]]);
    expect(texts(addColumn(stateIn(ragged, "b"), "after"))).toEqual([
      ["a", "b", ""],
      ["c", ""],
    ]);
    expect(texts(removeColumn(stateIn(ragged, "b")))).toEqual([["a"], ["c"]]);
  });
});

describe("moveToCell (Tab, Shift-Tab)", () => {
  it("selects the next or previous cell's text, across rows", () => {
    expect(cursorCell(moveToCell(stateIn(doc, "b"), 1))).toBe("c");
    expect(cursorCell(moveToCell(stateIn(doc, "c"), -1))).toBe("b");
    const tr = moveToCell(stateIn(doc, "a"), 1);
    expect(tr?.selection.empty).toBe(false);
  });

  it("adds a row from the last cell and stays put in the first one", () => {
    const tr = moveToCell(stateIn(doc, "d"), 1);
    expect(texts(tr)).toEqual([
      ["a", "b"],
      ["c", "d"],
      ["", ""],
    ]);
    expect(tr?.selection.$from.index(tr.selection.$from.depth - 1)).toBe(0);
    expect(moveToCell(stateIn(doc, "a"), -1)?.docChanged).toBe(false);
  });
});
