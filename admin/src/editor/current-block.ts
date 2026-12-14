import { Extension, type Editor } from "@tiptap/core";
import { Plugin, PluginKey, type EditorState, type Transaction } from "@tiptap/pm/state";
import { Decoration, DecorationSet } from "@tiptap/pm/view";
import { rangeDecorations, selectedBlockRange } from "./block-range";
import { locateBlock } from "./move-block";
import type { BlockRegistry } from "./registry";

// "idle" until the text first takes focus; "cleared" after the block path's Document item.
export type Stage = "idle" | "editing" | "cleared";
const key = new PluginKey<Stage>("currentBlock");

// Whether editors have started editing: until the text first takes focus, no block is current
// (no outline, toolbar or settings), as in Gutenberg. A state without the plugin counts as started.
export const editingStarted = (state: EditorState) => (key.getState(state) ?? "editing") === "editing";

// The block path's Document item (K7), Gutenberg's "clear selection": no block is current until
// the text takes focus again or a block is selected (the list view, a click).
export function clearCurrentBlock(editor: Editor) {
  editor.view.dispatch(clearTransaction(editor.state));
  (editor.view.dom as HTMLElement).blur();
}

export const clearTransaction = (state: EditorState) => state.tr.setMeta(key, "cleared");

// A region inside a block takes the focus without the text ever having it: that is editing too.
export const startEditing = (tr: Transaction) => tr.setMeta(key, "editing");

export function nextStage(tr: Transaction, stage: Stage): Stage {
  const meta = tr.getMeta(key) as Stage | undefined;
  if (meta) return meta;
  return stage === "cleared" && tr.selectionSet ? "editing" : stage;
}

// Outlines the block the toolbar and the inspector act on, so editors always see their target.
export function currentBlockExtension(registry: BlockRegistry) {
  return Extension.create({
    name: "currentBlock",
    addProseMirrorPlugins() {
      return [
        new Plugin<Stage>({
          key,
          state: { init: () => "idle", apply: nextStage },
          props: {
            handleDOMEvents: {
              focus: (view) => {
                if (!editingStarted(view.state)) view.dispatch(view.state.tr.setMeta(key, "editing"));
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
