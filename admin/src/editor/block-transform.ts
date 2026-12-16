import { Fragment, type Node as PMNode, type Schema } from "@tiptap/pm/model";
import { TextSelection, type EditorState, type Transaction } from "@tiptap/pm/state";
import type { MessageKey } from "../i18n";
import type { BlockAction, BlockTarget } from "./block-actions";
import { blockNode, transactionAction } from "./block-edit";
import { carriedAttrs, splitAttrs } from "./native-styles";

// Lot A: "Transform to", between the text blocks. The text and its formatting are kept (code keeps
// the text only); a one-to-one transform keeps the block's id, so provenance stays attached to it.

type Target = { id: string; type: string; level?: number; label: MessageKey };

export const TRANSFORM_TARGETS: readonly Target[] = [
  { id: "paragraph", type: "paragraph", label: "editor.block.paragraph" },
  { id: "heading1", type: "heading", level: 1, label: "editor.transform.heading1" },
  { id: "heading2", type: "heading", level: 2, label: "editor.transform.heading2" },
  { id: "heading3", type: "heading", level: 3, label: "editor.transform.heading3" },
  { id: "blockquote", type: "blockquote", label: "editor.block.blockquote" },
  { id: "bulletList", type: "bulletList", label: "editor.block.bulletList" },
  { id: "orderedList", type: "orderedList", label: "editor.block.orderedList" },
  { id: "codeBlock", type: "codeBlock", label: "editor.block.codeBlock" },
];

const SOURCES = new Set(TRANSFORM_TARGETS.map((target) => target.type));

// The inline content of each line of a text block: a paragraph is one line, each item of a list or
// paragraph of a quote is one, and so is each line of code.
function linesOf(node: PMNode, schema: Schema): Fragment[] {
  if (node.type.name === "codeBlock") {
    return node.textContent
      .split("\n")
      .map((line) => (line ? Fragment.from(schema.text(line)) : Fragment.empty));
  }
  if (node.isTextblock) return [node.content];
  const lines: Fragment[] = [];
  node.descendants((child) => {
    if (child.isTextblock) lines.push(...linesOf(child, schema));
    return !child.isTextblock;
  });
  return lines;
}

function build(
  schema: Schema,
  target: Target,
  lines: Fragment[],
  id: unknown,
  carried: Record<string, unknown>,
): PMNode | PMNode[] | null {
  const { paragraph, listItem } = schema.nodes;
  const type = schema.nodes[target.type];
  if (!type || !paragraph || !listItem) return null;
  const attrs = { id, level: target.level, ...carried };
  // Every paragraph of a list or quote keeps its look; only the first keeps the id, so the others
  // are new blocks and take no more than their author may add.
  const added = splitAttrs(carried);
  const paragraphs = lines.map((line, index) => paragraph.create(index ? added : { id, ...carried }, line));
  switch (target.type) {
    case "paragraph":
      return paragraphs;
    case "heading":
      return lines.length === 1 ? type.create(attrs, lines[0]) : null;
    case "codeBlock": {
      const text = lines.map((line) => line.textBetween(0, line.size, "\n", "\n")).join("\n");
      return type.create(attrs, text ? schema.text(text) : null);
    }
    case "blockquote":
      return type.create(
        attrs,
        lines.map((line) => paragraph.create(null, line)),
      );
    default:
      return type.create(
        attrs,
        lines.map((line) => listItem.create(null, paragraph.create(null, line))),
      );
  }
}

function sameKind(node: PMNode, target: Target): boolean {
  return node.type.name === target.type && (target.level === undefined || node.attrs.level === target.level);
}

// Replaces the current text block with the target kind; null when it is not a text block, already
// of that kind, or the result is not allowed there.
export function transformTransaction(
  state: EditorState,
  block: BlockTarget,
  target: Target,
): Transaction | null {
  const node = blockNode(state, block);
  if (!node || !SOURCES.has(node.type.name) || sameKind(node, target)) return null;
  // Alignment, styles, classes and anchor go where the target takes them.
  const carried = carriedAttrs(node, target.type);
  const built = build(state.schema, target, linesOf(node, state.schema), node.attrs.id, carried);
  const content = built && Fragment.from(built);
  const $start = state.doc.resolve(block.start);
  if (!content || content.size === 0 || !$start.parent.canReplace(block.index, block.index + 1, content))
    return null;
  // The cursor stays at the same place in the text when a text block becomes another text block.
  const { $from } = state.selection;
  const offset =
    $from.parent === node && content.childCount === 1 && content.child(0).isTextblock
      ? $from.parentOffset
      : 0;
  const tr = state.tr.replaceWith(block.start, block.start + block.size, content);
  const first = tr.doc.nodeAt(block.start);
  return tr.setSelection(
    TextSelection.near(tr.doc.resolve(block.start + 1 + Math.min(offset, first ? first.content.size : 0))),
  );
}

export const TRANSFORM_BLOCK_ACTIONS: readonly BlockAction[] = TRANSFORM_TARGETS.map((target) =>
  transactionAction(
    { id: `block.transform.${target.id}`, label: target.label, icon: "layout-grid", group: "transform" },
    (state, block) => transformTransaction(state, block, target),
  ),
);
