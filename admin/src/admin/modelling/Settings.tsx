import { Label } from "@/components/ui/label";
import { Checkbox } from "@/components/ui/checkbox";
import { Textarea } from "@/components/ui/textarea";
import { NativeSelect, NativeSelectOption } from "@/components/ui/native-select";
import { useState } from "react";
import { FieldList } from "../entry/FieldList";
import { isMultilingual, useLocales } from "../languages/locales";
import type { Field } from "../model";
import { Labelled, TextField } from "../ui";
import { optionsOf, optionsText, type DraftField } from "./draft";
import { m, type ModelKey } from "./messages";

// The settings of one field, by type (F-CONT-05).

export type Target = { handle: string; name: string };

type Props = {
  field: DraftField;
  siblings: DraftField[];
  targets: Target[];
  // No index and no condition.
  plain?: boolean;
  // Only a field of the entry itself can be the same in every language.
  shareable?: boolean;
  onChange: (patch: Partial<DraftField>) => void;
};

const LENGTHS: [keyof Field, ModelKey][] = [
  ["min_length", "setting.minLength"],
  ["max_length", "setting.maxLength"],
];
const ITEMS: [keyof Field, ModelKey][] = [
  ["min_items", "setting.minItems"],
  ["max_items", "setting.maxItems"],
];

const NUMBERS: Record<string, [keyof Field, ModelKey][]> = {
  text: LENGTHS,
  textarea: LENGTHS,
  richtext: LENGTHS,
  number: [
    ["min", "setting.min"],
    ["max", "setting.max"],
  ],
  repeater: ITEMS,
  media: ITEMS,
};

// The types whose default is typed with their own control.
const WITH_DEFAULT = new Set([
  "text",
  "textarea",
  "number",
  "boolean",
  "date",
  "datetime",
  "select",
  "color",
]);
// The types a condition may compare.
const COMPARABLE = new Set(["text", "number", "boolean", "date", "select"]);

export function Check(props: { label: ModelKey; checked: boolean; onChange: (checked: boolean) => void }) {
  return (
    <Label>
      <Checkbox checked={props.checked} onCheckedChange={(checked) => props.onChange(checked)} />
      {m(props.label)}
    </Label>
  );
}

// One value typed with the control of a field.
function ValueOf(props: {
  field: DraftField;
  label: ModelKey;
  value: unknown;
  onValue: (v: unknown) => void;
}) {
  const field = {
    ...(props.field as Field),
    key: "value",
    label: m(props.label),
    required: false,
    when: undefined,
    help: undefined,
  };
  return (
    <FieldList fields={[field]} data={{ value: props.value }} onData={(data) => props.onValue(data.value)} />
  );
}

function Options({ field, onChange }: Props) {
  const [text, setText] = useState(() => optionsText(field.options));
  return (
    <Labelled label={m("setting.options")} help={m("setting.options.help")}>
      {(control) => (
        <Textarea
          {...control}

          rows={4}
          value={text}
          onChange={(e) => {
            setText(e.target.value);
            onChange({ options: optionsOf(e.target.value) });
          }}
        />
      )}
    </Labelled>
  );
}

function Targets({ field, targets, onChange }: Props) {
  const toggle = (handle: string, on: boolean) => {
    const to = field.to ?? [];
    onChange({ to: on ? [...to, handle] : to.filter((h) => h !== handle) });
  };
  return (
    <fieldset className="admin-group">
      <legend>{m("setting.to")}</legend>
      {targets.map((target) => (
        <Label key={target.handle}>
          <Checkbox
            checked={field.to?.includes(target.handle) ?? false}
            onCheckedChange={(checked) => toggle(target.handle, checked)}
          />
          {target.name}
        </Label>
      ))}
    </fieldset>
  );
}

