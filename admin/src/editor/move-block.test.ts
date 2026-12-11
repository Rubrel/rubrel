import { getSchema } from "@tiptap/core";
import { EditorState, NodeSelection, TextSelection } from "@tiptap/pm/state";
import { describe, expect, it } from "vitest";
import { coreExtensions } from "./extensions";
import { moveBlockTransaction } from "./move-block";
import { createBlockRegistry } from "./registry";

// Spec: ADR-0037 (move blocks without dragging: WCAG 2.2, 2.5.7).
const registry = createBlockRegistry();
const schema = getSchema(coreExtensions(registry));
const p = (text: string) => ({ type: "paragraph", content: [{ type: "text", text }] });
const doc = schema.nodeFromJSON({
  type: "doc",
  content: [
    p("A"),
    p("B"),
    {
      type: "columns",
      content: [
        { type: "column", content: [p("C1"), p("C2")] },
        { type: "column", content: [p("D")] },
      ],
    },
  ],
});
const texts = (state: EditorState) => {
  const out: string[] = [];
  state.doc.descendants((node) => {
    if (node.isTextblock) out.push(node.textContent);
  });
  return out;
};
const cursorIn = (text: string) => {
  let at = 0;
  doc.descendants((node, pos) => {
    if (node.isTextblock && node.textContent === text) at = pos + 1;
  });
  return EditorState.create({ doc, selection: TextSelection.create(doc, at) });
};

const move = (state: EditorState, direction: "up" | "down") => {
  const tr = moveBlockTransaction(state, registry, direction);
  if (!tr) throw new Error("block did not move");
  return state.apply(tr);
};

describe("moveBlockTransaction", () => {
  it("swaps a top-level paragraph with its neighbor and keeps the cursor in it", () => {
    const state = move(cursorIn("B"), "up");
    expect(texts(state)).toEqual(["B", "A", "C1", "C2", "D"]);
    expect(state.selection.$from.parent.textContent).toBe("B");
  });

  it("moves within a column, never out of it", () => {
    const down = move(cursorIn("C1"), "down");
    expect(texts(down)).toEqual(["A", "B", "C2", "C1", "D"]);
    expect(moveBlockTransaction(cursorIn("C1"), registry, "up")).toBeNull();
  });

  it("moves a selected node and keeps it selected", () => {
    const state = EditorState.create({ doc, selection: NodeSelection.create(doc, 0) });
    const moved = move(state, "down");
    expect(texts(moved).slice(0, 2)).toEqual(["B", "A"]);
    expect(moved.selection).toBeInstanceOf(NodeSelection);
  });

  it("returns null at the edges", () => {
    expect(moveBlockTransaction(cursorIn("A"), registry, "up")).toBeNull();
  });
});
