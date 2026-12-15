import type { Editor } from "@tiptap/core";
import { Fragment, Slice } from "@tiptap/pm/model";
import { withoutIds } from "./insert-blocks";
import type { BlockDocument } from "./types";

// Dragging a block or a pattern from the inserter onto the page (K8, G44). ProseMirror takes it from
// there as it takes a block dragged inside the page: the drop cursor shows where it lands, between
// blocks and inside the containers that take it, and the drop inserts it with new ids. Only the
// mouse drags; the keyboard and touch choose an entry, which inserts it next to the current block.
export const dragFromInserter = (editor: Editor, content: readonly BlockDocument[]) => ({
  start(data: DataTransfer) {
    const nodes = content.map((block) => editor.schema.nodeFromJSON(withoutIds(block)));
    data.effectAllowed = "copy";
    data.setData("text/plain", nodes.map((node) => node.textContent).join("\n\n"));
    editor.view.dragging = { slice: new Slice(Fragment.from(nodes), 0, 0), move: false };
  },
  // A drag that ends outside the page leaves nothing for the page to drop.
  end() {
    if (!editor.isDestroyed) editor.view.dragging = null;
  },
});
