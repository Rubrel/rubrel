import type { BlockDocument } from "../editor/types";
import { m } from "./messages";

// The screens derive an entry's fields from its collection's JSON Schema (AGENTS.md, "a single
// schema"): the server validates with the same schema.

type Property = {
  type?: string;
  maxLength?: number;
  title?: string;
  description?: string;
  enum?: unknown[];
  properties?: Record<string, Property>;
  const?: unknown;
};

export type EntrySchema = { properties?: Record<string, Property>; required?: string[] };

export type ScalarField = {
  key: string;
  label: string;
  help?: string;
  kind: "string" | "number" | "integer" | "boolean";
  options?: unknown[];
  // The words shown for the options, when they are not their own.
  labels?: Record<string, string>;
  // A text long enough to be written on several lines.
  long?: boolean;
  required: boolean;
};

export type EntryShape = {
  // The field named "title", shown at the head of the page and in the list.
  title?: ScalarField;
  // The field holding the block document: the first object whose "type" is the constant "doc".
  document?: string;
  fields: ScalarField[];
  // Fields this screen cannot edit; saving keeps them.
  others: string[];
  // The core's search and sharing field, unless the collection has a field of that name (ADR 0051).
  seo: boolean;
};

const SCALARS = new Set(["string", "number", "integer", "boolean"]);

export function shapeOf(schema: EntrySchema): EntryShape {
  const required = new Set(schema.required ?? []);
  const shape: EntryShape = { fields: [], others: [], seo: !schema.properties?.seo };
  for (const [key, property] of Object.entries(schema.properties ?? {})) {
    if (!shape.document && property.properties?.type?.const === "doc") {
      shape.document = key;
      continue;
    }
    if (!SCALARS.has(property.type ?? "")) {
      shape.others.push(key);
      continue;
    }
    const field = fieldOf(key, property, required.has(key));
    if (key === "title" && field.kind === "string") shape.title = field;
    else shape.fields.push(field);
  }
  return shape;
}

export function fieldOf(key: string, property: Property, required = false): ScalarField {
  return {
    key,
    label: property.title ?? key,
    help: property.description,
    kind: (property.type ?? "string") as ScalarField["kind"],
    options: property.enum,
    long: (property.maxLength ?? 0) > 200,
    required,
  };
}

// A field's value from what its control holds; undefined removes the field.
export function valueOf(field: ScalarField, raw: string | boolean): unknown {
  if (field.kind === "boolean") return raw === true;
  if (raw === "" && (field.kind !== "string" || field.options)) return undefined;
  if (field.options) return field.options.find((option) => String(option) === raw);
  if (field.kind === "string") return raw;
  return Number(raw);
}

export const emptyDocument = (): BlockDocument => ({ type: "doc", content: [{ type: "paragraph" }] });

// The schema of a collection created from the admin: a title and a block document (F-CONT-01).
export function defaultSchema() {
  return {
    $schema: "https://json-schema.org/draft/2020-12/schema",
    type: "object",
    additionalProperties: false,
    required: ["title"],
    properties: {
      title: { type: "string", title: m("schema.title"), minLength: 1, maxLength: 200 },
      body: {
        type: "object",
        title: m("schema.content"),
        required: ["type"],
        properties: { type: { const: "doc" }, content: { type: "array" } },
      },
    },
  };
}

export function slugify(name: string): string {
  return name
    .normalize("NFKD")
    .replace(/\p{M}/gu, "")
    .toLowerCase()
    .replace(/[^a-z0-9]+/g, "-")
    .replace(/^-|-$/g, "");
}
