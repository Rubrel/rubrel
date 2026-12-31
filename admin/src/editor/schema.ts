import type { MediaKind } from "./types";

// The subset of JSON Schema a block's props may use. Anything else is rejected at registration,
// so the inspector, the node spec and server-side validation always understand the same schema.
export const RICH_SCHEMA_ID = "urn:rubrel:schema:inline-rich";

export type PropertySchema = {
  // Absent for a rich prop, whose shape is the core schema it refers to.
  type?: "string" | "number" | "integer" | "boolean";
  $ref?: typeof RICH_SCHEMA_ID;
  title?: string;
  description?: string;
  default?: string | number | boolean | [];
  enum?: (string | number)[];
  minLength?: number;
  maxLength?: number;
  minimum?: number;
  maximum?: number;
  pattern?: string;
  format?: "uri";
  // "embed" is the address of a video of another site, which the host reads (ADR 0102).
  // "asset" is the ID of a file of the media library, chosen with the host's picker (ADR 0049).
  "x-rubrel-widget"?: "textarea" | "asset" | "embed";
  // What kind of file an asset prop takes; any but an image without it.
  "x-rubrel-accept"?: MediaKind;
  // The prop's choices are the tokens of a scale of the theme's styles.json ("spacing"), not an enum.
  "x-rubrel-token"?: string;
  // Role of the prop in the block's Markdown export; unmarked props are not exported.
  "x-rubrel-markdown"?: MarkdownRole;
  // The prop is typed in the canvas, inside the block's rendering, and leaves the inspector (ADR 0040):
  // "text" is plain text on one line, "rich" text with bold, italic, code and links.
  "x-rubrel-inline"?: InlineKind;
  // What each choice of an enum is called in the inspector, by value; a value with no title reads
  // as its words ("space-between" is "Space between"). Presentation only: the stored value is the enum's.
  "x-rubrel-titles"?: Record<string, string>;
  // The inspector section the prop is in; props with the same group are folded together (K5).
  "x-rubrel-group"?: string;
};

export const INLINE_KINDS = ["text", "rich"] as const;
export type InlineKind = (typeof INLINE_KINDS)[number];

// Whether the block has props typed in the canvas.
export const hasInlineProps = (schema: BlockSchema): boolean =>
  Object.values(schema.properties ?? {}).some((property) => property["x-rubrel-inline"] !== undefined);

export const hasRichProps = (schema: BlockSchema): boolean =>
  Object.values(schema.properties ?? {}).some((property) => property["x-rubrel-inline"] === "rich");

export const MARKDOWN_ROLES = ["heading", "paragraph", "strong", "linkLabel", "linkUrl"] as const;
export type MarkdownRole = (typeof MARKDOWN_ROLES)[number];

// "none": a leaf block edited only through the inspector; "blocks": any blocks as children;
// an object: only the listed block types, with optional bounds; "text": a line of plain text typed
// in the block (a button label); "table": rows of cells holding formatted text.
export type BlockContent =
  "none" | "blocks" | "text" | "table" | { only: string[]; min?: number; max?: number };

const CONTENT_KINDS = new Set(["none", "blocks", "text", "table"]);

export type BlockSchema = {
  $id: string;
  title: string;
  description?: string;
  type: "object";
  properties?: Record<string, PropertySchema>;
  required?: string[];
  additionalProperties?: false;
  "x-rubrel": {
    name: string;
    // A Lucide icon name, shown for the block in the editor (ADR 0048). One the editor does not
    // carry (icon-set.ts), or none, shows a plain box.
    icon?: string;
    category: "text" | "layout" | "media" | "theme";
    content?: BlockContent;
    // The block can only be placed inside this block type (a column inside columns).
    parent?: string;
    // Hidden from the insertion menu (inserted by its parent).
    hidden?: boolean;
    // Ready-made arrangements of a container's children (50 / 50, 33 / 67…): each gives the
    // props of every child, so applying one sets the number of children and their props at once.
    layouts?: BlockLayout[];
    // Style features the block takes (ADR 0042). Read by styles/supports.ts in the lazy inspector;
    // Go checks them when the theme is registered (core/styles), so a bad key stops startup.
    supports?: unknown;
  };
};

export type BlockCategory = BlockSchema["x-rubrel"]["category"];

export type BlockLayout = { title: string; children: Record<string, string | number | boolean>[] };

const NAME = /^[a-z][a-zA-Z0-9]*$/;
const ICON_NAME = /^[a-z0-9]+(-[a-z0-9]+)*$/;
const PROPERTY_TYPES = new Set(["string", "number", "integer", "boolean"]);
const PROPERTY_KEYS = new Set([
  "type",
  "$ref",
  "title",
  "description",
  "default",
  "enum",
  "minLength",
  "maxLength",
  "minimum",
  "maximum",
  "pattern",
  "format",
  "x-rubrel-widget",
  "x-rubrel-token",
  "x-rubrel-markdown",
  "x-rubrel-inline",
  "x-rubrel-titles",
  "x-rubrel-group",
  "x-rubrel-accept",
]);

function fail(id: string, message: string): never {
  throw new Error(`block schema ${id}: ${message}`);
}

