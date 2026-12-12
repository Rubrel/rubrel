import { Extension, type Editor } from "@tiptap/core";
import { NodeSelection, Plugin, PluginKey, type EditorState } from "@tiptap/pm/state";
import { dropPoint } from "@tiptap/pm/transform";
import { Decoration, DecorationSet } from "@tiptap/pm/view";
import { selectBlocks } from "./block-range";

// Drag feedback (K7), as Gutenberg's: the dragged blocks dim where they are, and a small chip with
// their name follows the pointer instead of a picture of the whole block.
type Source = { from: number; to: number } | null;
const sourceKey = new PluginKey<Source>("dragSource");

export const dragSource = (state: EditorState): Source => sourceKey.getState(state) ?? null;

function sourceDecorations(state: EditorState): DecorationSet | null {
  const source = dragSource(state);
  if (!source) return null;
  const decorations: Decoration[] = [];
  const $from = state.doc.resolve(source.from);
  let pos = source.from;
  for (let index = $from.index(); index < $from.parent.childCount && pos < source.to; index++) {
    const size = $from.parent.child(index).nodeSize;
    decorations.push(Decoration.node(pos, pos + size, { class: "rubrel-drag-source" }));
    pos += size;
  }
  return DecorationSet.create(state.doc, decorations);
}

// The chip under the pointer: the browser takes its picture when setDragImage is called, so it is
// in the page for that moment only.
function dragChip(data: DataTransfer, label: string) {
  const chip = document.createElement("div");
  chip.className = "rubrel-drag-chip";
  chip.textContent = label;
  document.body.append(chip);
  data.setDragImage(chip, 0, 0);
  setTimeout(() => chip.remove());
}

// Marks the dragged blocks until the drag ends, dropped or cancelled (dragend reaches the window
// from the drag handle, which is outside the text).
function markSource(editor: Editor, from: number, to: number) {
  const { view } = editor;
  view.dispatch(view.state.tr.setMeta(sourceKey, { from, to }));
  window.addEventListener(
    "dragend",
    () => {
      draggedRange = null;
      if (!editor.isDestroyed && dragSource(view.state))
        view.dispatch(view.state.tr.setMeta(sourceKey, null));
    },
    { once: true },
  );
}

// Starts dragging the block at `start` with ProseMirror's own drop handling: on drop, ProseMirror
// deletes the current selection (this block) and inserts it where the drop cursor shows.
export function startBlockDrag(editor: Editor, start: number, data: DataTransfer, label: string): void {
  const { view } = editor;
  const selection = NodeSelection.create(view.state.doc, start);
  view.dispatch(view.state.tr.setSelection(selection));
  data.effectAllowed = "move";
  data.setData("text/plain", selection.node.textContent);
  dragChip(data, label);
  markSource(editor, start, start + selection.node.nodeSize);
  view.dragging = { slice: selection.content(), move: true };
}

// Several selected blocks being dragged (K3, G40). ProseMirror would delete the selected text, which
// covers only part of the first and last blocks, so the drop handler below moves the whole blocks.
let draggedRange: { from: number; to: number } | null = null;

export function startBlocksDrag(
  editor: Editor,
  from: number,
  to: number,
  data: DataTransfer,
  label: string,
): void {
  const { view } = editor;
  const slice = view.state.doc.slice(from, to);
  data.effectAllowed = "move";
  data.setData("text/plain", slice.content.textBetween(0, slice.content.size, "\n\n"));
  dragChip(data, label);
  markSource(editor, from, to);
  view.dragging = { slice, move: true };
  draggedRange = { from, to };
}

export const blockDragExtension = Extension.create({
  name: "blockDrag",
  addProseMirrorPlugins() {
    return [
      new Plugin<Source>({
        key: sourceKey,
        state: {
          init: () => null,
          apply: (tr, source) => {
            const meta = tr.getMeta(sourceKey) as Source | undefined;
            if (meta !== undefined) return meta;
            // A drop (or any change) ends the drag's feedback: positions are stale anyway.
            return tr.docChanged ? null : source;
          },
        },
        props: {
          decorations: sourceDecorations,
          handleDrop(view, event, slice, moved) {
            const range = draggedRange;
            draggedRange = null;
            if (!range || !moved) return false;
            const hit = view.posAtCoords({ left: event.clientX, top: event.clientY });
            const target = hit && dropPoint(view.state.doc, hit.pos, slice);
            // Dropped on the blocks themselves, or where they may not go: nothing moves.
            if (target === null || !hit || (target > range.from && target < range.to)) return true;
            const tr = view.state.tr.delete(range.from, range.to);
            const pos = tr.mapping.map(target);
            const $pos = tr.doc.resolve(pos);
            if (!$pos.parent.canReplace($pos.index(), $pos.index(), slice.content)) return true;
            tr.insert(pos, slice.content);
            const last = pos + slice.content.size - (slice.content.lastChild?.nodeSize ?? 0);
            const selection = selectBlocks(tr, pos, last);
            if (selection) tr.setSelection(selection);
            view.focus();
            view.dispatch(tr.setMeta("uiEvent", "drop"));
            return true;
          },
        },
      }),
    ];
  },
});
