import { getSchema } from "@tiptap/core";
import { EditorState, NodeSelection } from "@tiptap/pm/state";
import { describe, expect, it } from "vitest";
import { applyLayout, childBounds, currentLayout, setChildren } from "./container-layout";
import { coreExtensions } from "./extensions";
import { createBlockRegistry, createEmptyBlockRegistry } from "./registry";

// Spec: ADR-0037 (columns: number of columns and widths chosen in the inspector, content never lost).
const registry = createBlockRegistry();
const schema = getSchema(coreExtensions(registry));
const p = (text: string) => ({ type: "paragraph", content: [{ type: "text", text }] });
const column = (id: string, ...texts: string[]) => ({
  type: "column",
  attrs: { id, width: "1/3" },
  content: texts.map(p),
});
const start = (columns: ReturnType<typeof column>[]) => {
  const doc = schema.nodeFromJSON({
    type: "doc",
    content: [{ type: "columns", attrs: { id: "cols" }, content: columns }],
  });
  return EditorState.create({ doc, selection: NodeSelection.create(doc, 0) });
};
type ColumnJSON = { attrs: Record<string, unknown>; content: { content?: { text: string }[] }[] };
const columnsOf = (state: EditorState) => state.doc.child(0).toJSON().content as ColumnJSON[];
const texts = (state: EditorState) =>
  columnsOf(state).map((c) => c.content.map((block) => block.content?.[0]?.text ?? ""));

describe("container layout", () => {
  it("adds empty columns and resets widths", () => {
    const state = start([column("a", "A"), column("b", "B")]);
    const tr = setChildren(state, registry, 0, [{}, {}, {}]);
    if (!tr) throw new Error("not applied");
    const next = state.apply(tr);
    expect(texts(next)).toEqual([["A"], ["B"], [""]]);
    expect(columnsOf(next).map((c) => c.attrs.width)).toEqual(["auto", "auto", "auto"]);
    expect(
      columnsOf(next)
        .slice(0, 2)
        .map((c) => c.attrs.id),
    ).toEqual(["a", "b"]);
    expect(next.selection).toBeInstanceOf(NodeSelection);
    expect(next.selection.from).toBe(0);
  });

  it("moves the content of removed columns into the last column kept", () => {
    const state = start([column("a", "A"), column("b", "B1", "B2"), column("c", "C")]);
    const tr = setChildren(state, registry, 0, [{}, {}]);
    if (!tr) throw new Error("not applied");
    expect(texts(state.apply(tr))).toEqual([["A"], ["B1", "B2", "C"]]);
  });

  it("refuses a number of columns outside the schema bounds", () => {
    const state = start([column("a", "A"), column("b", "B")]);
    expect(setChildren(state, registry, 0, [{}])).toBeNull();
    expect(setChildren(state, registry, 0, [{}, {}, {}, {}, {}])).toBeNull();
  });

  it("applies a layout and recognises it", () => {
    const state = start([column("a", "A"), column("b", "B")]);
    const columns = registry.get("columns");
    const layout = columns?.["x-rubrel"].layouts?.find((l) => l.title === "25 / 50 / 25");
    if (!columns || !layout) throw new Error("layout missing");
    const tr = applyLayout(state, registry, 0, layout);
    if (!tr) throw new Error("not applied");
    const next = state.apply(tr);
    expect(columnsOf(next).map((c) => c.attrs.width)).toEqual(["1/4", "1/2", "1/4"]);
    expect(currentLayout(next.doc.child(0), columns)?.title).toBe("25 / 50 / 25");
    expect(currentLayout(state.doc.child(0), columns)).toBeUndefined();
  });

  it("knows which containers have a choosable number of children", () => {
    expect(childBounds(registry.get("columns") ?? fail())).toEqual({ type: "column", min: 2, max: 4 });
    expect(childBounds(registry.get("section") ?? fail())).toBeNull();
  });

  it("rejects layouts that break the schema", () => {
    const base = {
      $id: "urn:test:row",
      title: "Row",
      type: "object",
      additionalProperties: false,
      "x-rubrel": { name: "row", category: "layout", content: { only: ["column"], min: 2, max: 3 } },
    };
    const withLayouts = (layouts: unknown) => ({ ...base, "x-rubrel": { ...base["x-rubrel"], layouts } });
    expect(() =>
      createEmptyBlockRegistry().register(withLayouts([{ title: "One", children: [{}] }])),
    ).toThrow(/outside the content bounds/);
    expect(() =>
      createEmptyBlockRegistry().register({
        ...base,
        "x-rubrel": { ...base["x-rubrel"], content: "blocks", layouts: [] },
      }),
    ).toThrow(/single child type/);
    const bad = createBlockRegistry();
    bad.register(withLayouts([{ title: "Wide", children: [{ width: "9/10" }, {}] }]));
    expect(() => coreExtensions(bad)).toThrow(/invalid "width"/);
  });
});

function fail(): never {
  throw new Error("missing block");
}
