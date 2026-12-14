import { Extension } from "@tiptap/core";
import type { Node } from "@tiptap/pm/model";
import { Plugin, PluginKey, TextSelection } from "@tiptap/pm/state";
import { Decoration, DecorationSet, type EditorView } from "@tiptap/pm/view";
import { t } from "../i18n";
import type { BlockRegistry } from "./registry";

// Fired on the editor's element when an empty container's "+" is clicked; detail: the "+" box,
// where the quick inserter opens.
export const APPENDER_EVENT = "rubrel-appender";

const isEmptyParagraph = (node: Node | null) => node?.type.name === "paragraph" && node.content.size === 0;

function appenderDOM(view: EditorView, getPos: () => number | undefined): HTMLElement {
  const element = document.createElement("span");
  element.className = "rubrel-appender";
  element.title = t("editor.inserter.add");
  element.setAttribute("aria-hidden", "true");
  element.addEventListener("mousedown", (event) => {
    event.preventDefault();
    const pos = getPos();
    if (pos === undefined) return;
    // The empty paragraph just before the "+": the quick inserter replaces it.
    view.dispatch(view.state.tr.setSelection(TextSelection.near(view.state.doc.resolve(pos - 1), -1)));
    view.focus();
    view.dom.dispatchEvent(new CustomEvent(APPENDER_EVENT, { detail: element.getBoundingClientRect() }));
  });
  return element;
}

// A "+" at the end of every empty container (a single empty paragraph), as in Gutenberg. It is for
// the mouse: from the keyboard, the placeholder's "/" and the inserter panel do the same. Only
// containers are visited, and only when the document changes, so typing stays fast.
function appenders(doc: Node, registry: BlockRegistry): DecorationSet {
  const widgets: Decoration[] = [];
  doc.descendants((node, pos) => {
    if (!registry.get(node.type.name)) return false;
    if (node.childCount === 1 && isEmptyParagraph(node.firstChild)) {
      widgets.push(Decoration.widget(pos + node.nodeSize - 1, appenderDOM, { side: -1, key: "appender" }));
    }
    return true;
  });
  return DecorationSet.create(doc, widgets);
}

// "Type / to choose a block" on the empty paragraph that has the cursor, at the top level or
// directly in a container (not in list items or quotes).
function placeholder(registry: BlockRegistry) {
  return new Plugin({
    key: new PluginKey("placeholder"),
    props: {
      decorations({ doc, selection }) {
        const { $from } = selection;
        const container = $from.depth > 1 ? $from.node($from.depth - 1) : null;
        if (!selection.empty || !isEmptyParagraph($from.parent)) return null;
        if (container && !registry.get(container.type.name)) return null;
        return DecorationSet.create(doc, [
          Decoration.node($from.before(), $from.after(), {
            class: "rubrel-placeholder",
            "data-placeholder": t("editor.inserter.placeholder"),
          }),
        ]);
      },
    },
  });
}

export function appenderExtension(registry: BlockRegistry) {
  return Extension.create({
    name: "appender",
    addProseMirrorPlugins() {
      const plugin: Plugin<DecorationSet> = new Plugin({
        key: new PluginKey("appender"),
        state: {
          init: (_, state) => appenders(state.doc, registry),
          apply: (tr, set) => (tr.docChanged ? appenders(tr.doc, registry) : set),
        },
        props: { decorations: (state) => plugin.getState(state) },
      });
      return [plugin, placeholder(registry)];
    },
  });
}
