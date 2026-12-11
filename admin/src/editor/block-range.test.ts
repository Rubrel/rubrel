import { getSchema } from "@tiptap/core";
import type { Node as PMNode } from "@tiptap/pm/model";
import { AllSelection, EditorState, NodeSelection, TextSelection } from "@tiptap/pm/state";
import { describe, expect, it } from "vitest";
import { blocksOfRange, removeBlockRangeTransaction, selectBlocks, selectedBlockRange } from "./block-range";
import { coreExtensions } from "./extensions";
import { locateBlock, moveBlockTransaction } from "./move-block";
import { createBlockRegistry } from "./registry";

// Spec: ADR-0037 (block selection and actions on several blocks at once).
const must = <T>(value: T | null | undefined): T => {
  if (value === null || value === undefined) throw new Error("expected a value");
  return value;
};
const registry = createBlockRegistry();
const schema = getSchema(coreExtensions(registry));
const p = (text: string) => ({ type: "paragraph", content: [{ type: "text", text }] });
const doc = schema.nodeFromJSON({
  type: "doc",
  content: [
    p("A"),
    p("B"),
    p("C"),
    {
      type: "columns",
      content: [
        { type: "column", content: [p("C1"), p("C2")] },
        { type: "column", content: [p("D")] },
      ],
    },
    {
      type: "bulletList",
      content: [
        { type: "listItem", content: [p("L1")] },
        { type: "listItem", content: [p("L2")] },
      ],
    },
  ],
});

const textPos = (node: PMNode, text: string, end = false) => {
  let at = -1;
  node.descendants((child, pos) => {
    if (at < 0 && child.isTextblock && child.textContent === text)
      at = pos + 1 + (end ? child.content.size : 0);
  });
  return at;
};
const select = (from: string, to: string, base = doc) =>
  EditorState.create({
    doc: base,
    selection: TextSelection.create(base, textPos(base, from), textPos(base, to, true)),
  });
const texts = (state: EditorState) => {
  const out: string[] = [];
  state.doc.descendants((node) => {
    if (node.isTextblock) out.push(node.textContent);
  });
  return out;
};
const types = (state: EditorState) => {
  const range = selectedBlockRange(state, registry);
  return range ? blocksOfRange(range).map(({ node }) => node.textContent || node.type.name) : null;
};

describe("selectedBlockRange", () => {
  it("is the sibling blocks a text selection spans", () => {
    expect(types(select("A", "C"))).toEqual(["A", "B", "C"]);
  });

  it("is null for a cursor, a selection inside one block and a selected node", () => {
    expect(selectedBlockRange(EditorState.create({ doc }), registry)).toBeNull();
    expect(types(select("A", "A"))).toBeNull();
    expect(
      selectedBlockRange(EditorState.create({ doc, selection: NodeSelection.create(doc, 0) }), registry),
    ).toBeNull();
  });

  it("climbs to the closest common container", () => {
    expect(types(select("C1", "C2"))).toEqual(["C1", "C2"]);
    expect(types(select("C2", "D"))).toEqual(["C1C2", "D"]);
    expect(types(select("C", "D"))).toEqual(["C", "C1C2D"]);
  });

  it("treats a list as one block, as the block toolbar does", () => {
    expect(types(select("L1", "L2"))).toBeNull();
    expect(types(select("C", "L1"))).toEqual(["C", "C1C2D", "L1L2"]);
  });

  it("covers the whole page for select all", () => {
    const state = EditorState.create({ doc, selection: new AllSelection(doc) });
    expect(blocksOfRange(must(selectedBlockRange(state, registry)))).toHaveLength(5);
  });

  it("makes the range's first block the located block, with the range's size as count", () => {
    expect(locateBlock(select("C2", "D"), registry)).toMatchObject({ index: 0, count: 2, parentDepth: 1 });
  });
});

describe("selectBlocks", () => {
  it("selects sibling blocks in either direction", () => {
    const state = EditorState.create({ doc });
    const b = textPos(doc, "B") - 1;
    const c = textPos(doc, "C") - 1;
    const forward = must(selectBlocks(state, b, c));
    expect(types(state.apply(state.tr.setSelection(forward)))).toEqual(["B", "C"]);
    const backward = must(selectBlocks(state, c, b));
    expect(backward.head).toBeLessThan(backward.anchor);
  });
});

describe("moving a range", () => {
  it("moves all its blocks and keeps them selected", () => {
    const state = select("B", "C");
    const tr = must(moveBlockTransaction(state, registry, "up"));
    const moved = state.apply(tr);
    expect(texts(moved).slice(0, 3)).toEqual(["B", "C", "A"]);
    expect(types(moved)).toEqual(["B", "C"]);
  });

  it("stops when the last block of the range has no next sibling", () => {
    expect(moveBlockTransaction(select("C1", "C2"), registry, "down")).toBeNull();
    const state = select("A", "B");
    expect(texts(state.apply(must(moveBlockTransaction(state, registry, "down")))).slice(0, 3)).toEqual([
      "C",
      "A",
      "B",
    ]);
  });
});

describe("removeBlockRangeTransaction", () => {
  it("removes the blocks of the range", () => {
    const state = select("A", "B");
    expect(texts(state.apply(must(removeBlockRangeTransaction(state, registry)))).slice(0, 2)).toEqual([
      "C",
      "C1",
    ]);
  });

  it("leaves the smallest valid content when a container would be empty", () => {
    const state = select("C1", "C2");
    const removed = state.apply(must(removeBlockRangeTransaction(state, registry)));
    expect(texts(removed)).toEqual(["A", "B", "C", "", "D", "L1", "L2"]);
  });

  it("refills a container with its minimum content, and needs a range", () => {
    const columns = schema.nodeFromJSON({
      type: "doc",
      content: [
        {
          type: "columns",
          content: [
            { type: "column", content: [p("X")] },
            { type: "column", content: [p("Y")] },
          ],
        },
      ],
    });
    const state = select("X", "Y", columns);
    const refilled = state.apply(must(removeBlockRangeTransaction(state, registry)));
    expect(refilled.doc.firstChild?.childCount).toBe(2);
    expect(texts(refilled)).toEqual(["", ""]);
    expect(removeBlockRangeTransaction(EditorState.create({ doc: columns }), registry)).toBeNull();
  });
});
