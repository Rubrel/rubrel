import { Input } from "@/components/ui/input";
import { NativeSelect, NativeSelectOption } from "@/components/ui/native-select";
import { Label } from "@/components/ui/label";
import { Checkbox } from "@/components/ui/checkbox";
import { Textarea } from "@/components/ui/textarea";
import { Button } from "@/components/ui/button";
import { lazy, Suspense, useState } from "react";
import { shown, type Field } from "../model";
import { Labelled } from "../ui";
import { m } from "./entry-messages";
import { useProblem } from "./problems";
import { RichText } from "./RichText";

// The library is fetched with the first field that holds files.
const MediaField = lazy(() => import("./MediaField"));
// The entries a reference may point to, with the button that adds a term.
const Reference = lazy(() => import("./Reference"));
// The tooltip of a field, when the help has one (F-AIDE-01).
const HelpTip = lazy(() => import("../help/HelpTip"));

// Spec: F-CONT-04, F-CONT-05, ADR-0050: the fields of an entry, drawn from the content model. Each
// control holds no state of its own: it shows a value and reports the next one, undefined to remove it.

type Data = Record<string, unknown>;

export type ControlProps<T = unknown> = {
  field: Field;
  value: T | undefined;
  onValue: (value: unknown) => void;
  // The control's id and help, from Labelled.
  control: { id: string; "aria-describedby"?: string; "aria-invalid"?: boolean };
};

const text = (value: unknown) =>
  typeof value === "string" || typeof value === "number" ? String(value) : "";

const record = (value: unknown) => (value && typeof value === "object" ? (value as Data) : {});

// An object without a single value is no value.
function compact(data: Data) {
  const kept = Object.fromEntries(Object.entries(data).filter(([, v]) => v !== undefined && v !== ""));
  return Object.keys(kept).length ? kept : undefined;
}

function TextInput({ field, value, onValue, control, type }: ControlProps & { type: string }) {
  return (
    <Input
      {...control}
      type={type}

      required={field.required}
      maxLength={field.max_length}
      value={text(value)}
      onChange={(e) => onValue(e.target.value || undefined)}
    />
  );
}

function NumberInput({ field, value, onValue, control }: ControlProps) {
  return (
    <Input
      {...control}
      type="number"

      min={field.min}
      max={field.max}
      step={field.integer ? 1 : "any"}
      required={field.required}
      defaultValue={text(value)}
      onChange={(e) => onValue(e.target.value === "" ? undefined : Number(e.target.value))}
    />
  );
}

// The stored value names its time zone; the control shows and takes local time.
function localTime(value: unknown) {
  const at = new Date(text(value));
  if (Number.isNaN(at.getTime())) return "";
  return new Date(at.getTime() - at.getTimezoneOffset() * 60_000).toISOString().slice(0, 16);
}

function DateTime({ field, value, onValue, control }: ControlProps) {
  return (
    <Input
      {...control}
      type="datetime-local"

      required={field.required}
      value={localTime(value)}
      onChange={(e) => onValue(e.target.value ? new Date(e.target.value).toISOString() : undefined)}
    />
  );
}

