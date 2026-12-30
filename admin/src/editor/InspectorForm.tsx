import { Switch } from "@/components/ui/switch";
import { NativeSelect, NativeSelectOption } from "@/components/ui/native-select";
import { Textarea } from "@/components/ui/textarea";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Button } from "@/components/ui/button";
import { chosen, mediaHost, mediaKind } from "./media-host";
import type { Editor } from "@tiptap/core";
import { Fragment, useId } from "react";
import { t, type MessageKey } from "../i18n";
import { words } from "./words";
import { updateAttributes } from "./inspector-update";
import { LayoutControls } from "./LayoutControls";
import { safeUrl } from "./safe-url";
import { Section } from "./Section";
import { Segmented } from "./Segmented";
import { humanize, tokenLabels } from "./values";
import { CONTROLS } from "./controls-module";
import { fieldsFor, valueFrom, type Field, type SelectedBlock } from "./inspector-fields";
import type { BlockRegistry } from "./registry";
import type { BlockSchema } from "./schema";
import type { StylesConfig } from "./styles/config";

// The form of the inspector, one control per schema property (lazy, in the controls chunk: the
// inspector's frame is in the editor chunk and shows it once loaded).

// The most choices shown as joined buttons.
const SEGMENTS = 6;

// A link that safeUrl refuses is kept as typed, but editors are told it will not be published.
function linkCheck(field: Field, value: unknown, id: string, helpId: string | undefined) {
  const unsafe = field.control === "url" && String(value ?? "").trim() !== "" && safeUrl(value) === null;
  if (!unsafe) return { "aria-describedby": helpId, "aria-invalid": undefined };
  return { "aria-describedby": [helpId, `${id}-unsafe`].filter(Boolean).join(" "), "aria-invalid": true };
}

function Control({
  field,
  value,
  options,
  labels,
  onChange,
}: {
  field: Field;
  value: unknown;
  // The choices of a select: the prop's enum, or the tokens of its scale.
  options: readonly (string | number)[];
  // Their names, in words.
  labels: readonly string[];
  onChange: (raw: string | boolean) => void;
}) {
  const id = useId();
  const helpId = field.help ? `${id}-help` : undefined;
  const { property } = field;
  const common = { id, required: field.required, ...linkCheck(field, value, id, helpId) };
  const help = field.help && (
    <p id={helpId} className="rubrel-hint">
      {field.help}
    </p>
  );
  // A few choices are joined buttons, more are a list.
  if (field.control === "select" && options.length <= SEGMENTS) {
    return (
      <div className="rubrel-control">
        <span id={id} className="rubrel-control-header">
          {field.label}
        </span>
        <Segmented
          labelledBy={id}
          describedBy={helpId}
          options={options.map((option, index) => ({ value: String(option), label: labels[index] ?? "" }))}
          value={String(value ?? "")}
          onChange={onChange}
        />
        {help}
      </div>
    );
  }
  let control;
  if (field.control === "checkbox") {
    control = <Switch {...common} checked={value === true} onCheckedChange={onChange} />;
  } else if (field.control === "select") {
    control = (
      <NativeSelect {...common} value={String(value ?? "")} onChange={(e) => onChange(e.target.value)}>
        {options.map((option, index) => (
          <NativeSelectOption key={option} value={option}>
            {labels[index]}
          </NativeSelectOption>
        ))}
      </NativeSelect>
    );
  } else if (field.control === "textarea") {
    control = (
      <Textarea
        {...common}
        rows={3}
        maxLength={property.maxLength}
        minLength={property.minLength}
        value={String(value ?? "")}
        onChange={(e) => onChange(e.target.value)}
      />
    );
  } else {
    control = (
      <Input
        {...common}
        type={field.control}
        maxLength={property.maxLength}
        minLength={property.minLength}
        min={property.minimum}
        max={property.maximum}
        step={property.type === "integer" ? 1 : undefined}
        pattern={property.pattern}
        value={String(value ?? "")}
        onChange={(e) => onChange(e.target.value)}
      />
    );
  }
  return (
    <div className={field.control === "checkbox" ? "rubrel-check" : "rubrel-control"}>
      <Label htmlFor={id} className="rubrel-control-header">
        {field.label}
      </Label>
      {control}
      {help}
      {common["aria-invalid"] && (
        <p id={`${id}-unsafe`} className="rubrel-warning">
          {t("editor.inspector.unsafeUrl")}
        </p>
      )}
    </div>
  );
}

// The names of a prop's choices: its scale's steps (S, M, L…), or its values in words.
function labelsOf(field: Field, config: StylesConfig | undefined, options: (string | number)[]): string[] {
  const scale = field.property["x-rubrel-token"];
  if (!scale) {
    const titles = field.property["x-rubrel-titles"];
    return options.map((option) => titles?.[option] ?? humanize(option));
  }
  const tokens = config?.tokens[scale] ?? [];
  const names = tokenLabels(tokens);
  return options.map(
    (option) => names[tokens.findIndex((token) => token.name === option)] ?? humanize(option),
  );
}

// The choices of a select prop: its enum, or the tokens of its scale. Until the theme's styles have
// loaded, and for a stored token the theme no longer has, the current value stays in the list.
function optionsOf(field: Field, config: StylesConfig | undefined, current: unknown): (string | number)[] {
  const scale = field.property["x-rubrel-token"];
  if (!scale) return field.property.enum ?? [];
  const names = (config?.tokens[scale] ?? []).map((token) => token.name);
  return typeof current === "string" && current !== "" && !names.includes(current)
    ? [current, ...names]
    : names;
}

