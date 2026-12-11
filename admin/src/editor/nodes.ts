import { mergeAttributes, Node, type Attributes } from "@tiptap/core";
import { leafMarkdown } from "./block-markdown";
import type { BlockSchema, PropertySchema } from "./schema";

const dataAttribute = (key: string) => `data-${key.replace(/[A-Z]/g, (c) => `-${c.toLowerCase()}`)}`;

function coerce(property: PropertySchema, raw: string | null): unknown {
  if (raw === null) return property.default ?? null;
  if (property.type === "boolean") return raw === "true";
  if (property.type === "number" || property.type === "integer") {
    const value = Number(raw);
    return Number.isFinite(value) ? value : (property.default ?? null);
  }
  return raw;
}

function attributesFrom(schema: BlockSchema): Attributes {
  return Object.fromEntries(
    Object.entries(schema.properties ?? {}).map(([key, property]) => [
      key,
      {
        default: property.default ?? null,
        parseHTML: (element: HTMLElement) => coerce(property, element.getAttribute(dataAttribute(key))),
        renderHTML: (attrs: Record<string, unknown>) =>
          attrs[key] === null || attrs[key] === undefined ? {} : { [dataAttribute(key)]: String(attrs[key]) },
      },
    ]),
  );
}

export function contentExpression(schema: BlockSchema): string | undefined {
  const content = schema["x-rubrel"].content ?? "none";
  if (content === "none") return undefined;
  if (content === "blocks") return "block+";
  const types = content.only.length === 1 ? content.only[0] : `(${content.only.join(" | ")})`;
  return `${types}{${content.min ?? 1},${content.max ?? ""}}`;
}

// Text shown for a leaf block inside the editor: its first non-empty string prop.
function summary(schema: BlockSchema, attrs: Record<string, unknown>): string {
  for (const [key, property] of Object.entries(schema.properties ?? {})) {
    if (property.type === "string" && !property.enum && typeof attrs[key] === "string" && attrs[key] !== "") {
      return attrs[key];
    }
  }
  return "";
}

// Derives the ProseMirror node of a block from its JSON Schema: nothing is written by hand per block.
export function nodeFromBlock(schema: BlockSchema): Node {
  const meta = schema["x-rubrel"];
  const content = contentExpression(schema);
  const base = { "data-block": meta.name, class: `rubrel-block rubrel-block-${meta.name}` };
  return Node.create({
    name: meta.name,
    group: meta.parent ? undefined : "block",
    content,
    atom: content === undefined,
    defining: content !== undefined,
    isolating: content !== undefined,
    draggable: true,
    selectable: true,
    addAttributes: () => attributesFrom(schema),
    parseHTML: () => [{ tag: `div[data-block="${meta.name}"]` }],
    // Layout reads in document order in Markdown: a container is its children, one after another.
    renderMarkdown: (node, helpers) =>
      content === undefined
        ? leafMarkdown(schema, node.attrs ?? {})
        : helpers.renderChildren(node.content ?? [], "\n\n"),
    renderHTML: ({ node, HTMLAttributes }) => {
      const attrs = mergeAttributes(HTMLAttributes, base);
      if (content !== undefined) return ["div", attrs, 0];
      return [
        "div",
        attrs,
        ["span", { class: "rubrel-block-label" }, schema.title],
        ["span", { class: "rubrel-block-summary" }, summary(schema, node.attrs)],
      ];
    },
  });
}
