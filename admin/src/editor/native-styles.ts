import { Extension, type Editor } from "@tiptap/core";
import type { Node as PMNode } from "@tiptap/pm/model";
import { Plugin, type EditorState, type Transaction } from "@tiptap/pm/state";
import { NATIVE_STYLED } from "./native-blocks";
import { keepStyle, styleClipboard } from "./style-actions";
import { styleAttributes } from "./style-attrs";
import { toStored } from "./styles/style";
import { supportsOf } from "./styles/supports";

// Block styles on paragraphs, headings, lists and quotes (ADR 0042): the style attributes of their
// nodes, and what happens to them when a block is split or becomes another one. Neither may produce a document
// the server refuses (core/styles/guard.go).

const NONE = { style: null, variant: null, className: null, anchor: null };

// What a block keeps when it becomes another kind of block: its alignment, and the styles,
// classes and anchor the target takes. The block keeps its id, so its values are not new ones and
// custom values stay whoever transforms it. A block style belongs to its block type.
export function carriedAttrs(node: PMNode, type: string): Record<string, unknown> {
  const schema = NATIVE_STYLED[type];
  if (!schema) return {};
  const supports = supportsOf(schema);
  const { textAlign, style, variant, className, anchor } = node.attrs;
  return {
    textAlign,
    style: toStored(keepStyle(style, supports, true).kept),
    variant: node.type.name === type ? variant : null,
    className,
    anchor: supports.has("anchor") ? anchor : null,
  };
}

// The attributes of a further paragraph made from one styled block (transform): it is a new block, so
// only what its author may add.
export function splitAttrs(carried: Record<string, unknown>): Record<string, unknown> {
  if (styleClipboard.canManage || !NATIVE_STYLED.paragraph) return { ...carried, anchor: null };
  const { kept } = keepStyle(carried.style, supportsOf(NATIVE_STYLED.paragraph), false);
  return { ...carried, anchor: null, style: toStored(kept), className: null };
}

// Lists and quotes are split by more than one command (Enter on an empty item lifts it out). Whatever
// made a copy of one under a new id, the copy loses what its author may not add, which the server
// would refuse (core/styles/guard.go).
export function copiedWithout(before: EditorState, after: EditorState): Transaction | null {
  const known = new Set<unknown>();
  before.doc.descendants((node) => void known.add(node.attrs.id));
  const looks = (node: PMNode) => JSON.stringify([node.type.name, node.attrs.style, node.attrs.className]);
  const originals = new Set<string>();
  const copies: [number, PMNode][] = [];
  after.doc.descendants((node, pos) => {
    const schema = NATIVE_STYLED[node.type.name];
    if (!schema || node.isTextblock || (node.attrs.style == null && node.attrs.className == null)) return;
    if (known.has(node.attrs.id)) originals.add(looks(node));
    else copies.push([pos, node]);
  });
  const tr = after.tr;
  for (const [pos, node] of copies) {
    if (!originals.has(looks(node))) continue;
    const schema = NATIVE_STYLED[node.type.name];
    if (!schema) continue;
    const { kept } = keepStyle(node.attrs.style, supportsOf(schema), false);
    const style = toStored(kept);
    if (node.attrs.className != null) tr.setNodeAttribute(pos, "className", null);
    if (JSON.stringify(style) !== JSON.stringify(node.attrs.style)) tr.setNodeAttribute(pos, "style", style);
  }
  return tr.docChanged ? tr : null;
}

// What the new half of a split block of type `from` must not carry over: its patch.
export function splitPatch(added: PMNode, from: string, canManage: boolean): Record<string, unknown> {
  const schema = NATIVE_STYLED[added.type.name];
  if (added.type.name !== from || !schema) return NONE;
  if (canManage) return { anchor: null };
  const { kept } = keepStyle(added.attrs.style, supportsOf(schema), false);
  return { anchor: null, style: toStored(kept), className: null };
}

// Enter in a styled text block: both halves keep its look, as in Gutenberg. The anchor stays unique,
// a block of another type starts bare (a paragraph after a heading), and the new half only gets the
// custom values and classes its author may add.
function splitStyled(editor: Editor): boolean {
  const { $from } = editor.state.selection;
  const node = $from.parent;
  const type = node.type.name;
  const styled = Object.keys(NONE).some((key) => node.attrs[key] != null);
  // An empty block may have to leave its container instead, and a list item splits its own way.
  if (!NATIVE_STYLED[type] || !styled || node.content.size === 0 || $from.node(-1).type.name === "listItem")
    return false;
  // At the start of the text, the new block is the empty one before the caret.
  const atStart = $from.parentOffset === 0;
  return editor
    .chain()
    .splitBlock()
    .command(({ tr }) => {
      const second = tr.selection.$from.before();
      const first = tr.doc.resolve(second).nodeBefore;
      const at = atStart && first ? second - first.nodeSize : second;
      const added = tr.doc.nodeAt(at);
      if (!added) return true;
      const patch = splitPatch(added, type, styleClipboard.canManage);
      for (const [key, value] of Object.entries(patch))
        if (key in added.attrs) tr.setNodeAttribute(at, key, value);
      return true;
    })
    .run();
}

export const NativeStyles = Extension.create({
  name: "nativeStyles",
  addGlobalAttributes() {
    return Object.entries(NATIVE_STYLED).map(([type, schema]) => ({
      types: [type],
      attributes: styleAttributes(schema),
    }));
  },
  addProseMirrorPlugins() {
    return [
      new Plugin({
        appendTransaction: (transactions, before, after) =>
          !styleClipboard.canManage && transactions.some((tr) => tr.docChanged)
            ? copiedWithout(before, after)
            : null,
      }),
    ];
  },
  addKeyboardShortcuts() {
    return { Enter: () => splitStyled(this.editor) };
  },
});
