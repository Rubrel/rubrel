import type { Editor } from "@tiptap/core";
import { NodeSelection } from "@tiptap/pm/state";
import type { SelectedBlock } from "./inspector-fields";

// Writes attributes of the selected block (props, a style): one transaction, so one undo step.
export function updateAttributes(editor: Editor, selected: SelectedBlock, patch: Record<string, unknown>) {
  editor
    .chain()
    .command(({ tr }) => {
      // A selected container stays selected: mapping would drop the selection into its text, and
      // the field being typed in would vanish after one keystroke.
      const reselect = tr.selection instanceof NodeSelection && tr.selection.from === selected.pos;
      tr.setNodeMarkup(selected.pos, undefined, { ...selected.attrs, ...patch });
      if (reselect) tr.setSelection(NodeSelection.create(tr.doc, selected.pos));
      return true;
    })
    .run();
}
