import { readRich, richPlainText, type RichText } from "../theme/rich";
import { mergeAttributes, Node, type Attributes, type JSONContent } from "@tiptap/core";
import { blockMarkdown } from "./block-markdown";
import { safeUrl } from "./safe-url";
import { styleAttributes } from "./style-attrs";
import type { BlockSchema, PropertySchema } from "./schema";
import { TABLE_ROW } from "./table-content";
import { themeNodeView, type ThemeViews } from "./theme-views";
import type { BlockDocument } from "./types";

const dataAttribute = (key: string) => `data-${key.replace(/[A-Z]/g, (c) => `-${c.toLowerCase()}`)}`;

// A rich prop travels in its data attribute as JSON; what is pasted from elsewhere is read back through
// the same filter as any stored value.
function richFrom(raw: string | null): RichText {
  try {
    return readRich(JSON.parse(raw ?? "[]"));
  } catch {
    return [];
  }
}

function coerce(property: PropertySchema, raw: string | null): unknown {
  if (raw === null) return property.default ?? null;
  // Pasted HTML is untrusted: a link prop only keeps a web, mail or relative address.
  if (property.format === "uri") return safeUrl(raw) ?? property.default ?? null;
  if (property["x-rubrel-inline"] === "rich") return richFrom(raw);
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
        default: property.default ?? (property["x-rubrel-inline"] === "rich" ? [] : null),
        parseHTML: (element: HTMLElement) => coerce(property, element.getAttribute(dataAttribute(key))),
        renderHTML: (attrs: Record<string, unknown>) => {
          const value = property.format === "uri" ? safeUrl(attrs[key]) : attrs[key];
          if (property["x-rubrel-inline"] === "rich") {
            const rich = readRich(attrs[key]);
            return rich.length > 0 ? { [dataAttribute(key)]: JSON.stringify(rich) } : {};
          }
          return value === null || value === undefined ? {} : { [dataAttribute(key)]: String(value) };
        },
      },
    ]),
  );
}

export function contentExpression(schema: BlockSchema): string | undefined {
  const content = schema["x-rubrel"].content ?? "none";
  if (content === "none") return undefined;
  if (content === "blocks") return "block+";
  if (content === "text") return "text*";
  if (content === "table") return `${TABLE_ROW}+`;
  const types = content.only.length === 1 ? content.only[0] : `(${content.only.join(" | ")})`;
  return `${types}{${content.min ?? 1},${content.max ?? ""}}`;
}

// Text shown for a leaf block inside the editor: its first non-empty string prop.
export function summary(schema: BlockSchema, attrs: Record<string, unknown>): string {
  for (const [key, property] of Object.entries(schema.properties ?? {})) {
    const rich = property["x-rubrel-inline"] === "rich" ? richPlainText(attrs[key]) : "";
    if (rich !== "") return rich;
    if (
      property.type === "string" &&
      !property.enum &&
      !property["x-rubrel-widget"] &&
      // A step of a theme scale ("space-6") is a stored name, not something to read.
      !property["x-rubrel-token"] &&
      typeof attrs[key] === "string" &&
      attrs[key] !== ""
    ) {
      return attrs[key];
    }
  }
  return "";
}

// Derives the ProseMirror node of a block from its JSON Schema: nothing is written by hand per block.
export function nodeFromBlock(schema: BlockSchema, themeViews?: ThemeViews): Node {
  const meta = schema["x-rubrel"];
  const content = contentExpression(schema);
  const base = {
    "data-block": meta.name,
    "data-label": schema.title,
    class: `rubrel-block rubrel-block-${meta.name}`,
  };
  const kind = meta.content ?? "none";
  // The editor shows a table as a table, so columns line up while editing.
  const parseRules =
    kind === "table"
      ? [{ tag: `div[data-block="${meta.name}"]`, contentElement: "tbody" }, { tag: "table" }]
      : [{ tag: `div[data-block="${meta.name}"]` }];
  const nodeView = themeViews ? themeNodeView(schema, themeViews) : undefined;
  return Node.create({
    name: meta.name,
    group: meta.parent ? undefined : "block",
    content,
    // A typed label (button) is plain text: a link or a format inside it would make no sense.
    marks: kind === "text" ? "" : undefined,
    atom: content === undefined,
    defining: content !== undefined,
    isolating: content !== undefined,
    draggable: true,
    selectable: true,
    addAttributes: () => ({ ...attributesFrom(schema), ...styleAttributes(schema) }),
    parseHTML: () => parseRules,
    // A theme block shows as the theme renders it, once the theme is loaded (theme-views.ts).
    addNodeView: nodeView ? () => (props) => nodeView(props.node, props.view, props.getPos) : undefined,
    // Layout reads in document order in Markdown: a container is its children, one after another.
    renderMarkdown: (node, helpers) =>
      blockMarkdown(schema, node as BlockDocument, (nodes, separator) =>
        helpers.renderChildren(nodes as JSONContent[], separator),
      ),
    renderHTML: ({ node, HTMLAttributes }) => {
      const attrs = mergeAttributes(HTMLAttributes, base);
      if (kind === "table") return ["div", attrs, ["table", ["tbody", 0]]];
      if (content !== undefined) return ["div", attrs, 0];
      return ["div", attrs, ["span", { class: "rubrel-block-summary" }, summary(schema, node.attrs)]];
    },
  });
}
