import { getSchema } from "@tiptap/core";
import { EditorState, NodeSelection, TextSelection } from "@tiptap/pm/state";
import { describe, expect, it } from "vitest";
import { largeDocument } from "../demo-theme/large-document";
import { registerDemoTheme } from "../demo-theme";
import {
  collapseOthers,
  blockExcerpt,
  blockExcerpts,
  changesTextOnly,
  countBlocks,
  deriveBlockTree,
  moveBlockToTransaction,
  posAtPath,
  structureKey,
  visibleRows,
} from "./document-tree";
import { coreExtensions } from "./extensions";
import { createBlockRegistry } from "./registry";

// Spec: ADR-0037 (list view: the document tree).
const must = <T>(value: T | null | undefined): T => {
  if (value === null || value === undefined) throw new Error("expected a value");
  return value;
};
const registry = createBlockRegistry();
registerDemoTheme(registry);
const schema = getSchema(coreExtensions(registry));
const p = (text: string, id?: string) => ({
  type: "paragraph",
  attrs: { id },
  content: [{ type: "text", text }],
});
const doc = schema.nodeFromJSON({
  type: "doc",
  content: [
    p("Intro", "a"),
    {
      type: "columns",
      attrs: { id: "cols" },
      content: [
        { type: "column", attrs: { id: "c1" }, content: [p("Left", "l1"), p("More", "l2")] },
        { type: "column", attrs: { id: "c2" }, content: [p("Right", "r1")] },
      ],
    },
    {
      type: "bulletList",
      attrs: { id: "list" },
      content: [{ type: "listItem", content: [p("One"), p("Two")] }],
    },
    { type: "hero", attrs: { id: "hero", headline: "Big news" } },
  ],
});

describe("deriveBlockTree", () => {
  it("nests the blocks of containers and keys rows by block id", () => {
    const tree = deriveBlockTree(doc, registry);
    expect(tree.map((node) => node.key)).toEqual(["a", "cols", "list", "hero"]);
    const columns = must(tree[1]);
    expect(columns.container).toBe(true);
    expect(columns.children.map((node) => node.key)).toEqual(["c1", "c2"]);
    expect(must(columns.children[0]).children.map((node) => [node.key, node.level, node.path])).toEqual([
      ["l1", 3, [1, 0, 0]],
      ["l2", 3, [1, 0, 1]],
    ]);
    expect(must(tree[2]).container).toBe(false);
  });

  it("locates blocks by path", () => {
    expect(doc.nodeAt(must(posAtPath(doc, [1, 0, 1])))?.textContent).toBe("More");
    expect(posAtPath(doc, [9])).toBeNull();
  });

  it("counts every block, containers included", () => {
    expect(countBlocks(doc, registry)).toBe(9);
    // 15 blocks a section: tables and buttons count once, their rows, cells and labels do not.
    expect(countBlocks(schema.nodeFromJSON(largeDocument(20)), registry)).toBe(300);
  });

  it("lists the rows of open containers only", () => {
    const tree = deriveBlockTree(doc, registry);
    expect(visibleRows(tree, new Set()).map((row) => row.node.key)).toEqual([
      "a",
      "cols",
      "c1",
      "l1",
      "l2",
      "c2",
      "r1",
      "list",
      "hero",
    ]);
    const rows = visibleRows(tree, new Set(["c1"]));
    expect(rows.map((row) => row.node.key)).toEqual(["a", "cols", "c1", "c2", "r1", "list", "hero"]);
    expect(rows.find((row) => row.node.key === "c2")).toMatchObject({
      setSize: 2,
      posInSet: 2,
      parent: "cols",
    });
  });
});

describe("excerpts", () => {
  it("are the block text, a theme block's first text prop, nothing for containers", () => {
    const excerpts = blockExcerpts(doc, registry);
    expect(excerpts.get("l1")).toBe("Left");
    expect(excerpts.get("list")).toBe("One Two");
    expect(excerpts.get("hero")).toBe("Big news");
    expect(excerpts.has("cols")).toBe(false);
  });

  it("are cut to a short line", () => {
    const long = schema.nodeFromJSON(p("word ".repeat(40)));
    expect(blockExcerpt(long, registry).length).toBeLessThanOrEqual(48);
    expect(blockExcerpt(long, registry).endsWith("…")).toBe(true);
  });
});

describe("structure changes", () => {
  const state = EditorState.create({ doc, selection: TextSelection.create(doc, 3) });

  it("typing and marks change text only; the structure key stays the same", () => {
    const typed = state.tr.insertText("xyz");
    expect(changesTextOnly(typed)).toBe(true);
    expect(changesTextOnly(state.tr.addMark(1, 4, must(schema.marks.bold).create()))).toBe(true);
    expect(changesTextOnly(state.tr.delete(2, 4))).toBe(true);
    expect(structureKey(typed.doc, registry)).toBe(structureKey(doc, registry));
  });

  it("a new block, a deletion across blocks or a move is a structure change", () => {
    const split = state.tr.split(3);
    expect(changesTextOnly(split)).toBe(false);
    expect(structureKey(split.doc, registry)).not.toBe(structureKey(doc, registry));
    expect(changesTextOnly(state.tr.delete(2, 12))).toBe(false);
  });
});

describe("moveBlockToTransaction", () => {
  const state = EditorState.create({ doc });
  const keys = (next: EditorState) => deriveBlockTree(next.doc, registry);

  it("moves a block before or after another one, in another container too, ids kept", () => {
    const intoColumn = state.apply(must(moveBlockToTransaction(state, [0], [1, 1, 0], "after")));
    const tree = keys(intoColumn);
    expect(tree.map((node) => node.key)).toEqual(["cols", "list", "hero"]);
    expect(must(must(tree[0]).children[1]).children.map((node) => node.key)).toEqual(["r1", "a"]);
    expect(intoColumn.selection).toBeInstanceOf(NodeSelection);

    const down = state.apply(must(moveBlockToTransaction(state, [0], [3], "after")));
    expect(keys(down).map((node) => node.key)).toEqual(["cols", "list", "hero", "a"]);
  });

  it("refuses a move the schema forbids, into itself, or that changes nothing", () => {
    expect(moveBlockToTransaction(state, [1, 0], [0], "before")).toBeNull();
    expect(moveBlockToTransaction(state, [1], [1, 0, 0], "after")).toBeNull();
    expect(moveBlockToTransaction(state, [0], [1], "before")).toBeNull();
    expect(moveBlockToTransaction(state, [1, 1, 0], [0], "after")).toBeNull();
  });
});

// Spec: ADR-0037, K1 (G27): Alt+L in the list view keeps only the focused block's branch open.
describe("collapseOthers", () => {
  const tree = deriveBlockTree(doc, registry);
  it("collapses every container but the ancestors of the block", () => {
    expect([...collapseOthers(tree, "r1")]).toEqual(["c1"]);
    expect([...collapseOthers(tree, "a")].sort()).toEqual(["c1", "c2", "cols"]);
  });
});
