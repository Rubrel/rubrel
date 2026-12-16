import { Schema, Slice, Fragment, type MarkType, type Node as PMNode } from "@tiptap/pm/model";
import { EditorState, type Plugin } from "@tiptap/pm/state";
import { readRich, type RichMark, type RichText } from "../theme/rich";
import { linkRel, safeUrl } from "./safe-url";

// The document of one rich prop, for the nested view (ADR 0040): text and four marks, no blocks, no
// line breaks, and no history of its own (undo is the editor's).

// The names of the marks, all of which the schema below defines.
export const markType = (name: string): MarkType => richSchema.marks[name] as MarkType;

export const richSchema = new Schema({
  nodes: { doc: { content: "text*", whitespace: "pre" }, text: {} },
  marks: {
    link: {
      attrs: { href: {} },
      inclusive: false,
      parseDOM: [
        {
          tag: "a[href]",
          getAttrs: (element) => {
            const href = safeUrl(element.getAttribute("href"));
            return href === null ? false : { href };
          },
        },
      ],
      toDOM: (mark) => {
        const href = String(mark.attrs.href);
        return ["a", { href, rel: linkRel(href) }, 0];
      },
    },
    bold: { parseDOM: [{ tag: "strong" }, { tag: "b" }], toDOM: () => ["strong", 0] },
    italic: { parseDOM: [{ tag: "em" }, { tag: "i" }], toDOM: () => ["em", 0] },
    // Code combines with no other mark.
    code: { excludes: "_", parseDOM: [{ tag: "code" }], toDOM: () => ["code", 0] },
  },
});

const textNode = (text: string, marks: RichMark[] = []): PMNode =>
  richSchema.text(
    text,
    marks.map((mark) => richSchema.mark(mark.type, "attrs" in mark ? mark.attrs : undefined)),
  );

export function richState(value: unknown, plugins: Plugin[] = []): EditorState {
  const nodes = readRich(value).map((node) => textNode(node.text, node.marks));
  return EditorState.create({ doc: richSchema.node("doc", null, nodes), plugins });
}

export function richValue(doc: PMNode): RichText {
  const nodes: unknown[] = [];
  doc.forEach((node) =>
    nodes.push({
      type: "text",
      text: node.text,
      marks: node.marks.map((mark) => ({ type: mark.type.name, attrs: mark.attrs })),
    }),
  );
  return readRich(nodes);
}

// The length maxLength counts, as JSON Schema does: code points.
export const richLength = (text: string) => Array.from(text).length;

// A pasted slice cut to what still fits.
export function fitSlice(slice: Slice, available: number): Slice {
  const nodes: PMNode[] = [];
  let left = available;
  slice.content.descendants((node) => {
    if (!node.isText || left <= 0) return;
    const points = Array.from(node.text ?? "").slice(0, left);
    left -= points.length;
    nodes.push(richSchema.text(points.join(""), node.marks));
  });
  return new Slice(Fragment.from(nodes), 0, 0);
}
