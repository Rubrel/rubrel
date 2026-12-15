import { Extension } from "@tiptap/core";
import { NodeSelection, Plugin, PluginKey, Selection } from "@tiptap/pm/state";
import type { EditorView } from "@tiptap/pm/view";
import { announce } from "./block-clipboard";
import { blockLabel } from "./block-label";
import { clearTransaction } from "./current-block";
import { locateBlock } from "./move-block";
import type { BlockRegistry } from "./registry";
import { w } from "./words";

// Escape and the arrow keys on whole blocks (K4, G21, E6, C8): Escape in the text selects the
// block, Escape on a selected block clears the selection, Up and Down move to the sibling block
// and Enter goes back into the text. Gutenberg's keys; the code is ours. Escape runs after
// the other owners of Escape (the slash menu, a range of blocks, the toolbars), which use it first;
// the arrows and Enter run before the keymaps, which would move the caret or split the block.
// Typing over a selected block is already refused for every registered block (container-select.ts).
function selectBlock(view: EditorView, registry: BlockRegistry): boolean {
  const located = locateBlock(view.state, registry);
  const node = located && view.state.doc.nodeAt(located.start);
  if (!located || !node || !NodeSelection.isSelectable(node)) return false;
  view.dispatch(view.state.tr.setSelection(NodeSelection.create(view.state.doc, located.start)));
  announce({ view }, w("selected.block", { block: blockLabel(node.type.name, registry) }));
  return true;
}

function sibling(view: EditorView, selection: NodeSelection, step: 1 | -1, registry: BlockRegistry) {
  const $pos = selection.$from;
  const index = $pos.index() + step;
  if (index < 0 || index >= $pos.parent.childCount) return;
  let pos = $pos.start();
  for (let at = 0; at < index; at++) pos += $pos.parent.child(at).nodeSize;
  view.dispatch(view.state.tr.setSelection(NodeSelection.create(view.state.doc, pos)).scrollIntoView());
  const node = $pos.parent.child(index);
  announce({ view }, w("selected.block", { block: blockLabel(node.type.name, registry) }));
}

const plugin = (name: string, keyDown: (view: EditorView, event: KeyboardEvent) => boolean) =>
  new Plugin({
    key: new PluginKey(name),
    props: {
      // Typing over a selected block would replace it with the letter.
      handleTextInput: (view) =>
        view.state.selection instanceof NodeSelection && !view.state.selection.node.isAtom,
      handleKeyDown(view, event) {
        return !(event.metaKey || event.ctrlKey || event.altKey || event.shiftKey) && keyDown(view, event);
      },
    },
  });

export function blockSelectExtensions(registry: BlockRegistry) {
  const escape = Extension.create({
    name: "blockSelectEscape",
    priority: 10,
    addProseMirrorPlugins: () => [
      plugin("blockSelectEscape", (view, event) => {
        if (event.key !== "Escape") return false;
        if (!(view.state.selection instanceof NodeSelection)) return selectBlock(view, registry);
        view.dispatch(clearTransaction(view.state));
        view.dom.blur();
        return true;
      }),
    ],
  });
  const arrows = Extension.create({
    name: "blockSelectArrows",
    priority: 900,
    addProseMirrorPlugins: () => [
      plugin("blockSelectArrows", (view, event) => {
        const { selection } = view.state;
        if (!(selection instanceof NodeSelection)) return false;
        if (event.key === "ArrowUp" || event.key === "ArrowDown") {
          sibling(view, selection, event.key === "ArrowUp" ? -1 : 1, registry);
          return true;
        }
        if (event.key !== "Enter" || selection.node.isAtom) return false;
        const inside = Selection.findFrom(view.state.doc.resolve(selection.from + 1), 1, true);
        if (inside) view.dispatch(view.state.tr.setSelection(inside).scrollIntoView());
        return inside !== null;
      }),
    ],
  });
  return [escape, arrows];
}
