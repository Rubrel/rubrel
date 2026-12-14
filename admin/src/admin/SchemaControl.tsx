import { useState } from "react";
import { Labelled } from "./ui";

// Spec: F-CONT-01, F-SEO-01: the control of one field, derived from its JSON Schema.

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
  kind: "string" | "number" | "integer" | "boolean";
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
  if (raw === "" && (field.kind !== "string" || field.options)) return undefined;
  if (field.options) return field.options.find((option) => String(option) === raw);
  if (field.kind === "string") return raw;
  return Number(raw);
}

type Props = {
  field: ScalarField;
  initial: unknown;
  disabled: boolean;
  onValue: (value: unknown) => void;
};

export function SchemaControl(props: Props) {
  const { field } = props;
  const [value, setValue] = useState(props.initial);
  const set = (raw: string | boolean) => {
    const next = field.kind === "boolean" || field.options ? valueOf(field, raw) : raw;
    setValue(next);
    props.onValue(valueOf(field, raw));
  };
  return (
    <Labelled label={field.label} help={field.help}>
      {(labelled) => {
        const control = { ...labelled, disabled: props.disabled };
        const text = {
          ...control,
          className: "admin-input",
          required: field.required,
          value: String(value ?? ""),
        };
        if (field.kind === "boolean") {
          return (
            <input
              {...control}
              type="checkbox"
              checked={value === true}
              onChange={(e) => set(e.target.checked)}
            />
          );
        }
        if (field.options) {
          return (
            <select {...text} onChange={(e) => set(e.target.value)}>
              {!field.required && !field.options.includes("") && <option value="" />}
              {field.options.map((option) => (
                <option key={String(option)} value={String(option)}>
                  {field.labels?.[String(option)] ?? String(option)}
                </option>
              ))}
            </select>
          );
        }
        if (field.long) return <textarea {...text} rows={3} onChange={(e) => set(e.target.value)} />;
        return (
          <input
            {...text}
            type={field.kind === "string" ? "text" : "number"}
            onChange={(e) => set(e.target.value)}
          />
        );
      }}
    </Labelled>
  );
}
