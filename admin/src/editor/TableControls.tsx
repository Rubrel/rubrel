import type { Editor } from "@tiptap/core";
import { closeHistory } from "@tiptap/pm/history";
import type { EditorState, Transaction } from "@tiptap/pm/state";
import { useEditorState } from "@tiptap/react";
import { t, type MessageKey } from "../i18n";
import { addColumn, addRow, removeColumn, removeRow, tableAt, tableSize } from "./table";

const buttonClass =
  "min-h-8 rounded-sm border border-input px-2 py-1 text-sm hover:bg-accent disabled:cursor-not-allowed disabled:opacity-50";

type Action = { key: MessageKey; run: (state: EditorState) => Transaction | null };

const ROWS: Action[] = [
  { key: "editor.table.rowBefore", run: (state) => addRow(state, "before") },
  { key: "editor.table.rowAfter", run: (state) => addRow(state, "after") },
  { key: "editor.table.rowRemove", run: removeRow },
];
const COLUMNS: Action[] = [
  { key: "editor.table.columnBefore", run: (state) => addColumn(state, "before") },
  { key: "editor.table.columnAfter", run: (state) => addColumn(state, "after") },
  { key: "editor.table.columnRemove", run: removeColumn },
];

// Rows and columns of the table around the selection, next to the table's schema fields. They act
// at the cursor's cell, or at the end of the table when the whole table is selected.
export function TableControls({ editor }: { editor: Editor }) {
  const size = useEditorState({
    editor,
    selector: ({ editor: current }) => {
      const at = tableAt(current.state);
      return at ? `${tableSize(at.node).rows}:${tableSize(at.node).columns}` : null;
    },
  });
  if (!size) return null;
  const [rows = 0, columns = 0] = size.split(":").map(Number);
  const group = (legend: MessageKey, actions: Action[]) => (
    <fieldset>
      <legend className="font-medium">{t(legend)}</legend>
      <div className="mt-1 flex flex-wrap gap-1">
        {actions.map(({ key, run }) => (
          <button
            key={key}
            type="button"
            className={buttonClass}
            disabled={run(editor.state) === null}
            onClick={() => {
              const tr = run(editor.state);
              if (tr) editor.view.dispatch(closeHistory(tr));
            }}
          >
            {t(key)}
          </button>
        ))}
      </div>
    </fieldset>
  );
  return (
    <>
      <p className="text-sm text-muted-foreground">{t("editor.table.size", { rows, columns })}</p>
      {group("editor.table.rows", ROWS)}
      {group("editor.table.columns", COLUMNS)}
    </>
  );
}