function checkProperty(id: string, key: string, raw: unknown): void {
  if (!NAME.test(key)) fail(id, `property name "${key}" must be camelCase`);
  if (typeof raw !== "object" || raw === null) fail(id, `property "${key}" must be an object`);
  const property = raw as Record<string, unknown>;
  const rich = property["x-rubrel-inline"] === "rich";
  // A rich prop is a $ref to its core schema, and only a rich prop is.
  const typed = rich
    ? property.$ref === RICH_SCHEMA_ID && !("type" in property)
    : !("$ref" in property) && PROPERTY_TYPES.has(property.type as string);
  if (!typed) fail(id, `property "${key}" has an unsupported type`);
  for (const name of Object.keys(property)) {
    if (!PROPERTY_KEYS.has(name)) fail(id, `property "${key}" uses unsupported keyword "${name}"`);
  }
  const role = property["x-rubrel-markdown"];
  if (role !== undefined && !(MARKDOWN_ROLES as readonly unknown[]).includes(role)) {
    fail(id, `property "${key}" has an unknown Markdown role`);
  }
  if (
    ![undefined, "textarea", "asset", "embed"].includes(property["x-rubrel-widget"] as string | undefined)
  ) {
    fail(id, `property "${key}" has an unknown x-rubrel-widget value`);
  }
  checkInline(id, key, property);
  checkPresentation(id, key, property);
}

// How the inspector words and folds a prop (K5): the titles of an enum's values, a group.
function checkPresentation(id: string, key: string, property: Record<string, unknown>): void {
  const titles = property["x-rubrel-titles"];
  if (titles !== undefined && !(isStringMap(titles) && Array.isArray(property.enum))) {
    fail(id, `property "${key}": x-rubrel-titles is an object of texts, on a prop with an enum`);
  }
  const group = property["x-rubrel-group"];
  if (group !== undefined && !(typeof group === "string" && group !== "")) {
    fail(id, `property "${key}": x-rubrel-group is a title`);
  }
}

const isStringMap = (value: unknown): boolean =>
  typeof value === "object" &&
  value !== null &&
  Object.values(value).every((text) => typeof text === "string");

// A prop typed in the canvas is one line of text, plain (a string) or rich: with no choices, no link and no textarea
// (ADR 0040). Anything else has no region to be typed in.
function checkInline(id: string, key: string, property: Record<string, unknown>): void {
  const kind = property["x-rubrel-inline"];
  if (kind === undefined) return;
  if (!(INLINE_KINDS as readonly unknown[]).includes(kind)) {
    fail(id, `property "${key}" has an unknown x-rubrel-inline value`);
  }
  const plain = kind === "rich" || property.type === "string";
  if (
    !plain ||
    property.enum ||
    property.format ||
    property["x-rubrel-token"] ||
    property["x-rubrel-widget"]
  ) {
    fail(id, `property "${key}": x-rubrel-inline takes a text with no enum, format, token or widget`);
  }
}

function checkContent(id: string, content: unknown): void {
  if (content === undefined || CONTENT_KINDS.has(content as string)) return;
  const only = (content as { only?: unknown } | null)?.only;
  if (typeof content !== "object" || !Array.isArray(only) || only.length === 0) {
    fail(id, "x-rubrel.content must be none, blocks, text, table or a list of block types");
  }
}

function checkHeader(id: string, schema: BlockSchema): void {
  if (typeof schema.title !== "string" || schema.title === "") fail(id, "title is required");
  const meta = schema["x-rubrel"];
  if (!meta || !NAME.test(meta.name)) fail(id, "x-rubrel.name must be camelCase");
  if (schema.additionalProperties !== false) fail(id, "additionalProperties must be false");
  checkContent(id, meta.content);
  if (meta.icon !== undefined && !(typeof meta.icon === "string" && ICON_NAME.test(meta.icon)))
    fail(id, "x-rubrel.icon must be a Lucide name");
  if (meta.layouts !== undefined) checkLayouts(id, meta);
}

function checkLayouts(id: string, meta: BlockSchema["x-rubrel"]): void {
  const content = meta.content;
  if (typeof content !== "object" || content.only.length !== 1) {
    fail(id, "layouts need a container of a single child type");
  }
  if (!Array.isArray(meta.layouts)) fail(id, "layouts must be an array");
  for (const layout of meta.layouts) {
    if (typeof layout.title !== "string" || layout.title === "") fail(id, "every layout needs a title");
    const count = Array.isArray(layout.children) ? layout.children.length : -1;
    if (count < (content.min ?? 1) || count > (content.max ?? Infinity)) {
      fail(id, `layout "${layout.title}" has a number of children outside the content bounds`);
    }
  }
}

export function parseBlockSchema(raw: unknown): BlockSchema {
  if (typeof raw !== "object" || raw === null) throw new Error("block schema must be an object");
  const schema = raw as BlockSchema;
  const id = typeof schema.$id === "string" ? schema.$id : "(no $id)";
  if (schema.type !== "object") fail(id, 'type must be "object"');
  checkHeader(id, schema);
  for (const [key, property] of Object.entries(schema.properties ?? {})) {
    checkProperty(id, key, property);
  }
  for (const key of schema.required ?? []) {
    if (!schema.properties?.[key]) fail(id, `required property "${key}" is not declared`);
  }
  return schema;
}

// A container of blocks: its children are blocks of their own (selected, moved, inspected), unlike
// the text of a button or the rows of a table.
export function holdsBlocks(schema: BlockSchema | undefined): boolean {
  const content = schema?.["x-rubrel"].content;
  return content === "blocks" || typeof content === "object";
}

export function defaultProps(schema: BlockSchema): Record<string, unknown> {
  return Object.fromEntries(
    Object.entries(schema.properties ?? {}).map(([key, property]) => [
      key,
      property.default ?? (property["x-rubrel-inline"] === "rich" ? [] : null),
    ]),
  );
}
