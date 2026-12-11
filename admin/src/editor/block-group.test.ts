import { NodeSelection } from "@tiptap/pm/state";
import { describe, expect, it } from "vitest";
import { groupTransaction, ungroupTransaction } from "./block-group";
import { apply, cursorIn, docOf, ids, node, nodeSelected, outline, p, target } from "./test-state";

// Spec: ADR-0037 (Gutenberg parity, lot A: group and ungroup).
describe("group", () => {
  it("wraps the block in a section, keeps its id and selects the section", () => {
    const state = cursorIn(docOf(p("A"), p("B")), "B");
    const next = apply(state, groupTransaction(state, target(state)));
    expect(outline(next.doc)).toEqual(["paragraph:A", "section[paragraph:B]"]);
    expect(ids(next.doc)).toEqual([ids(state.doc)[0], null, ids(state.doc)[1]]);
    expect(next.selection).toBeInstanceOf(NodeSelection);
    expect((next.selection as NodeSelection).node.type.name).toBe("section");
  });

  it("wraps a range of siblings, ready for multi-selection", () => {
    const state = cursorIn(docOf(p("A"), p("B"), p("C")), "A");
    const next = apply(state, groupTransaction(state, target(state), 0, 1));
    expect(outline(next.doc)).toEqual(["section[paragraph:A,paragraph:B]", "paragraph:C"]);
    expect(groupTransaction(state, target(state), 1, 3)).toBeNull();
  });

  it("groups a block inside a column but never a column itself", () => {
    const doc = docOf(node("columns", [node("column", [p("L")]), node("column", [p("R")])]));
    const inColumn = cursorIn(doc, "L");
    expect(outline(apply(inColumn, groupTransaction(inColumn, target(inColumn))).doc)).toEqual([
      "columns[column[section[paragraph:L]],column[paragraph:R]]",
    ]);
    const column = nodeSelected(doc, "column");
    expect(groupTransaction(column, target(column))).toBeNull();
  });
});

describe("ungroup", () => {
  it("puts a section's blocks in its place, with their ids", () => {
    const state = nodeSelected(docOf(p("A"), node("section", [p("B"), p("C")])), "section");
    const next = apply(state, ungroupTransaction(state, target(state)));
    expect(outline(next.doc)).toEqual(["paragraph:A", "paragraph:B", "paragraph:C"]);
    expect(ids(next.doc)).toEqual(ids(state.doc).filter((id) => !String(id).startsWith("section")));
    expect(next.selection.$from.parent.textContent).toBe("B");
  });

  it("works for a group, not for other blocks", () => {
    const group = nodeSelected(docOf(node("group", [p("G")])), "group");
    expect(outline(apply(group, ungroupTransaction(group, target(group))).doc)).toEqual(["paragraph:G"]);
    const columns = nodeSelected(
      docOf(node("columns", [node("column", [p("L")]), node("column", [p("R")])])),
      "columns",
    );
    expect(ungroupTransaction(columns, target(columns))).toBeNull();
    const text = cursorIn(docOf(p("T")), "T");
    expect(ungroupTransaction(text, target(text))).toBeNull();
  });
});
