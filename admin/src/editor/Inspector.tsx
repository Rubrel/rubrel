import type { Editor } from "@tiptap/core";
import { useEditorState } from "@tiptap/react";
import { useId } from "react";
import { t } from "../i18n";
import { fieldsFor, selectedBlock, valueFrom, type Field, type SelectedBlock } from "./inspector-fields";
import type { BlockRegistry } from "./registry";

const sameBlock = (a: SelectedBlock | null, b: SelectedBlock | null) =>
  a?.pos === b?.pos && a?.schema === b?.schema && JSON.stringify(a?.attrs) === JSON.stringify(b?.attrs);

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
    if (!selected) return;
    editor
      .chain()
      .command(({ tr }) => {
        tr.setNodeMarkup(selected.pos, undefined, { ...selected.attrs, [key]: value });
        return true;
      })
      .run();
  };

  return (
    <aside aria-labelledby="rubrel-inspector-title" className="rounded-sm border border-border bg-card p-4">
      <h2 id="rubrel-inspector-title" className="font-semibold">
        {selected ? t("editor.inspector.for", { block: selected.schema.title }) : t("editor.inspector.title")}
      </h2>
      {selected ? (
        <form className="mt-3 flex flex-col gap-4" onSubmit={(e) => e.preventDefault()}>
          {fieldsFor(selected.schema).map((field) => (
            <Control
              key={`${selected.pos}-${field.key}`}
              field={field}
              value={selected.attrs[field.key]}
              onChange={(raw) => update(field.key, valueFrom(field.property, raw))}
            />
          ))}
        </form>
      ) : (
        <p className="mt-3 text-muted-foreground">{t("editor.inspector.empty")}</p>
      )}
    </aside>
  );
}
