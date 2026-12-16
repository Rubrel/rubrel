import { Extension, type Editor, type JSONContent } from "@tiptap/core";
import { NodeSelection, Plugin, PluginKey, type EditorState } from "@tiptap/pm/state";
import { plural, t } from "../i18n";
import { isSilent, withoutSilentBlocks } from "./block-markdown";
import { MARKDOWN } from "./markdown-module";
import { locateBlock } from "./move-block";
import type { BlockAction, BlockActionContext } from "./block-actions";
import { removeTransaction } from "./block-edit";
import type { BlockRegistry } from "./registry";
import type { BlockDocument } from "./types";

// Whole blocks on the clipboard (K3, G25), as in Gutenberg: with blocks selected (a selected block,
// or several), Mod-c and Mod-x copy or cut the blocks themselves, not the text the selection
// happens to cover in the first and last ones. The clipboard gets ProseMirror's HTML, so a paste
// in the editor creates the same blocks (with new ids), and Markdown as its plain text, for any
// other application. Mod-v needs nothing: ProseMirror pastes that HTML as blocks.

export type SelectedBlocks = { from: number; to: number; count: number };

// The blocks selected as blocks, or null for a caret or text inside one block.
export function selectedBlocks(state: EditorState, registry: BlockRegistry): SelectedBlocks | null {
  const block = locateBlock(state, registry);
  if (!block) return null;
  if (!block.count && !(state.selection instanceof NodeSelection && state.selection.from === block.start)) {
    return null;
  }
  return { from: block.start, ...blockSpan(state, block) };
}

// The end of a block, or of the last block of a multi-selection, and how many blocks that is.
export function blockSpan(
  state: EditorState,
  block: NonNullable<ReturnType<typeof locateBlock>>,
): { to: number; count: number } {
  const $start = state.doc.resolve(block.start);
  const count = block.count ?? 1;
  let to = block.start;
  for (let index = block.index; index < block.index + count; index++)
    to += $start.parent.child(index).nodeSize;
  return { to, count };
}

// What the clipboard gets for the blocks between two positions: HTML that ProseMirror pastes back
// as the same blocks, and Markdown (blocks without text left out, as in the export). The Markdown
// serializer is a lazy chunk preloaded when the editor is idle; until it is there, the plain text.
export function blocksForClipboard(editor: Editor, registry: BlockRegistry, from: number, to: number) {
  const parts = clipboardParts(editor, registry, from, to);
  return { html: parts.html, text: parts.markdown() || parts.text };
}

// The HTML and plain text now, the Markdown when asked: a cut removes the blocks before the
// Markdown chunk may have arrived.
function clipboardParts(editor: Editor, registry: BlockRegistry, from: number, to: number) {
  const slice = editor.state.doc.slice(from, to);
  const { dom, text } = editor.view.serializeForClipboard(slice);
  const doc = { type: "doc", content: slice.content.toJSON() as JSONContent[] } as BlockDocument;
  const silent = (type: string) => isSilent(registry.get(type));
  const markdown = () =>
    MARKDOWN.get()
      ?.markdownOf(editor)
      .serialize(withoutSilentBlocks(doc, silent) as JSONContent)
      .trim() ?? "";
  return { html: dom.innerHTML, text, markdown };
}

// The editor's status line (BlockEditor) listens to this event on the editor's element.
export const STATUS_EVENT = "rubrel-status";

export function announce(editor: { view: { dom: Element } }, message: string) {
  editor.view.dom.dispatchEvent(new CustomEvent(STATUS_EVENT, { detail: message }));
}

// Puts blocks on the system clipboard from a menu (no clipboard event to fill): the async API. Its
// items may be promises, so the plain text can wait for the Markdown chunk while the write itself
// stays in the user's gesture.
function writeBlocks(editor: Editor, registry: BlockRegistry, blocks: SelectedBlocks) {
  const parts = clipboardParts(editor, registry, blocks.from, blocks.to);
  const text = MARKDOWN.load().then(
    () => parts.markdown() || parts.text,
    () => parts.text,
  );
  const blob = (type: string, data: string) => new Blob([data], { type });
  void navigator.clipboard
    ?.write([
      new ClipboardItem({
        "text/html": blob("text/html", parts.html),
        "text/plain": text.then((plain) => blob("text/plain", plain)),
      }),
    ])
    .catch(() => undefined);
}

