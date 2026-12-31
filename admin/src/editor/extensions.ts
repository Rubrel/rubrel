import type { Extensions } from "@tiptap/core";
import UniqueID from "@tiptap/extension-unique-id";
import StarterKit from "@tiptap/starter-kit";
import { SafeLink } from "./link";
import { MarkdownPaste } from "./markdown-paste";
import { NativeStyles } from "./native-styles";
import { nodeFromBlock } from "./nodes";
import { assertResolvable, type BlockRegistry } from "./registry";
import { tableExtensions } from "./table";
import type { ThemeViews } from "./theme-views";
import { textBlockKeys } from "./text-block-keys";
import { TextAlign } from "./text-align";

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

// The block types that carry an id, and that a template may lock.
export const blockTypes = (registry: BlockRegistry) => [
  ...IDENTIFIED_BLOCKS,
  ...registry.list().map((schema) => schema["x-rubrel"].name),
];

// Extensions shared by the interactive editor, the static renderer and the Markdown export,
// so the three never disagree on the document schema.
export function coreExtensions(registry: BlockRegistry, themeViews?: ThemeViews): Extensions {
  assertResolvable(registry);
  const blocks = registry.list();
  return [
    // The drop indicator uses the color of the focus, so drop targets are easy to see.
    StarterKit.configure({ link: false, dropcursor: { color: "var(--ring)", width: 2 } }),
    // Inline formatting (lot B): links held to safeUrl, text alignment as data-align.
    SafeLink,
    TextAlign,
    // Block styles of paragraphs and headings (ADR 0042).
    NativeStyles,
    ...blocks.map((schema) => nodeFromBlock(schema, themeViews)),
    // Rows and cells of table blocks, and the keys of tables and button labels.
    ...tableExtensions,
    textBlockKeys(blocks),
    UniqueID.configure({ types: blockTypes(registry) }),
  ];
}

export function editingExtensions(registry: BlockRegistry, themeViews?: ThemeViews): Extensions {
  return [...coreExtensions(registry, themeViews), MarkdownPaste];
}
