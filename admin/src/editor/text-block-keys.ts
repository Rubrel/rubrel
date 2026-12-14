import { Extension, type Editor } from "@tiptap/core";
import { Selection } from "@tiptap/pm/state";
import type { BlockSchema } from "./schema";

// Keys of a block whose text is typed in it (content "text", a button label), as in Gutenberg:
// Enter starts a new block of the same type after it (a new button), Backspace in an empty one
// removes it when its container keeps another. The block is isolating, so ProseMirror's own Enter
// and Backspace would neither split it nor merge it with its neighbour.
function textBlockShortcuts(editor: Editor, types: Set<string>) {
  const inBlock = () => {
    const { $from, empty } = editor.state.selection;
    return types.has($from.parent.type.name) && $from.depth > 1 ? { $from, empty } : null;
  };
  return {
    Enter: () => {
      const at = inBlock();
      if (!at) return false;
      const { $from } = at;
      const container = $from.node(-1);
      if (!container.contentMatchAt($from.indexAfter(-1)).matchType($from.parent.type)) return true;
      return editor.commands.command(({ tr }) => {
        tr.deleteSelection();
        tr.split(tr.selection.from, 1, [{ type: $from.parent.type }]).scrollIntoView();
        return true;
      });
    },
    Backspace: () => {
      const at = inBlock();
      if (!at || !at.empty || at.$from.parent.content.size > 0 || at.$from.node(-1).childCount < 2)
        return false;
      const { $from } = at;
      return editor.commands.command(({ tr }) => {
        tr.delete($from.before(), $from.after());
        tr.setSelection(Selection.near(tr.doc.resolve(tr.mapping.map($from.before())), -1));
        return true;
      });
    },
  };
}

export function textBlockKeys(blocks: readonly BlockSchema[]) {
  const types = new Set(
    blocks.filter((s) => s["x-rubrel"].content === "text").map((s) => s["x-rubrel"].name),
  );
  return Extension.create({
    name: "textBlockKeys",
    // Ahead of the default Enter and Backspace.
    priority: 1000,
    addKeyboardShortcuts() {
      return textBlockShortcuts(this.editor, types);
    },
  });
}
