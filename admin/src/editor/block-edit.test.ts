import { Schema } from "@tiptap/pm/model";
import { NodeSelection } from "@tiptap/pm/state";
import { describe, expect, it } from "vitest";
import { duplicateTransaction, insertTransaction, removeTransaction, withoutIds } from "./block-edit";
import { apply, cursorIn, docOf, ids, node, nodeSelected, outline, p, target } from "./test-state";

// Spec: ADR-0037 (Gutenberg parity, lot A: duplicate, insert before and after, remove).
const columns = (...texts: string[]) =>
  node(
    "columns",
    texts.map((text) => node("column", [p(text)])),
  );

describe("duplicate", () => {
  it("inserts a copy after the block, with no ids, and moves the cursor into it", () => {
    const state = cursorIn(docOf(p("A"), p("B")), "A");
    const next = apply(state, duplicateTransaction(state, target(state)));
    expect(outline(next.doc)).toEqual(["paragraph:A", "paragraph:A", "paragraph:B"]);
    expect(ids(next.doc)).toEqual([ids(state.doc)[0], null, ids(state.doc)[1]]);
    expect(next.selection.from).toBe(state.selection.from + 3);
  });

  it("clears every id inside a copied container, and keeps it selected", () => {
    const state = nodeSelected(docOf(node("section", [columns("L", "R")])), "section");
    const next = apply(state, duplicateTransaction(state, target(state)));
    const copy = next.doc.child(1);
    expect(outline(next.doc)[1]).toBe("section[columns[column[paragraph:L],column[paragraph:R]]]");
    expect(ids(copy).every((id) => id === null)).toBe(true);
    expect(ids(next.doc.child(0)).every((id) => id !== null)).toBe(true);
    expect(next.selection).toBeInstanceOf(NodeSelection);
    expect(next.selection.from).toBe(copy.nodeSize);
  });

  it("refuses a fifth column", () => {
    const full = nodeSelected(docOf(columns("1", "2", "3", "4")), "column");
    expect(duplicateTransaction(full, target(full))).toBeNull();
    const three = nodeSelected(docOf(columns("1", "2", "3")), "column");
    expect(outline(apply(three, duplicateTransaction(three, target(three))).doc)[0]).toMatch(
      /^columns\[(column\[paragraph:\d\],?){4}\]$/,
    );
  });

  it("keeps marks and nested ids out of the copy", () => {
    const copy = withoutIds(docOf(node("blockquote", [p("Q")])).child(0));
    expect(ids(copy)).toEqual([null]);
    expect(copy.attrs.id).toBeNull();
  });

  it("never keeps the HTML anchor, which must stay unique on the page", () => {
    const schema = new Schema({
      nodes: {
        doc: { content: "block+" },
        text: { group: "inline" },
        block: {
          group: "block",
          attrs: { id: { default: null }, anchor: { default: null } },
          content: "inline*",
        },
      },
    });
    const copy = withoutIds(schema.nodeFromJSON({ type: "block", attrs: { id: "x", anchor: "intro" } }));
    expect(copy.attrs).toEqual({ id: null, anchor: null });
  });
});

describe("insert before and after", () => {
  it("adds an empty paragraph and puts the cursor in it", () => {
    const state = cursorIn(docOf(p("A"), p("B")), "B");
    const before = apply(state, insertTransaction(state, target(state), "before"));
    expect(outline(before.doc)).toEqual(["paragraph:A", "paragraph:", "paragraph:B"]);
    expect(before.selection.$from.parent.textContent).toBe("");
    expect(before.selection.$from.index(0)).toBe(1);
    const after = apply(state, insertTransaction(state, target(state), "after"));
    expect(outline(after.doc)).toEqual(["paragraph:A", "paragraph:B", "paragraph:"]);
    expect(after.selection.$from.index(0)).toBe(2);
  });

  it("adds a column next to a column, up to the maximum", () => {
    const state = nodeSelected(docOf(columns("1", "2")), "column");
    const next = apply(state, insertTransaction(state, target(state), "after"));
    expect(outline(next.doc)).toEqual([
      "columns[column[paragraph:1],column[paragraph:],column[paragraph:2]]",
    ]);
    const full = nodeSelected(docOf(columns("1", "2", "3", "4")), "column");
    expect(insertTransaction(full, target(full), "before")).toBeNull();
  });
});

describe("remove", () => {
  it("removes the block and moves the cursor to the end of the previous one", () => {
    const state = cursorIn(docOf(p("A"), p("B"), p("C")), "B");
    const next = apply(state, removeTransaction(state, target(state)));
    expect(outline(next.doc)).toEqual(["paragraph:A", "paragraph:C"]);
    expect(next.selection.$from.parent.textContent).toBe("A");
    expect(next.selection.$from.parentOffset).toBe(1);
  });

  it("moves the cursor to the next block when the first one goes", () => {
    const state = cursorIn(docOf(p("A"), p("B")), "A");
    expect(apply(state, removeTransaction(state, target(state))).selection.$from.parent.textContent).toBe(
      "B",
    );
  });

  it("leaves an empty paragraph in place of the last block of a column or of the page", () => {
    const column = cursorIn(docOf(columns("L", "R")), "L");
    expect(outline(apply(column, removeTransaction(column, target(column))).doc)).toEqual([
      "columns[column[paragraph:],column[paragraph:R]]",
    ]);
    const page = cursorIn(docOf(p("Only")), "Only");
    expect(outline(apply(page, removeTransaction(page, target(page))).doc)).toEqual(["paragraph:"]);
  });

  it("refuses to go under the minimum number of columns", () => {
    const state = nodeSelected(docOf(columns("L", "R")), "column");
    expect(removeTransaction(state, target(state))).toBeNull();
  });
});
