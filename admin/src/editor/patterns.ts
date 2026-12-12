import { safeUrl } from "./safe-url";
import type { BlockContent, BlockSchema, PropertySchema } from "./schema";
import type { BlockDocument } from "./types";

// A ready-made composition of blocks supplied by a theme (a hero and its text, a call to action…),
// offered in the inserter's Patterns tab. Inserting one copies its blocks with new ids.
export type Pattern = {
  // "namespace/slug", unique in the editor ("demo/call-to-action").
  name: string;
  title: string;
  // Group of the Patterns tab, as the theme names it ("Banners").
  category: string;
  description?: string;
  content: BlockDocument[];
};

type Lookup = (type: string) => BlockSchema | undefined;

const STYLE_ATTRS: Record<string, string> = {
  style: "object",
  align: "string",
  className: "string",
  variant: "string",
};

const NAME = /^[a-z0-9-]+\/[a-z0-9-]+$/;

function fail(name: string, message: string): never {
  throw new Error(`pattern ${name}: ${message}`);
}

const validNumber = (property: PropertySchema, value: unknown) =>
  typeof value === "number" &&
  (property.type === "number" || Number.isInteger(value)) &&
  value >= (property.minimum ?? -Infinity) &&
  value <= (property.maximum ?? Infinity);

// Rich text is a list of text nodes, its links held to safeUrl like those of the document. Checked here
// rather than with the reader of rich text, which this chunk does not carry.
const validRich = (value: unknown) =>
  Array.isArray(value) &&
  value.every(
    (node: BlockDocument | null) =>
      node?.type === "text" &&
      (node.marks ?? []).every((mark) => mark.type !== "link" || safeUrl(mark.attrs?.href) !== null),
  );

const validString = (property: PropertySchema, value: unknown) =>
  typeof value === "string" &&
  value.length <= (property.maxLength ?? Infinity) &&
  (property.pattern === undefined || new RegExp(property.pattern).test(value)) &&
  (property.format !== "uri" || value === "" || safeUrl(value) !== null);

// A prop value a block's schema accepts; null stands for the default.
function validValue(property: PropertySchema, value: unknown): boolean {
  if (value === null) return true;
  if (property["x-rubrel-inline"] === "rich") return validRich(value);
  if (property.enum) return property.enum.includes(value as string | number);
  if (property.type === "boolean") return typeof value === "boolean";
  return property.type === "string" ? validString(property, value) : validNumber(property, value);
}

// Whether a block's children match its schema's content: none, any blocks, the listed types
// within bounds, or inline text and table rows.
function validChildren(content: BlockContent, children: readonly BlockDocument[]): boolean {
  // Text and table content: the editor schema checks it when the pattern is inserted.
  if (content === "text" || content === "table") return true;
  if (content === "none" || children.length === 0) return content === "none" && children.length === 0;
  return (
    content === "blocks" ||
    (children.length >= (content.min ?? 1) &&
      children.length <= (content.max ?? Infinity) &&
      children.every((child) => content.only.includes(child?.type)))
  );
}

// Checks a registered block against its schema: placement, props and children. The nesting rules of
// the core text blocks belong to the editor schema, which checks them again when a pattern is inserted.
function checkBlock(name: string, schema: BlockSchema, node: BlockDocument, parent: string): void {
  const meta = schema["x-rubrel"];
  const type = meta.name;
  if (meta.parent && meta.parent !== parent) fail(name, `"${type}" can only be placed in "${meta.parent}"`);
  for (const [key, value] of Object.entries(node.attrs ?? {})) {
    const property = schema.properties?.[key];
    // Ids are replaced on insertion; the style attributes (ADR 0042) are cleaned by the node's own
    // parse rules, and a pattern never carries an anchor, which must stay unique.
    if (key === "id" || (key in STYLE_ATTRS && typeof value === STYLE_ATTRS[key])) continue;
    if (!property || !validValue(property, value)) {
      fail(name, `"${type}" has an invalid "${key}"`);
    }
  }
  if (!validChildren(meta.content ?? "none", node.content ?? [])) {
    fail(name, `"${type}" has content its schema does not allow`);
  }
}

function checkNode(
  name: string,
  raw: unknown,
  parent: string,
  lookup: Lookup,
  core: ReadonlySet<string>,
): void {
  const node = raw as BlockDocument;
  if (typeof node !== "object" || node === null || typeof node.type !== "string") {
    fail(name, 'every block needs a "type"');
  }
  const schema = lookup(node.type);
  if (!schema && !core.has(node.type)) fail(name, `unknown block type "${node.type}"`);
  if (schema) checkBlock(name, schema, node, parent);
  for (const mark of node.marks ?? []) {
    if (mark.type === "link" && safeUrl(mark.attrs?.href) === null) fail(name, "a link has an unsafe URL");
  }
  if (node.content !== undefined && !Array.isArray(node.content))
    fail(name, `"${node.type}" content must be an array`);
  node.content?.forEach((child) => checkNode(name, child, node.type, lookup, core));
}

// Validates a pattern document against the registered blocks: unknown block types, misplaced blocks
// and props or children their schema rejects stop the registration with the reason.
export function parsePattern(raw: unknown, lookup: Lookup, core: ReadonlySet<string>): Pattern {
  if (typeof raw !== "object" || raw === null) throw new Error("pattern must be an object");
  const pattern = raw as Pattern;
  const name = typeof pattern.name === "string" ? pattern.name : "(no name)";
  if (!NAME.test(name)) fail(name, 'name must be "namespace/slug"');
  for (const key of ["title", "category"] as const) {
    if (typeof pattern[key] !== "string" || pattern[key] === "") fail(name, `${key} is required`);
  }
  if (pattern.description !== undefined && typeof pattern.description !== "string") {
    fail(name, "description must be a string");
  }
  if (!Array.isArray(pattern.content) || pattern.content.length === 0) {
    fail(name, "content must be a non-empty array of blocks");
  }
  pattern.content.forEach((node) => checkNode(name, node, "doc", lookup, core));
  return pattern;
}
