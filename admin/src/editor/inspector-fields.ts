import type { EditorState } from "@tiptap/pm/state";
import { childBounds } from "./container-layout";
import { locateBlock } from "./move-block";
import type { BlockRegistry } from "./registry";
import type { BlockSchema, PropertySchema } from "./schema";

export type Control = "text" | "textarea" | "url" | "number" | "checkbox" | "select" | "rich" | "asset";

export type Field = {
  key: string;
  label: string;
  help?: string;
  control: Control;
  required: boolean;
  property: PropertySchema;
};

function controlFor(property: PropertySchema): Control {
  if (property["x-rubrel-inline"] === "rich") return "rich";
  if (property.enum || property["x-rubrel-token"]) return "select";
  if (property.type === "boolean") return "checkbox";
  if (property.type === "number" || property.type === "integer") return "number";
  const widget = property["x-rubrel-widget"];
  if (property.format === "uri" || widget === "embed") return "url";
  return widget ?? "text";
}

// The inspector form is derived from the block's schema: no block has a hand-written form.
export function fieldsFor(schema: BlockSchema): Field[] {
  const required = new Set(schema.required ?? []);
  return Object.entries(schema.properties ?? {}).map(([key, property]) => ({
    key,
    label: property.title ?? key,
    help: property.description,
    control: controlFor(property),
    required: required.has(key),
    property,
  }));
}

// Whether a block has settings of its own to show: a field of its schema (props typed in the canvas
// apart, while it is rendered there), a number of children to choose, or a table's rows and columns.
export const hasSettings = (schema: BlockSchema | null, rendered: boolean): boolean =>
  !!schema &&
  (schema["x-rubrel"].content === "table" ||
    childBounds(schema) !== null ||
    fieldsFor(schema).some((field) => !(rendered && field.property["x-rubrel-inline"])));

// Converts a form value back to the prop's JSON type; an empty number field means "no value".
export function valueFrom(property: PropertySchema, raw: string | boolean): unknown {
  if (property.type === "boolean") return raw === true;
  if (property.type === "number" || property.type === "integer") {
    if (raw === "") return null;
    const value = Number(raw);
    return Number.isFinite(value) ? value : null;
  }
  if (property.enum && typeof property.enum[0] === "number") return Number(raw);
  return String(raw);
}

export type SelectedBlock = {
  pos: number;
  type: string;
  // Null for core blocks, which have no settings.
  schema: BlockSchema | null;
  attrs: Record<string, unknown>;
  // The registered block around it, offered when the block itself has no settings.
  parent: { pos: number; schema: BlockSchema } | null;
  // Number and props of the children of a container with layouts, so the inspector redraws
  // when they change.
  children: string;
};

// The block the inspector edits is the block the toolbar shows: the selected node, or the block
// around the cursor. Both always agree, so editors never wonder which block a setting applies to.
export function selectedBlock(state: EditorState, registry: BlockRegistry): SelectedBlock | null {
  const block = locateBlock(state, registry);
  const node = block ? state.doc.nodeAt(block.start) : null;
  if (!block || !node) return null;
  const $start = state.doc.resolve(block.start);
  const container = block.parentDepth > 0 ? $start.node(block.parentDepth) : null;
  const parentSchema = container ? registry.get(container.type.name) : undefined;
  const schema = registry.get(node.type.name);
  const children: unknown[] = [];
  if (schema && childBounds(schema)) node.forEach((child) => children.push(child.attrs));
  return {
    pos: block.start,
    type: node.type.name,
    schema: schema ?? null,
    attrs: node.attrs,
    parent: parentSchema ? { pos: $start.before(block.parentDepth), schema: parentSchema } : null,
    children: children.length ? JSON.stringify(children) : "",
  };
}
