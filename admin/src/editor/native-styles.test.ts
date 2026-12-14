import { describe, expect, it } from "vitest";
import { MarkdownManager } from "@tiptap/markdown";
import { coreExtensions } from "./extensions";
import { EditorState } from "@tiptap/pm/state";
import { copiedWithout, splitPatch } from "./native-styles";
import { docOf, node, registry, schema } from "./test-state";

// Spec: ADR-0042 (docs/specs/Block-styles.md sections 4 and 6): block styles on paragraphs and
// headings.
const style = {
  color: { text: "ink" },
  spacing: { padding: { top: "2rem", left: "space-4" } },
};
const attrs = { style, className: "lead", variant: "quiet", textAlign: "center" };
const paragraph = () => ({ ...node("paragraph", [], attrs), content: [{ type: "text", text: "Words" }] });
const heading = () => ({
  ...node("heading", [], { ...attrs, level: 2, anchor: "intro" }),
  content: [{ type: "text", text: "Title" }],
});

describe("block styles of text blocks", () => {
  it("gives paragraphs and headings the attributes of what they support", () => {
    const { paragraph: p, heading: h } = schema.nodes;
    expect(Object.keys(p?.spec.attrs ?? {})).toEqual(
      expect.arrayContaining(["style", "variant", "className", "textAlign"]),
    );
    expect(p?.spec.attrs).not.toHaveProperty("anchor");
    expect(h?.spec.attrs).toHaveProperty("anchor");
    for (const type of ["bulletList", "orderedList", "blockquote"]) {
      expect(schema.nodes[type]?.spec.attrs).toHaveProperty("style");
      expect(schema.nodes[type]?.spec.attrs).not.toHaveProperty("anchor");
    }
  });

  it("splits without copying an anchor, or what its author may not add", () => {
    const [added] = [docOf(heading()).child(0)];
    expect(splitPatch(added, "heading", true)).toEqual({ anchor: null });
    expect(splitPatch(added, "heading", false)).toEqual({
      anchor: null,
      className: null,
      style: { color: { text: "ink" }, spacing: { padding: { left: "space-4" } } },
    });
  });

  it("strips what its author may not add from the new half of a split list or quote", () => {
    const item = (text: string) => ({
      type: "listItem",
      content: [{ type: "paragraph", content: [{ type: "text", text }] }],
    });
    const list = node("bulletList", [item("a"), item("b")], { style, className: "lead" });
    const state = EditorState.create({ doc: docOf(list) });
    // What splitting a list does: two lists with the same attributes, the second under a new id.
    const at = 1 + state.doc.child(0).child(0).nodeSize;
    const split = state.tr.split(at);
    split.setNodeAttribute(split.mapping.map(at) - 1, "id", "new");
    const next = state.apply(split);
    expect(next.doc.childCount).toBe(2);
    const fixed = copiedWithout(state, next);
    expect(fixed?.doc.child(0).attrs).toMatchObject({ style, className: "lead" });
    expect(fixed?.doc.child(1).attrs.className).toBeNull();
    expect(fixed?.doc.child(1).attrs.style).toEqual({
      color: { text: "ink" },
      spacing: { padding: { left: "space-4" } },
    });
  });

  it("starts a block of another type bare", () => {
    expect(splitPatch(docOf(paragraph()).child(0), "heading", true)).toEqual({
      style: null,
      variant: null,
      className: null,
      anchor: null,
    });
  });

  it("leaves styles out of the Markdown export", () => {
    const manager = new MarkdownManager({ extensions: coreExtensions(registry) });
    const out = manager.serialize({ type: "doc", content: [heading(), paragraph()] });
    expect(out.trim()).toBe("## Title\n\nWords");
  });
});
