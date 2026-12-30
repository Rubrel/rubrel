// The content model the server derives from a collection's JSON Schema (AGENTS.md, "a single schema";
// ADR 0050): the screens draw their forms from it and never write a validation rule of their own.

export type Condition = { field: string; equals: unknown };

export type Field = {
  key?: string;
  type: string;
  label?: string;
  help?: string;
  // The served tooltip of the field (F-AIDE-01): not part of the model, added when an entry is shown.
  tip?: string;
  required?: boolean;
  default?: unknown;
  indexed?: boolean;
  // The same value in every language of the site (ADR 0091).
  shared?: boolean;
  when?: Condition;
  min_length?: number;
  max_length?: number;
  pattern?: string;
  min?: number;
  max?: number;
  integer?: boolean;
  min_items?: number;
  max_items?: number;
  options?: { value: string; label?: string }[];
  multiple?: boolean;
  to?: string[];
  // "image" limits a media field to images.
  accept?: string;
  fields?: Field[];
  set?: string;
  schema?: unknown;
};

export type Blueprint = { key: string; label?: string; fields: Field[] };

export type Model = { blueprints: Blueprint[]; extra?: Record<string, unknown> };

// The property of an entry's data that names its blueprint.
export const BLUEPRINT = "_blueprint";

export const blueprintOf = (model: Model, data?: Record<string, unknown>): Blueprint =>
  model.blueprints.find((b) => b.key === data?.[BLUEPRINT]) ?? (model.blueprints[0] as Blueprint);

export type EntryShape = {
  // The text field named "title", shown at the head of the page and in the list.
  title?: Field & { key: string };
  // The first block document, edited as the page itself.
  document?: string;
  // Every other field, in order.
  fields: Field[];
  // The core's search and sharing field, unless the collection has a field of that name (ADR 0051).
  seo: boolean;
  // The collection shows related entries (ADR 0093).
  related?: boolean;
  // Global content: one entry, with no slug to choose and no page (ADR 0055).
  single?: boolean;
};

export function shapeOf(model: Model, data?: Record<string, unknown>): EntryShape {
  const { fields } = blueprintOf(model, data);
  const shape: EntryShape = { fields: [], seo: !fields.some((field) => field.key === "seo") };
  for (const field of fields) {
    if (field.type === "blocks" && !shape.document) shape.document = field.key;
    else if (field.type === "text" && field.key === "title") shape.title = { ...field, key: "title" };
    else shape.fields.push(field);
  }
  return shape;
}

// A conditional field is shown while its sibling holds the value (the schema requires it then).
export const shown = (field: Field, siblings: Record<string, unknown>) =>
  !field.when || siblings[field.when.field] === field.when.equals;

export const emptyDocument = () => ({ type: "doc" as const, content: [{ type: "paragraph" }] });

// The model of a collection created from the admin: a title and a block document (F-CONT-01).
export const defaultModel = (title: string, content: string): Model => ({
  blueprints: [
    {
      key: "default",
      fields: [
        { key: "title", type: "text", label: title, required: true, max_length: 200 },
        { key: "body", type: "blocks", label: content },
      ],
    },
  ],
});

export function slugify(name: string): string {
  return name
    .normalize("NFKD")
    .replace(/\p{M}/gu, "")
    .toLowerCase()
    .replace(/[^a-z0-9]+/g, "-")
    .replace(/^-|-$/g, "");
}
