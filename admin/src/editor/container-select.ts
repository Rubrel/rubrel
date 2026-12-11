import { Extension } from "@tiptap/core";
import { NodeSelection, Plugin, PluginKey, Selection } from "@tiptap/pm/state";
import type { EditorView } from "@tiptap/pm/view";
import type { BlockRegistry } from "./registry";

function selectedContainer(view: EditorView, registry: BlockRegistry): NodeSelection | null {
  const { selection } = view.state;
  if (!(selection instanceof NodeSelection)) return null;
  const { node } = selection;
  return registry.get(node.type.name) && !node.isAtom ? selection : null;
}

// Containers (section, columns, column) are selected by clicking their own frame: the padding
// around their children or their label. A click on a child still edits the child.
// Once a container is selected, typing does not replace it with the typed letter (a whole column
// would be lost to a keystroke); Enter puts the cursor inside it instead.
export function containerSelectExtension(registry: BlockRegistry) {
  return Extension.create({
    name: "containerSelect",
    addProseMirrorPlugins() {
      return [
        new Plugin({
          key: new PluginKey("containerSelect"),
          props: {
            handleClickOn(view, _pos, node, nodePos, event) {
              if (node.isAtom || !registry.get(node.type.name)) return false;
              if (event.target !== view.nodeDOM(nodePos)) return false;
              view.dispatch(view.state.tr.setSelection(NodeSelection.create(view.state.doc, nodePos)));
              return true;
            },
            handleTextInput(view) {
              return selectedContainer(view, registry) !== null;
            },
            handleKeyDown(view, event) {
              const container = selectedContainer(view, registry);
              if (!container || event.key !== "Enter" || event.shiftKey || event.altKey) return false;
              const inside = Selection.findFrom(view.state.doc.resolve(container.from + 1), 1, true);
              if (!inside) return false;
              view.dispatch(view.state.tr.setSelection(inside).scrollIntoView());
              return true;
            },
          },
        }),
      ];
    },
  });
}
