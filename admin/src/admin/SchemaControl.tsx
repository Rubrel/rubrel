import { useState } from "react";
import { valueOf, type ScalarField } from "./schema";
import { Labelled } from "./ui";

// Spec: F-CONT-01, F-SEO-01: the control of one field, derived from its JSON Schema.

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
