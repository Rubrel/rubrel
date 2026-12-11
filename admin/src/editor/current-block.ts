import { Extension } from "@tiptap/core";
import { Plugin, PluginKey, type EditorState } from "@tiptap/pm/state";
import { Decoration, DecorationSet } from "@tiptap/pm/view";
import { rangeDecorations, selectedBlockRange } from "./block-range";
import { locateBlock } from "./move-block";
import type { BlockRegistry } from "./registry";

const key = new PluginKey<boolean>("currentBlock");

// Whether editors have started editing: until the text first takes focus, no block is current
// (no outline, toolbar or settings), as in Gutenberg. A state without the plugin counts as started.
export const editingStarted = (state: EditorState) => key.getState(state) ?? true;

// Outlines the block the toolbar and the inspector act on, so editors always see their target.
export function currentBlockExtension(registry: BlockRegistry) {
  return Extension.create({
    name: "currentBlock",
    addProseMirrorPlugins() {
      return [
        new Plugin<boolean>({
          key,
          state: { init: () => false, apply: (tr, started) => started || tr.getMeta(key) === true },
          props: {
            handleDOMEvents: {
              focus: (view) => {
                if (!editingStarted(view.state)) view.dispatch(view.state.tr.setMeta(key, true));
                return false;
              },
            },
            decorations(state) {
              if (!editingStarted(state)) return null;
              const range = selectedBlockRange(state, registry);
              if (range) return DecorationSet.create(state.doc, rangeDecorations(range));
              const block = locateBlock(state, registry);
              if (!block) return null;
              return DecorationSet.create(state.doc, [
                Decoration.node(block.start, block.start + block.size, { class: "rubrel-current-block" }),
              ]);
            },
          },
        }),
      ];
    },
  });
}
