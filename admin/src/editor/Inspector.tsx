import type { Editor } from "@tiptap/core";
import { NodeSelection } from "@tiptap/pm/state";
import { useEditorState } from "@tiptap/react";
import { useId } from "react";
import { plural, t } from "../i18n";
import { blockLabel } from "./block-label";
import { editingStarted } from "./current-block";
import { LayoutControls } from "./LayoutControls";
import { locateBlock } from "./move-block";
import { safeUrl } from "./safe-url";
import { TableControls } from "./TableControls";
import { fieldsFor, selectedBlock, valueFrom, type Field, type SelectedBlock } from "./inspector-fields";
import type { BlockRegistry } from "./registry";
import type { BlockSchema } from "./schema";

const signature = (block: SelectedBlock | null) =>
  block && JSON.stringify([block.pos, block.type, block.parent?.pos, block.children, block.attrs]);
const sameBlock = (a: SelectedBlock | null, b: SelectedBlock | null) => signature(a) === signature(b);

const inputClass = "mt-1 w-full rounded-sm border border-input bg-background px-2 py-1.5";

// A link that safeUrl refuses is kept as typed, but editors are told it will not be published.
function linkCheck(field: Field, value: unknown, id: string, helpId: string | undefined) {
  const unsafe = field.control === "url" && String(value ?? "").trim() !== "" && safeUrl(value) === null;
  if (!unsafe) return { "aria-describedby": helpId, "aria-invalid": undefined };
  return { "aria-describedby": [helpId, `${id}-unsafe`].filter(Boolean).join(" "), "aria-invalid": true };
}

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
  const common = { id, required: field.required, ...linkCheck(field, value, id, helpId) };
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
      {common["aria-invalid"] && (
        <p id={`${id}-unsafe`} className="mt-1 text-sm text-destructive">
          {t("editor.inspector.unsafeUrl")}
        </p>
      )}
    </div>
  );
}

function SchemaForm(props: {
  editor: Editor;
  registry: BlockRegistry;
  selected: SelectedBlock;
  schema: BlockSchema;
}) {
  const { editor, registry, selected, schema } = props;
  const update = (key: string, value: unknown) => {
    editor
      .chain()
      .command(({ tr }) => {
        // A selected container stays selected: mapping would drop the selection into its text, and
        // the field being typed in would vanish after one keystroke.
        const reselect = tr.selection instanceof NodeSelection && tr.selection.from === selected.pos;
        tr.setNodeMarkup(selected.pos, undefined, { ...selected.attrs, [key]: value });
        if (reselect) tr.setSelection(NodeSelection.create(tr.doc, selected.pos));
        return true;
      })
      .run();
  };
  return (
    <form className="flex flex-col gap-4" onSubmit={(e) => e.preventDefault()}>
      <LayoutControls editor={editor} registry={registry} pos={selected.pos} schema={schema} />
      <TableControls editor={editor} />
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
}

// Settings sidebar of the selected block, like Gutenberg's: one control per schema property.
export function Inspector({ id, editor, registry }: { id: string; editor: Editor; registry: BlockRegistry }) {
  const selected = useEditorState({
    editor,
    selector: ({ editor: current }) =>
      editingStarted(current.state) ? selectedBlock(current.state, registry) : null,
    equalityFn: sameBlock,
  });

  // Several blocks selected: their settings differ, so none are shown (as in Gutenberg).
  const range = useEditorState({
    editor,
    selector: ({ editor: current }) =>
      editingStarted(current.state) ? (locateBlock(current.state, registry)?.count ?? 0) : 0,
  });
  const title =
    selected && !range
      ? t("editor.inspector.for", { block: blockLabel(selected.type, registry) })
      : t("editor.inspector.title");
  let body;
  if (!selected || range) {
    body = (
      <p className="mt-3 text-muted-foreground">
        {range ? plural("editor.inspector.range", range) : t("editor.inspector.empty")}
      </p>
    );
  } else {
    const parent = selected.parent;
    body = (
      <div className="mt-3 flex flex-col items-stretch gap-4">
        {selected.schema ? (
          <SchemaForm editor={editor} registry={registry} selected={selected} schema={selected.schema} />
        ) : (
          <p className="text-muted-foreground">
            {t("editor.inspector.none", { block: blockLabel(selected.type, registry) })}
          </p>
        )}
        {parent && (
          <button
            type="button"
            className="self-start rounded-sm border border-input px-3 py-1.5 hover:bg-accent"
            onClick={() => editor.chain().focus().setNodeSelection(parent.pos).run()}
          >
            {t("editor.inspector.parent", { block: parent.schema.title })}
          </button>
        )}
      </div>
    );
  }

  return (
    <aside id={id} aria-labelledby="rubrel-inspector-title" className="rubrel-inspector">
      <h2 id="rubrel-inspector-title" className="font-semibold">
        {title}
      </h2>
      {body}
    </aside>
  );
}
