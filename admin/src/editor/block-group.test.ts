import { NodeSelection } from "@tiptap/pm/state";
import type { Editor } from "@tiptap/core";
import { createBlockActions } from "./block-actions";
import { duplicateTransaction, EDIT_BLOCK_ACTIONS, removeTransaction } from "./block-edit";
import { describe, expect, it } from "vitest";
import { GROUP_BLOCK_ACTIONS, groupTransaction, ungroupTransaction } from "./block-group";
import { TextSelection } from "@tiptap/pm/state";
import { apply, cursorIn, docOf, ids, node, nodeSelected, outline, p, registry, target } from "./test-state";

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

// Spec: ADR-0037, parity review C2: with several blocks selected, only the actions that act on all
// of them apply; group wraps them all.
describe("actions on a multi-selection", () => {
  const doc = docOf(p("A"), p("B"), p("C"));
  const state = cursorIn(doc, "A");
  const range = state.apply(state.tr.setSelection(TextSelection.create(doc, 2, 5)));
  const actions = createBlockActions([...EDIT_BLOCK_ACTIONS, ...GROUP_BLOCK_ACTIONS]);
  const context = (current: typeof state) => ({
    editor: { state: current } as Editor,
    registry,
    block: target(current),
  });

  it("disables the actions that would change only the first block", () => {
    expect(target(range).count).toBe(2);
    const enabled = (current: typeof state) =>
      actions
        .list()
        .filter((action) => action.enabled(context(current)))
        .map((action) => action.id);
    // K3: duplicate acts on every selected block too.
    expect(enabled(range)).toEqual(["block.duplicate", "block.remove", "block.group"]);
    expect(enabled(state)).toContain("block.duplicate");
  });

  // Spec: ADR-0037, K3 (E4): duplicating a multi-selection copies every block, with new ids.
  it("duplicates every selected block after the last one and selects the copies", () => {
    const next = apply(range, duplicateTransaction(range, target(range)));
    expect(outline(next.doc)).toEqual([
      "paragraph:A",
      "paragraph:B",
      "paragraph:A",
      "paragraph:B",
      "paragraph:C",
    ]);
    expect(target(next)).toMatchObject({ index: 2, count: 2 });
  });

  it("removes every selected block", () => {
    const next = apply(range, removeTransaction(range, target(range)));
    expect(outline(next.doc)).toEqual(["paragraph:C"]);
    const all = range.apply(range.tr.setSelection(TextSelection.create(doc, 2, 8)));
    expect(outline(apply(all, removeTransaction(all, target(all))).doc)).toEqual(["paragraph:"]);
  });

  it("groups every selected block", () => {
    const group = actions.get("block.group");
    const block = target(range);
    expect(group?.enabled(context(range))).toBe(true);
    const next = apply(range, groupTransaction(range, block, block.index, block.index + 1));
    expect(outline(next.doc)).toEqual(["section[paragraph:A,paragraph:B]", "paragraph:C"]);
  });
});
