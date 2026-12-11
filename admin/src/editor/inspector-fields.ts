import type { EditorState } from "@tiptap/pm/state";
import { NodeSelection } from "@tiptap/pm/state";
import type { BlockRegistry } from "./registry";
import type { BlockSchema, PropertySchema } from "./schema";

export type Control = "text" | "textarea" | "url" | "number" | "checkbox" | "select";

export type Field = {
  key: string;
  label: string;
  help?: string;
  control: Control;
  required: boolean;
  property: PropertySchema;
};

function controlFor(property: PropertySchema): Control {
  if (property.enum) return "select";
  if (property.type === "boolean") return "checkbox";
  if (property.type === "number" || property.type === "integer") return "number";
  if (property.format === "uri") return "url";
  return property["x-rubrel-widget"] === "textarea" ? "textarea" : "text";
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

export type SelectedBlock = { pos: number; schema: BlockSchema; attrs: Record<string, unknown> };

// The block the inspector edits: the selected block itself, or the innermost registered block
// around the cursor (typing in a column edits that column's settings).
export function selectedBlock(state: EditorState, registry: BlockRegistry): SelectedBlock | null {
  const { selection } = state;
  if (selection instanceof NodeSelection) {
    const schema = registry.get(selection.node.type.name);
    if (schema) return { pos: selection.from, schema, attrs: selection.node.attrs };
  }
  const { $from } = selection;
  for (let depth = $from.depth; depth > 0; depth--) {
    const node = $from.node(depth);
    const schema = registry.get(node.type.name);
    if (schema) return { pos: $from.before(depth), schema, attrs: node.attrs };
  }
  return null;
}