function When({ field, siblings, plain, onChange }: Props) {
  const comparable = siblings.filter((s) => s.uid !== field.uid && s.key && COMPARABLE.has(s.type));
  const compared = comparable.find((s) => s.key === field.when?.field);
  if (plain || !comparable.length) return null;
  return (
    <>
      <Labelled label={m("setting.when")}>
        {(control) => (
          <NativeSelect
            {...control}
            className="w-full"
            value={field.when?.field ?? ""}
            onChange={(e) => {
              const next = comparable.find((s) => s.key === e.target.value);
              const equals = next?.type === "boolean" ? true : "";
              onChange({ when: next?.key ? { field: next.key, equals } : undefined });
            }}
          >
            <NativeSelectOption value="">{m("setting.when.always")}</NativeSelectOption>
            {comparable.map((s) => (
              <NativeSelectOption key={s.uid} value={s.key}>
                {s.label || s.key}
              </NativeSelectOption>
            ))}
          </NativeSelect>
        )}
      </Labelled>
      {compared && field.when && (
        <ValueOf
          key={compared.uid}
          field={compared}
          label="setting.when.equals"
          value={field.when.equals}
          onValue={(equals) => onChange({ when: { field: compared.key ?? "", equals: equals ?? "" } })}
        />
      )}
    </>
  );
}

function Indexed({ field, plain, onChange }: Props) {
  if (plain) return null;
  return (
    <Check label="setting.indexed" checked={!!field.indexed} onChange={(indexed) => onChange({ indexed })} />
  );
}

const number = (value: string) => (value === "" ? undefined : Number(value));

// Offered once the site has a second language, and as long as a field says so (ADR 0091).
function Shared({ field, shareable, onChange }: Props) {
  const locales = useLocales();
  if (!shareable || (!field.shared && !isMultilingual(locales))) return null;
  return (
    <Check
      label="setting.shared"
      checked={!!field.shared}
      onChange={(shared) => onChange({ shared: shared || undefined })}
    />
  );
}

export function Settings(props: Props) {
  const { field, onChange } = props;
  const choice = ["select", "reference", "media"].includes(field.type);
  return (
    <>
      <TextField label={m("setting.help")} value={field.help ?? ""} onValue={(help) => onChange({ help })} />
      <Check
        label="setting.required"
        checked={!!field.required}
        onChange={(required) => onChange({ required })}
      />
      <Indexed {...props} />
      <Shared {...props} />
      {field.type === "select" && <Options {...props} />}
      {field.type === "reference" && <Targets {...props} />}
      {field.type === "media" && (
        <Check
          label="setting.images"
          checked={field.accept === "image"}
          onChange={(images) => onChange({ accept: images ? "image" : undefined })}
        />
      )}
      {choice && (
        <Check
          label="setting.multiple"
          checked={!!field.multiple}
          onChange={(multiple) => onChange({ multiple, default: undefined })}
        />
      )}
      {field.type === "number" && (
        <Check
          label="setting.integer"
          checked={!!field.integer}
          onChange={(integer) => onChange({ integer })}
        />
      )}
      {((field.type === "media" && !field.multiple ? undefined : NUMBERS[field.type]) ?? []).map(
        ([setting, label]) => (
          <TextField
            key={setting}
            type="number"
            label={m(label)}
            defaultValue={String(field[setting as keyof DraftField] ?? "")}
            onValue={(value) => onChange({ [setting]: number(value) })}
          />
        ),
      )}
      {(field.type === "text" || field.type === "textarea") && (
        <TextField
          label={m("setting.pattern")}
          value={field.pattern ?? ""}
          onValue={(pattern) => onChange({ pattern: pattern || undefined })}
        />
      )}
      {WITH_DEFAULT.has(field.type) && !field.multiple && (
        <ValueOf
          key={field.type}
          field={field}
          label="setting.default"
          value={field.default}
          onValue={(value) => onChange({ default: value === "" ? undefined : value })}
        />
      )}
      <When {...props} />
    </>
  );
}