function Color({ field, value, onValue, control }: ControlProps) {
  return (
    <span className="admin-pair">
      <TextInput {...{ field, value, onValue, control }} type="text" />
      <input
        type="color"
        aria-label={m("color.pick", { field: field.label ?? field.key ?? "" })}
        value={/^#[0-9a-f]{6}$/i.test(text(value)) ? text(value) : "#000000"}
        onChange={(e) => onValue(e.target.value)}
      />
    </span>
  );
}

function Choice({ field, value, onValue, control }: ControlProps) {
  return (
    <NativeSelect
      {...control}
      className="w-full"
      required={field.required}
      value={text(value)}
      onChange={(e) => onValue(e.target.value || undefined)}
    >
      <NativeSelectOption value="">{m("choice.none")}</NativeSelectOption>
      {field.options?.map((o) => (
        <NativeSelectOption key={o.value} value={o.value}>
          {o.label || o.value}
        </NativeSelectOption>
      ))}
    </NativeSelect>
  );
}

// Several values of a list: one checkbox each, kept in the order of the list.
export function Choices(props: {
  legend: string;
  options: { value: string; label: string; depth?: number }[];
  value: unknown;
  onValue: (value: unknown) => void;
}) {
  const chosen = Array.isArray(props.value) ? (props.value as string[]) : [];
  const toggle = (value: string, on: boolean) => {
    const next = on ? [...chosen, value] : chosen.filter((v) => v !== value);
    props.onValue(next.length ? next : undefined);
  };
  return (
    <fieldset className="admin-group">
      <legend>{props.legend}</legend>
      {props.options.map((o) => (
        <Label
          key={o.value}

          style={o.depth ? { paddingInlineStart: `calc(${o.depth} * var(--space-5))` } : undefined}
        >
          <Checkbox
            checked={chosen.includes(o.value)}
            onCheckedChange={(checked) => toggle(o.value, checked)}
          />
          {o.label}
        </Label>
      ))}
    </fieldset>
  );
}

function Json({ value, onValue, control }: ControlProps) {
  const [typed, setTyped] = useState(() => (value === undefined ? "" : JSON.stringify(value, null, 2)));
  const [broken, setBroken] = useState(false);
  const change = (next: string) => {
    setTyped(next);
    try {
      onValue(next.trim() ? JSON.parse(next) : undefined);
      setBroken(false);
    } catch {
      // What does not parse yet is not saved.
      setBroken(true);
    }
  };
  return (
    <>
      <Textarea
        {...control}
        className="admin-code"
        rows={4}
        aria-invalid={broken}
        value={typed}
        onChange={(e) => change(e.target.value)}
      />
      {broken && <p role="alert">{m("json.invalid")}</p>}
    </>
  );
}

// The two parts of a link or a place, each with its own label.
function Parts(props: {
  legend: string;
  help?: string;
  value: unknown;
  parts: { key: string; label: string; type: string }[];
  onValue: (value: unknown) => void;
}) {
  const data = record(props.value);
  const set = (key: string, type: string, raw: string) => {
    const next = raw === "" ? undefined : type === "number" ? Number(raw) : raw;
    props.onValue(compact({ ...data, [key]: next }));
  };
  return (
    <fieldset className="admin-group">
      <legend>{props.legend}</legend>
      {props.help && <p className="text-xs text-muted-foreground">{props.help}</p>}
      {props.parts.map((part) => (
        <Labelled key={part.key} label={part.label}>
          {(control) => (
            <Input
              {...control}

              type={part.type}
              step="any"
              defaultValue={text(data[part.key])}
              onChange={(e) => set(part.key, part.type, e.target.value)}
            />
          )}
        </Labelled>
      ))}
    </fieldset>
  );
}

const CONTROLS: Record<string, (props: ControlProps) => React.ReactNode> = {
  text: (p) => <TextInput {...p} type="text" />,
  textarea: ({ field, value, onValue, control }) => (
    <Textarea
      {...control}

      rows={4}
      required={field.required}
      maxLength={field.max_length}
      value={text(value)}
      onChange={(e) => onValue(e.target.value || undefined)}
    />
  ),
  number: (p) => <NumberInput {...p} />,
  boolean: ({ value, onValue, control }) => (
    <Checkbox
      {...control}

      checked={value === true}
      onCheckedChange={(checked) => onValue(checked)}
    />
  ),
  date: (p) => <TextInput {...p} type="date" />,
  datetime: (p) => <DateTime {...p} />,
  color: (p) => <Color {...p} />,
  select: (p) => <Choice {...p} />,
  json: (p) => <Json {...p} />,
};

// The items of a repeater keep an identity while they move, so that each control keeps its text.
function useItems(value: unknown, onValue: (value: unknown) => void) {
  const [items, setItems] = useState(() =>
    (Array.isArray(value) ? value : []).map((data, id) => ({ id, data: record(data) })),
  );
  const set = (next: typeof items) => {
    setItems(next);
    onValue(next.length ? next.map((item) => item.data) : undefined);
  };
  return {
    items,
    add: () => set([...items, { id: 1 + Math.max(-1, ...items.map((i) => i.id)), data: {} }]),
    remove: (at: number) => set(items.filter((_, i) => i !== at)),
    move(at: number, by: number) {
      const next = [...items];
      next.splice(at + by, 0, ...next.splice(at, 1));
      set(next);
    },
    change: (at: number, data: Data) => set(items.map((item, i) => (i === at ? { ...item, data } : item))),
  };
}

function Repeater({
  field,
  value,
  onValue,
}: {
  field: Field;
  value: unknown;
  onValue: (v: unknown) => void;
}) {
  const list = useItems(value, onValue);
  const label = field.label || field.key || "";
  return (
    <fieldset className="admin-group">
      <legend>{label}</legend>
      {field.help && <p className="text-xs text-muted-foreground">{field.help}</p>}
      {list.items.map((item, at) => (
        <fieldset key={item.id} className="admin-group">
          <legend>{m("repeater.item", { field: label, number: at + 1 })}</legend>
          <FieldList fields={field.fields ?? []} data={item.data} onData={(data) => list.change(at, data)} />
          <div className="flex flex-wrap gap-2">
            <Button
              variant="outline"
              type="button"

              disabled={at === 0}
              onClick={() => list.move(at, -1)}
            >
              {m("repeater.up", { number: at + 1 })}
            </Button>
            <Button
              variant="outline"
              type="button"

              disabled={at === list.items.length - 1}
              onClick={() => list.move(at, 1)}
            >
              {m("repeater.down", { number: at + 1 })}
            </Button>
            <Button variant="outline" type="button" onClick={() => list.remove(at)}>
              {m("repeater.remove", { number: at + 1 })}
            </Button>
          </div>
        </fieldset>
      ))}
      <Button variant="outline" type="button" onClick={list.add}>
        {m("repeater.add", { field: label })}
      </Button>
    </fieldset>
  );
}

type OneProps = { field: Field; value: unknown; onValue: (value: unknown) => void };

// The fields that draw their own group and legend.
const BLOCKS: Record<string, (props: OneProps) => React.ReactNode> = {
  group: ({ field, value, onValue }) => (
    <fieldset className="admin-group">
      <legend>{field.label || field.key}</legend>
      {field.help && <p className="text-xs text-muted-foreground">{field.help}</p>}
      <FieldList fields={field.fields ?? []} data={record(value)} onData={(data) => onValue(compact(data))} />
    </fieldset>
  ),
  repeater: (p) => <Repeater {...p} />,
  link: ({ field, value, onValue }) => (
    <Parts
      legend={field.label || field.key || ""}
      help={field.help}
      value={value}
      onValue={onValue}
      parts={[
        { key: "url", label: m("link.url"), type: "text" },
        { key: "label", label: m("link.label"), type: "text" },
      ]}
    />
  ),
  geolocation: ({ field, value, onValue }) => (
    <Parts
      legend={field.label || field.key || ""}
      help={field.help}
      value={value}
      onValue={onValue}
      parts={[
        { key: "lat", label: m("geo.lat"), type: "number" },
        { key: "lng", label: m("geo.lng"), type: "number" },
      ]}
    />
  ),
  selectMany: ({ field, value, onValue }) => (
    <Choices
      legend={field.label || field.key || ""}
      options={(field.options ?? []).map((o) => ({ value: o.value, label: o.label || o.value }))}
      value={value}
      onValue={onValue}
    />
  ),
  richtext: (p) => <RichText {...p} />,
  reference: (p) => (
    <Suspense fallback={<p role="status">{m("field.loading")}</p>}>
      <Reference {...p} />
    </Suspense>
  ),
  media: (p) => (
    <Suspense fallback={<p role="status">{m("field.loading")}</p>}>
      <MediaField {...p} />
    </Suspense>
  ),
};

// Fields this screen cannot edit: a second block document, and what a hand-written schema describes.
const KEPT = new Set(["blocks", "custom"]);

function One({ field, value, onValue }: OneProps) {
  const problem = useProblem(field.key);
  const block = BLOCKS[field.type === "select" && field.multiple ? "selectMany" : field.type];
  if (block) return block({ field, value, onValue });
  const control = CONTROLS[field.type];
  const label = field.label || field.key || "";
  if (!control || KEPT.has(field.type))
    return <p className="text-xs text-muted-foreground">{m("field.kept", { field: label })}</p>;
  const labelled = (
    <Labelled label={field.required ? m("field.required", { field: label }) : label} help={field.help}>
      {(id) => control({ field, value, onValue, control: problem ? { ...id, "aria-invalid": true } : id })}
    </Labelled>
  );
  const marked = problem ? (
    <>
      {labelled}
      <p role="alert" className="admin-field-problem">
        {problem}
      </p>
    </>
  ) : (
    labelled
  );
  if (!field.tip) return marked;
  return (
    <div className="help-host">
      {marked}
      <Suspense fallback={null}>
        <HelpTip field={label} text={field.tip} />
      </Suspense>
    </div>
  );
}

export function FieldList(props: {
  fields: Field[];
  data: Data;
  readOnly?: string[];
  onData: (data: Data, key: string) => void;
}) {
  const { fields, data, readOnly = [], onData } = props;
  return fields.map((field) => {
    const key = field.key as string;
    if (!shown(field, data)) return null;
    return (
      <fieldset key={key} className="admin-plain-set" disabled={readOnly.includes(key)}>
        <One field={field} value={data[key]} onValue={(value) => onData({ ...data, [key]: value }, key)} />
      </fieldset>
    );
  });
}
