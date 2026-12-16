import { NativeSelect, NativeSelectOption } from "@/components/ui/native-select";
import { Button } from "@/components/ui/button";
import { useState } from "react";
import { slugify } from "../model";
import { Labelled, TextField, EmptyState } from "../ui";
import { move, newUid, type DraftField } from "./draft";
import { m } from "./messages";
import { Settings, type Target } from "./Settings";
import { TYPES, typeName } from "./types";

// Spec: F-CONT-04, F-CONT-05: the fields of a collection, added, set up, ordered and removed. Order
// changes with buttons, so that no drag is needed (WCAG 2.5.7).

const NESTING = new Set(["group", "repeater"]);

const keyOf = (label: string) =>
  slugify(label)
    .replaceAll("-", "_")
    .replace(/^[0-9_]+/, "");

type ListProps = {
  fields: DraftField[];
  targets: Target[];
  // The field sets one can include; a set includes none.
  sets?: Target[];
  // Whether these fields are inside a group or a repeater: a document cannot be.
  nested?: boolean;
  onFields: (fields: DraftField[]) => void;
  // For a blueprint that takes fewer types than a content model, and no index or condition.
  types?: readonly string[];
  plain?: boolean;
};

type RowProps = Omit<ListProps, "onFields"> & {
  field: DraftField;
  onChange: (patch: Partial<DraftField>) => void;
};

// The label, key and type of a field, then what its type lets one set.
function Editor({ field, fields, targets, sets, nested, types = TYPES, plain, onChange }: RowProps) {
  // The key follows the label of a new field until it is typed.
  const [typed, setTyped] = useState(!!field.key);
  const label = (value: string) => onChange({ label: value, ...(typed ? {} : { key: keyOf(value) }) });
  const hasDocument = fields.some((f) => f.type === "blocks" && f.uid !== field.uid);
  return (
    <>
      <TextField label={m("setting.label")} value={field.label ?? ""} onValue={label} />
      <TextField
        label={m("setting.key")}
        help={m("setting.key.help")}
        value={field.key ?? ""}
        onValue={(key) => {
          setTyped(true);
          onChange({ key });
        }}
      />
      {field.type !== "custom" && (
        <Labelled label={m("setting.type")}>
          {(control) => (
            <NativeSelect
              {...control}
              className="w-full"
              value={field.type}
              onChange={(e) => onChange({ type: e.target.value, default: undefined, when: undefined })}
            >
              {types.map((type) => (
                <NativeSelectOption
                  key={type}
                  value={type}
                  disabled={type === "blocks" && (nested || hasDocument)}
                >
                  {typeName(type)}
                </NativeSelectOption>
              ))}
            </NativeSelect>
          )}
        </Labelled>
      )}
      <Settings
        field={field}
        siblings={fields}
        targets={targets}
        plain={plain}
        shareable={!nested && !plain}
        onChange={onChange}
      />
      {NESTING.has(field.type) && (
        <fieldset className="admin-group">
          <legend>{m("fields.nested", { field: field.label || field.key || m("fields.new") })}</legend>
          <Fields
            fields={field.fields ?? []}
            targets={targets}
            sets={sets}
            nested
            onFields={(next) => onChange({ fields: next })}
          />
        </fieldset>
      )}
    </>
  );
}

export function Fields({ fields, targets, sets = [], nested, types = TYPES, plain, onFields }: ListProps) {
  const [open, setOpen] = useState<number | null>(null);
  const [type, setType] = useState<string>("text");
  const add = () => {
    const uid = newUid();
    const [kind = type, set] = type.split(":");
    onFields([...fields, { uid, type: kind, ...(set ? { set } : {}), label: "" }]);
    setOpen(uid);
  };
  return (
    <>
      {fields.length === 0 && <EmptyState>{m("fields.empty")}</EmptyState>}
      <ol className="admin-fields-list">
        {fields.map((field, at) => {
          const name = field.label || field.key || field.set || m("fields.new");
          return (
            <li key={field.uid} className="admin-field-row">
              <div className="admin-field-head">
                <Button
                  variant="outline"
                  type="button"

                  aria-expanded={open === field.uid}
                  aria-label={m("fields.settings", { field: name })}
                  onClick={() => setOpen(open === field.uid ? null : field.uid)}
                >
                  {name}
                </Button>
                <span className="font-mono text-xs font-normal text-muted-foreground">
                  {typeName(field.type)}
                </span>
                <Button
                  variant="outline"
                  type="button"

                  disabled={at === 0}
                  aria-label={m("fields.up", { field: name })}
                  onClick={() => onFields(move(fields, at, -1))}
                >
                  ↑
                </Button>
                <Button
                  variant="outline"
                  type="button"

                  disabled={at === fields.length - 1}
                  aria-label={m("fields.down", { field: name })}
                  onClick={() => onFields(move(fields, at, 1))}
                >
                  ↓
                </Button>
                <Button
                  variant="outline"
                  type="button"

                  aria-label={m("fields.remove", { field: name })}
                  onClick={() => onFields(fields.filter((f) => f.uid !== field.uid))}
                >
                  ×
                </Button>
              </div>
              {open === field.uid && field.type !== "set" && (
                <div className="admin-field-settings">
                  <Editor
                    field={field}
                    fields={fields}
                    targets={targets}
                    sets={sets}
                    nested={nested}
                    types={types}
                    plain={plain}
                    onChange={(patch) =>
                      onFields(fields.map((f) => (f.uid === field.uid ? { ...f, ...patch } : f)))
                    }
                  />
                </div>
              )}
            </li>
          );
        })}
      </ol>
      <div className="flex w-full flex-wrap items-end gap-3">
        <Labelled label={m("fields.newType")}>
          {(control) => (
            <NativeSelect
              {...control}
              className="w-full"
              value={type}
              onChange={(e) => setType(e.target.value)}
            >
              {types
                .filter((t) => t !== "blocks" || !(nested || fields.some((f) => f.type === t)))
                .map((t) => (
                  <NativeSelectOption key={t} value={t}>
                    {typeName(t)}
                  </NativeSelectOption>
                ))}
              {sets.map((set) => (
                <NativeSelectOption key={set.handle} value={`set:${set.handle}`}>
                  {m("type.setNamed", { set: set.name })}
                </NativeSelectOption>
              ))}
            </NativeSelect>
          )}
        </Labelled>
        <Button variant="outline" type="button" onClick={add}>
          {m("fields.add")}
        </Button>
      </div>
    </>
  );
}
