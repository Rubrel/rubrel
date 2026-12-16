import type { Editor } from "@tiptap/core";
import { useId } from "react";
import { RICH_FIELD } from "./controls-module";
import type { Field } from "./inspector-fields";

// A rich prop in the inspector: only for a block the canvas cannot render (ADR 0040). The same field as
// in the canvas, fetched when it is needed.
export function RichControl(props: {
  editor: Editor;
  field: Field;
  value: unknown;
  onChange: (value: unknown) => void;
}) {
  const { editor, field, value, onChange } = props;
  const rich = RICH_FIELD.use();
  const id = useId();
  return (
    <div>
      <span id={id} className="font-medium">
        {field.label}
      </span>
      {rich && (
        <rich.default
          value={value}
          label={field.label}
          labelledBy={id}
          description={field.help}
          required={field.required}
          maxLength={field.property.maxLength}
          className="mt-1 w-full rounded-md border border-input bg-card px-3 py-2 text-sm"
          onChange={onChange}
          onHistory={(action) => editor.commands[action]()}
        />
      )}
      {field.help && <p className="mt-1 text-sm text-muted-foreground">{field.help}</p>}
    </div>
  );
}
