import type { Extensions } from "@tiptap/core";
import UniqueID from "@tiptap/extension-unique-id";
import { Markdown } from "@tiptap/markdown";
import StarterKit from "@tiptap/starter-kit";
import { MarkdownPaste } from "./markdown-paste";
import { nodeFromBlock } from "./nodes";
import { assertResolvable, type BlockRegistry } from "./registry";

// Block-level node types that carry a stable id (ADR 0037, ADR 0024): AI provenance and
// comments are attached to these ids, so they must survive edits, drag and drop and undo.
export const IDENTIFIED_BLOCKS = [
  "paragraph",
  "heading",
  "blockquote",
  "bulletList",
  "orderedList",
  "codeBlock",
  "horizontalRule",
];

// Extensions shared by the interactive editor, the static renderer and the Markdown export,
// so the three never disagree on the document schema.
export function coreExtensions(registry: BlockRegistry): Extensions {
  assertResolvable(registry);
  const blocks = registry.list();
  return [
    // The drop indicator uses the focus ring color, so drop targets are easy to see.
    StarterKit.configure({ link: { openOnClick: false }, dropcursor: { color: "var(--ring)", width: 2 } }),
    Markdown,
    ...blocks.map(nodeFromBlock),
    UniqueID.configure({ types: [...IDENTIFIED_BLOCKS, ...blocks.map((schema) => schema["x-rubrel"].name)] }),
  ];
}

export function editingExtensions(registry: BlockRegistry): Extensions {
  return [...coreExtensions(registry), MarkdownPaste];
}
