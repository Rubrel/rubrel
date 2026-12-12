import { escapeMarkdown as escape, richMarkdown } from "./rich-markdown";
import type { BlockSchema, MarkdownRole } from "./schema";
import { safeUrl } from "./safe-url";
import type { BlockDocument } from "./types";

const richPart = (role: MarkdownRole, value: unknown) => {
  const markdown = richMarkdown(value);
  return markdown !== "" && role === "heading" ? `## ${markdown}` : markdown;
};

// Markdown of a block's props, for agents and `Accept: text/markdown` (ADR 0022). Only props marked
// with x-rubrel-markdown are exported: presentation props (tone, width) carry no meaning. `label` is
// the text typed in the block itself (a button label): it is the link label, or a paragraph.
export function leafMarkdown(
  schema: BlockSchema,
  attrs: Record<string, unknown>,
  label: string | null = null,
): string {
  const parts: string[] = [];
  let url: string | null = null;
  for (const [key, property] of Object.entries(schema.properties ?? {})) {
    const value = attrs[key];
    const role = property["x-rubrel-markdown"];
    if (role && Array.isArray(value)) {
      parts.push(richPart(role, value));
      continue;
    }
    if (!role || typeof value !== "string" || value.trim() === "") continue;
    if (role === "heading") parts.push(`## ${escape(value.trim())}`);
    if (role === "paragraph") parts.push(escape(value.trim()));
    if (role === "strong") parts.push(`**${escape(value.trim())}**`);
    if (role === "linkLabel") label = value.trim();
    if (role === "linkUrl") url = safeUrl(value);
  }
  const link = linkMarkdown(label, url, schema["x-rubrel"].content === "text");
  return [...parts, link].filter((part) => part !== "").join("\n\n");
}

// A link; a block's own text without a safe URL is still exported, as plain text.
function linkMarkdown(label: string | null, url: string | null, ownText: boolean): string {
  if (!label) return "";
  if (url) return `[${escape(label)}](<${url.replace(/[<>\s]/g, encodeURIComponent)}>)`;
  return ownText ? escape(label) : "";
}

const plainText = (nodes: BlockDocument[] = []) =>
  nodes
    .map((node) => node.text ?? "")
    .join("")
    .trim();

// A GFM cell is one line: pipes are escaped, line breaks become <br>.
const cell = (markdown: string) =>
  markdown
    .trim()
    .replace(/\|/g, "\\|")
    .replace(/ *(\\| {2})?\n */g, "<br>");

// A GFM table. GFM always has a header line: without a header row, it is left empty. Rows with
// fewer cells than the widest one (JSON from the API may be ragged) are padded.
export function tableMarkdown(
  rows: BlockDocument[],
  headerRow: boolean,
  inline: (nodes: BlockDocument[]) => string,
): string {
  const cells = rows.map((row) => (row.content ?? []).map((c) => cell(inline(c.content ?? []))));
  const width = Math.max(1, ...cells.map((row) => row.length));
  const line = (row: string[]) => `| ${Array.from({ length: width }, (_, i) => row[i] ?? "").join(" | ")} |`;
  const [head = [], ...body] = headerRow ? cells : [[], ...cells];
  return [line(head), line(Array<string>(width).fill("---")), ...body.map(line)].join("\n");
}

// Markdown of any registered block, by the kind of its content.
export function blockMarkdown(
  schema: BlockSchema,
  node: BlockDocument,
  inline: (nodes: BlockDocument[], separator?: string) => string,
): string {
  const attrs = node.attrs ?? {};
  const kind = schema["x-rubrel"].content ?? "none";
  if (kind === "none") return leafMarkdown(schema, attrs);
  if (kind === "text") return leafMarkdown(schema, attrs, plainText(node.content));
  const body =
    kind === "table"
      ? tableMarkdown(node.content ?? [], attrs.headerRow !== false, inline)
      : inline(node.content ?? [], "\n\n");
  return [leafMarkdown(schema, attrs), body].filter((part) => part !== "").join("\n\n");
}

// Blocks with nothing to say in Markdown (a spacer) are taken out of the tree before export, so
// they leave no blank lines behind.
export function withoutSilentBlocks(node: BlockDocument, silent: (type: string) => boolean): BlockDocument {
  if (!node.content) return node;
  return {
    ...node,
    content: node.content
      .filter((child) => !silent(child.type))
      .map((child) => withoutSilentBlocks(child, silent)),
  };
}

export const isSilent = (schema: BlockSchema | undefined) =>
  schema !== undefined &&
  (schema["x-rubrel"].content ?? "none") === "none" &&
  !Object.values(schema.properties ?? {}).some((property) => property["x-rubrel-markdown"]);
