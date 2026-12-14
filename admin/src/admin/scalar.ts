// The scalar fields of the SEO and settings screens, derived from the core's JSON Schemas.

type Property = {
  type?: string;
  maxLength?: number;
  title?: string;
  description?: string;
  enum?: unknown[];
};

export type ScalarField = {
  key: string;
  label: string;
  help?: string;
  // The settings and SEO schemas hold texts, choices and switches, no number.
  kind: "string" | "boolean";
  options?: unknown[];
  // The words shown for the options, when they are not their own.
  labels?: Record<string, string>;
  // A text long enough to be written on several lines.
  long?: boolean;
  required: boolean;
};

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
  if (field.options) return field.options.find((option) => String(option) === raw);
  return raw;
}
