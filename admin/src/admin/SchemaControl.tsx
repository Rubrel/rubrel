import { Checkbox } from "@/components/ui/checkbox";
import { NativeSelect, NativeSelectOption } from "@/components/ui/native-select";
import { Textarea } from "@/components/ui/textarea";
import { Input } from "@/components/ui/input";
import { useState } from "react";
import { valueOf, type ScalarField } from "./scalar";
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
          required: field.required,
          value: String(value ?? ""),
        };
        if (field.kind === "boolean") {
          return (
            <Checkbox
              {...control}

              checked={value === true}
              onCheckedChange={(checked) => set(checked)}
            />
          );
        }
        if (field.options) {
          return (
            <NativeSelect className="w-full" {...text} onChange={(e) => set(e.target.value)}>
              {!field.required && !field.options.includes("") && <NativeSelectOption value="" />}
              {field.options.map((option) => (
                <NativeSelectOption key={String(option)} value={String(option)}>
                  {field.labels?.[String(option)] ?? String(option)}
                </NativeSelectOption>
              ))}
            </NativeSelect>
          );
        }
        if (field.long) return <Textarea {...text} rows={3} onChange={(e) => set(e.target.value)} />;
        return <Input {...text} type="text" onChange={(e) => set(e.target.value)} />;
      }}
    </Labelled>
  );
}
