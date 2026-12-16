import { Extension, type Editor } from "@tiptap/core";
import { Plugin, PluginKey, TextSelection, type EditorState, type Transaction } from "@tiptap/pm/state";
import type { MessageKey } from "../i18n";
import { actionShortcuts, matchesShortcut } from "./block-actions";
import { transformTransaction } from "./block-transform";
import { removeLink } from "./formatting";
import { locateBlock } from "./move-block";
import type { BlockRegistry } from "./registry";

// Gutenberg's text chords that StarterKit does not bind (K1 of the parity review). "Access" is
// Gutenberg's access modifier, ⌃⌥ on Apple and Shift+Alt elsewhere (block-actions.ts). Chords are
// matched exactly, as for block actions, so a chord never runs a neighbour with one key less.
export type TextChord = {
  label: MessageKey;
  keys: readonly string[];
  run: (editor: Editor, registry: BlockRegistry) => boolean;
};

export const HEADING_LABELS: MessageKey[] = [
  "editor.transform.heading1",
  "editor.transform.heading2",
  "editor.transform.heading3",
  "editor.transform.heading4",
  "editor.transform.heading5",
  "editor.transform.heading6",
];

// A paragraph or a heading becomes a heading of that level, or back to a paragraph (level 0), with
// its text, formatting, id and caret kept. Other blocks are left alone, as in Gutenberg.
export function setTextLevel(
  editor: Editor,
  registry: BlockRegistry,
  level: number,
  label: MessageKey,
): boolean {
  const block = locateBlock(editor.state, registry);
  const node = block && !block.count ? editor.state.doc.nodeAt(block.start) : null;
  if (!block || !node || !["paragraph", "heading"].includes(node.type.name)) return false;
  const target = level
    ? { id: `heading${level}`, type: "heading", level, label }
    : { id: "paragraph", type: "paragraph", label };
  const tr = transformTransaction(editor.state, block, target);
  // Already of that kind: the chord is used up, nothing changes.
  if (tr) editor.view.dispatch(tr);
  return true;
}

export const TEXT_CHORDS: readonly TextChord[] = [
  ...(["editor.block.paragraph", ...HEADING_LABELS] as const).map((label, level) => ({
    label,
    keys: [`Access-${level}`],
    run: (editor: Editor, registry: BlockRegistry) => setTextLevel(editor, registry, level, label),
  })),
  {
    label: "editor.shortcuts.code",
    keys: ["Access-x"],
    run: (editor) => editor.commands.toggleMark("code"),
  },
  {
    label: "editor.link.remove",
    keys: ["Mod-Shift-k"],
    // Used up even without a link: ProseMirror's keymap would otherwise retry it as Mod-k.
    run: (editor, registry) => {
      removeLink(editor, registry);
      return true;
    },
  },
];

// Select all by steps, as in Gutenberg: the first press selects the text of the current block, the
// next one (or the first one in an empty block, or with a block selected) every block.
export function selectBlockText(state: EditorState): Transaction | null {
  const { selection } = state;
  if (!(selection instanceof TextSelection)) return null;
  const { $from, $to } = selection;
  if (!$from.sameParent($to) || !$from.parent.isTextblock) return null;
  const start = $from.start();
  const end = $from.end();
  if (selection.from === start && selection.to === end) return null;
  return state.tr.setSelection(TextSelection.create(state.doc, start, end));
}

export const SELECT_ALL = "Mod-a";

export function keyboardParityExtension(registry: BlockRegistry) {
  return Extension.create({
    name: "keyboardParity",
    // Ahead of the keymaps: ProseMirror's keymap retries Mod-Shift-k without Shift, as Mod-k (the
    // link field), when nothing bound the exact chord before it.
    priority: 1000,
    addProseMirrorPlugins() {
      const editor = this.editor;
      return [
        new Plugin({
          key: new PluginKey("keyboardParity"),
          props: {
            handleKeyDown: (view, event) => {
              if (matchesShortcut(event, SELECT_ALL)) {
                const tr = selectBlockText(view.state);
                if (!tr) return false;
                view.dispatch(tr);
                return true;
              }
              const chord = TEXT_CHORDS.find((candidate) =>
                candidate.keys.some((key) =>
                  actionShortcuts({ shortcut: key }).some((resolved) => matchesShortcut(event, resolved)),
                ),
              );
              return chord !== undefined && chord.run(editor, registry);
            },
          },
        }),
      ];
    },
  });
}
