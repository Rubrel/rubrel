import { NodeSelection, TextSelection } from "@tiptap/pm/state";
import { describe, expect, it } from "vitest";
import { allBlocks, selectedBlocks } from "./block-clipboard";
import { cursorIn, docOf, node, p, registry } from "./test-state";

// Spec: ADR-0037, K3 of docs/specs/Editor-Gutenberg-parity.md (G25): Mod-c and Mod-x take whole
// blocks when blocks are selected, and the text otherwise.
describe("selectedBlocks", () => {
  const doc = docOf(p("A"), p("B"), node("section", [p("C")]));

  it("is null for a caret or text inside one block", () => {
    const state = cursorIn(doc, "A");
    expect(selectedBlocks(state, registry)).toBeNull();
    const text = state.apply(state.tr.setSelection(TextSelection.create(doc, 1, 2)));
    expect(selectedBlocks(text, registry)).toBeNull();
  });

  it("spans whole blocks for a multi-selection, from inside the first to inside the last", () => {
    const state = cursorIn(doc, "A");
    const range = state.apply(state.tr.setSelection(TextSelection.create(doc, 2, 4)));
    expect(selectedBlocks(range, registry)).toEqual({ from: 0, to: 6, count: 2 });
  });

  it("is the block for a selected block", () => {
    const state = cursorIn(doc, "A");
    const section = state.apply(state.tr.setSelection(NodeSelection.create(doc, 6)));
    expect(selectedBlocks(section, registry)).toEqual({ from: 6, to: doc.content.size, count: 1 });
  });
});

// Spec: ADR-0037, K2: "Copy all blocks" in the top bar's options menu takes the whole entry.
describe("allBlocks", () => {
  it("spans every top-level block, containers with their content", () => {
    const doc = docOf(p("A"), node("section", [p("B"), p("C")]), p("D"));
    expect(allBlocks({ doc })).toEqual({ from: 0, to: doc.content.size, count: 3 });
    expect(doc.slice(0, doc.content.size).content.textBetween(0, doc.content.size, " ")).toBe("A B C D");
  });
});