export function copyBlocks(editor: Editor, registry: BlockRegistry, blocks: SelectedBlocks) {
  writeBlocks(editor, registry, blocks);
  announce(editor, plural("editor.status.copied", blocks.count));
}

// Every block of the entry, top-level blocks counted (containers bring their content).
export function allBlocks(state: Pick<EditorState, "doc">): SelectedBlocks {
  return { from: 0, to: state.doc.content.size, count: state.doc.childCount };
}

// The whole entry as Markdown, for the Markdown view (K9): empty until the Markdown chunk has loaded.
export function documentMarkdown(editor: Editor, registry: BlockRegistry): string {
  const all = allBlocks(editor.state);
  return clipboardParts(editor, registry, all.from, all.to).markdown();
}

// Every block of the entry (K2, the top bar's options menu), as for a selection of them all: blocks
// for a paste in an editor, Markdown for any other application.
export function copyAllBlocks(editor: Editor, registry: BlockRegistry) {
  writeBlocks(editor, registry, allBlocks(editor.state));
  announce(editor, t("editor.status.copiedAll"));
}

const current = ({ editor, block }: BlockActionContext): SelectedBlocks => ({
  from: block.start,
  ...blockSpan(editor.state, block),
});

// Copy and cut in the block menu, for one block or several.
export const CLIPBOARD_BLOCK_ACTIONS: readonly BlockAction[] = [
  {
    id: "block.copy",
    label: "editor.action.copy",
    describe: (context) => plural("editor.action.copyCount", current(context).count),
    icon: "copy",
    group: "edit",
    hint: "Mod-c",
    range: true,
    enabled: () => true,
    run: (context) => {
      copyBlocks(context.editor, context.registry, current(context));
      context.editor.commands.focus();
      return true;
    },
  },
  {
    id: "block.cut",
    label: "editor.action.cut",
    describe: (context) => plural("editor.action.cutCount", current(context).count),
    icon: "scissors",
    group: "edit",
    hint: "Mod-x",
    range: true,
    enabled: ({ editor, block }) => removeTransaction(editor.state, block) !== null,
    run: (context) => {
      const { editor, registry, block } = context;
      const blocks = current(context);
      const tr = removeTransaction(editor.state, block);
      if (!tr) return false;
      writeBlocks(editor, registry, blocks);
      editor.view.focus();
      editor.view.dispatch(tr.scrollIntoView());
      announce(editor, plural("editor.status.cut", blocks.count));
      return true;
    },
  },
];

export function blockClipboardExtension(registry: BlockRegistry) {
  return Extension.create({
    name: "blockClipboard",
    addProseMirrorPlugins() {
      const editor = this.editor;
      const handle = (cut: boolean) => (_view: unknown, event: ClipboardEvent) => {
        const blocks = selectedBlocks(editor.state, registry);
        if (!blocks || !event.clipboardData) return false;
        const { html, text } = blocksForClipboard(editor, registry, blocks.from, blocks.to);
        event.preventDefault();
        event.clipboardData.clearData();
        event.clipboardData.setData("text/html", html);
        event.clipboardData.setData("text/plain", text);
        const block = locateBlock(editor.state, registry);
        const tr = cut && block ? removeTransaction(editor.state, block) : null;
        if (tr) editor.view.dispatch(tr.scrollIntoView().setMeta("uiEvent", "cut"));
        announce(editor, plural(cut && tr ? "editor.status.cut" : "editor.status.copied", blocks.count));
        return true;
      };
      return [
        new Plugin({
          key: new PluginKey("blockClipboard"),
          props: { handleDOMEvents: { copy: handle(false), cut: handle(true) } },
        }),
      ];
    },
  });
}
