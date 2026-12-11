// The subset of JSON Schema a block's props may use. Anything else is rejected at registration,
// so the inspector, the node spec and server-side validation always understand the same schema.
export type PropertySchema = {
  type: "string" | "number" | "integer" | "boolean";
  title?: string;
  description?: string;
  default?: string | number | boolean;
  enum?: (string | number)[];
  minLength?: number;
  maxLength?: number;
  minimum?: number;
  maximum?: number;
  pattern?: string;
  format?: "uri";
  "x-rubrel-widget"?: "textarea";
  // Role of the prop in the block's Markdown export; unmarked props are not exported.
  "x-rubrel-markdown"?: "heading" | "paragraph" | "linkLabel" | "linkUrl";
};

// "none": a leaf block edited only through the inspector; "blocks": any blocks as children;
// an object: only the listed block types, with optional bounds.
export type BlockContent = "none" | "blocks" | { only: string[]; min?: number; max?: number };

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
    category: "text" | "layout" | "media" | "theme";
    content?: BlockContent;
    // The block can only be placed inside this block type (a column inside columns).
    parent?: string;
    // Hidden from the insertion menu (inserted by its parent).
    hidden?: boolean;
    // Ready-made arrangements of a container's children (50 / 50, 33 / 67…): each gives the
    // props of every child, so applying one sets the number of children and their props at once.
    layouts?: BlockLayout[];
  };
};

export type BlockCategory = BlockSchema["x-rubrel"]["category"];

export type BlockLayout = { title: string; children: Record<string, string | number | boolean>[] };

const NAME = /^[a-z][a-zA-Z0-9]*$/;
const PROPERTY_TYPES = new Set(["string", "number", "integer", "boolean"]);
const PROPERTY_KEYS = new Set([
  "type",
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
  "x-rubrel-markdown",
]);

function fail(id: string, message: string): never {
  throw new Error(`block schema ${id}: ${message}`);
}

function checkProperty(id: string, key: string, raw: unknown): void {
  if (!NAME.test(key)) fail(id, `property name "${key}" must be camelCase`);
  if (typeof raw !== "object" || raw === null) fail(id, `property "${key}" must be an object`);
  const property = raw as Record<string, unknown>;
  if (!PROPERTY_TYPES.has(property.type as string)) fail(id, `property "${key}" has an unsupported type`);
  for (const name of Object.keys(property)) {
    if (!PROPERTY_KEYS.has(name)) fail(id, `property "${key}" uses unsupported keyword "${name}"`);
  }
}

function checkHeader(id: string, schema: BlockSchema): void {
  if (typeof schema.title !== "string" || schema.title === "") fail(id, "title is required");
  const meta = schema["x-rubrel"];
  if (!meta || !NAME.test(meta.name)) fail(id, "x-rubrel.name must be camelCase");
  if (schema.additionalProperties !== false) fail(id, "additionalProperties must be false");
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

export function defaultProps(schema: BlockSchema): Record<string, unknown> {
  return Object.fromEntries(
    Object.entries(schema.properties ?? {}).map(([key, property]) => [key, property.default ?? null]),
  );
}
