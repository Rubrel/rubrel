import { getSchema } from "@tiptap/core";
import type { Node } from "@tiptap/pm/model";
import { EditorState, NodeSelection, TextSelection, type Transaction } from "@tiptap/pm/state";
import { describe, expect, it } from "vitest";
import hero from "../../../themes/demo/blocks/hero.schema.json";
import { coreExtensions } from "./extensions";
import { insertTransaction, withoutIds, type InsertAt } from "./insert-blocks";
import { createBlockRegistry } from "./registry";
import type { BlockDocument } from "./types";

// Spec: ADR-0037 (inserter and patterns: insertion position, new ids).
const registry = createBlockRegistry();
registry.register(hero);
const schema = getSchema(coreExtensions(registry));

const p = (text?: string, id?: string): BlockDocument => ({
  type: "paragraph",
  attrs: id ? { id } : {},
  content: text ? [{ type: "text", text }] : undefined,
});
const heading = { type: "heading", attrs: { level: 2 } };

// A state with the cursor at the end of the text block holding `text` ("" for an empty one).
function stateAt(content: BlockDocument[], text: string): EditorState {
  const doc = schema.nodeFromJSON({ type: "doc", content });
  let cursor = 0;
  doc.descendants((node, pos) => {
    if (!cursor && node.isTextblock && node.textContent === text) cursor = pos + 1 + node.content.size;
    return !cursor;
  });
  return EditorState.create({ doc, selection: TextSelection.create(doc, cursor) });
}

// Inserts and fails the test when nothing could be inserted.
function insert(state: EditorState, content: BlockDocument[], at?: InsertAt): Transaction {
  const tr = insertTransaction(state, registry, content, at);
  if (!tr) throw new Error("nothing inserted");
  return tr;
}

const types = (node: Node) => node.children.map((child) => child.type.name);
const texts = (node: Node) => node.children.map((child) => child.textContent);

describe("insertion position", () => {
  it("goes after the current block", () => {
    const tr = insert(stateAt([p("One"), p("Two")], "One"), [heading]);
    expect(types(tr.doc)).toEqual(["paragraph", "heading", "paragraph"]);
    expect(tr.selection.$from.parent.type.name).toBe("heading");
  });

  it("replaces the current empty paragraph", () => {
    const tr = insert(stateAt([p("One"), p()], ""), [heading]);
    expect(types(tr.doc)).toEqual(["paragraph", "heading"]);
  });

  it("stays inside the container of the current block", () => {
    const columns = {
      type: "columns",
      content: [
        { type: "column", content: [p("Left")] },
        { type: "column", content: [p("Right")] },
      ],
    };
    const tr = insert(stateAt([columns], "Left"), [heading]);
    const first = tr.doc.child(0).child(0);
    expect(types(first)).toEqual(["paragraph", "heading"]);
  });

  it("climbs out of a container that does not accept the block", () => {
    const columns = {
      type: "columns",
      content: [
        { type: "column", content: [p("Left")] },
        { type: "column", content: [p("Right")] },
      ],
    };
    const state = stateAt([columns, p("After")], "Left");
    const onColumn = state.apply(state.tr.setSelection(NodeSelection.create(state.doc, 1)));
    const tr = insert(onColumn, [{ type: "section", content: [p("In")] }]);
    expect(types(tr.doc)).toEqual(["columns", "section", "paragraph"]);
    expect(tr.selection.$from.parent.textContent).toBe("In");
  });

  it("appends at the end of the document, replacing a trailing empty paragraph", () => {
    expect(types(insert(stateAt([p("One"), p("Two")], "One"), [heading], "end").doc)).toEqual([
      "paragraph",
      "paragraph",
      "heading",
    ]);
    expect(types(insert(stateAt([p("One"), p()], "One"), [heading], "end").doc)).toEqual([
      "paragraph",
      "heading",
    ]);
  });

  it("selects an inserted block that has no text", () => {
    const tr = insert(stateAt([p("One")], "One"), [{ type: "hero" }]);
    expect(tr.selection).toBeInstanceOf(NodeSelection);
    expect((tr.selection as NodeSelection).node.type.name).toBe("hero");
  });

  it("returns null when no position accepts the block", () => {
    expect(
      insertTransaction(stateAt([p("One")], "One"), registry, [{ type: "column", content: [p()] }]),
    ).toBeNull();
  });

  it("throws on content the editor schema rejects", () => {
    expect(() => insert(stateAt([p("One")], "One"), [{ type: "paragraph", content: [heading] }])).toThrow();
  });
});

describe("new ids", () => {
  it("drops every id from inserted content, so the unique-id extension assigns new ones", () => {
    const section = { type: "section", attrs: { id: "s1" }, content: [p("A", "p1")] };
    expect(withoutIds(section)).toEqual({ type: "section", attrs: {}, content: [p("A")] });
    expect(section.attrs.id).toBe("s1");
  });

  it("inserts blocks without ids and keeps the ids already in the document", () => {
    const state = stateAt([p("One", "kept")], "One");
    const tr = insert(state, [p("New", "copied"), p("Next", "copied")]);
    expect(texts(tr.doc)).toEqual(["One", "New", "Next"]);
    expect(tr.doc.children.map((child) => child.attrs.id)).toEqual(["kept", null, null]);
  });
});
