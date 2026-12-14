import { TextSelection } from "@tiptap/pm/state";
import { describe, expect, it } from "vitest";
import { TRANSFORM_TARGETS, transformTransaction } from "./block-transform";
import { apply, cursorIn, docOf, node, nodeSelected, p, schema, target } from "./test-state";

// Spec: ADR-0037 (Gutenberg parity, lot A: transform to paragraph, heading, quote, lists and code).
const to = (id: string) => {
  const found = TRANSFORM_TARGETS.find((t) => t.id === id);
  if (!found) throw new Error(id);
  return found;
};
const item = (text: string) => ({ type: "listItem", content: [p(text)] });
const list = (type: string, ...texts: string[]) => node(type, texts.map(item));
const transformed = (doc: ReturnType<typeof docOf>, cursor: string, id: string) => {
  const state = cursorIn(doc, cursor);
  return apply(state, transformTransaction(state, target(state), to(id)));
};
const offered = (doc: ReturnType<typeof docOf>, cursor: string) => {
  const state = cursorIn(doc, cursor);
  return TRANSFORM_TARGETS.filter((t) => transformTransaction(state, target(state), t)).map((t) => t.id);
};

describe("transform to", () => {
  it("turns a paragraph into a heading, keeping text, marks, id and cursor", () => {
    const bold = {
      type: "paragraph",
      attrs: { id: "keep" },
      content: [{ type: "text", text: "Title", marks: [{ type: "bold" }] }],
    };
    const state = cursorIn(docOf(bold), "Title");
    const moved = state.apply(state.tr.setSelection(TextSelection.create(state.doc, 4)));
    const next = apply(moved, transformTransaction(moved, target(moved), to("heading2")));
    const heading = next.doc.child(0);
    expect(heading.type.name).toBe("heading");
    expect(heading.attrs).toMatchObject({ level: 2, id: "keep" });
    expect(heading.firstChild?.marks.map((m) => m.type.name)).toEqual(["bold"]);
    expect(next.selection.$from.parentOffset).toBe(3);
  });

  it("offers every other kind for a paragraph, and only valid ones for a list", () => {
    expect(offered(docOf(p("Text")), "Text")).toEqual([
      "heading1",
      "heading2",
      "heading3",
      "blockquote",
      "bulletList",
      "orderedList",
      "codeBlock",
    ]);
    // Several items cannot make one heading.
    expect(offered(docOf(list("bulletList", "a", "b")), "a")).toEqual([
      "paragraph",
      "blockquote",
      "orderedList",
      "codeBlock",
    ]);
  });

  it("turns list items into paragraphs, a quote or code lines", () => {
    const doc = docOf(list("bulletList", "one", "two"));
    expect(
      transformed(doc, "one", "paragraph")
        .doc.toJSON()
        .content.map((c: { type: string }) => c.type),
    ).toEqual(["paragraph", "paragraph"]);
    expect(transformed(doc, "one", "blockquote").doc.child(0).childCount).toBe(2);
    expect(transformed(doc, "one", "orderedList").doc.child(0).type.name).toBe("orderedList");
    expect(transformed(doc, "one", "codeBlock").doc.textContent).toBe("one\ntwo");
  });

  it("turns code lines back into paragraphs", () => {
    const code = { type: "codeBlock", content: [{ type: "text", text: "a\n\nb" }] };
    const next = transformed(docOf(code), "a\n\nb", "paragraph");
    expect(next.doc.childCount).toBe(3);
    expect(next.doc.textBetween(0, next.doc.content.size, "|")).toBe("a||b");
  });

  it("offers nothing for a container or a divider", () => {
    const section = nodeSelected(docOf(node("section", [p("S")])), "section");
    expect(TRANSFORM_TARGETS.some((t) => transformTransaction(section, target(section), t))).toBe(false);
    const divider = nodeSelected(docOf(p("x"), { type: "horizontalRule" }), "horizontalRule");
    expect(TRANSFORM_TARGETS.some((t) => transformTransaction(divider, target(divider), t))).toBe(false);
    expect(schema.nodes.heading).toBeDefined();
  });
});

// Spec: ADR-0042 (block styles on text blocks): a transform keeps what the target takes.
describe("transform of a styled text block", () => {
  const style = {
    color: { text: "ink" },
    typography: { fontFamily: "display" },
    spacing: { padding: { top: "2rem" } },
  };
  const heading = () =>
    docOf({
      ...node("heading", [], { level: 2, style, anchor: "intro", className: "lead", textAlign: "center" }),
      content: [{ type: "text", text: "Title" }],
    });

  it("keeps the styles, custom values, classes and alignment the target takes", () => {
    const paragraph = transformed(heading(), "Title", "paragraph").doc.child(0);
    expect(paragraph.attrs.style).toEqual({
      color: { text: "ink" },
      spacing: { padding: { top: "2rem" } },
    });
    expect(paragraph.attrs).toMatchObject({ className: "lead", textAlign: "center" });
    expect(paragraph.attrs).not.toHaveProperty("anchor");
  });

  it("keeps everything between heading levels", () => {
    const next = transformed(heading(), "Title", "heading3").doc.child(0);
    expect(next.attrs).toMatchObject({ level: 3, style, anchor: "intro", className: "lead" });
  });

  it("drops a block style when the block changes type", () => {
    const styled = docOf({ ...p("Text"), attrs: { id: "v", variant: "lead" } });
    expect(transformed(styled, "Text", "heading2").doc.child(0).attrs.variant).toBeNull();
  });

  it("carries styles to a list or a quote, and drops what it does not take", () => {
    for (const id of ["bulletList", "blockquote"]) {
      const next = transformed(heading(), "Title", id).doc.child(0);
      expect(next.attrs.style).toEqual({ color: { text: "ink" }, spacing: { padding: { top: "2rem" } } });
      expect(next.attrs.className).toBe("lead");
    }
  });

  it("carries a list's styles to a quote and to each of its paragraphs", () => {
    const styled = () => {
      const block = list("bulletList", "one", "two");
      const values = { border: { width: "thin" }, color: { text: "ink" } };
      return docOf({ ...block, attrs: { ...block.attrs, style: values, variant: "framed" } });
    };
    const quote = transformed(styled(), "one", "blockquote").doc.child(0);
    expect(quote.attrs.style).toEqual({ border: { width: "thin" }, color: { text: "ink" } });
    expect(quote.attrs.variant).toBeNull();
    const next = transformed(styled(), "one", "paragraph").doc;
    expect([next.child(0).attrs.style, next.child(1).attrs.style]).toEqual([
      { color: { text: "ink" } },
      { color: { text: "ink" } },
    ]);
  });
});
