import { getSchema } from "@tiptap/core";
import type { Node as PMNode } from "@tiptap/pm/model";
import { EditorState, NodeSelection, TextSelection, type Transaction } from "@tiptap/pm/state";
import { coreExtensions } from "./extensions";
import { locateBlock } from "./move-block";
import { createBlockRegistry } from "./registry";
import type { BlockDocument } from "./types";

// Test helpers for block transactions (not part of the editor bundle).
export const registry = createBlockRegistry();
export const schema = getSchema(coreExtensions(registry));

let next = 0;
// A paragraph with an id, as the unique-id extension would give it.
export const p = (text: string): BlockDocument => ({
  type: "paragraph",
  attrs: { id: `p${++next}` },
  content: text ? [{ type: "text", text }] : [],
});
export const node = (type: string, content: BlockDocument[], attrs: Record<string, unknown> = {}) => ({
  type,
  attrs: { id: `${type}${++next}`, ...attrs },
  content,
});

export const docOf = (...content: BlockDocument[]) => schema.nodeFromJSON({ type: "doc", content });

// A state with the cursor in the text block that reads `text`.
export function cursorIn(doc: PMNode, text: string): EditorState {
  let at = -1;
  doc.descendants((child, pos) => {
    if (at < 0 && child.isTextblock && child.textContent === text) at = pos + 1;
  });
  if (at < 0) throw new Error(`no text block reads "${text}"`);
  return EditorState.create({ doc, selection: TextSelection.create(doc, at) });
}

// A state with the first node of that type selected.
export function nodeSelected(doc: PMNode, type: string): EditorState {
  let at = -1;
  doc.descendants((child, pos) => {
    if (at < 0 && child.type.name === type) at = pos;
  });
  return EditorState.create({ doc, selection: NodeSelection.create(doc, at) });
}

export const target = (state: EditorState) => {
  const block = locateBlock(state, registry);
  if (!block) throw new Error("no current block");
  return block;
};

// Applies a transaction after checking the result against the schema.
export function apply(state: EditorState, tr: Transaction | null): EditorState {
  if (!tr) throw new Error("the transaction was refused");
  tr.doc.check();
  return state.apply(tr);
}

// The document as a compact outline: "paragraph:A", "section[paragraph:B]".
export function outline(doc: PMNode): string[] {
  const out: string[] = [];
  doc.forEach((child) => out.push(describe(child)));
  return out;
}

function describe(node: PMNode): string {
  if (node.isTextblock)
    return `${node.type.name}${node.attrs.level ? node.attrs.level : ""}:${node.textContent}`;
  const children: string[] = [];
  node.forEach((child) => children.push(describe(child)));
  return `${node.type.name}[${children.join(",")}]`;
}

export const ids = (doc: PMNode) => {
  const out: unknown[] = [];
  doc.descendants((child) => {
    if ("id" in child.attrs) out.push(child.attrs.id);
  });
  return out;
};
