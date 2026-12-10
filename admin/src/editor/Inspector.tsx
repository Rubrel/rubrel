import type { Editor } from "@tiptap/core";
import { useEditorState } from "@tiptap/react";
import { useId } from "react";
import { t } from "../i18n";
import { blockLabel } from "./block-label";
import { fieldsFor, selectedBlock, valueFrom, type Field, type SelectedBlock } from "./inspector-fields";
import type { BlockRegistry } from "./registry";

const sameBlock = (a: SelectedBlock | null, b: SelectedBlock | null) =>
  a?.pos === b?.pos &&
  a?.type === b?.type &&
  a?.parent?.pos === b?.parent?.pos &&
  JSON.stringify(a?.attrs) === JSON.stringify(b?.attrs);

const inputClass = "mt-1 w-full rounded-sm border border-input bg-background px-2 py-1.5";

function Control({
  field,
  value,
  onChange,
}: {
  field: Field;
  value: unknown;
  onChange: (raw: string | boolean) => void;
}) {
  const id = useId();
  const helpId = field.help ? `${id}-help` : undefined;
  const { property } = field;
  const common = { id, "aria-describedby": helpId, required: field.required };
  let control;
  if (field.control === "checkbox") {
    control = (
      <input
        {...common}
        type="checkbox"
        checked={value === true}
        onChange={(e) => onChange(e.target.checked)}
      />
    );
  } else if (field.control === "select") {
    control = (
      <select
        {...common}
        className={inputClass}
        value={String(value ?? "")}
        onChange={(e) => onChange(e.target.value)}
      >
        {property.enum?.map((option) => (
          <option key={option} value={option}>
            {option}
          </option>
        ))}
      </select>
    );
  } else if (field.control === "textarea") {
    control = (
      <textarea
        {...common}
        className={inputClass}
        rows={3}
        maxLength={property.maxLength}
        minLength={property.minLength}
        value={String(value ?? "")}
        onChange={(e) => onChange(e.target.value)}
      />
    );
  } else {
    control = (
      <input
        {...common}
        className={inputClass}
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
    <div
      className={field.control === "checkbox" ? "flex flex-row-reverse items-center justify-end gap-2" : ""}
    >
      <label htmlFor={id} className="font-medium">
        {field.label}
      </label>
      {control}
      {field.help && (
        <p id={helpId} className="mt-1 text-sm text-muted-foreground">
          {field.help}
        </p>
      )}
    </div>
  );
}

// Settings sidebar of the selected block, like Gutenberg's: one control per schema property.
export function Inspector({ editor, registry }: { editor: Editor; registry: BlockRegistry }) {
  const selected = useEditorState({
    editor,
    selector: ({ editor: current }) => selectedBlock(current.state, registry),
    equalityFn: sameBlock,
  });

  const update = (key: string, value: unknown) => {
    if (!selected?.schema) return;
    editor
      .chain()
      .command(({ tr }) => {
        tr.setNodeMarkup(selected.pos, undefined, { ...selected.attrs, [key]: value });
        return true;
      })
      .run();
  };

  const title = selected
    ? t("editor.inspector.for", { block: blockLabel(selected.type, registry) })
    : t("editor.inspector.title");
  let body;
  if (!selected) {
    body = <p className="mt-3 text-muted-foreground">{t("editor.inspector.empty")}</p>;
  } else if (selected.schema) {
    const schema = selected.schema;
    body = (
      <form className="mt-3 flex flex-col gap-4" onSubmit={(e) => e.preventDefault()}>
        {fieldsFor(schema).map((field) => (
          <Control
            key={`${selected.pos}-${field.key}`}
            field={field}
            value={selected.attrs[field.key]}
            onChange={(raw) => update(field.key, valueFrom(field.property, raw))}
          />
        ))}
      </form>
    );
  } else {
    const parent = selected.parent;
    body = (
      <div className="mt-3 flex flex-col items-start gap-3">
        <p className="text-muted-foreground">
          {t("editor.inspector.none", { block: blockLabel(selected.type, registry) })}
        </p>
        {parent && (
          <button
            type="button"
            className="rounded-sm border border-input px-3 py-1.5 hover:bg-accent"
            onClick={() => editor.chain().focus().setNodeSelection(parent.pos).run()}
          >
            {t("editor.inspector.parent", { block: parent.schema.title })}
          </button>
        )}
      </div>
    );
  }

  return (
    <aside
      aria-labelledby="rubrel-inspector-title"
      className="self-start rounded-sm border border-border bg-card p-4 lg:sticky lg:top-0"
    >
      <h2 id="rubrel-inspector-title" className="font-semibold">
        {title}
      </h2>
      {body}
    </aside>
  );
}
