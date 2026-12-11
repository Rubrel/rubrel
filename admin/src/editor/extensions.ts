import type { Extensions } from "@tiptap/core";
import UniqueID from "@tiptap/extension-unique-id";
import { Markdown } from "@tiptap/markdown";
import StarterKit from "@tiptap/starter-kit";
import { MarkdownPaste } from "./markdown-paste";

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
export function coreExtensions(): Extensions {
  return [
    StarterKit.configure({ link: { openOnClick: false } }),
    Markdown,
    UniqueID.configure({ types: IDENTIFIED_BLOCKS }),
  ];
}

export function editingExtensions(): Extensions {
  return [...coreExtensions(), MarkdownPaste];
}
