import { Extension } from "@tiptap/core";
import { Plugin, PluginKey } from "@tiptap/pm/state";
import { Decoration, DecorationSet } from "@tiptap/pm/view";
import { rangeDecorations, selectedBlockRange } from "./block-range";
import { locateBlock } from "./move-block";
import type { BlockRegistry } from "./registry";

// Outlines the block the toolbar and the inspector act on, so editors always see their target.
export function currentBlockExtension(registry: BlockRegistry) {
  return Extension.create({
    name: "currentBlock",
    addProseMirrorPlugins() {
      return [
        new Plugin({
          key: new PluginKey("currentBlock"),
          props: {
            decorations(state) {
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