const choices = (field: Field, config: StylesConfig | undefined, current: unknown) => {
  const options = optionsOf(field, config, current);
  return { options, labels: labelsOf(field, config, options) };
};

// The file of a block is chosen in the host's library, never typed. From the settings, so the keyboard
// reaches it as it does every prop. Another file than the block's own (a video's poster, its captions) has
// its name over its buttons, and can be taken away.
function AssetControl(props: { editor: Editor; selected: SelectedBlock; field: Field }) {
  const { editor, selected, field } = props;
  const id = useId();
  const host = mediaHost(editor);
  if (!host) return null;
  const kind = mediaKind(field.property);
  const main = field.key === "asset";
  const value = selected.attrs[field.key];
  const set = (patch: (attrs: Record<string, unknown>) => Record<string, unknown>) => {
    // The block as it is now: what was typed while the library was closing stays.
    const attrs = editor.state.doc.nodeAt(selected.pos)?.attrs ?? selected.attrs;
    updateAttributes(editor, { ...selected, attrs }, patch(attrs));
  };
  const choose = () =>
    void host
      .pick(kind)
      .then((file) => file && set((attrs) => (main ? chosen(kind, attrs, file) : { [field.key]: file.id })));
  const button = (
    <Button variant="outline" type="button" aria-describedby={main ? undefined : id} onClick={choose}>
      {t(`editor.media.${value ? "replace" : "choose"}.${kind}`)}
    </Button>
  );
  if (main) return button;
  return (
    <div role="group" aria-labelledby={id} className="rubrel-control">
      <span id={id} className="rubrel-control-header">
        {field.label}
      </span>
      {field.help && <p className="text-muted-foreground">{field.help}</p>}
      {button}
      {!!value && (
        <Button variant="outline" type="button" onClick={() => set(() => ({ [field.key]: "" }))}>
          {t("editor.media.remove")}
        </Button>
      )}
    </div>
  );
}

export function SchemaForm(props: {
  editor: Editor;
  registry: BlockRegistry;
  selected: SelectedBlock;
  schema: BlockSchema;
  // Whether the theme renders the block in the canvas.
  rendered: boolean;
  // The theme's style file, for props whose choices are the tokens of a scale (x-rubrel-token).
  config?: StylesConfig;
}) {
  // Props typed in the canvas leave the form while the theme renders the block there; if it cannot (no
  // component, or it failed), they are back here (ADR 0040).
  const { editor, registry, selected, schema, config, rendered } = props;
  // The table controls come with the editor's lazy controls (preloaded when idle).
  const controls = CONTROLS.use();
  const update = (key: string, value: unknown) => updateAttributes(editor, selected, { [key]: value });
  const shown = fieldsFor(schema).filter((field) => !(rendered && field.property["x-rubrel-inline"]));
  const render = (field: Field) =>
    field.control === "asset" ? (
      <AssetControl key={`${selected.pos}-${field.key}`} editor={editor} selected={selected} field={field} />
    ) : field.control === "rich" ? (
      controls && (
        <controls.RichControl
          key={`${selected.pos}-${field.key}`}
          editor={editor}
          field={field}
          value={selected.attrs[field.key]}
          onChange={(value) => update(field.key, value)}
        />
      )
    ) : (
      <Fragment key={`${selected.pos}-${field.key}`}>
        <Control
          field={field}
          {...choices(field, config, selected.attrs[field.key])}
          value={selected.attrs[field.key]}
          onChange={(raw) => update(field.key, valueFrom(field.property, raw))}
        />
        {controls && field.property["x-rubrel-widget"] === "embed" && (
          <controls.EmbedCheck editor={editor} selected={selected} />
        )}
      </Fragment>
    );
  // Props of a group are folded into a section of their own, after the ungrouped ones (K5).
  const groups = [...new Set(shown.map((field) => field.property["x-rubrel-group"]))].filter(Boolean);
  return (
    <form className="flex flex-col gap-4" onSubmit={(e) => e.preventDefault()}>
      <LayoutControls editor={editor} registry={registry} pos={selected.pos} schema={schema} />
      {controls && <controls.TableControls editor={editor} />}
      {shown.filter((field) => !field.property["x-rubrel-group"]).map(render)}
      {groups.map((group) => (
        <Section key={`${selected.pos}-${group}`} title={group ?? ""}>
          <div className="flex flex-col gap-4">
            {shown.filter((field) => field.property["x-rubrel-group"] === group).map(render)}
          </div>
        </Section>
      ))}
    </form>
  );
}

const LEVELS = [1, 2, 3, 4, 5, 6];
const w = words({ level: "Level" });

// The level of a heading: a core block with no schema, so its one setting is here (C10). The same
// change as the heading chords and the toolbar's level picker: the text, its formatting and its id stay.
export function HeadingSettings({ editor, selected }: { editor: Editor; selected: SelectedBlock }) {
  const id = useId();
  return (
    <div className="rubrel-settings">
      <div className="rubrel-control">
        <span id={id} className="rubrel-control-header">
          {w("level")}
        </span>
        <Segmented
          labelledBy={id}
          options={LEVELS.map((level) => ({
            value: String(level),
            label: String(level),
            name: t(`editor.transform.heading${level}` as MessageKey),
          }))}
          value={String(selected.attrs.level ?? "")}
          onChange={(level) => updateAttributes(editor, selected, { level: Number(level) })}
        />
      </div>
    </div>
  );
}
