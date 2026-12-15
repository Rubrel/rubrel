import type { Editor } from "@tiptap/core";
import { closeHistory } from "@tiptap/pm/history";
import { useEditorState } from "@tiptap/react";
import { t, type MessageKey } from "../i18n";
import { tableAt, tableSize } from "./table";
import { COLUMNS, ROWS, type Action } from "./table-actions";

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
      <legend className="rubrel-control-header">{t(legend)}</legend>
      <div className="rubrel-picks">
        {actions.map(({ key, run }) => (
          <button
            key={key}
            type="button"
            className="rubrel-pick"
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
